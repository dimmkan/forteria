#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${FORTERIA_IMAGE:-forteria:0.3.0}"
PORT="${FORTERIA_PORT:-18083}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="${FORTERIA_CONTAINER:-forteria-stage2-$RUN_ID}"
CONFIG_VOLUME="${FORTERIA_CONFIG_VOLUME:-forteria-stage2-config-$RUN_ID}"
DATA_VOLUME="${FORTERIA_DATA_VOLUME:-forteria-stage2-data-$RUN_ID}"
BASE="http://127.0.0.1:$PORT"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then DOCKER+=(--context "$DOCKER_CONTEXT"); fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage2.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
PATTERNS="$TMP/secret-patterns"
touch "$PATTERNS"
chmod 600 "$PATTERNS"
FAIL_DIR="${FORTERIA_E2E_FAILURE_DIR:-$ROOT/.cache/stage2-e2e-failures/$RUN_ID}"
CURRENT_STEP=bootstrap
TEST_PASSWORD='stage2-fixture-password'
declare -A USER_IDS PAT_SECRETS

sanitize() {
  sed -E -e 's/forteria_(pat|session|csrf)_[A-Za-z0-9._-]+/<redacted>/g' \
    -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' \
    -e 's/(PRIVATE-TOKEN:|Authorization:|token=|password=)[^ "]+/\1<redacted>/gi'
}
on_error() {
  local code="$1" line="$2" command="$3"
  [[ "${FAIL_CAPTURED:-0}" == 1 ]] && return
  FAIL_CAPTURED=1
  mkdir -p "$FAIL_DIR"
  chmod 700 "$FAIL_DIR"
  printf 'E2E_FAILURE_EXIT=%s\nE2E_FAILURE_LINE=%s\nE2E_FAILURE_STEP=%s\nE2E_FAILURE_COMMAND=%s\n' \
    "$code" "$line" "$CURRENT_STEP" "$(printf '%s' "$command" | sanitize)" > "$FAIL_DIR/failure.txt"
  "${DOCKER[@]}" logs "$NAME" > "$FAIL_DIR/container.log" 2>&1 || true
  if grep -R -l -E 'forteria_(pat|session|csrf)_[A-Za-z0-9._-]+|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+' "$FAIL_DIR" > "$TMP/fail-secret-files"; then
    while IFS= read -r file; do
      sed -i -E -e 's/forteria_(pat|session|csrf)_[A-Za-z0-9._-]+/<redacted>/g' \
        -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' "$file"
    done < "$TMP/fail-secret-files"
  fi
  printf 'E2E_FAILURE_DIR=%s\n' "$FAIL_DIR" >&2
}
trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'if [[ "$?" -eq 0 ]]; then rm -rf "$TMP"; else printf "E2E_TEMP_PRESERVED=%s\n" "$TMP" >&2; fi' EXIT

fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
step() { CURRENT_STEP="$1"; printf 'STEP=%s\n' "$CURRENT_STEP"; }
pass() { printf 'PASS: %s\n' "$1"; }
json_number() { sed -n "s/.*\"$1\": \?\([0-9][0-9]*\).*/\1/p" | head -n 1; }
json_string() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" | head -n 1; }
ctl() { "${DOCKER[@]}" exec "$NAME" forteriactl "$@"; }
psql() { "${DOCKER[@]}" exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 "$@"; }

wait_ready() {
  local url="$1" container="$2" attempts=0
  until curl --disable --silent --fail "$url/health/ready" > "$TMP/ready.json"; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || fail "readiness timeout for $container"; sleep 2
  done
  attempts=0
  until [[ "$("${DOCKER[@]}" inspect --format '{{.State.Health.Status}}' "$container")" == healthy ]]; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 60 ]] || fail "Docker health timeout for $container"; sleep 2
  done
}

call() {
  local user="$1" method="$2" url="$3" body="$4" output="$5"
  local args=(--silent --show-error --output "$output" --write-out '%{http_code}' -X "$method")
  if [[ "$user" != anonymous ]]; then
    args+=(-b "$TMP/$user.cookies")
    local csrf
    csrf="$(json_string csrf_token < "$TMP/$user.login.json")"
    if [[ -n "$csrf" && "$method" != GET ]]; then args+=(-H "X-CSRF-Token: $csrf"); fi
  fi
  if [[ -n "$body" ]]; then args+=(-H 'Content-Type: application/json' --data "$body"); fi
  curl --disable "${args[@]}" "$BASE$url"
}

register() {
  local user="$1" status
  status="$(call anonymous POST /auth/register "{\"username\":\"$user\",\"email\":\"$user@example.invalid\",\"name\":\"${user^}\",\"password\":\"$TEST_PASSWORD\"}" "$TMP/$user.register.json")"
  [[ "$status" == 201 ]] || fail "register $user returned $status"
  USER_IDS[$user]="$(json_number id < "$TMP/$user.register.json")"
}

login() {
  local user="$1" next="${2:-/groups}" status
  status="$(curl --disable --silent --show-error -b "$TMP/$user.cookies" -c "$TMP/$user.cookies" \
    --dump-header "$TMP/$user.login.headers" --output "$TMP/$user.login.json" --write-out '%{http_code}' \
    -H 'Content-Type: application/json' --data "{\"login\":\"$user\",\"password\":\"$TEST_PASSWORD\",\"next\":\"$next\"}" "$BASE/auth/login")"
  [[ "$status" == 200 ]] || fail "login $user returned $status"
  json_string forteria_session < "$TMP/$user.cookies" >/dev/null 2>&1 || true
  local token
  token="$(awk -F '\t' '/forteria_session/{print $NF}' "$TMP/$user.cookies" | tail -n 1)"
  [[ -n "$token" ]] && printf '%s\n' "$token" >> "$PATTERNS"
}

new_pat() {
  local user="$1" output="$TMP/$user.pat.json"
  ctl pat create --user "$user" --name stage2 --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$output"
  chmod 600 "$output"
  PAT_SECRETS[$user]="$(json_string token < "$output")"
  [[ "${PAT_SECRETS[$user]}" == forteria_pat_* ]] || fail "PAT creation for $user"
  printf '%s\n' "${PAT_SECRETS[$user]}" >> "$PATTERNS"
}

pat_call() {
  local token="$1" method="$2" url="$3" body="$4" output="$5"
  if [[ -n "$body" ]]; then
    printf 'header = "PRIVATE-TOKEN: %s"\nheader = "Content-Type: application/json"\n' "$token" |
      curl --disable --silent --show-error --config - --data "$body" --output "$output" --write-out '%{http_code}' -X "$method" "$BASE$url"
  else
    printf 'header = "PRIVATE-TOKEN: %s"\n' "$token" |
      curl --disable --silent --show-error --config - --output "$output" --write-out '%{http_code}' -X "$method" "$BASE$url"
  fi
}

cat > "$TMP/askpass" <<'ASKPASS'
#!/usr/bin/env bash
case "$1" in
  *Username*) printf '%s\n' "${FORTERIA_GIT_USERNAME:?}" ;;
  *Password*) printf '%s\n' "${FORTERIA_TEST_PAT:?}" ;;
  *) exit 1 ;;
esac
ASKPASS
cat > "$TMP/deny-askpass" <<'DENY'
#!/usr/bin/env bash
exit 1
DENY
chmod 700 "$TMP/askpass" "$TMP/deny-askpass"
export GIT_TERMINAL_PROMPT=0 GIT_ASKPASS="$TMP/askpass" GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0=
git_as() { export FORTERIA_GIT_USERNAME="$1" FORTERIA_TEST_PAT="$2"; shift 2; git "$@"; }
anonymous_git() { GIT_ASKPASS="$TMP/deny-askpass" git -c credential.helper= "$@"; }
expect_git_failure() { local description="$1"; shift; if "$@" > "$TMP/expected-git-failure.log" 2>&1; then fail "$description unexpectedly succeeded"; fi; pass "$description"; }

step fresh-install
"${DOCKER[@]}" run -d --name "$NAME" --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false --env FORTERIA_SIGNUP_ENABLED=true \
  --stop-timeout 45 "$IMAGE" > "$TMP/container-id"
wait_ready "$BASE" "$NAME"
pass "fresh all-in-one install and readiness"

step registration-auth
for user in owner guest reporter developer maintainer outsider sibling projectuser expiry; do register "$user"; done
login owner
[[ "$(call owner GET /api/v4/user '' "$TMP/current.json")" == 200 ]] || fail "current user"
grep -q '"username":"owner"' "$TMP/current.json" || fail "current user identity"
[[ "$(call anonymous POST /auth/login '{"login":"owner","password":"wrong-password"}' "$TMP/wrong.json")" == 401 ]] || fail "wrong password status"
[[ "$(call anonymous POST /auth/login '{"login":"missing-user","password":"wrong-password"}' "$TMP/missing.json")" == 401 ]] || fail "missing login status"
cmp "$TMP/wrong.json" "$TMP/missing.json" || fail "login errors disclose account existence"
[[ "$(call anonymous POST /auth/register '{"username":"OWNER","email":"other@example.invalid","name":"Duplicate","password":"stage2-fixture-password"}' "$TMP/duplicate-user.json")" == 409 ]] || fail "case-insensitive username conflict"
[[ "$(call anonymous POST /auth/register '{"username":"other-user","email":"OWNER@example.invalid","name":"Duplicate","password":"stage2-fixture-password"}' "$TMP/duplicate-email.json")" == 409 ]] || fail "case-insensitive email conflict"
grep -Eiq 'HttpOnly' "$TMP/owner.login.headers"
grep -Eiq 'SameSite=Lax' "$TMP/owner.login.headers"
grep -Eiq 'Path=/' "$TMP/owner.login.headers"
if grep -Eiq 'Secure' "$TMP/owner.login.headers"; then fail "development cookie unexpectedly Secure"; fi
SESSION_DIGEST="$(psql -tAc "SELECT encode(token_digest, 'hex') FROM browser_sessions b JOIN users u ON u.id=b.user_id WHERE u.username='owner' ORDER BY b.id DESC LIMIT 1")"
[[ "${#SESSION_DIGEST}" == 64 ]] || fail "session digest length"
OWNER_COOKIE="$(awk -F '\t' '/forteria_session/{print $NF}' "$TMP/owner.cookies" | tail -n 1)"
[[ "$OWNER_COOKIE" != "$SESSION_DIGEST" ]] || fail "raw session token stored in PostgreSQL"
pass "registration, personal namespaces, login errors, cookie and digest"

step csrf-session-security
status="$(curl --disable --silent -b "$TMP/owner.cookies" -H 'Content-Type: application/json' \
  --data '{"name":"No CSRF","path":"no-csrf","visibility":"private"}' --output "$TMP/no-csrf.json" --write-out '%{http_code}' "$BASE/api/v4/groups")"
[[ "$status" == 403 ]] || fail "missing CSRF accepted"
printf 'not a valid csrf token' > "$TMP/invalid-csrf"
status="$(curl --disable --silent -b "$TMP/owner.cookies" -H 'X-CSRF-Token: invalid' -H 'Content-Type: application/json' \
  --data '{"name":"Bad CSRF","path":"bad-csrf"}' --output "$TMP/bad-csrf.json" --write-out '%{http_code}' "$BASE/api/v4/groups")"
[[ "$status" == 403 ]] || fail "invalid CSRF accepted"
[[ "$(call owner GET '/api/v4/user?private_token=not-accepted' '' "$TMP/query-pat.json")" == 400 ]] || fail "query PAT accepted"
[[ "$(call owner GET '/api/v4/user?session_token=not-accepted' '' "$TMP/query-session.json")" == 400 ]] || fail "query session accepted"
OLD_COOKIE="$OWNER_COOKIE"
login owner
NEW_COOKIE="$(awk -F '\t' '/forteria_session/{print $NF}' "$TMP/owner.cookies" | tail -n 1)"
[[ "$OLD_COOKIE" != "$NEW_COOKIE" ]] || fail "session credential was not rotated"
status="$(curl --disable --silent --output "$TMP/old-session.json" --write-out '%{http_code}' -H "Cookie: forteria_session=$OLD_COOKIE" "$BASE/api/v4/user")"
[[ "$status" == 401 ]] || fail "pre-rotation session remained valid"
login expiry
EXPIRY_ID="$(psql -tAc "SELECT b.id FROM browser_sessions b JOIN users u ON u.id=b.user_id WHERE u.username='expiry' ORDER BY b.id DESC LIMIT 1")"
psql -c "UPDATE browser_sessions SET expires_at=now()-interval '1 second' WHERE id=$EXPIRY_ID" >/dev/null
[[ "$(call expiry GET /api/v4/user '' "$TMP/expired.json")" == 401 ]] || fail "expired session accepted"
pass "CSRF, query-token rejection, fixation protection and expiration"

step group-hierarchy
[[ "$(call owner POST /api/v4/groups '{"name":"Engineering","path":"engineering","visibility":"private","parent_id":null}' "$TMP/root.json")" == 201 ]] || fail "root group create"
ROOT_ID="$(json_number id < "$TMP/root.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Backend","path":"backend","visibility":"private","parent_id":'$ROOT_ID'}' "$TMP/subgroup.json")" == 201 ]] || fail "subgroup create"
SUBGROUP_ID="$(json_number id < "$TMP/subgroup.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Services","path":"services","visibility":"private","parent_id":'$SUBGROUP_ID'}' "$TMP/nested.json")" == 201 ]] || fail "nested subgroup create"
NESTED_ID="$(json_number id < "$TMP/nested.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Duplicate","path":"BACKEND","visibility":"private","parent_id":'$ROOT_ID'}' "$TMP/sibling-conflict.json")" == 409 ]] || fail "sibling case conflict"
[[ "$(call owner POST /api/v4/groups '{"name":"Conflict","path":"Engineering","visibility":"private"}' "$TMP/root-conflict.json")" == 409 ]] || fail "root case conflict"
[[ "$(call owner POST /api/v4/groups '{"name":"Reserved","path":"api","visibility":"private"}' "$TMP/reserved.json")" == 400 ]] || fail "reserved root path"
[[ "$(call owner POST /api/v4/groups '{"name":"Unicode","path":"группа","visibility":"private"}' "$TMP/unicode.json")" == 400 ]] || fail "Unicode namespace path accepted"
[[ "$(call owner POST /api/v4/groups '{"name":"Invalid visibility","path":"invalid-visibility","visibility":"public","parent_id":'$ROOT_ID'}' "$TMP/visibility.json")" == 400 ]] || fail "visibility inheritance"
[[ "$(call owner POST /api/v4/groups '{"parent_id":'$ROOT_ID'}' "$TMP/cycle.json")" == 400 ]] || fail "parent move payload accepted"
[[ "$(call owner POST /api/v4/groups '{"name":"Personal child","path":"personal-child","parent_id":1}' "$TMP/personal-child.json")" != 201 ]] || fail "personal namespace child accepted"
[[ "$(call owner DELETE /api/v4/groups/$ROOT_ID '' "$TMP/delete-nonempty.json")" == 409 ]] || fail "nonempty group delete"
[[ "$(call owner POST /api/v4/groups '{"name":"Empty","path":"empty","visibility":"private"}' "$TMP/empty.json")" == 201 ]] || fail "empty group create"
EMPTY_ID="$(json_number id < "$TMP/empty.json")"
[[ "$(call owner DELETE /api/v4/groups/$EMPTY_ID '' "$TMP/delete-empty.json")" == 204 ]] || fail "empty group delete"
if psql -c "UPDATE namespaces SET parent_id=id WHERE id=$ROOT_ID" > "$TMP/self-parent.log" 2>&1; then fail "self-parent accepted"; fi
if psql -c "UPDATE namespaces SET parent_id=$NESTED_ID, depth=3, full_path='engineering/backend/services/engineering' WHERE id=$ROOT_ID" > "$TMP/cycle-parent.log" 2>&1; then fail "namespace cycle accepted"; fi
[[ "$(call owner POST /api/v4/groups '{"name":"Depth 0","path":"depth-0","visibility":"private"}' "$TMP/depth-0.json")" == 201 ]] || fail "depth fixture root"
DEEP_PARENT="$(json_number id < "$TMP/depth-0.json")"
for depth in $(seq 1 20); do
  [[ "$(call owner POST /api/v4/groups '{"name":"Depth '$depth'","path":"depth-'$depth'","visibility":"private","parent_id":'$DEEP_PARENT'}' "$TMP/depth-$depth.json")" == 201 ]] || fail "valid depth $depth rejected"
  DEEP_PARENT="$(json_number id < "$TMP/depth-$depth.json")"
done
[[ "$(call owner POST /api/v4/groups '{"name":"Too deep","path":"too-deep","visibility":"private","parent_id":'$DEEP_PARENT'}' "$TMP/too-deep.json")" == 400 ]] || fail "21st ancestor accepted"
pass "root/subgroup/nested hierarchy, path/visibility and delete invariants"

step concurrent-namespace-probes
(call owner POST /api/v4/groups '{"name":"Concurrent","path":"concurrent","visibility":"private"}' "$TMP/concurrent-a.json") > "$TMP/concurrent-a.status" &
PID_A=$!
(call owner POST /api/v4/groups '{"name":"Concurrent","path":"Concurrent","visibility":"private"}' "$TMP/concurrent-b.json") > "$TMP/concurrent-b.status" &
PID_B=$!
wait "$PID_A"; wait "$PID_B"
STATUSES="$(cat "$TMP/concurrent-a.status" "$TMP/concurrent-b.status")"
[[ "$STATUSES" == *201* && "$STATUSES" == *409* ]] || fail "concurrent create statuses $STATUSES"
VIOLATIONS="$(psql -tAc "SELECT count(*) FROM namespaces c JOIN namespaces p ON p.id=c.parent_id WHERE c.kind='group' AND (c.depth<>p.depth+1 OR c.full_path<>p.full_path||'/'||c.path)")"
[[ "$VIOLATIONS" == 0 ]] || fail "namespace invariant violations: $VIOLATIONS"
(call owner PUT /api/v4/groups/$ROOT_ID '{"path":"engineering-first"}' "$TMP/rename-first.json") > "$TMP/rename-first.status" &
PID_A=$!
(call owner PUT /api/v4/groups/$ROOT_ID '{"path":"engineering-second"}' "$TMP/rename-second.json") > "$TMP/rename-second.status" &
PID_B=$!
wait "$PID_A"; wait "$PID_B"
[[ "$(cat "$TMP/rename-first.status")" == 200 && "$(cat "$TMP/rename-second.status")" == 200 ]] || fail "concurrent rename serialization"
VIOLATIONS="$(psql -tAc "SELECT count(*) FROM namespaces c JOIN namespaces p ON p.id=c.parent_id WHERE c.kind='group' AND (c.depth<>p.depth+1 OR c.full_path<>p.full_path||'/'||c.path)")"
[[ "$VIOLATIONS" == 0 ]] || fail "rename invariant violations: $VIOLATIONS"
[[ "$(call owner PUT /api/v4/groups/$ROOT_ID '{"path":"engineering"}' "$TMP/rename-restore.json")" == 200 ]] || fail "restore rename fixture"
pass "concurrent create/rename conflicts and recursive depth/full_path invariants"

step group-projects
[[ "$(call owner POST /api/v4/projects '{"namespace_id":'$NESTED_ID',"name":"Demo","path":"demo","visibility":"private"}' "$TMP/project.json")" == 201 ]] || fail "group project create"
PROJECT_ID="$(json_number id < "$TMP/project.json")"
PROJECT_RELATIVE="$(json_string relative_path < "$TMP/project.json")"
[[ "$(json_string repository_state < "$TMP/project.json")" == ready ]] || fail "repository not ready"
[[ "$(call owner POST /api/v4/projects '{"namespace_id":'$NESTED_ID',"name":"Bad visibility","path":"bad-visibility","visibility":"public"}' "$TMP/project-visibility.json")" == 400 ]] || fail "project visibility inheritance"
for visibility in public internal; do
  [[ "$(call owner POST /api/v4/groups '{"name":"'${visibility^}'","path":"'$visibility'-projects","visibility":"'$visibility'"}' "$TMP/$visibility-group.json")" == 201 ]] || fail "$visibility group"
  GROUP_ID="$(json_number id < "$TMP/$visibility-group.json")"
  [[ "$(call owner POST /api/v4/projects '{"namespace_id":'$GROUP_ID',"name":"'${visibility^}' Repo","path":"repo","visibility":"'$visibility'"}' "$TMP/$visibility-project.json")" == 201 ]] || fail "$visibility project"
done
pass "personal/group namespace project creation through real Gitaly"

step owner-protection-and-membership
for user in guest reporter developer maintainer outsider sibling projectuser; do login "$user"; new_pat "$user"; done
new_pat owner
[[ "$(call owner PUT /api/v4/groups/$ROOT_ID/members/${USER_IDS[owner]} '{"access_level":40}' "$TMP/last-owner-demotion.json")" == 409 ]] || fail "last owner demotion"
[[ "$(call owner DELETE /api/v4/groups/$ROOT_ID/members/${USER_IDS[owner]} '' "$TMP/last-owner-delete.json")" == 409 ]] || fail "last owner removal"
for user_role in guest:10 reporter:20 developer:30 maintainer:40 projectuser:10; do
  user="${user_role%%:*}"; role="${user_role##*:}"
  [[ "$(call owner POST /api/v4/groups/$ROOT_ID/members '{"username":"'$user'","access_level":'$role'}' "$TMP/add-$user.json")" == 201 ]] || fail "add $user"
done
[[ "$(call owner POST /api/v4/groups/$ROOT_ID/members '{"username":"reporter","access_level":20}' "$TMP/duplicate-member.json")" == 409 ]] || fail "duplicate direct membership"
pass "last Owner protection and direct memberships"

step real-git-role-matrix
OWNER_URL="$BASE/engineering/backend/services/demo.git"
git_as owner "${PAT_SECRETS[owner]}" clone "$OWNER_URL" "$TMP/owner-repo" > "$TMP/clone-owner.log" 2>&1
git -C "$TMP/owner-repo" config user.name 'Stage Two'
git -C "$TMP/owner-repo" config user.email 'stage2@example.invalid'
git -C "$TMP/owner-repo" checkout -B main
printf 'stage 2\n' > "$TMP/owner-repo/README.md"
git -C "$TMP/owner-repo" add README.md
git -C "$TMP/owner-repo" commit -m 'Initial stage 2' > "$TMP/commit.log"
git_as owner "${PAT_SECRETS[owner]}" -C "$TMP/owner-repo" push -u origin main > "$TMP/push-owner.log" 2>&1
INITIAL_SHA="$(git -C "$TMP/owner-repo" rev-parse HEAD)"
for user in guest reporter developer maintainer outsider projectuser; do
  if [[ "$user" == guest || "$user" == outsider || "$user" == projectuser ]]; then
    expect_git_failure "$user cannot read private repository" git_as "$user" "${PAT_SECRETS[$user]}" ls-remote "$OWNER_URL"
  else
    git_as "$user" "${PAT_SECRETS[$user]}" ls-remote "$OWNER_URL" > "$TMP/$user.refs"
    grep -q "$INITIAL_SHA" "$TMP/$user.refs" || fail "$user inherited read"
  fi
done
for user in reporter developer maintainer; do
  if [[ "$user" == reporter ]]; then
    expect_git_failure "Reporter cannot push" git_as "$user" "${PAT_SECRETS[$user]}" -C "$TMP/owner-repo" push "$OWNER_URL" main:refs/heads/reporter-denied
  else
    git_as "$user" "${PAT_SECRETS[$user]}" -C "$TMP/owner-repo" push "$OWNER_URL" main:refs/heads/$user-write > "$TMP/$user-push.log" 2>&1
  fi
done
pass "Guest/Reporter/Developer/Maintainer inherited repository matrix"

step sibling-and-direct-project
[[ "$(call owner POST /api/v4/groups '{"name":"Sibling","path":"sibling-root","visibility":"private"}' "$TMP/sibling-group.json")" == 201 ]] || fail "sibling root"
SIBLING_ROOT_ID="$(json_number id < "$TMP/sibling-group.json")"
[[ "$(call owner POST /api/v4/groups/$SIBLING_ROOT_ID/members '{"username":"sibling","access_level":30}' "$TMP/sibling-member.json")" == 201 ]] || fail "sibling direct membership"
expect_git_failure "sibling membership does not grant access" git_as sibling "${PAT_SECRETS[sibling]}" ls-remote "$OWNER_URL"
[[ "$(call owner POST /api/v4/projects/$PROJECT_ID/members '{"username":"projectuser","access_level":20}' "$TMP/direct-reporter.json")" == 201 ]] || fail "direct project Reporter"
git_as projectuser "${PAT_SECRETS[projectuser]}" ls-remote "$OWNER_URL" > "$TMP/direct-reporter.refs"
expect_git_failure "direct Reporter cannot push" git_as projectuser "${PAT_SECRETS[projectuser]}" -C "$TMP/owner-repo" push "$OWNER_URL" main:refs/heads/direct-reporter-denied
[[ "$(call owner PUT /api/v4/projects/$PROJECT_ID/members/${USER_IDS[projectuser]} '{"access_level":30}' "$TMP/direct-developer.json")" == 200 ]] || fail "direct project Developer"
git_as projectuser "${PAT_SECRETS[projectuser]}" -C "$TMP/owner-repo" push "$OWNER_URL" main:refs/heads/direct-developer > "$TMP/direct-developer.log" 2>&1
[[ "$(call owner DELETE /api/v4/projects/$PROJECT_ID/members/${USER_IDS[projectuser]} '' "$TMP/direct-remove.json")" == 204 ]] || fail "direct project membership removal"
expect_git_failure "direct project revocation is immediate" git_as projectuser "${PAT_SECRETS[projectuser]}" ls-remote "$OWNER_URL"
pass "no sibling inheritance and direct project role overrides"

step immediate-demotion-revocation
[[ "$(call owner PUT /api/v4/groups/$ROOT_ID/members/${USER_IDS[developer]} '{"access_level":20}' "$TMP/demote-developer.json")" == 200 ]] || fail "Developer demotion"
expect_git_failure "demoted Developer cannot push" git_as developer "${PAT_SECRETS[developer]}" -C "$TMP/owner-repo" push "$OWNER_URL" main:refs/heads/demotion-denied
git_as developer "${PAT_SECRETS[developer]}" ls-remote "$OWNER_URL" > "$TMP/demoted-read.refs"
[[ "$(call owner DELETE /api/v4/groups/$ROOT_ID/members/${USER_IDS[developer]} '' "$TMP/revoke-developer.json")" == 204 ]] || fail "Developer revoke"
expect_git_failure "revoked Developer loses read immediately" git_as developer "${PAT_SECRETS[developer]}" ls-remote "$OWNER_URL"
pass "synchronous grant/demotion/revocation"

step visibility-git-and-cookie
anonymous_git clone "$BASE/public-projects/repo.git" "$TMP/public-clone" > "$TMP/public-clone.log" 2>&1
expect_git_failure "anonymous internal read denied" anonymous_git ls-remote "$BASE/internal-projects/repo.git"
expect_git_failure "anonymous private read denied" anonymous_git ls-remote "$OWNER_URL"
git_as outsider "${PAT_SECRETS[outsider]}" ls-remote "$BASE/internal-projects/repo.git" > "$TMP/internal-outsider.refs"
expect_git_failure "authenticated outsider private read hidden" git_as outsider "${PAT_SECRETS[outsider]}" ls-remote "$OWNER_URL"
status="$(curl --disable --silent -b "$TMP/owner.cookies" --output "$TMP/cookie-git.json" --write-out '%{http_code}' "$BASE/engineering/backend/services/demo.git/info/refs?service=git-upload-pack")"
[[ "$status" == 401 ]] || fail "browser cookie authorized Git HTTP"
status="$(curl --disable --silent --output "$TMP/query-git.json" --write-out '%{http_code}' "$BASE/engineering/backend/services/demo.git/info/refs?service=git-upload-pack&private_token=not-accepted")"
[[ "$status" == 401 ]] || fail "query PAT accepted by Git HTTP"
pass "public/internal/private and browser-cookie Git denial"

step group-rename
[[ "$(call owner PUT /api/v4/groups/$ROOT_ID '{"path":"engineering-renamed"}' "$TMP/rename.json")" == 200 ]] || fail "group rename"
NEW_URL="$BASE/engineering-renamed/backend/services/demo.git"
git_as owner "${PAT_SECRETS[owner]}" ls-remote "$NEW_URL" > "$TMP/renamed.refs"
grep -q "$INITIAL_SHA" "$TMP/renamed.refs" || fail "history changed after group rename"
expect_git_failure "old group URL has no redirect" git_as owner "${PAT_SECRETS[owner]}" ls-remote "$OWNER_URL"
RENAMED_RELATIVE="$(ctl project get --id "$PROJECT_ID" | json_string relative_path)"
[[ "$RENAMED_RELATIVE" == "$PROJECT_RELATIVE" ]] || fail "physical repository path changed"
[[ "$(psql -tAc "SELECT full_path FROM namespaces WHERE id=$NESTED_ID")" == engineering-renamed/backend/services ]] || fail "descendant full_path not renamed"
pass "atomic descendant rename, new Git URL and immutable repository"

step pat-api-and-persistence
[[ "$(pat_call "${PAT_SECRETS[owner]}" POST /api/v4/groups '{"name":"PAT Group","path":"pat-group","visibility":"private"}' "$TMP/pat-group.json")" == 201 ]] || fail "PAT API mutation without CSRF"
"${DOCKER[@]}" stop --time 45 "$NAME" > /dev/null
"${DOCKER[@]}" start "$NAME" > /dev/null
wait_ready "$BASE" "$NAME"
[[ "$(call owner GET /api/v4/user '' "$TMP/restart-user.json")" == 200 ]] || fail "session did not persist restart"
[[ "$(call owner GET /api/v4/groups/$ROOT_ID/members '' "$TMP/restart-members.json")" == 200 ]] || fail "memberships did not persist restart"
git_as owner "${PAT_SECRETS[owner]}" -C "$TMP/owner-repo" fetch "$NEW_URL" > "$TMP/restart-fetch.log" 2>&1
pass "PAT API without CSRF, graceful restart and persistent session/groups/Git"

step logout
[[ "$(call owner POST /auth/logout '' "$TMP/logout.json")" == 204 ]] || fail "logout"
[[ "$(call owner GET /api/v4/user '' "$TMP/logout-user.json")" == 401 ]] || fail "revoked logout session accepted"
pass "logout revokes current session"

step production-cookie-and-disabled-signup
PROD_NAME="$NAME-production"
PROD_PORT=$((PORT + 1))
"${DOCKER[@]}" run -d --name "$PROD_NAME" --publish "127.0.0.1:$PROD_PORT:8080" \
  --volume "$CONFIG_VOLUME-prod:/etc/forteria" --volume "$DATA_VOLUME-prod:/var/lib/forteria" \
  --env FORTERIA_SIGNUP_ENABLED=true --stop-timeout 45 "$IMAGE" > "$TMP/prod-id"
wait_ready "http://127.0.0.1:$PROD_PORT" "$PROD_NAME"
PROD_BASE="http://127.0.0.1:$PROD_PORT"
curl --disable --silent --fail -H 'Content-Type: application/json' --data '{"username":"production","email":"production@example.invalid","name":"Production","password":"stage2-fixture-password"}' "$PROD_BASE/auth/register" > "$TMP/prod-register.json"
curl --disable --silent --fail --dump-header "$TMP/prod-login.headers" --output "$TMP/prod-login.json" -H 'Content-Type: application/json' --data '{"login":"production","password":"stage2-fixture-password"}' "$PROD_BASE/auth/login"
grep -Eiq 'Secure' "$TMP/prod-login.headers" || fail "production cookie lacks Secure"
"${DOCKER[@]}" stop --time 45 "$PROD_NAME" >/dev/null
DISABLED_NAME="$NAME-disabled"
DISABLED_PORT=$((PORT + 2))
"${DOCKER[@]}" run -d --name "$DISABLED_NAME" --publish "127.0.0.1:$DISABLED_PORT:8080" \
  --volume "$CONFIG_VOLUME-disabled:/etc/forteria" --volume "$DATA_VOLUME-disabled:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false --env FORTERIA_SIGNUP_ENABLED=false \
  --stop-timeout 45 "$IMAGE" > "$TMP/disabled-id"
wait_ready "http://127.0.0.1:$DISABLED_PORT" "$DISABLED_NAME"
status="$(curl --disable --silent --output "$TMP/disabled-register.json" --write-out '%{http_code}' -H 'Content-Type: application/json' --data '{"username":"disabled","email":"disabled@example.invalid","name":"Disabled","password":"stage2-fixture-password"}' "http://127.0.0.1:$DISABLED_PORT/auth/register")"
[[ "$status" == 403 ]] || fail "disabled sign-up returned $status"
"${DOCKER[@]}" stop --time 45 "$DISABLED_NAME" >/dev/null
pass "production Secure cookie and configurable sign-up disablement"

step secret-scan
"${DOCKER[@]}" logs "$NAME" > "$TMP/container.log" 2>&1
if grep -F -q -f "$PATTERNS" "$TMP/container.log"; then fail "credential found in container logs"; fi
if grep -q 'stage2-fixture-password' "$TMP/container.log"; then fail "password found in container logs"; fi
pass "credentials absent from container logs"
printf 'STAGE2_E2E_RESULT=PASS\nCONTAINER=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\nBASE_URL=%s\nROOT_GROUP_ID=%s\nPROJECT_ID=%s\n' \
  "$NAME" "$CONFIG_VOLUME" "$DATA_VOLUME" "$BASE" "$ROOT_ID" "$PROJECT_ID"
