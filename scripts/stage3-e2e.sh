#!/usr/bin/env bash
set -eEuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
IMAGE="${FORTERIA_IMAGE:-forteria:0.4.2}"
PORT="${FORTERIA_PORT:-18090}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="${FORTERIA_CONTAINER:-forteria-stage3-$RUN_ID}"
CONFIG_VOLUME="${FORTERIA_CONFIG_VOLUME:-forteria-stage3-config-$RUN_ID}"
DATA_VOLUME="${FORTERIA_DATA_VOLUME:-forteria-stage3-data-$RUN_ID}"
BASE="http://127.0.0.1:$PORT"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
EXPECTED_REVISION="${FORTERIA_EXPECTED_REVISION:-$(git -C "$ROOT_NATIVE" rev-parse HEAD)}"
export MSYS_NO_PATHCONV=1
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage3.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
EVIDENCE="$ROOT/.cache/stage3-e2e-$RUN_ID"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
TEST_PASSWORD="$(python -c 'import secrets; print(secrets.token_urlsafe(24))')"
PATTERNS="$TMP/secret-patterns"
printf '%s\n' "$TEST_PASSWORD" > "$PATTERNS"
chmod 600 "$PATTERNS"
CURRENT_STEP=bootstrap
FAIL_CAPTURED=0

sanitize() {
  sed -E -e 's/forteria_(pat|session|csrf|pre_auth_session)_[A-Za-z0-9._-]+/<redacted>/g' \
    -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' \
    -e 's/(PRIVATE-TOKEN:|Authorization:|token=|password=)[^ "]+/\1<redacted>/gi'
}
on_error() {
  local code="$1" line="$2" command="$3"
  [[ "$FAIL_CAPTURED" == 1 ]] && return
  FAIL_CAPTURED=1
  printf 'E2E_FAILURE_EXIT=%s\nE2E_FAILURE_LINE=%s\nE2E_FAILURE_STEP=%s\nE2E_FAILURE_COMMAND=%s\n' \
    "$code" "$line" "$CURRENT_STEP" "$(printf '%s' "$command" | sanitize)" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
  while IFS= read -r file; do
    sed -i -E -e 's/forteria_(pat|session|csrf|pre_auth_session)_[A-Za-z0-9._-]+/<redacted>/g' \
      -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' "$file"
  done < <(grep -R -l -E 'forteria_(pat|session|csrf|pre_auth_session)_[A-Za-z0-9._-]+|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+' "$EVIDENCE" 2>/dev/null || true)
  printf 'STAGE3_FAILURE_EVIDENCE=%s\nSTAGE3_TEMP_PRESERVED=%s\n' "$EVIDENCE" "$TMP" >&2
}
trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'if [[ "$?" -eq 0 ]]; then rm -rf "$TMP"; else printf 'E2E_TEMP_PRESERVED=%s\n' "$TMP" >&2; fi' EXIT
fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
step() { CURRENT_STEP="$1"; printf 'STEP=%s\n' "$CURRENT_STEP"; }
pass() { printf 'PASS: %s\n' "$1"; }
json_number() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
json_string() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
psql() { docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 "$@"; }
ctl() { docker exec "$NAME" forteriactl "$@"; }

wait_ready() {
  local attempts=0
  until curl --disable --silent --fail "$BASE/health/ready" > "$TMP/ready.json"; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || fail "readiness timeout"; sleep 2
  done
}

issue_pre_auth() {
  local key="$1" status
  status="$(curl --disable --silent --show-error -b "$TMP/$key.preauth.cookies" -c "$TMP/$key.preauth.cookies" \
    --output "$TMP/$key.preauth.json" --write-out '%{http_code}' "$BASE/auth/csrf")"
  [[ "$status" == 200 ]] || fail "pre-auth issue $key"
  printf '%s\n' "$(json_string csrf_token < "$TMP/$key.preauth.json")" >> "$PATTERNS"
  awk -F '\t' '/forteria_pre_auth_session/{print $NF}' "$TMP/$key.preauth.cookies" | tail -n 1 >> "$PATTERNS"
}

register() {
  local user="$1" status
  printf '{"username":"%s","email":"%s@example.invalid","name":"%s","password":"%s"}' \
    "$user" "$user" "$user" "$TEST_PASSWORD" > "$TMP/$user.register-payload.json"
  chmod 600 "$TMP/$user.register-payload.json"
  issue_pre_auth "$user"
  status="$(curl --disable --silent --show-error -b "$TMP/$user.preauth.cookies" -c "$TMP/$user.cookies" \
    --output "$TMP/$user.login.json" --write-out '%{http_code}' \
    -H "X-CSRF-Token: $(json_string csrf_token < "$TMP/$user.preauth.json")" \
    -H 'Content-Type: application/json' --data-binary "@$TMP/$user.register-payload.json" "$BASE/auth/register")"
  [[ "$status" == 201 ]] || fail "register $user returned $status"
  awk -F '\t' '/forteria_session/{print $NF}' "$TMP/$user.cookies" | tail -n 1 >> "$PATTERNS"
  json_string csrf_token < "$TMP/$user.login.json" >> "$PATTERNS"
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

step image-and-fresh-install
ACTUAL_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
[[ "$ACTUAL_REVISION" == "$EXPECTED_REVISION" ]] || fail "image revision $ACTUAL_REVISION != $EXPECTED_REVISION"
docker run -d --name "$NAME" --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false --env FORTERIA_SIGNUP_ENABLED=true \
  --env FORTERIA_EXTERNAL_URL="$BASE" \
  --stop-timeout 45 "$IMAGE" > "$TMP/container-id"
wait_ready
pass "production image fresh install and readiness"

step startup-external-url-validation
expect_invalid_config() {
  local name="$1" external="$2" expected="$3" status output
  if output="$(docker run --rm --entrypoint forteria-server \
    --env FORTERIA_DATABASE_URL='postgres://forteria@localhost/forteria?sslmode=disable' \
    --env FORTERIA_GITALY_SOCKET=/run/gitaly.socket --env FORTERIA_GITALY_TOKEN_FILE=/run/token \
    --env FORTERIA_WORKHORSE_HEALTH_SOCKET=/run/workhorse.socket --env FORTERIA_WORKHORSE_SECRET_FILE=/run/workhorse.secret \
    --env FORTERIA_SHELL_SECRET_FILE=/run/shell.secret --env FORTERIA_EXTERNAL_URL="$external" "$IMAGE" 2>&1)"; then
    status=0
  else
    status=$?
  fi
  printf '%s\n' "$output" > "$TMP/config-$name.log"
  [[ "$status" -ne 0 && "$output" == *"$expected"* ]] || fail "invalid external URL config $name"
}
expect_invalid_config missing '' 'FORTERIA_EXTERNAL_URL is required'
expect_invalid_config insecure 'http://git.example.com' 'FORTERIA_EXTERNAL_URL must use https in production'
expect_invalid_config userinfo 'https://user@example.com' 'FORTERIA_EXTERNAL_URL must not contain userinfo'
expect_invalid_config subpath 'https://git.example.com/subpath' 'path-based deployment is not supported'
pass "malformed and insecure production external URL configuration rejected"

step users-and-namespaces
for user in owner maintainer developer reporter guest outsider; do register "$user"; done
ctl pat create --user owner --name stage3 --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$TMP/owner.pat.json"
chmod 600 "$TMP/owner.pat.json"
OWNER_PAT="$(json_string token < "$TMP/owner.pat.json")"
printf '%s\n' "$OWNER_PAT" >> "$PATTERNS"
ctl pat create --user outsider --name stage3 --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$TMP/outsider.pat.json"
chmod 600 "$TMP/outsider.pat.json"
OUTSIDER_PAT="$(json_string token < "$TMP/outsider.pat.json")"
printf '%s\n' "$OUTSIDER_PAT" >> "$PATTERNS"
[[ "$(call owner POST /api/v4/groups '{"name":"Stage 3","path":"stage3","visibility":"public"}' "$TMP/root.json")" == 201 ]] || fail "root group"
ROOT_ID="$(json_number id < "$TMP/root.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Team","path":"team","visibility":"public","parent_id":'$ROOT_ID'}' "$TMP/team.json")" == 201 ]] || fail "nested group"
TEAM_ID="$(json_number id < "$TMP/team.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Internal","path":"internal-stage3","visibility":"internal"}' "$TMP/internal-group.json")" == 201 ]] || fail "internal group"
INTERNAL_GROUP_ID="$(json_number id < "$TMP/internal-group.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Private","path":"private-stage3","visibility":"private"}' "$TMP/private-group.json")" == 201 ]] || fail "private group"
PRIVATE_GROUP_ID="$(json_number id < "$TMP/private-group.json")"
for role_user in maintainer:40 developer:30 reporter:20 guest:10; do
  user="${role_user%%:*}"; role="${role_user##*:}"
  [[ "$(call owner POST /api/v4/groups/$ROOT_ID/members '{"username":"'$user'","access_level":'$role'}' "$TMP/member-$user.json")" == 201 ]] || fail "member $user"
done
pass "users, nested namespaces and effective role memberships"

step project-fixtures
create_project() {
  local namespace="$1" name="$2" path="$3" visibility="$4" output="$5" body
  printf -v body '{"namespace_id":%s,"name":"%s","path":"%s","description":"Stage 3 repository fixture","visibility":"%s"}' \
    "$namespace" "$name" "$path" "$visibility"
  call owner POST /api/v4/projects "$body" "$output"
}
[[ "$(create_project "$TEAM_ID" Repo repo public "$TMP/repo.json")" == 201 ]] || fail "main project"
PROJECT_ID="$(json_number id < "$TMP/repo.json")"
PROJECT_RELATIVE="$(json_string relative_path < "$TMP/repo.json")"
[[ "$(create_project "$TEAM_ID" Empty empty public "$TMP/empty.json")" == 201 ]] || fail "empty project"
EMPTY_ID="$(json_number id < "$TMP/empty.json")"
[[ "$(create_project "$INTERNAL_GROUP_ID" Internal internal-repo internal "$TMP/internal.json")" == 201 ]] || fail "internal project"
INTERNAL_ID="$(json_number id < "$TMP/internal.json")"
[[ "$(create_project "$PRIVATE_GROUP_ID" Private private-repo private "$TMP/private.json")" == 201 ]] || fail "private project"
PRIVATE_ID="$(json_number id < "$TMP/private.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"Tombstones","path":"tombstones","visibility":"private"}' "$TMP/tombstone-group.json")" == 201 ]] || fail "tombstone group"
TOMBSTONE_GROUP_ID="$(json_number id < "$TMP/tombstone-group.json")"
[[ "$(create_project "$TOMBSTONE_GROUP_ID" Delete delete-me private "$TMP/delete.json")" == 201 ]] || fail "delete project"
DELETE_ID="$(json_number id < "$TMP/delete.json")"
LOCALE=ru
for width in 1440 375; do
  [[ "$(create_project "$ROOT_ID" "Settings $LOCALE $width" ui-settings-$LOCALE-$width public "$TMP/ui-settings-$LOCALE-$width.json")" == 201 ]] || fail "UI settings $width"
  [[ "$(create_project "$ROOT_ID" "Delete $LOCALE $width" ui-delete-$LOCALE-$width public "$TMP/ui-delete-$LOCALE-$width.json")" == 201 ]] || fail "UI delete $width"
done
for index in $(seq -w 1 11); do
  [[ "$(create_project 0 "Page $index" page-$index public "$TMP/page-$index.json")" == 201 ]] || fail "pagination project $index"
done
pass "project and lifecycle fixtures through real Gitaly"

step real-git-repository
REPO_URL="$(json_string http_url_to_repo < "$TMP/repo.json")"
[[ "$REPO_URL" == "$BASE/stage3/team/repo.git" ]] || fail "configured clone URL"
git_as owner "$OWNER_PAT" clone "$REPO_URL" "$TMP/repository" > "$TMP/clone.log" 2>&1
git -C "$TMP/repository" config user.name Stage3
git -C "$TMP/repository" config user.email stage3@example.invalid
git -C "$TMP/repository" checkout -B main
mkdir -p "$TMP/repository/docs/nested" "$TMP/repository/unicode" "$TMP/repository/history"
cat > "$TMP/repository/README.md" <<'README'
# Stage 3 repository

Safe **Markdown** and [nested document](docs/nested/file.txt).
<script>window.__stage3Xss = true</script>
[unsafe](javascript:window.__stage3Xss=true)
![SVG is not inline](vector.svg)
README
printf 'Escaped <script>window.__stage3Xss=true</script> and <b>text</b>\n' > "$TMP/repository/docs/nested/file.txt"
printf '<script>window.__stage3Xss=true</script>\n' > "$TMP/repository/xss.html"
printf '<svg xmlns="http://www.w3.org/2000/svg"><script>window.__stage3Xss=true</script></svg>\n' > "$TMP/repository/vector.svg"
python -c 'from pathlib import Path; import sys; Path(sys.argv[1]).write_bytes(bytes(range(256))*4); Path(sys.argv[2]).write_bytes(bytes((i*31)%256 for i in range(1100000)))' \
  "$TMP/repository/binary.dat" "$TMP/repository/large.bin"
git -C "$TMP/repository" add .
git -C "$TMP/repository" commit -m 'Initial <script>window.__stage3Xss=true</script> fixture' > "$TMP/initial-commit.log"
for index in $(seq 1 25); do
  printf 'commit %s\n' "$index" > "$TMP/repository/history/commit-$index.txt"
  git -C "$TMP/repository" add "history/commit-$index.txt"
  git -C "$TMP/repository" commit -m "History $index" > "$TMP/history-$index.log"
done
git_as owner "$OWNER_PAT" -C "$TMP/repository" push -u origin main > "$TMP/push-main-initial.log" 2>&1
cat > "$TMP/encoded-fixture.sh" <<'LINUX_FIXTURE'
#!/bin/sh
set -eu
cat > /tmp/askpass <<'ASKPASS'
#!/bin/sh
case "$1" in
  *Username*) printf '%s\n' "$FORTERIA_GIT_USERNAME" ;;
  *Password*) printf '%s\n' "$FORTERIA_TEST_PAT" ;;
  *) exit 1 ;;
esac
ASKPASS
chmod 700 /tmp/askpass
export GIT_ASKPASS=/tmp/askpass GIT_TERMINAL_PROMPT=0
git -c credential.helper= clone "$FIXTURE_URL" /tmp/repository
cd /tmp/repository
git config user.name Stage3
git config user.email stage3@example.invalid
mkdir -p unicode
printf 'Unicode <script>alert(1)</script> 100%% # ?\n' > 'unicode/файл #? 100%.txt'
printf '<img src=x onerror=alert(1)>\n' > '<img onerror=alert(1)>.txt'
git add .
git commit -m 'Encoded Unicode and special paths'
git push origin main
git tag same/name
git tag release/v1
git checkout -b same/name
printf 'branch marker\n' > branch-marker.txt
git add branch-marker.txt
git commit -m 'Same name branch marker'
git push origin refs/heads/same/name
git checkout -b feature/nested origin/main
git push origin refs/heads/feature/nested
git push origin refs/tags/same/name refs/tags/release/v1
LINUX_FIXTURE
docker run --rm --add-host host.docker.internal:host-gateway \
  --volume "$TMP/encoded-fixture.sh:/encoded-fixture.sh:ro" \
  --env FIXTURE_URL="http://host.docker.internal:$PORT/stage3/team/repo.git" \
  --env FORTERIA_GIT_USERNAME=owner --env FORTERIA_TEST_PAT="$OWNER_PAT" \
  --entrypoint sh "$IMAGE" /encoded-fixture.sh > "$TMP/encoded-fixture.log" 2>&1
git -C "$TMP/repository" fetch origin main > "$TMP/fetch-encoded.log" 2>&1
MAIN_SHA="$(git -C "$TMP/repository" rev-parse origin/main)"
git_as owner "$OWNER_PAT" -C "$TMP/repository" push origin "$MAIN_SHA:refs/review2-hidden/secret" > "$TMP/push-custom-refs.log" 2>&1
refspecs=()
for index in $(seq -w 1 105); do refspecs+=("$MAIN_SHA:refs/heads/review/page-$index"); done
git_as owner "$OWNER_PAT" -C "$TMP/repository" push origin "${refspecs[@]}" > "$TMP/push-paginated-refs.log" 2>&1
pass "real repository with Unicode/XSS/binary/large/refs/pagination fixtures"

step project-list-and-visibility-api
curl --disable --silent --fail --dump-header "$TMP/anonymous-list.headers" "$BASE/api/v4/projects?per_page=5&page=1" > "$TMP/anonymous-list.json"
grep -q '"path":"page-' "$TMP/anonymous-list.json" || fail "anonymous public list page"
curl --disable --silent --fail "$BASE/api/v4/projects?per_page=100" > "$TMP/anonymous-list-all.json"
grep -q '"path":"repo"' "$TMP/anonymous-list-all.json" || fail "anonymous public list"
! grep -q 'internal-repo\|private-repo' "$TMP/anonymous-list-all.json" || fail "anonymous list leaked nonpublic"
[[ "$(sed -n 's/^X-Total-Pages: \([0-9]*\).*/\1/ip' "$TMP/anonymous-list.headers" | tr -d '\r')" -ge 2 ]] || fail "project pagination headers"
[[ "$(call anonymous GET '/api/v4/projects?search=Stage%203%20repository%20fixture&per_page=100' '' "$TMP/search.json")" == 200 ]] || fail "project search"
grep -q '"path":"repo"' "$TMP/search.json" || fail "search description"
[[ "$(call outsider GET /api/v4/projects?per_page=100 '' "$TMP/outsider-list.json")" == 200 ]] || fail "authenticated list"
grep -q 'internal-repo' "$TMP/outsider-list.json" || fail "authenticated internal list"
! grep -q 'private-repo' "$TMP/outsider-list.json" || fail "authenticated private list leak"
[[ "$(call anonymous GET /api/v4/projects/stage3%2Fteam%2Frepo '' "$TMP/full-path.json")" == 200 ]] || fail "full path show"
[[ "$(call anonymous GET /api/v4/projects/$INTERNAL_ID '' "$TMP/anonymous-internal.json")" == 404 ]] || fail "anonymous internal hiding"
[[ "$(call anonymous GET /api/v4/projects/$PRIVATE_ID '' "$TMP/anonymous-private.json")" == 404 ]] || fail "anonymous private hiding"
[[ "$(call outsider GET /api/v4/projects/$INTERNAL_ID '' "$TMP/outsider-internal.json")" == 200 ]] || fail "internal show"
[[ "$(call outsider GET /api/v4/projects/$PRIVATE_ID '' "$TMP/outsider-private.json")" == 404 ]] || fail "private show hiding"
[[ "$(call owner GET /api/v4/projects/$PRIVATE_ID '' "$TMP/owner-private.json")" == 200 ]] || fail "owner private show"
pass "project list/search/pagination and public/internal/private visibility"

step external-url-header-policy
for header in \
  'Host: attacker.example:8443' \
  'X-Forwarded-Host: attacker.example' \
  'Forwarded: host=attacker.example;proto=https' \
  'X-Forwarded-Proto: https'; do
  curl --disable --silent --show-error --fail -H "$header" "$BASE/api/v4/projects/$PROJECT_ID" > "$TMP/external-url.json"
  python -c 'import json,sys; d=json.load(sys.stdin); base=sys.argv[1]; path=d["path_with_namespace"]; assert d["web_url"]==base+"/"+path; assert d["http_url_to_repo"]==base+"/"+path+".git"' \
    "$BASE" < "$TMP/external-url.json" || fail "untrusted header changed external URLs: $header"
done
pass "configured external origin is immutable across hostile request headers"

step repository-read-contract
[[ "$(call anonymous GET "/api/v4/projects/$EMPTY_ID/repository/tree" '' "$TMP/empty-tree.json")" == 200 ]] || fail "empty root"
[[ "$(tr -d '[:space:]' < "$TMP/empty-tree.json")" == '[]' ]] || fail "empty root not []"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?path=docs%2Fnested&ref=feature%2Fnested" '' "$TMP/nested-tree.json")" == 200 ]] || fail "slash ref nested tree"
grep -q 'file.txt' "$TMP/nested-tree.json" || fail "nested file"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?ref=missing%2Fref" '' "$TMP/missing-ref.json")" == 404 ]] || fail "missing ref"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?path=missing&ref=main" '' "$TMP/missing-path.json")" == 404 ]] || fail "missing path"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/commits/0000000000000000000000000000000000000000" '' "$TMP/missing-sha.json")" == 404 ]] || fail "missing SHA"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/files/binary.dat/metadata?ref=main" '' "$TMP/binary-meta.json")" == 200 ]] || fail "binary metadata"
grep -q '"binary":true' "$TMP/binary-meta.json" || fail "binary detection"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/files/large.bin/metadata?ref=main" '' "$TMP/large-meta.json")" == 200 ]] || fail "large metadata"
grep -q '"large":true' "$TMP/large-meta.json" || fail "large detection"
curl --disable --silent --fail --dump-header "$TMP/raw.headers" "$BASE/api/v4/projects/$PROJECT_ID/repository/files/large.bin/raw?ref=main" > "$TMP/downloaded-large.bin"
cmp "$TMP/repository/large.bin" "$TMP/downloaded-large.bin" || fail "raw byte comparison"
grep -Eiq '^X-Content-Type-Options: nosniff' "$TMP/raw.headers" || fail "raw nosniff"
grep -Eiq '^Content-Disposition: attachment' "$TMP/raw.headers" || fail "raw attachment"
[[ "$(stat -c %s "$TMP/downloaded-large.bin" 2>/dev/null || stat -f %z "$TMP/downloaded-large.bin")" -ge 1000000 ]] || fail "large raw size"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/files/unicode%2F%D1%84%D0%B0%D0%B9%D0%BB%20%23%3F%20100%25.txt/raw?ref=main" '' "$TMP/unicode-raw.txt")" == 200 ]] || fail "Unicode raw"
grep -q 'Unicode <script>' "$TMP/unicode-raw.txt" || fail "Unicode raw content"
pass "tree/ref/missing states, bounded preview and streaming raw byte identity"

step revision-allowlist-security
forbidden_refs=(
  'refs/review2-hidden/secret' 'stash' 'refs/stash' 'refs/remotes/origin/hidden' 'refs/pull/1/head'
  'refs/merge-requests/1/head' 'refs/changes/1' 'refs/notes/hidden' 'refs/bisect/bad'
  'refs/worktree/private' 'HEAD~1' 'HEAD^' 'main^{commit}' 'main:README.md'
  'main@{1}' ':/Initial' '../secret' 'main..other' "${MAIN_SHA:0:8}"
)
for raw_ref in "${forbidden_refs[@]}"; do
  encoded_ref="$(python -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1],safe=""))' "$raw_ref")"
  for route in \
    "repository/tree?ref=$encoded_ref" \
    "repository/files/README.md/raw?ref=$encoded_ref" \
    "repository/files/README.md/metadata?ref=$encoded_ref" \
    "repository/commits?ref_name=$encoded_ref"; do
    [[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/$route" '' "$TMP/forbidden-ref.json")" == 404 ]] || fail "forbidden revision accepted: $raw_ref $route"
  done
done
for raw_ref in "$MAIN_SHA" 'main' 'feature/nested' 'release/v1' 'refs/heads/feature/nested' 'refs/tags/release/v1' 'review/page-105'; do
  encoded_ref="$(python -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1],safe=""))' "$raw_ref")"
  for route in \
    "repository/tree?ref=$encoded_ref" \
    "repository/files/README.md/raw?ref=$encoded_ref" \
    "repository/files/README.md/metadata?ref=$encoded_ref" \
    "repository/commits?ref_name=$encoded_ref"; do
    [[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/$route" '' "$TMP/allowed-ref.json")" == 200 ]] || fail "real revision rejected: $raw_ref $route"
  done
done
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?ref=same%2Fname" '' "$TMP/ambiguous-branch.json")" == 200 ]] || fail "ambiguous default branch"
grep -q 'branch-marker.txt' "$TMP/ambiguous-branch.json" || fail "ambiguous default is not branch"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?ref=same%2Fname&ref_type=branch" '' "$TMP/typed-branch.json")" == 200 ]] || fail "typed branch"
grep -q 'branch-marker.txt' "$TMP/typed-branch.json" || fail "ref_type=branch content"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/tree?ref=same%2Fname&ref_type=tag" '' "$TMP/typed-tag.json")" == 200 ]] || fail "typed tag"
! grep -q 'branch-marker.txt' "$TMP/typed-tag.json" || fail "ref_type=tag content"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/commits/$MAIN_SHA" '' "$TMP/full-sha-summary.json")" == 200 ]] || fail "full SHA summary"
[[ "$(call anonymous GET "/api/v4/projects/$PROJECT_ID/repository/commits/${MAIN_SHA:0:8}" '' "$TMP/short-sha-summary.json")" == 404 ]] || fail "abbreviated SHA summary"
pass "allowlisted real refs, full SHA, ref_type and all-pages lookup; arbitrary revisions rejected"

step pat-and-csrf-policy
for scope in read_repository write_repository; do
  ctl pat create --user owner --name "stage3-$scope" --scopes "$scope" --expires-at 2027-12-31T23:59:59Z > "$TMP/$scope.pat.json"
  chmod 600 "$TMP/$scope.pat.json"
  token="$(json_string token < "$TMP/$scope.pat.json")"
  printf '%s\n' "$token" >> "$PATTERNS"
  for operation in 'GET /api/v4/projects' "GET /api/v4/projects/$PROJECT_ID" "PUT /api/v4/projects/$PROJECT_ID" "DELETE /api/v4/projects/$PROJECT_ID"; do
    method="${operation%% *}"; route="${operation#* }"
    [[ "$(pat_call "$token" "$method" "$route" '{"description":"denied"}' "$TMP/scope-denied.json")" == 403 ]] || fail "$scope general $method"
    grep -q insufficient_scope "$TMP/scope-denied.json" || fail "scope error"
  done
  [[ "$(pat_call "$token" GET "/api/v4/projects/$PROJECT_ID/repository/files/docs%2Fnested%2Ffile.txt/metadata?ref=main" '' "$TMP/scope-meta.json")" == 200 ]] || fail "$scope metadata read"
done
status="$(curl --disable --silent -b "$TMP/owner.cookies" -H 'Content-Type: application/json' --data '{"description":"no csrf"}' --output "$TMP/no-csrf-update.json" --write-out '%{http_code}' -X PUT "$BASE/api/v4/projects/$PROJECT_ID")"
[[ "$status" == 403 ]] || fail "update without CSRF"
status="$(curl --disable --silent -b "$TMP/owner.cookies" --output "$TMP/no-csrf-delete.json" --write-out '%{http_code}' -X DELETE "$BASE/api/v4/projects/$DELETE_ID")"
[[ "$status" == 403 ]] || fail "delete without CSRF"
pass "repository-only PAT default deny and browser CSRF"

step settings-role-matrix
for user in guest reporter developer; do
  [[ "$(call "$user" PUT /api/v4/projects/$PROJECT_ID '{"description":"forbidden"}' "$TMP/$user-update.json")" == 403 ]] || fail "$user update"
done
[[ "$(call maintainer PUT /api/v4/projects/$PROJECT_ID '{"description":"Maintainer update","name":"Repo maintained"}' "$TMP/maintainer-update.json")" == 200 ]] || fail "maintainer update"
[[ "$(call maintainer PUT /api/v4/projects/$PROJECT_ID '{"visibility":"internal"}' "$TMP/maintainer-visibility.json")" == 403 ]] || fail "maintainer visibility"
[[ "$(call maintainer DELETE /api/v4/projects/$PROJECT_ID '' "$TMP/maintainer-delete.json")" == 403 ]] || fail "maintainer delete"
[[ "$(call outsider PUT /api/v4/projects/$PROJECT_ID '{"description":"outsider"}' "$TMP/outsider-update.json")" == 403 ]] || fail "outsider update"
[[ "$(call owner PUT /api/v4/projects/$PRIVATE_ID '{"visibility":"public"}' "$TMP/invalid-visibility.json")" == 400 ]] || fail "parent visibility constraint"
pass "Guest/Reporter/Developer/Maintainer/Owner backend authorization"

step visibility-immediacy
[[ "$(call owner PUT /api/v4/projects/$PROJECT_ID '{"visibility":"internal"}' "$TMP/internal-update.json")" == 200 ]] || fail "make internal"
[[ "$(call anonymous GET /api/v4/projects/$PROJECT_ID '' "$TMP/now-internal.json")" == 404 ]] || fail "anonymous internal API"
expect_git_failure "anonymous internal Git denied" anonymous_git ls-remote "$REPO_URL"
git_as outsider "$OUTSIDER_PAT" ls-remote "$REPO_URL" > "$TMP/internal-outsider.refs" 2> "$TMP/internal-outsider.log"
[[ "$(call owner PUT /api/v4/projects/$PROJECT_ID '{"visibility":"private"}' "$TMP/private-update.json")" == 200 ]] || fail "make private"
[[ "$(call outsider GET /api/v4/projects/$PROJECT_ID '' "$TMP/now-private.json")" == 404 ]] || fail "outsider private API"
expect_git_failure "outsider private Git hidden" git_as outsider "$OUTSIDER_PAT" ls-remote "$REPO_URL"
git_as owner "$OWNER_PAT" ls-remote "$REPO_URL" > "$TMP/private-owner.refs" 2> "$TMP/private-owner.log"
[[ "$(call owner PUT /api/v4/projects/$PROJECT_ID '{"visibility":"public"}' "$TMP/public-update.json")" == 200 ]] || fail "restore public"
pass "visibility immediately controls API and real Git HTTP"

step rename-contract
[[ "$(call owner PUT /api/v4/projects/$PROJECT_ID '{"path":"repo-renamed"}' "$TMP/rename.json")" == 200 ]] || fail "project rename"
[[ "$(json_number id < "$TMP/rename.json")" == "$PROJECT_ID" ]] || fail "rename changed ID"
[[ "$(json_string relative_path < "$TMP/rename.json")" == "$PROJECT_RELATIVE" ]] || fail "rename changed physical path"
[[ "$(call anonymous GET /api/v4/projects/stage3%2Fteam%2Frepo '' "$TMP/old-project.json")" == 404 ]] || fail "old path redirect"
[[ "$(call anonymous GET /api/v4/projects/stage3%2Fteam%2Frepo-renamed '' "$TMP/new-project.json")" == 200 ]] || fail "new path show"
NEW_REPO_URL="$BASE/stage3/team/repo-renamed.git"
git_as owner "$OWNER_PAT" ls-remote "$NEW_REPO_URL" > "$TMP/renamed.refs" 2> "$TMP/renamed-git.log"
grep -q "$MAIN_SHA" "$TMP/renamed.refs" || fail "rename lost history"
expect_git_failure "old Git URL has no redirect" git_as owner "$OWNER_PAT" ls-remote "$REPO_URL"
[[ "$(call owner PUT /api/v4/projects/$EMPTY_ID '{"path":"repo-renamed"}' "$TMP/rename-conflict.json")" == 409 ]] || fail "rename collision"
pass "rename preserves ID/history/relative_path and updates real Git URL"

step delete-and-tombstone
[[ "$(call owner DELETE /api/v4/projects/$DELETE_ID '' "$TMP/delete-response.json")" == 202 ]] || fail "delete project"
[[ "$(call owner DELETE /api/v4/projects/$DELETE_ID '' "$TMP/delete-repeat.json")" == 202 ]] || fail "idempotent delete"
[[ "$(psql -tAc "SELECT state FROM repositories WHERE project_id=$DELETE_ID")" == deleted ]] || fail "deleted tombstone"
[[ "$(psql -tAc "SELECT count(*) FROM projects WHERE id=$DELETE_ID")" == 1 ]] || fail "project tombstone row"
[[ "$(call owner DELETE /api/v4/groups/$TOMBSTONE_GROUP_ID '' "$TMP/nonempty-after-delete.json")" == 409 ]] || fail "tombstone group nonempty"
expect_git_failure "deleted repository inaccessible" git_as owner "$OWNER_PAT" ls-remote "$BASE/tombstones/delete-me.git"
pass "delete lifecycle, idempotency, repository removal and tombstone semantics"

step browser-fixture
mkdir -p "$ROOT/.cache/stage3-browser"
python -c 'import json,sys; json.dump({"project_id":int(sys.argv[1]),"project_path":"stage3/team/repo-renamed","empty_path":"stage3/team/empty","private_path":"private-stage3/private-repo","internal_path":"internal-stage3/internal-repo","main_sha":sys.argv[2],"large_size":1100000,"owner":"owner","maintainer":"maintainer","external_url":sys.argv[4]},open(sys.argv[3],"w"))' \
  "$PROJECT_ID" "$MAIN_SHA" "$ROOT_NATIVE/.cache/stage3-browser/fixture.json" "$BASE"
chmod 600 "$ROOT/.cache/stage3-browser/fixture.json"
for LOCALE in ru en; do
  if [[ "$LOCALE" == en ]]; then
    for width in 1440 375; do
      [[ "$(create_project "$ROOT_ID" "Settings $LOCALE $width" ui-settings-$LOCALE-$width public "$TMP/ui-settings-$LOCALE-$width-en.json")" == 201 ]] || fail "EN UI settings $width"
      [[ "$(create_project "$ROOT_ID" "Delete $LOCALE $width" ui-delete-$LOCALE-$width public "$TMP/ui-delete-$LOCALE-$width-en.json")" == 201 ]] || fail "EN UI delete $width"
    done
  fi
  FORTERIA_BASE_URL="$BASE" FORTERIA_LOCALE="$LOCALE" FORTERIA_STAGE3_FIXTURE="$ROOT_NATIVE/.cache/stage3-browser/fixture.json" \
    STAGE3_OWNER_PASSWORD="$TEST_PASSWORD" STAGE3_MAINTAINER_PASSWORD="$TEST_PASSWORD" \
    npm --prefix "$ROOT_NATIVE/web" run test:browser -- --config=playwright.stage3.config.ts 2>&1 | tee "$EVIDENCE/playwright-$LOCALE.log"
  grep -Eq '(^|[[:space:]])8 passed([[:space:]]|$)' "$EVIDENCE/playwright-$LOCALE.log" || fail "Stage 3 $LOCALE browser suite did not report 8 passed"
done
pass "production Chromium repository/settings tests and screenshots in RU and EN"

step persistence-and-secret-scan
docker stop --time 45 "$NAME" > /dev/null
docker start "$NAME" > /dev/null
wait_ready
[[ "$(call owner GET /api/v4/projects/$PROJECT_ID '' "$TMP/restart-project.json")" == 200 ]] || fail "session/project persistence"
git_as owner "$OWNER_PAT" -C "$TMP/repository" fetch "$NEW_REPO_URL" > "$TMP/restart-fetch.log" 2>&1
[[ "$(psql -tAc "SELECT state FROM repositories WHERE project_id=$DELETE_ID")" == deleted ]] || fail "tombstone restart persistence"
docker logs "$NAME" > "$TMP/container.log" 2>&1
if grep -F -q -f "$PATTERNS" "$TMP/container.log"; then fail "credential found in container logs"; fi
cp "$TMP/container.log" "$EVIDENCE/container.log"
printf 'STAGE3_E2E_RESULT=PASS\nCONTAINER=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\nBASE_URL=%s\nPROJECT_ID=%s\nEVIDENCE=%s\n' \
  "$NAME" "$CONFIG_VOLUME" "$DATA_VOLUME" "$BASE" "$PROJECT_ID" "$EVIDENCE"
