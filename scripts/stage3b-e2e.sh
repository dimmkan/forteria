#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
export DOCKER_CONTEXT=desktop-linux
IMAGE="${FORTERIA_IMAGE:-forteria:0.4.1}"
PORT="${FORTERIA_PORT:-18094}"
DISABLED_PORT="${FORTERIA_DISABLED_PORT:-18095}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="${FORTERIA_CONTAINER:-forteria-stage3b-$RUN_ID}"
DISABLED_NAME="forteria-stage3b-disabled-$RUN_ID"
CONFIG_VOLUME="forteria-stage3b-config-$RUN_ID"
DATA_VOLUME="forteria-stage3b-data-$RUN_ID"
DISABLED_CONFIG_VOLUME="forteria-stage3b-disabled-config-$RUN_ID"
DISABLED_DATA_VOLUME="forteria-stage3b-disabled-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
DISABLED_BASE="http://127.0.0.1:$DISABLED_PORT"
EXPECTED_REVISION="${FORTERIA_EXPECTED_REVISION:-$(git -C "$ROOT" rev-parse HEAD)}"
EVIDENCE="${FORTERIA_STAGE3B_EVIDENCE:-$ROOT/.cache/stage3b-e2e-$RUN_ID}"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
EVIDENCE_NATIVE="$EVIDENCE"
if pwd -W >/dev/null 2>&1; then EVIDENCE_NATIVE="$(cd "$EVIDENCE" && pwd -W)"; fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage3b.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
TEST_PASSWORD="$(python -c 'import secrets; print(secrets.token_urlsafe(24))')"
PATTERNS="$TMP/secret-patterns"
printf '%s\n' "$TEST_PASSWORD" > "$PATTERNS"
chmod 600 "$PATTERNS"
CURRENT_STEP=preflight

sanitize() {
  sed -E -e 's/forteria_(pat|session|csrf|pre_auth_session)_[A-Za-z0-9._-]+/<redacted>/g' \
    -e 's/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/<redacted-jwt>/g' \
    -e 's/(PRIVATE-TOKEN:|Authorization:|token=|password=)[^ "]+/\1<redacted>/gi'
}
on_error() {
  local code="$1" line="$2" command="$3"
  printf 'STAGE3B_FAILURE_EXIT=%s\nSTAGE3B_FAILURE_LINE=%s\nSTAGE3B_FAILURE_STEP=%s\nSTAGE3B_FAILURE_COMMAND=%s\n' \
    "$code" "$line" "$CURRENT_STEP" "$(printf '%s' "$command" | sanitize)" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
  docker logs "$DISABLED_NAME" > "$EVIDENCE/disabled-container.log" 2>&1 || true
  python - "$PATTERNS" "$EVIDENCE" <<'PY'
from pathlib import Path
import sys
patterns = [value for value in Path(sys.argv[1]).read_text().splitlines() if value]
for path in Path(sys.argv[2]).rglob("*"):
    if not path.is_file():
        continue
    try:
        text = path.read_text(encoding="utf-8")
    except (UnicodeDecodeError, OSError):
        continue
    for pattern in patterns:
        text = text.replace(pattern, "<redacted>")
    path.write_text(text, encoding="utf-8")
PY
  printf 'STAGE3B_FAILURE_EVIDENCE=%s\nSTAGE3B_TEMP_PRESERVED=%s\n' "$EVIDENCE" "$TMP" >&2
}
trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'if [[ "$?" -eq 0 ]]; then rm -rf "$TMP"; fi' EXIT
fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
step() { CURRENT_STEP="$1"; printf 'STEP=%s\n' "$CURRENT_STEP"; }
pass() { printf 'PASS: %s\n' "$1"; }
json_number() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
json_string() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
ctl() { docker exec "$NAME" forteriactl "$@"; }

command -v docker >/dev/null 2>&1 || fail "docker CLI not found"
docker version > "$EVIDENCE/docker-version.txt" 2>&1
{
  printf 'RUN_ID=%s\nCLI=%s\nCONTEXT=%s\nDAEMON_STATUS=%s\n' \
    "$RUN_ID" "$(command -v docker)" "$(docker context show)" \
    "$(docker info --format '{{.ServerVersion}}')"
} > "$EVIDENCE/docker-environment.txt"
ACTUAL_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
[[ "$ACTUAL_REVISION" == "$EXPECTED_REVISION" ]] || fail "image revision $ACTUAL_REVISION != $EXPECTED_REVISION"

step fresh-production-containers
docker run -d --name "$NAME" --label "dev.forteria.test.run-id=$RUN_ID" \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_SIGNUP_ENABLED=true --env FORTERIA_EXTERNAL_URL="$BASE" \
  --stop-timeout 45 "$IMAGE" > "$EVIDENCE/container-id"
docker run -d --name "$DISABLED_NAME" --label "dev.forteria.test.run-id=$RUN_ID" \
  --publish "127.0.0.1:$DISABLED_PORT:8080" \
  --volume "$DISABLED_CONFIG_VOLUME:/etc/forteria" --volume "$DISABLED_DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_SIGNUP_ENABLED=false --env FORTERIA_EXTERNAL_URL="$DISABLED_BASE" \
  --stop-timeout 45 "$IMAGE" > "$EVIDENCE/disabled-container-id"
wait_ready() {
  local base="$1" output="$2" attempts=0
  until curl --disable --silent --fail "$base/health/ready" > "$output"; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || fail "readiness timeout $base"; sleep 2
  done
}
wait_ready "$BASE" "$EVIDENCE/ready.json"
wait_ready "$DISABLED_BASE" "$EVIDENCE/disabled-ready.json"
pass "fresh production images and real dependency readiness"

issue_pre_auth() {
  local key="$1" status
  status="$(curl --disable --silent --show-error -b "$TMP/$key.preauth.cookies" -c "$TMP/$key.preauth.cookies" \
    --output "$TMP/$key.preauth.json" --write-out '%{http_code}' "$BASE/auth/csrf")"
  [[ "$status" == 200 ]] || fail "pre-auth issue $key"
  json_string csrf_token < "$TMP/$key.preauth.json" >> "$PATTERNS"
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
  local token="$1" url="$2" output="$3"
  printf 'header = "PRIVATE-TOKEN: %s"\n' "$token" |
    curl --disable --silent --show-error --config - --output "$output" --write-out '%{http_code}' "$BASE$url"
}

step users-hierarchy-projects
for user in owner developer reporter outsider; do register "$user"; done
OWNER_ID="$(json_number id < "$TMP/owner.login.json")"
REPORTER_ID="$(json_number id < "$TMP/reporter.login.json")"
[[ "$(call owner POST /api/v4/groups '{"name":"EPD","path":"epd","visibility":"public"}' "$TMP/root.json")" == 201 ]] || fail "root group"
ROOT_ID="$(json_number id < "$TMP/root.json")"
create_group() {
  local parent="$1" name="$2" path="$3" visibility="$4" output="$5" body
  printf -v body '{"name":"%s","path":"%s","visibility":"%s","parent_id":%s}' \
    "$name" "$path" "$visibility" "$parent"
  call owner POST /api/v4/groups "$body" "$output"
}
[[ "$(create_group "$ROOT_ID" Agents agents public "$TMP/agents.json")" == 201 ]] || fail "agents"
AGENTS_ID="$(json_number id < "$TMP/agents.json")"
[[ "$(create_group "$AGENTS_ID" Adapters adapters public "$TMP/adapters.json")" == 201 ]] || fail "adapters"
ADAPTERS_ID="$(json_number id < "$TMP/adapters.json")"
[[ "$(create_group "$AGENTS_ID" Sibling sibling public "$TMP/sibling.json")" == 201 ]] || fail "sibling"
SIBLING_ID="$(json_number id < "$TMP/sibling.json")"
[[ "$(create_group "$AGENTS_ID" Private private-sub private "$TMP/private.json")" == 201 ]] || fail "private"
PRIVATE_ID="$(json_number id < "$TMP/private.json")"
[[ "$(create_group "$ROOT_ID" Paging paging public "$TMP/paging.json")" == 201 ]] || fail "paging"
PAGING_ID="$(json_number id < "$TMP/paging.json")"
for index in $(seq -w 0 20); do
  [[ "$(create_group "$PAGING_ID" "Page $index" "page-$index" public "$TMP/page-$index.json")" == 201 ]] || fail "page $index"
done
for role_user in developer:30 reporter:20; do
  user="${role_user%%:*}"; role="${role_user##*:}"
  [[ "$(call owner POST /api/v4/groups/$ROOT_ID/members '{"username":"'$user'","access_level":'$role'}' "$TMP/member-$user.json")" == 201 ]] || fail "member $user"
done
create_project() {
  local namespace="$1" name="$2" path="$3" visibility="$4" output="$5" body
  printf -v body '{"namespace_id":%s,"name":"%s","path":"%s","visibility":"%s"}' \
    "$namespace" "$name" "$path" "$visibility"
  call owner POST /api/v4/projects "$body" "$output"
}
[[ "$(create_project "$ROOT_ID" 'Root repository' root-repo public "$TMP/root-repo.json")" == 201 ]] || fail "root repo"
ROOT_PROJECT_ID="$(json_number id < "$TMP/root-repo.json")"
[[ "$(create_project "$AGENTS_ID" 'Agents repository' agents-repo public "$TMP/agents-repo.json")" == 201 ]] || fail "agents repo"
[[ "$(create_project "$ADAPTERS_ID" 'Adapters repository' adapters-repo public "$TMP/adapters-repo.json")" == 201 ]] || fail "adapters repo"
ADAPTERS_PROJECT_ID="$(json_number id < "$TMP/adapters-repo.json")"
[[ "$(create_project "$SIBLING_ID" 'Sibling repository' sibling-repo public "$TMP/sibling-repo.json")" == 201 ]] || fail "sibling repo"
[[ "$(create_project "$PRIVATE_ID" 'Private repository' private-repo private "$TMP/private-repo.json")" == 201 ]] || fail "private repo"
pass "multi-level and sibling hierarchy with real Gitaly projects"

step real-git-repository
ctl pat create --user owner --name stage3b --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$TMP/owner.pat.json"
chmod 600 "$TMP/owner.pat.json"
OWNER_PAT="$(json_string token < "$TMP/owner.pat.json")"
printf '%s\n' "$OWNER_PAT" >> "$PATTERNS"
cat > "$TMP/askpass" <<'ASKPASS'
#!/usr/bin/env bash
case "$1" in
  *Username*) printf '%s\n' owner ;;
  *Password*) printf '%s\n' "${FORTERIA_TEST_PAT:?}" ;;
  *) exit 1 ;;
esac
ASKPASS
chmod 700 "$TMP/askpass"
export GIT_TERMINAL_PROMPT=0 GIT_ASKPASS="$TMP/askpass" FORTERIA_TEST_PAT="$OWNER_PAT"
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0=
git clone "$BASE/epd/agents/adapters/adapters-repo.git" "$TMP/repository" > "$TMP/clone.log" 2>&1
git -C "$TMP/repository" config user.name Stage3B
git -C "$TMP/repository" config user.email stage3b@example.invalid
git -C "$TMP/repository" checkout -B main
printf '# Adapters repository\n' > "$TMP/repository/README.md"
git -C "$TMP/repository" add . && git -C "$TMP/repository" commit -m 'Initial Stage 3B commit' > "$TMP/commit-main.log"
git -C "$TMP/repository" push -u origin main > "$TMP/push-main.log" 2>&1
git -C "$TMP/repository" checkout -B feature/nested
mkdir -p "$TMP/repository/docs/nested" "$TMP/repository/unicode"
printf 'Stage 3B nested file\n' > "$TMP/repository/docs/nested/file.txt"
printf 'Unicode и пробелы 100%% # ?\n' > "$TMP/repository/unicode/файл # 100%.txt"
git -C "$TMP/repository" add . && git -C "$TMP/repository" commit -m 'Add nested and Unicode paths' > "$TMP/commit-feature.log"
git -C "$TMP/repository" push -u origin feature/nested > "$TMP/push-feature.log" 2>&1
unset FORTERIA_TEST_PAT
pass "real Git clone and push including slash branch and Unicode paths"

step api-contract-security-pagination
[[ "$(call owner GET /api/v4/groups/epd%2Fagents '' "$TMP/group-by-path.json")" == 200 ]] || fail "group path API"
python -c 'import json,sys; g=json.load(sys.stdin); assert [a["name"] for a in g["ancestors"]] == ["EPD"]; assert g["can_create_project"] and g["can_create_subgroup"]; assert g["web_url"] == "/groups/epd/agents"' < "$TMP/group-by-path.json"
[[ "$(call outsider GET "/api/v4/groups/$ROOT_ID/children?search=private&per_page=100" '' "$TMP/private-search.json")" == 200 ]] || fail "private search"
python -c 'import json,sys; assert json.load(sys.stdin) == []' < "$TMP/private-search.json"
[[ "$(call outsider GET "/api/v4/groups/$ADAPTERS_ID/children?per_page=100" '' "$TMP/adapters-children.json")" == 200 ]] || fail "adapters children"
python -c 'import json,sys; rows=json.load(sys.stdin); assert [r["name"] for r in rows] == ["Adapters repository"]; assert all(r["kind"] == "project" for r in rows)' < "$TMP/adapters-children.json"
[[ "$(call outsider GET "/api/v4/groups/$ROOT_ID/children?search=Adapters%20repository&per_page=20" '' "$TMP/search-tree.json")" == 200 ]] || fail "search tree"
python -c 'import json,sys; rows=json.load(sys.stdin); matches=[r for r in rows if r["is_match"]]; assert len(matches)==1 and matches[0]["name"]=="Adapters repository"; ancestors={r["name"] for r in rows if not r["is_match"]}; assert ancestors=={"Agents","Adapters"}; assert not any("Private" in r["name"] for r in rows)' < "$TMP/search-tree.json"
for page in 1 2 3; do
  [[ "$(call outsider GET "/api/v4/groups/$PAGING_ID/children?sort=name_asc&per_page=10&page=$page" '' "$TMP/paging-$page.json")" == 200 ]] || fail "paging $page"
done
python -c 'import json; rows=sum([json.load(open(f"'$TMP'/paging-{p}.json")) for p in (1,2,3)], []); ids=[r["id"] for r in rows]; names=[r["name"] for r in rows]; assert len(ids)==len(set(ids))==21; assert names==sorted(names, key=str.lower); assert names[0]=="Page 00" and names[-1]=="Page 20"'
[[ "$(call outsider GET "/api/v4/groups/$PAGING_ID/children?sort=name_desc&per_page=1" '' "$TMP/sort-desc.json")" == 200 ]] || fail "sort desc"
python -c 'import json,sys; assert json.load(sys.stdin)[0]["name"] == "Page 20"' < "$TMP/sort-desc.json"
[[ "$(call reporter POST /api/v4/projects '{"namespace_id":'$ROOT_ID',"name":"Denied","path":"denied","visibility":"private"}' "$TMP/denied.json")" == 403 ]] || fail "reporter create denial"
[[ "$(call developer POST /api/v4/projects '{"namespace_id":'$ROOT_ID',"name":"Developer repository","path":"developer-repo","visibility":"private"}' "$TMP/developer-repo.json")" == 201 ]] || fail "developer create"
[[ "$(pat_call "$OWNER_PAT" "/api/v4/groups/$ROOT_ID/children" "$TMP/pat-general.json")" == 403 ]] || fail "repository PAT general access"
[[ "$(call owner DELETE /api/v4/groups/$ROOT_ID/members/$OWNER_ID '' "$TMP/last-owner.json")" == 409 ]] || fail "last owner protection"
[[ "$(call owner GET /api/v4/projects/$ADAPTERS_PROJECT_ID '' "$TMP/trusted-url.json")" == 200 ]] || fail "project URL"
python -c 'import json,sys; p=json.load(sys.stdin); assert p["http_url_to_repo"] == "'$BASE'/epd/agents/adapters/adapters-repo.git"' < "$TMP/trusted-url.json"
status="$(curl --disable --silent --output "$TMP/host-header.json" --write-out '%{http_code}' -H 'Host: attacker.invalid' "$BASE/api/v4/projects/$ADAPTERS_PROJECT_ID")"
[[ "$status" == 200 ]] || fail "host header read"
python -c 'import json,sys; assert json.load(sys.stdin)["http_url_to_repo"] == "'$BASE'/epd/agents/adapters/adapters-repo.git"' < "$TMP/host-header.json"
[[ "$(call outsider GET "/api/v4/projects/$ADAPTERS_PROJECT_ID/repository/tree?ref=refs/review-hidden/secret" '' "$TMP/arbitrary-ref.json")" == 404 ]] || fail "arbitrary ref rejection"
pass "path DTO, privacy, sorting, pagination, role/PAT denial, last Owner and negative controls"

step browser-acceptance
python -c 'import json,sys; json.dump({"root_id":'$ROOT_ID',"agents_id":'$AGENTS_ID',"root_path":"epd","agents_path":"epd/agents","adapters_path":"epd/agents/adapters","sibling_path":"epd/agents/sibling","private_path":"epd/agents/private-sub","paging_path":"epd/paging","project_path":"epd/root-repo","adapters_project_path":"epd/agents/adapters/adapters-repo","owner":"owner","developer":"developer","reporter":"reporter","disabled_url":"'$DISABLED_BASE'"}, open(sys.argv[1], "w"))' "$TMP/stage3b-fixture.json"
chmod 600 "$TMP/stage3b-fixture.json"
set -o pipefail
FORTERIA_BASE_URL="$BASE" FORTERIA_TARGET_ROLE=general \
  FORTERIA_TARGET_RUN_ID="$RUN_ID" FORTERIA_TARGET_CONTAINER="$NAME" \
  FORTERIA_TARGET_CONTAINER_ID="$(docker inspect "$NAME" --format '{{.Id}}')" \
  FORTERIA_STAGE3B_FIXTURE="$TMP/stage3b-fixture.json" \
  FORTERIA_STAGE3B_EVIDENCE="$EVIDENCE_NATIVE" STAGE3B_PASSWORD="$TEST_PASSWORD" \
  npm --prefix "$ROOT_NATIVE/web" run test:browser:stage3b 2>&1 | tee "$EVIDENCE/playwright.log"
grep -Eq '(^|[[:space:]])4 passed([[:space:]]|$)' "$EVIDENCE/playwright.log" || fail "Stage 3B browser suite did not report 4 passed"
printf 'STAGE3B_RESULT=PASS\nRUN_ID=%s\nIMAGE=%s\nREVISION=%s\nCONTAINER=%s\nDISABLED_CONTAINER=%s\nEVIDENCE=%s\n' \
  "$RUN_ID" "$IMAGE" "$ACTUAL_REVISION" "$NAME" "$DISABLED_NAME" "$EVIDENCE" | tee "$EVIDENCE/result.txt"
pass "production browser acceptance and screenshots"
