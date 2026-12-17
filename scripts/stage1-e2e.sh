#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${FORTERIA_IMAGE:-forteria:0.2.0}"
PORT="${FORTERIA_PORT:-18080}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="${FORTERIA_CONTAINER:-forteria-stage1-$RUN_ID}"
CONFIG_VOLUME="${FORTERIA_CONFIG_VOLUME:-forteria-stage1-config-$RUN_ID}"
DATA_VOLUME="${FORTERIA_DATA_VOLUME:-forteria-stage1-data-$RUN_ID}"
BASE="http://127.0.0.1:$PORT"
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
  DOCKER+=(--context "$DOCKER_CONTEXT")
fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage1.XXXXXXXX")"
if pwd -W > /dev/null 2>&1; then
  TMP="$(cd "$TMP" && pwd -W)"
fi
PATTERNS="$TMP/token-patterns"
ASKPASS_NATIVE="$TMP"
if pwd -W > /dev/null 2>&1; then
  ASKPASS_NATIVE="$(cd "$TMP" && pwd -W)"
fi
ASKPASS="$ASKPASS_NATIVE/git-askpass"
DENY_ASKPASS="$ASKPASS_NATIVE/git-deny"
chmod 700 "$TMP"
touch "$PATTERNS"
chmod 600 "$PATTERNS"
cat > "$ASKPASS" <<'ASKPASS'
#!/usr/bin/env bash
case "$1" in
  *Username*) printf '%s\n' "${FORTERIA_GIT_USERNAME:?}" ;;
  *Password*) printf '%s\n' "${FORTERIA_TEST_PAT:?}" ;;
  *) exit 1 ;;
esac
ASKPASS
cat > "$DENY_ASKPASS" <<'DENY'
#!/usr/bin/env bash
exit 1
DENY
chmod 700 "$ASKPASS" "$DENY_ASKPASS"
export GIT_TERMINAL_PROMPT=0 GIT_ASKPASS="$ASKPASS"
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0=
curl() {
  command curl --disable "$@"
}
CURRENT_STEP=bootstrap
FAIL_CAPTURED=0
FAIL_DIR="${FORTERIA_E2E_FAILURE_DIR:-$ROOT/.cache/stage1-e2e-failures/$RUN_ID}"

sanitize_command() {
  sed -E \
    -e 's/forteria_(pat|session|pre_auth_session|csrf)_[A-Za-z0-9._-]+/<redacted-credential>/g' \
    -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' \
    -e 's/(PRIVATE-TOKEN:|Authorization:|Cookie:|X-CSRF-Token:|token=|password=)[^ "\r\n]+/\1<redacted>/gi' \
    -e 's#(postgres(ql)?://)[^/@[:space:]]+@#\1<redacted>@#g'
}

capture_failure() {
  local exit_code="$1" line="$2" command="$3" sanitized
  if [[ "$FAIL_CAPTURED" -eq 1 ]]; then
    return
  fi
  FAIL_CAPTURED=1
  sanitized="$(printf '%s' "$command" | sanitize_command)"
  mkdir -p "$FAIL_DIR"
  chmod 700 "$FAIL_DIR"
  {
    printf 'E2E_FAILURE_EXIT=%s\n' "$exit_code"
    printf 'E2E_FAILURE_LINE=%s\n' "$line"
    printf 'E2E_FAILURE_STEP=%s\n' "$CURRENT_STEP"
    printf 'E2E_FAILURE_COMMAND=%s\n' "$sanitized"
    printf 'E2E_FAILURE_TIME=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    printf 'E2E_TEMP_DIR=%s\n' "$TMP"
  } | tee "$FAIL_DIR/failure.txt" >&2
  for name in ls-remote-workhorse-restart.stdout ls-remote-workhorse-restart.stderr readiness.log docker-inspect.log workhorse-before.pid workhorse-after.pid; do
    if [[ -f "$TMP/$name" ]]; then
      cp "$TMP/$name" "$FAIL_DIR/$name"
    fi
  done
  if ! "${DOCKER[@]}" inspect "$NAME" > "$FAIL_DIR/container-inspect.json" 2>&1; then
    printf 'container inspect unavailable\n' >> "$FAIL_DIR/failure.txt"
  fi
  if ! "${DOCKER[@]}" logs "$NAME" > "$FAIL_DIR/container.log" 2>&1; then
    printf 'container logs unavailable\n' >> "$FAIL_DIR/failure.txt"
  fi
  if ! "${DOCKER[@]}" exec "$NAME" ps -ef > "$FAIL_DIR/processes.log" 2>&1; then
    printf 'process snapshot unavailable\n' >> "$FAIL_DIR/failure.txt"
  fi
  if ! "${DOCKER[@]}" exec "$NAME" sh -c 'ss -lxp; ss -ltnp' > "$FAIL_DIR/sockets.log" 2>&1; then
    printf 'socket snapshot unavailable\n' >> "$FAIL_DIR/failure.txt"
  fi
  for log in access error; do
    if "${DOCKER[@]}" exec "$NAME" test -e "/var/log/nginx/$log.log"; then
      if ! "${DOCKER[@]}" exec "$NAME" cat "/var/log/nginx/$log.log" > "$FAIL_DIR/nginx-$log.log" 2>&1; then
        printf 'NGINX %s log unavailable\n' "$log" >> "$FAIL_DIR/failure.txt"
      fi
    fi
  done
  local secret_files
  secret_files="$FAIL_DIR/.secret-files"
  if grep -R -l -E 'forteria_pat_[A-Za-z0-9._-]+|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+' "$FAIL_DIR" > "$secret_files"; then
    while IFS= read -r file; do
      sed -i -E \
        -e 's/forteria_pat_[A-Za-z0-9._-]+/<redacted-pat>/g' \
        -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' "$file"
    done < "$secret_files"
  fi
  rm -f "$secret_files"
  printf 'E2E_FAILURE_DIR=%s\n' "$FAIL_DIR" >&2
}

on_error() {
  local exit_code="$1" line="$2" command="$3"
  if [[ "$BASH_SUBSHELL" -gt 0 ]]; then
    return
  fi
  capture_failure "$exit_code" "$line" "$command"
}

on_exit() {
  local exit_code="$1"
  if [[ "$exit_code" -ne 0 && "$FAIL_CAPTURED" -eq 0 ]]; then
    capture_failure "$exit_code" 0 'exit without an ERR trap'
  fi
  if [[ "$exit_code" -eq 0 ]]; then
    rm -rf "$TMP"
  else
    printf 'E2E_TEMP_PRESERVED=%s\n' "$TMP" >&2
  fi
  return "$exit_code"
}

trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'on_exit "$?"' EXIT

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  capture_failure 1 "${BASH_LINENO[0]}" "fail: $1"
  exit 1
}

step() {
  CURRENT_STEP="$1"
  printf 'STEP_BEGIN time=%s step=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$CURRENT_STEP"
}

step_done() {
  printf 'STEP_DONE time=%s step=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1"
}

pass() {
  printf 'PASS: %s\n' "$1"
}

json_number() {
  sed -n "s/.*\"$1\": \([0-9][0-9]*\).*/\1/p" | head -n 1
}

json_string() {
  sed -n "s/.*\"$1\": \"\([^\"]*\)\".*/\1/p" | head -n 1
}

ctl() {
  "${DOCKER[@]}" exec "$NAME" forteriactl "$@"
}

create_project() {
  local output
  output="$(ctl project create --owner "$1" --path "$2" --name "$2" --visibility "$3")"
  PROJECT_ID="$(printf '%s' "$output" | json_number id)"
  PROJECT_PATH="$(printf '%s' "$output" | json_string relative_path)"
  PROJECT_STATE="$(printf '%s' "$output" | json_string repository_state)"
  [[ -n "$PROJECT_ID" && "$PROJECT_STATE" == "${4:-ready}" ]] || fail "create project $2"
}

create_pat() {
  local output
  output="$(ctl pat create --user "$1" --name "$2" --scopes "$3" --expires-at "$4")"
  PAT_ID="$(printf '%s' "$output" | json_number id)"
  PAT_SECRET="$(printf '%s' "$output" | json_string token)"
  [[ -n "$PAT_ID" && "$PAT_SECRET" == forteria_pat_* ]] || fail "create PAT $2"
  printf '%s\n' "$PAT_SECRET" >> "$PATTERNS"
}

use_pat() {
  export FORTERIA_GIT_USERNAME="$1" FORTERIA_TEST_PAT="$2"
}

anonymous_git() {
  GIT_ASKPASS="$DENY_ASKPASS" git -c credential.helper= "$@"
}

api_get() {
  local token="$1" url="$2" output="$3"
  printf 'header = "PRIVATE-TOKEN: %s"\n' "$token" |
    curl --silent --show-error --fail --config - --dump-header "$output.headers" --output "$output" "$BASE$url"
}

api_status() {
  local token="$1" url="$2" output="$3"
  printf 'header = "PRIVATE-TOKEN: %s"\n' "$token" |
    curl --silent --show-error --config - --output "$output" --write-out '%{http_code}' "$BASE$url"
}

http_status() {
  local username="$1" token="$2" url="$3"
  printf 'user = "%s:%s"\n' "$username" "$token" |
    curl --silent --output "$TMP/http-null" --write-out '%{http_code}' --config - "$BASE$url"
}

anonymous_status() {
  curl --silent --output "$TMP/http-null" --write-out '%{http_code}' "$BASE$1"
}

wait_docker_healthy() {
  local attempts=0 max_attempts="${FORTERIA_DOCKER_INSPECT_ATTEMPTS:-60}"
  local retry_delay="${FORTERIA_DOCKER_INSPECT_RETRY_DELAY:-2}"
  local output health state stderr state_output state_stderr state_exit exit_code
  if [[ ! "$max_attempts" =~ ^[1-9][0-9]*$ || ! "$retry_delay" =~ ^[0-9]+$ ]]; then
    fail "invalid Docker inspect retry budget"
    return 1
  fi
  DOCKER_HEALTH=""
  while [[ "$attempts" -lt "$max_attempts" ]]; do
    attempts=$((attempts + 1))
    exit_code=0
    state="unavailable"
    state_exit=0
    if output="$("${DOCKER[@]}" inspect --format '{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$NAME" 2> "$TMP/docker-inspect.stderr")"; then
      health="${output##*|}"
      state="${output%%|*}"
    else
      exit_code=$?
      health="unavailable"
      if state_output="$("${DOCKER[@]}" inspect --format '{{.State.Status}}' "$NAME" 2> "$TMP/docker-state.stderr")"; then
        state="$state_output"
      else
        state_exit=$?
      fi
    fi
    stderr="$(sanitize_command < "$TMP/docker-inspect.stderr" | tr '\r\n' '  ')"
    state_stderr=""
    if [[ -f "$TMP/docker-state.stderr" ]]; then
      state_stderr="$(sanitize_command < "$TMP/docker-state.stderr" | tr '\r\n' '  ')"
      rm -f "$TMP/docker-state.stderr"
    fi
    if [[ "$exit_code" -ne 0 || "$health" != healthy ]]; then
      printf 'DOCKER_INSPECT_ATTEMPT=%s exit_code=%s container_state=%s health=%s stderr=%s state_exit_code=%s state_stderr=%s\n' \
        "$attempts" "$exit_code" "$(printf '%s' "$state" | sanitize_command | tr '\r\n' '  ')" "$health" \
        "${stderr:-<empty>}" "$state_exit" "${state_stderr:-<empty>}" | tee -a "$TMP/docker-inspect.log" >&2
    fi
    if [[ "$exit_code" -eq 0 && "$health" == healthy ]]; then
      DOCKER_HEALTH="$health"
      return 0
    fi
    if [[ "$attempts" -ge "$max_attempts" ]]; then
      fail "Docker healthcheck timeout after $attempts inspect attempts"
      return 1
    fi
    sleep "$retry_delay"
  done
  return 1
}

wait_ready() {
  local attempts=0 response health
  until curl --silent --fail "$BASE/health/ready" > "$TMP/ready.json"; do
    attempts=$((attempts + 1))
    [[ "$attempts" -lt 120 ]] || fail "readiness timeout"
    sleep 2
  done
  if ! wait_docker_healthy; then
    return 1
  fi
  response="$(tr -d '\r\n' < "$TMP/ready.json")"
  health="$DOCKER_HEALTH"
  printf 'READINESS_OK time=%s step=%s http=200 health=%s response=%s\n' \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$CURRENT_STEP" "$health" "$response" | tee -a "$TMP/readiness.log"
}

wait_state() {
  local id="$1" expected="$2" output state attempts=0
  while true; do
    output="$(ctl project get --id "$id")"
    state="$(printf '%s' "$output" | json_string repository_state)"
    [[ "$state" == "$expected" ]] && return 0
    attempts=$((attempts + 1))
    [[ "$attempts" -lt 60 ]] || fail "project $id did not reach $expected"
    sleep 1
  done
}

expect_git_failure() {
  local description="$1"
  shift
  if "$@" > "$TMP/expected-failure.log" 2>&1; then
    fail "$description unexpectedly succeeded"
  fi
  pass "$description"
}

assert_project_content() {
  local directory="$1" expected_sha="$2"
  [[ "$(git -C "$directory" rev-parse HEAD)" == "$expected_sha" ]] || fail "SHA mismatch in $directory"
  grep -q 'Forteria stage 1' "$directory/README.md" || fail "README mismatch"
  grep -q 'nested-content' "$directory/docs/nested/file.txt" || fail "nested file mismatch"
  grep -q 'second-clone-change' "$directory/docs/nested/file.txt" || fail "second clone change missing"
}

workhorse_restart_once() {
  local iteration="$1"
  step "workhorse-$iteration-pid-before"
  WORKHORSE_BEFORE="$("${DOCKER[@]}" exec "$NAME" pgrep -f '^gitlab-workhorse ')"
  printf '%s\n' "$WORKHORSE_BEFORE" | tee "$TMP/workhorse-before.pid" "$TMP/workhorse-$iteration-before.pid" > /dev/null
  printf 'WORKHORSE_BEFORE_PID=%s ITERATION=%s\n' "$WORKHORSE_BEFORE" "$iteration"

  step "workhorse-$iteration-stop"
  printf 'WORKHORSE_STOP_BEGIN time=%s iteration=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$iteration"
  "${DOCKER[@]}" exec "$NAME" pkill -TERM -f '^gitlab-workhorse '
  printf 'WORKHORSE_STOP_SENT time=%s iteration=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$iteration"

  step "workhorse-$iteration-readiness"
  wait_ready
  "${DOCKER[@]}" exec "$NAME" test -S /var/lib/forteria/run/workhorse.socket
  step "workhorse-$iteration-pid-after"
  WORKHORSE_AFTER="$("${DOCKER[@]}" exec "$NAME" pgrep -f '^gitlab-workhorse ')"
  printf '%s\n' "$WORKHORSE_AFTER" | tee "$TMP/workhorse-after.pid" "$TMP/workhorse-$iteration-after.pid" > /dev/null
  printf 'WORKHORSE_AFTER_PID=%s ITERATION=%s\n' "$WORKHORSE_AFTER" "$iteration"
  [[ -n "$WORKHORSE_BEFORE" && -n "$WORKHORSE_AFTER" && "$WORKHORSE_BEFORE" != "$WORKHORSE_AFTER" ]] || fail "Workhorse did not restart"
  if "${DOCKER[@]}" exec "$NAME" kill -0 "$WORKHORSE_BEFORE" 2>/dev/null; then
    fail "old Workhorse PID $WORKHORSE_BEFORE is still running"
  fi

  step "workhorse-$iteration-git-ls-remote"
  use_pat alice "$RW_SECRET"
  touch "$TMP/ls-remote-workhorse-restart.stdout" "$TMP/ls-remote-workhorse-restart.stderr"
  chmod 600 "$TMP/ls-remote-workhorse-restart.stdout" "$TMP/ls-remote-workhorse-restart.stderr"
  git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git" \
    > "$TMP/ls-remote-workhorse-restart.stdout" 2> "$TMP/ls-remote-workhorse-restart.stderr"
  grep -F "$SECOND_SHA"$'\t'"refs/heads/main" "$TMP/ls-remote-workhorse-restart.stdout" > /dev/null
  grep -F "$FEATURE_SHA"$'\t'"refs/heads/feature/stage-one" "$TMP/ls-remote-workhorse-restart.stdout" > /dev/null
  grep -F "$FIRST_SHA"$'\t'"refs/tags/v1.0.0^{}" "$TMP/ls-remote-workhorse-restart.stdout" > /dev/null
  if "${DOCKER[@]}" exec "$NAME" pgrep -x git > "$TMP/lingering-git.pid"; then
    fail "lingering Git process after Workhorse restart"
  fi
  if "${DOCKER[@]}" logs "$NAME" 2>&1 | grep -F -q -f "$PATTERNS"; then
    fail "PAT found in container logs during Workhorse restart"
  fi
  printf 'WORKHORSE_RESTART_ITERATION_%02d_RESULT=PASS\n' "$iteration"
  step_done "workhorse-$iteration-git-ls-remote"
}

step container-start
printf 'Stage 1 container: %s\n' "$NAME"
"${DOCKER[@]}" run -d --name "$NAME" \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" \
  --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_EXTERNAL_URL="https://127.0.0.1:$PORT" \
  --stop-timeout 45 "$IMAGE" > "$TMP/container-id"
wait_ready
[[ "$DOCKER_HEALTH" == "healthy" ]] || fail "Docker healthcheck"
pass "all-in-one startup and health/readiness"

ctl user create --username alice > "$TMP/user-a.json"
ctl user create --username bob > "$TMP/user-b.json"
create_project alice stage1-private private
PRIVATE_ID="$PROJECT_ID"
create_pat alice stage1-rw read_repository,write_repository 2027-12-31T23:59:59Z
RW_ID="$PAT_ID"
RW_SECRET="$PAT_SECRET"
use_pat alice "$RW_SECRET"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree" "$TMP/tree-empty-root.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?path=" "$TMP/tree-empty-root-path.json"
[[ "$(tr -d '\r\n' < "$TMP/tree-empty-root.json")" == "[]" ]] || fail "empty repository root is not empty"
[[ "$(tr -d '\r\n' < "$TMP/tree-empty-root-path.json")" == "[]" ]] || fail "empty repository root with empty path is not empty"
[[ "$(api_status "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main" "$TMP/tree-empty-missing-ref.json")" == "404" ]] || fail "empty repository explicit missing ref"
printf 'EMPTY_ROOT_HTTP=200\n'
cat "$TMP/tree-empty-root.json"
printf 'EMPTY_ROOT_EXPLICIT_MISSING_REF_HTTP=404\n'
cat "$TMP/tree-empty-missing-ref.json"
pass "empty repository root and explicit missing ref"
git -c credential.helper= clone "$BASE/alice/stage1-private.git" "$TMP/first" > "$TMP/clone-empty.log" 2>&1
pass "empty private clone with PAT"

git -C "$TMP/first" config user.name 'Stage One'
git -C "$TMP/first" config user.email 'stage1@example.invalid'
git -C "$TMP/first" checkout -B main
printf 'Forteria stage 1\n' > "$TMP/first/README.md"
mkdir -p "$TMP/first/docs/nested" "$TMP/first/docs/пример"
printf 'nested-content\n' > "$TMP/first/docs/nested/file.txt"
printf 'unicode-content\n' > "$TMP/first/docs/пример/файл.txt"
git -C "$TMP/first" add README.md docs
git -C "$TMP/first" commit -m 'Initial stage 1 commit' > "$TMP/commit-initial.log"
git -C "$TMP/first" push -u origin main > "$TMP/push-main.log" 2>&1
FIRST_SHA="$(git -C "$TMP/first" rev-parse HEAD)"
git -C "$TMP/first" checkout -b feature/stage-one
printf 'feature-content\n' > "$TMP/first/feature.txt"
git -C "$TMP/first" add feature.txt
git -C "$TMP/first" commit -m 'Feature branch commit' > "$TMP/commit-feature.log"
git -C "$TMP/first" push -u origin feature/stage-one > "$TMP/push-feature.log" 2>&1
FEATURE_SHA="$(git -C "$TMP/first" rev-parse HEAD)"
git -C "$TMP/first" tag -a v1.0.0 -m 'Stage 1 tag' "$FIRST_SHA"
git -C "$TMP/first" push origin v1.0.0 > "$TMP/push-tag.log" 2>&1
git -C "$TMP/first" checkout main
git -C "$TMP/first" fetch --tags origin
git -C "$TMP/first" pull --ff-only origin main
pass "push main/feature/tag, fetch and pull"

git -c credential.helper= clone "$BASE/alice/stage1-private.git" "$TMP/second" > "$TMP/clone-second.log" 2>&1
[[ "$(git -C "$TMP/second" rev-parse HEAD)" == "$FIRST_SHA" ]] || fail "second clone SHA"
cmp "$TMP/first/README.md" "$TMP/second/README.md"
cmp "$TMP/first/docs/nested/file.txt" "$TMP/second/docs/nested/file.txt"
[[ "$(git -C "$TMP/second" rev-parse origin/feature/stage-one)" == "$FEATURE_SHA" ]] || fail "feature branch mismatch"
[[ "$(git -C "$TMP/second" rev-list -n 1 v1.0.0)" == "$FIRST_SHA" ]] || fail "tag mismatch"
git -C "$TMP/second" config user.name 'Stage Two'
git -C "$TMP/second" config user.email 'stage2@example.invalid'
printf 'second-clone-change\n' >> "$TMP/second/docs/nested/file.txt"
git -C "$TMP/second" add docs/nested/file.txt
git -C "$TMP/second" commit -m 'Second clone commit' > "$TMP/commit-second.log"
git -C "$TMP/second" push origin main > "$TMP/push-second.log" 2>&1
SECOND_SHA="$(git -C "$TMP/second" rev-parse HEAD)"
git -C "$TMP/first" pull --ff-only origin main
[[ "$(git -C "$TMP/first" rev-parse HEAD)" == "$SECOND_SHA" ]] || fail "pull second clone commit"
assert_project_content "$TMP/first" "$SECOND_SHA"
pass "independent clone and bidirectional commits"

api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/branches?per_page=100" "$TMP/branches.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tags?per_page=100" "$TMP/tags.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree" "$TMP/tree-root.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?path=" "$TMP/tree-root-empty-path.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main" "$TMP/tree-root-ref.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&recursive=true" "$TMP/tree-root-recursive.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&path=docs&per_page=100" "$TMP/tree-docs.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&path=docs/nested&per_page=100" "$TMP/tree.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&path=docs%2Fnested" "$TMP/tree-encoded.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&path=docs%2F%D0%BF%D1%80%D0%B8%D0%BC%D0%B5%D1%80" "$TMP/tree-unicode.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&page=1&per_page=1" "$TMP/tree-root-page-one.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&page=2&per_page=1" "$TMP/tree-root-page-two.json"
NEXT_TOKEN="$(sed -n 's/^[Xx]-[Nn]ext-[Pp]age-[Tt]oken: \([^[:space:]]*\).*/\1/p' "$TMP/tree-root-page-one.json.headers" | head -n 1)"
[[ -n "$NEXT_TOKEN" ]] || fail "root keyset pagination token missing"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&per_page=1&page_token=$NEXT_TOKEN" "$TMP/tree-root-keyset-page-two.json"
[[ "$(api_status "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=main&path=missing" "$TMP/tree-missing-path.json")" == "404" ]] || fail "missing tree path"
[[ "$(api_status "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree?ref=missing" "$TMP/tree-missing-ref.json")" == "404" ]] || fail "missing tree ref"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/files/docs%2Fnested%2Ffile.txt/raw?ref=main" "$TMP/raw.txt"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/commits?ref_name=main&per_page=100" "$TMP/commits.json"
api_get "$RW_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/commits/$SECOND_SHA" "$TMP/commit.json"
grep -q 'feature/stage-one' "$TMP/branches.json"
grep -q '"default":true' "$TMP/branches.json"
grep -q 'v1.0.0' "$TMP/tags.json"
for root_tree in "$TMP/tree-root.json" "$TMP/tree-root-empty-path.json" "$TMP/tree-root-ref.json"; do
  grep -Fq '"path":"README.md"' "$root_tree" || fail "root README missing"
  grep -Fq '"path":"docs"' "$root_tree" || fail "root docs missing"
done
grep -Fq '"path":"docs/nested/file.txt"' "$TMP/tree-root-recursive.json" || fail "recursive root nested file missing"
grep -Fq '"path":"docs/пример/файл.txt"' "$TMP/tree-root-recursive.json" || fail "recursive root Unicode file missing"
grep -Fq '"path":"docs/nested"' "$TMP/tree-docs.json" || fail "docs tree missing"
grep -Fq 'file.txt' "$TMP/tree.json"
grep -Fq '"path":"docs/nested/file.txt"' "$TMP/tree-encoded.json" || fail "encoded nested tree missing"
grep -Fq '"path":"docs/пример/файл.txt"' "$TMP/tree-unicode.json" || fail "Unicode nested tree missing"
grep -Fq '"path":"docs"' "$TMP/tree-root-page-one.json" || fail "root legacy first page"
grep -Fq '"path":"README.md"' "$TMP/tree-root-page-two.json" || fail "root legacy second page"
grep -Fq '"path":"README.md"' "$TMP/tree-root-keyset-page-two.json" || fail "root keyset second page"
grep -q 'second-clone-change' "$TMP/raw.txt"
grep -q "$SECOND_SHA" "$TMP/commits.json"
grep -q 'Second clone commit' "$TMP/commit.json"
printf 'ROOT_TREE_OMITTED_HTTP=200\n'
cat "$TMP/tree-root.json"
printf 'ROOT_TREE_EXPLICIT_REF_HTTP=200\n'
cat "$TMP/tree-root-ref.json"
printf 'ROOT_TREE_RECURSIVE_HTTP=200\n'
cat "$TMP/tree-root-recursive.json"
printf 'MISSING_PATH_HTTP=404\n'
cat "$TMP/tree-missing-path.json"
printf 'MISSING_REF_HTTP=404\n'
cat "$TMP/tree-missing-ref.json"
pass "root/nested/encoded/Unicode/paginated tree and branches/tags/raw/commits API"

create_project alice disposable private
DISPOSABLE_ID="$PROJECT_ID"
DISPOSABLE_PATH="$PROJECT_PATH"
create_project alice disposable private
[[ "$PROJECT_ID" == "$DISPOSABLE_ID" && "$PROJECT_PATH" == "$DISPOSABLE_PATH" ]] || fail "idempotent create changed identity"
ctl project delete --id "$DISPOSABLE_ID" > "$TMP/delete-one.json"
ctl project delete --id "$DISPOSABLE_ID" > "$TMP/delete-two.json"
wait_state "$DISPOSABLE_ID" deleted
create_project alice disposable private deleted
[[ "$PROJECT_PATH" == "$DISPOSABLE_PATH" && "$PROJECT_STATE" == "deleted" ]] || fail "deleted path was recreated"
pass "idempotent create/delete and immutable tombstone"

create_project alice recovery-create private
RECOVERY_CREATE_ID="$PROJECT_ID"
"${DOCKER[@]}" exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 \
  -c "UPDATE repositories SET state='creating', operation_kind='create', operation_id=md5(random()::text)||md5(random()::text), operation_started_at=now() WHERE project_id=$RECOVERY_CREATE_ID" > /dev/null
create_project alice recovery-delete private
RECOVERY_DELETE_ID="$PROJECT_ID"
"${DOCKER[@]}" exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 \
  -c "UPDATE repositories SET state='deleting', operation_kind='delete', operation_id=md5(random()::text)||md5(random()::text), operation_started_at=now() WHERE project_id=$RECOVERY_DELETE_ID" > /dev/null
"${DOCKER[@]}" stop --time 45 "$NAME" > /dev/null
"${DOCKER[@]}" start "$NAME" > /dev/null
wait_ready
wait_state "$RECOVERY_CREATE_ID" ready
wait_state "$RECOVERY_DELETE_ID" deleted
pass "restart reconciliation for creating/deleting"

use_pat alice "$RW_SECRET"
git -C "$TMP/second" fetch --tags origin
git -c credential.helper= clone "$BASE/alice/stage1-private.git" "$TMP/after-restart" > "$TMP/clone-restart.log" 2>&1
assert_project_content "$TMP/after-restart" "$SECOND_SHA"
pass "graceful restart persistence"

step container-recreate
printf 'RECREATE_BEGIN time=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
"${DOCKER[@]}" stop --time 45 "$NAME" > /dev/null
"${DOCKER[@]}" rm "$NAME" > /dev/null
"${DOCKER[@]}" run -d --name "$NAME" \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" \
  --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_EXTERNAL_URL="https://127.0.0.1:$PORT" \
  --stop-timeout 45 "$IMAGE" > "$TMP/recreated-container-id"
printf 'RECREATE_STARTED time=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
wait_ready
git -c credential.helper= clone "$BASE/alice/stage1-private.git" "$TMP/after-recreate" > "$TMP/clone-recreate.log" 2>&1
assert_project_content "$TMP/after-recreate" "$SECOND_SHA"
pass "container recreate on same named volumes"
step_done container-recreate

WORKHORSE_RESTART_ITERATIONS="${FORTERIA_WORKHORSE_RESTART_ITERATIONS:-1}"
[[ "$WORKHORSE_RESTART_ITERATIONS" =~ ^[1-9][0-9]*$ ]] || fail "invalid Workhorse restart iteration count"
for ((iteration = 1; iteration <= WORKHORSE_RESTART_ITERATIONS; iteration++)); do
  workhorse_restart_once "$iteration"
done
pass "Workhorse crash/restart and real Git request"

step post-workhorse-authorization
create_pat alice stage1-read read_repository 2027-12-31T23:59:59Z
READ_SECRET="$PAT_SECRET"
use_pat alice "$READ_SECRET"
git -c credential.helper= clone "$BASE/alice/stage1-private.git" "$TMP/readonly" > "$TMP/clone-readonly.log" 2>&1
git -C "$TMP/readonly" fetch origin
git -C "$TMP/readonly" config user.name 'Read Only'
git -C "$TMP/readonly" config user.email 'readonly@example.invalid'
printf 'read-only-must-not-push\n' > "$TMP/readonly/denied.txt"
git -C "$TMP/readonly" add denied.txt
git -C "$TMP/readonly" commit -m 'Denied read only push' > "$TMP/commit-readonly.log"
expect_git_failure "read-only PAT cannot push" git -C "$TMP/readonly" push origin main
pass "read-only PAT clone/fetch"

create_pat bob stage1-bob read_repository,write_repository 2027-12-31T23:59:59Z
BOB_SECRET="$PAT_SECRET"
use_pat bob "$BOB_SECRET"
expect_git_failure "user B cannot read private project" git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git"
expect_git_failure "user B cannot push private project" git -C "$TMP/readonly" push "$BASE/alice/stage1-private.git" main
pass "checking private API authorization"
[[ "$(api_status "$BOB_SECRET" "/api/v4/projects/$PRIVATE_ID/repository/tree" "$TMP/tree-unauthorized.json")" == "404" ]] || fail "private API authorization hiding"
[[ "$(anonymous_status "/api/v4/projects/$PRIVATE_ID/repository/tree")" == "404" ]] || fail "anonymous private API authorization hiding"
grep -Fq '404 Project Not Found' "$TMP/tree-unauthorized.json" || fail "private tree response reveals repository object"
pass "private API authorization hidden as 404"

create_pat alice stage1-revoked read_repository,write_repository 2027-12-31T23:59:59Z
REVOKED_ID="$PAT_ID"
REVOKED_SECRET="$PAT_SECRET"
ctl pat revoke --user alice --id "$REVOKED_ID"
use_pat alice "$REVOKED_SECRET"
expect_git_failure "revoked PAT rejected" git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git"

create_pat alice stage1-expired read_repository,write_repository 2000-01-01T00:00:00Z
EXPIRED_SECRET="$PAT_SECRET"
use_pat alice "$EXPIRED_SECRET"
expect_git_failure "expired PAT rejected" git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git"

use_pat alice definitely-invalid
expect_git_failure "invalid PAT rejected" git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git"
use_pat nobody "$RW_SECRET"
expect_git_failure "wrong username rejected" git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git"
anonymous_git -c credential.helper= ls-remote "$BASE/alice/stage1-private.git" > "$TMP/anonymous-private.log" 2>&1 && fail "anonymous private clone succeeded"
pass "anonymous private access denied"
[[ "$(anonymous_status '/alice/stage1-private.git/info/refs?service=git-upload-pack')" == "401" ]] || fail "missing credentials status"
[[ "$(http_status alice definitely-invalid '/alice/stage1-private.git/info/refs?service=git-upload-pack')" == "401" ]] || fail "invalid credentials status"
[[ "$(anonymous_status '/alice/missing.git/info/refs?service=git-upload-pack')" == "401" ]] || fail "missing repository status"
[[ "$(anonymous_status '/api/v4/internal/allowed')" == "404" ]] || fail "internal endpoint exposed"
[[ "$("${DOCKER[@]}" exec "$NAME" curl --silent --output /dev/null --write-out '%{http_code}' -X POST http://127.0.0.1:8081/api/v4/internal/allowed)" == "404" ]] || fail "internal callback accepted without Gitaly authentication"
[[ "$("${DOCKER[@]}" exec "$NAME" curl --silent --output /dev/null --write-out '%{http_code}' 'http://127.0.0.1:8081/alice/stage1-private.git/info/refs?service=git-upload-pack')" == "404" ]] || fail "Git pre-authorization accepted without Workhorse authentication"
[[ "$("${DOCKER[@]}" port "$NAME")" != *"8081/tcp"* ]] || fail "Go internal port published"
pass "service-to-service authentication and loopback-only internal API"
for malformed in '/alice/../stage1-private.git/info/refs?service=git-upload-pack' '/alice%2Fbob/stage1-private.git/info/refs?service=git-upload-pack' '/@forteria/other.git/info/refs?service=git-upload-pack'; do
  code="$(anonymous_status "$malformed")"
  [[ "$code" != "200" && "$code" != "500" ]] || fail "malformed path status $code"
done
pass "401/404 matrix, traversal and internal route checks"

create_project alice stage1-public public
PUBLIC_ID="$PROJECT_ID"
anonymous_git -c credential.helper= clone "$BASE/alice/stage1-public.git" "$TMP/public" > "$TMP/clone-public.log" 2>&1
git -C "$TMP/public" config user.name 'Anonymous'
git -C "$TMP/public" config user.email 'anonymous@example.invalid'
git -C "$TMP/public" checkout -B main
printf 'anonymous-denied\n' > "$TMP/public/denied.txt"
git -C "$TMP/public" add denied.txt
git -C "$TMP/public" commit -m 'Anonymous denied' > "$TMP/commit-public.log"
expect_git_failure "public anonymous push denied" anonymous_git -c credential.helper= -C "$TMP/public" push origin main
pass "public anonymous clone"

create_project alice stage1-internal internal
anonymous_git -c credential.helper= ls-remote "$BASE/alice/stage1-internal.git" > "$TMP/anonymous-internal.log" 2>&1 && fail "anonymous internal clone succeeded"
use_pat bob "$BOB_SECRET"
git -c credential.helper= clone "$BASE/alice/stage1-internal.git" "$TMP/internal-bob" > "$TMP/clone-internal.log" 2>&1
pass "internal project requires authentication"

use_pat alice "$RW_SECRET"
if ! curl --silent --max-time 0.2 "$BASE/alice/stage1-private.git/info/refs?service=git-upload-pack" > /dev/null 2>&1; then
  printf 'CONNECTION_ABORT_CLIENT_EXIT=EXPECTED\n'
fi
sleep 2
if "${DOCKER[@]}" exec "$NAME" pgrep -x git > "$TMP/lingering-git-after-disconnect.pid"; then
  fail "lingering Git process after disconnect"
fi
curl --silent --fail "$BASE/health/ready" > /dev/null
pass "connection abort leaves ready service and no Git process"

if "${DOCKER[@]}" logs "$NAME" 2>&1 | grep -F -q -f "$PATTERNS"; then
  fail "PAT found in container logs"
fi
pass "no PAT in container logs"
printf 'STAGE1_E2E_RESULT=PASS\nCONTAINER=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\n' "$NAME" "$CONFIG_VOLUME" "$DATA_VOLUME"
