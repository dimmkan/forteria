#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
export DOCKER_CONTEXT=desktop-linux
IMAGE="${FORTERIA_IMAGE:-forteria:0.4.2}"
EXPECTED_REVISION="${FORTERIA_EXPECTED_REVISION:-$(git -C "$ROOT_NATIVE" rev-parse HEAD)}"
if [[ -z "${FORTERIA_STAGE3B_LOCALE:-}" ]]; then
  PARENT_RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
  PARENT_EVIDENCE="$ROOT/.cache/stage3b-e2e-$PARENT_RUN_ID"
  mkdir -p "$PARENT_EVIDENCE"
  chmod 700 "$PARENT_EVIDENCE"
  PARENT_IMAGE_ID="$(docker image inspect "$IMAGE" --format '{{.Id}}')"
  PARENT_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
  [[ "$PARENT_REVISION" == "$EXPECTED_REVISION" ]] || {
    printf 'FAIL: image revision %s != %s\n' "$PARENT_REVISION" "$EXPECTED_REVISION" >&2
    exit 1
  }
  LOCALE_ORDER="${FORTERIA_STAGE3B_LOCALES:-ru en}"
  read -r -a LOCALES <<< "${LOCALE_ORDER//,/ }"
  [[ "${#LOCALES[@]}" -gt 0 ]] || LOCALES=(ru en)
  : > "$PARENT_EVIDENCE/locale-results.txt"
  index=0
  for LOCALE in "${LOCALES[@]}"; do
    [[ "$LOCALE" == ru || "$LOCALE" == en ]] || {
      printf 'FAIL: unsupported Stage 3B locale %s\n' "$LOCALE" >&2
      exit 1
    }
    index=$((index + 1))
    CHILD_RUN_ID="$PARENT_RUN_ID-$LOCALE-$index"
    CHILD_EVIDENCE="$ROOT/.cache/stage3b-e2e-$CHILD_RUN_ID"
    printf 'STAGE3B_LOCALE_START locale=%s run_id=%s image_id=%s\n' \
      "$LOCALE" "$CHILD_RUN_ID" "$PARENT_IMAGE_ID" | tee -a "$PARENT_EVIDENCE/locale-results.txt"
    if ! FORTERIA_STAGE3B_LOCALE="$LOCALE" FORTERIA_E2E_RUN_ID="$CHILD_RUN_ID" \
      FORTERIA_EXPECTED_REVISION="$EXPECTED_REVISION" FORTERIA_STAGE3B_EVIDENCE="$CHILD_EVIDENCE" \
      FORTERIA_IMAGE="$IMAGE" bash "$ROOT_NATIVE/scripts/stage3b-e2e.sh" 2>&1 | \
      tee "$PARENT_EVIDENCE/child-$LOCALE-$index.log"; then
      printf 'STAGE3B_RESULT=FAIL\nLOCALE=%s\nRUN_ID=%s\nEVIDENCE=%s\n' \
        "$LOCALE" "$CHILD_RUN_ID" "$CHILD_EVIDENCE" | tee -a "$PARENT_EVIDENCE/locale-results.txt"
      exit 1
    fi
    CHILD_IMAGE_ID="$(docker image inspect "$IMAGE" --format '{{.Id}}')"
    [[ "$CHILD_IMAGE_ID" == "$PARENT_IMAGE_ID" ]] || {
      printf 'FAIL: candidate image changed during Stage 3B\n' >&2
      exit 1
    }
    printf 'STAGE3B_LOCALE_PASS locale=%s run_id=%s passed=5 image_id=%s\n' \
      "$LOCALE" "$CHILD_RUN_ID" "$CHILD_IMAGE_ID" | tee -a "$PARENT_EVIDENCE/locale-results.txt"
  done
  printf 'STAGE3B_RESULT=PASS\nRUN_ID=%s\nLOCALES=%s\nIMAGE=%s\nIMAGE_ID=%s\nOCI_REVISION=%s\nEVIDENCE=%s\n' \
    "$PARENT_RUN_ID" "${LOCALES[*]}" "$IMAGE" "$PARENT_IMAGE_ID" "$PARENT_REVISION" "$PARENT_EVIDENCE" | \
    tee "$PARENT_EVIDENCE/result.txt"
  exit 0
fi
LOCALE="$FORTERIA_STAGE3B_LOCALE"
PORT="${FORTERIA_PORT:-18094}"
DISABLED_PORT="${FORTERIA_DISABLED_PORT:-18095}"
RUN_ID="${FORTERIA_E2E_RUN_ID:?set FORTERIA_E2E_RUN_ID for the isolated locale run}"
NAME="${FORTERIA_CONTAINER:-forteria-stage3b-$RUN_ID}"
DISABLED_NAME="forteria-stage3b-disabled-$RUN_ID"
CONFIG_VOLUME="forteria-stage3b-config-$RUN_ID"
DATA_VOLUME="forteria-stage3b-data-$RUN_ID"
DISABLED_CONFIG_VOLUME="forteria-stage3b-disabled-config-$RUN_ID"
DISABLED_DATA_VOLUME="forteria-stage3b-disabled-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
DISABLED_BASE="http://127.0.0.1:$DISABLED_PORT"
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
psql() { docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U postgres -d forteria -v ON_ERROR_STOP=1 "$@"; }

command -v docker >/dev/null 2>&1 || fail "docker CLI not found"
docker version > "$EVIDENCE/docker-version.txt" 2>&1
{
  printf 'RUN_ID=%s\nCLI=%s\nCONTEXT=%s\nDAEMON_STATUS=%s\n' \
    "$RUN_ID" "$(command -v docker)" "$(docker context show)" \
    "$(docker info --format '{{.ServerVersion}}')"
} > "$EVIDENCE/docker-environment.txt"
ACTUAL_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
IMAGE_ID="$(docker image inspect "$IMAGE" --format '{{.Id}}')"
[[ "$ACTUAL_REVISION" == "$EXPECTED_REVISION" ]] || fail "image revision $ACTUAL_REVISION != $EXPECTED_REVISION"
printf 'IMAGE=%s\nIMAGE_ID=%s\nOCI_REVISION=%s\nRUN_ID=%s\nLOCALE=%s\n' \
  "$IMAGE" "$IMAGE_ID" "$ACTUAL_REVISION" "$RUN_ID" "$LOCALE" > "$EVIDENCE/candidate.txt"

step fresh-production-containers
for container in "$NAME" "$DISABLED_NAME"; do
  if docker container inspect "$container" > /dev/null 2>&1; then fail "owned container name already exists: $container"; fi
done
for volume in "$CONFIG_VOLUME" "$DATA_VOLUME" "$DISABLED_CONFIG_VOLUME" "$DISABLED_DATA_VOLUME"; do
  if docker volume inspect "$volume" > /dev/null 2>&1; then fail "owned volume already exists: $volume"; fi
  docker volume create --label "dev.forteria.test.run-id=$RUN_ID" \
    --label "dev.forteria.test.locale=$LOCALE" "$volume" > /dev/null
done
docker run -d --name "$NAME" --label "dev.forteria.test.run-id=$RUN_ID" \
  --label "dev.forteria.test.locale=$LOCALE" --label 'dev.forteria.test.target-role=general' \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_SIGNUP_ENABLED=true --env FORTERIA_EXTERNAL_URL="$BASE" \
  --stop-timeout 45 "$IMAGE" > "$EVIDENCE/container-id"
docker run -d --name "$DISABLED_NAME" --label "dev.forteria.test.run-id=$RUN_ID" \
  --label "dev.forteria.test.locale=$LOCALE" --label 'dev.forteria.test.target-role=general' \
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
for user in owner developer reporter outsider nestedguest nestedowner projectguest siblingowner inherited; do register "$user"; done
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
[[ "$(create_group "$ROOT_ID" 'Secret Parent' secret-parent private "$TMP/secret-parent.json")" == 201 ]] || fail "secret parent"
SECRET_PARENT_ID="$(json_number id < "$TMP/secret-parent.json")"
[[ "$(create_group "$SECRET_PARENT_ID" 'Secret Child' secret-child private "$TMP/secret-child.json")" == 201 ]] || fail "secret child"
SECRET_CHILD_ID="$(json_number id < "$TMP/secret-child.json")"
[[ "$(create_group "$ROOT_ID" Paging paging public "$TMP/paging.json")" == 201 ]] || fail "paging"
PAGING_ID="$(json_number id < "$TMP/paging.json")"
for index in $(seq -w 0 20); do
  [[ "$(create_group "$PAGING_ID" "Page $index" "page-$index" public "$TMP/page-$index.json")" == 201 ]] || fail "page $index"
done
for role_user in developer:30 reporter:20 inherited:40; do
  user="${role_user%%:*}"; role="${role_user##*:}"
  [[ "$(call owner POST /api/v4/groups/$ROOT_ID/members '{"username":"'$user'","access_level":'$role'}' "$TMP/member-$user.json")" == 201 ]] || fail "member $user"
done
for role_user in nestedguest:10 nestedowner:50; do
  user="${role_user%%:*}"; role="${role_user##*:}"
  [[ "$(call owner POST /api/v4/groups/$SECRET_CHILD_ID/members '{"username":"'$user'","access_level":'$role'}' "$TMP/member-$user.json")" == 201 ]] || fail "member $user"
done
[[ "$(call owner POST /api/v4/groups/$SIBLING_ID/members '{"username":"siblingowner","access_level":50}' "$TMP/member-siblingowner.json")" == 201 ]] || fail "member siblingowner"
create_project() {
  local namespace="$1" name="$2" path="$3" visibility="$4" output="$5" body
  printf -v body '{"namespace_id":%s,"name":"%s","path":"%s","visibility":"%s"}' \
    "$namespace" "$name" "$path" "$visibility"
  call owner POST /api/v4/projects "$body" "$output"
}
[[ "$(create_project "$ROOT_ID" 'Root repository' root-repo public "$TMP/root-repo.json")" == 201 ]] || fail "root repo"
ROOT_PROJECT_ID="$(json_number id < "$TMP/root-repo.json")"
[[ "$(create_project "$AGENTS_ID" 'Agents repository' agents-repo public "$TMP/agents-repo.json")" == 201 ]] || fail "agents repo"
AGENTS_PROJECT_ID="$(json_number id < "$TMP/agents-repo.json")"
[[ "$(create_project "$ADAPTERS_ID" 'Adapters repository' adapters-repo public "$TMP/adapters-repo.json")" == 201 ]] || fail "adapters repo"
ADAPTERS_PROJECT_ID="$(json_number id < "$TMP/adapters-repo.json")"
[[ "$(create_project "$SIBLING_ID" 'Sibling repository' sibling-repo public "$TMP/sibling-repo.json")" == 201 ]] || fail "sibling repo"
[[ "$(create_project "$PRIVATE_ID" 'Private repository' private-repo private "$TMP/private-repo.json")" == 201 ]] || fail "private repo"
[[ "$(create_project "$SECRET_CHILD_ID" 'Secret repository' secret-repo private "$TMP/secret-repo.json")" == 201 ]] || fail "secret repo"
SECRET_PROJECT_ID="$(json_number id < "$TMP/secret-repo.json")"
[[ "$(call owner POST /api/v4/projects/$SECRET_PROJECT_ID/members '{"username":"projectguest","access_level":10}' "$TMP/member-projectguest.json")" == 201 ]] || fail "direct project member"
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

step partial-namespace-authorization
[[ "$(call nestedguest GET /api/v4/groups/$SECRET_PARENT_ID '' "$TMP/nested-parent-denied.json")" == 404 ]] || fail "nested Guest parent must be hidden"
[[ "$(call nestedguest GET /api/v4/groups/$SECRET_CHILD_ID '' "$TMP/nested-child.json")" == 200 ]] || fail "nested Guest child read"
[[ "$(call nestedowner GET /api/v4/groups/$SECRET_PARENT_ID '' "$TMP/nestedowner-parent-denied.json")" == 404 ]] || fail "direct child Owner must not inherit upwards"
[[ "$(call nestedowner GET /api/v4/groups/$SECRET_CHILD_ID '' "$TMP/nestedowner-child.json")" == 200 ]] || fail "nested Owner child read"
[[ "$(call owner GET /api/v4/groups/$SECRET_CHILD_ID '' "$TMP/owner-secret-child.json")" == 200 ]] || fail "fully authorized child read"
[[ "$(call inherited GET /api/v4/groups/$SECRET_CHILD_ID '' "$TMP/inherited-secret-child.json")" == 200 ]] || fail "inherited Maintainer child read"
[[ "$(call projectguest GET /api/v4/projects/$SECRET_PROJECT_ID '' "$TMP/projectguest-secret.json")" == 200 ]] || fail "direct project read"
[[ "$(call projectguest GET '/api/v4/projects?per_page=100' '' "$TMP/projectguest-projects.json")" == 200 ]] || fail "direct project list"
[[ "$(call nestedguest GET /api/v4/groups '' "$TMP/nestedguest-groups.json")" == 200 ]] || fail "nested Guest group list"
[[ "$(call nestedowner GET /api/v4/namespaces '' "$TMP/nestedowner-namespaces.json")" == 200 ]] || fail "nested Owner namespaces"
call_get_headers() {
  local user="$1" url="$2" output="$3" headers="$4"
  local args=(--disable --silent --show-error -D "$headers" --output "$output" --write-out '%{http_code}')
  if [[ "$user" != anonymous ]]; then args+=(-b "$TMP/$user.cookies"); fi
  curl "${args[@]}" "$BASE$url"
}
[[ "$(call_get_headers projectguest "/api/v4/groups/$ROOT_ID/children?search=Secret%20repository&per_page=100" "$TMP/projectguest-search.json" "$TMP/projectguest-search.headers")" == 200 ]] || fail "project member descendant search"
for actor in anonymous outsider siblingowner; do
  [[ "$(call_get_headers "$actor" "/api/v4/groups/$ROOT_ID/children?search=Secret%20repository&per_page=100" "$TMP/$actor-secret-search.json" "$TMP/$actor-secret-search.headers")" == 200 ]] || fail "$actor secret search"
done
[[ "$(call outsider GET "/api/v4/groups/$AGENTS_ID/children?per_page=100" '' "$TMP/readable-parent-children.json")" == 200 ]] || fail "readable parent IDs"
[[ "$(call nestedguest GET /api/v4/groups/epd%2Fsecret-parent '' "$TMP/encoded-secret-parent.json")" == 404 ]] || fail "encoded private parent"
[[ "$(call nestedguest GET /api/v4/groups/epd%252Fsecret-parent '' "$TMP/double-encoded-secret-parent.json")" == 404 ]] || fail "double encoded private parent"
[[ "$(call nestedguest GET /api/v4/groups/epd%2Fsecret-parent%2Fsecret-child '' "$TMP/encoded-secret-child.json")" == 200 ]] || fail "encoded accessible child"
python - "$TMP" "$EVIDENCE_NATIVE" "$ROOT_ID" "$SECRET_PARENT_ID" "$SECRET_CHILD_ID" "$SECRET_PROJECT_ID" "$AGENTS_ID" "$ADAPTERS_ID" "$AGENTS_PROJECT_ID" "$SIBLING_ID" <<'PY'
import json
from pathlib import Path
import sys

tmp = Path(sys.argv[1])
evidence = Path(sys.argv[2])
root_id, parent_id, child_id, project_id, agents_id, adapters_id, agents_project_id, sibling_id = map(int, sys.argv[3:])
load = lambda name: json.loads((tmp / name).read_text())
checks = []
def check(name, condition):
    checks.append({"name": name, "pass": bool(condition)})

nested = load("nested-child.json")
check("nested Guest keeps only public root ancestor", [a["id"] for a in nested["ancestors"]] == [root_id])
check("nested Guest parent_id is null", nested.get("parent_id") is None)
check("nested Guest truncation is explicit", nested["ancestors_truncated"] is True)
check("nested Guest canonical full_path is preserved", nested["full_path"] == "epd/secret-parent/secret-child")
nestedowner = load("nestedowner-child.json")
check("nested Owner sees only independently readable ancestors", [a["id"] for a in nestedowner["ancestors"]] == [root_id])
check("nested Owner unauthorized parent_id is null", nestedowner.get("parent_id") is None)
check("nested Owner truncation is explicit", nestedowner.get("ancestors_truncated", False) is True)
owner = load("owner-secret-child.json")
check("Owner sees every ancestor", [a["id"] for a in owner["ancestors"]] == [root_id, parent_id])
check("Owner keeps readable parent_id", owner.get("parent_id") == parent_id)
check("Owner has no truncation", owner.get("ancestors_truncated", False) is False)
inherited = load("inherited-secret-child.json")
check("inherited Maintainer role is preserved", inherited["access_level"] == 40)
check("inherited Maintainer can create project", inherited["can_create_project"] is True)
check("inherited Maintainer cannot create subgroup", inherited["can_create_subgroup"] is False)
check("inherited Maintainer cannot leave as direct member", inherited["can_leave_group"] is False)
check("inherited Maintainer sees every ancestor", [a["id"] for a in inherited["ancestors"]] == [root_id, parent_id])
project = load("projectguest-secret.json")
check("project-only Guest sees only public root", [a["id"] for a in project["namespace_ancestors"]] == [root_id])
check("project-only Guest truncation is explicit", project["namespace_ancestors_truncated"] is True)
check("project canonical path is preserved", project["path_with_namespace"] == "epd/secret-parent/secret-child/secret-repo")
check("project readable root ID is preserved", project.get("root_namespace_id") == root_id)
projects = load("projectguest-projects.json")
listed = [p for p in projects if p["id"] == project_id]
check("project list retains accessible project", len(listed) == 1)
check("project list filters namespace ancestors", bool(listed) and [a["id"] for a in listed[0]["namespace_ancestors"]] == [root_id])
check("project list has no unauthorized ancestor IDs", all(a["id"] not in (parent_id, child_id) for p in projects for a in p.get("namespace_ancestors", [])))
check("project list omits unauthorized root IDs", all(p.get("root_namespace_id") not in (parent_id, child_id) for p in projects))
groups = load("nestedguest-groups.json")
child_rows = [g for g in groups if g["id"] == child_id]
check("group list retains direct child membership", len(child_rows) == 1)
check("group list hides unauthorized parent_id", bool(child_rows) and child_rows[0].get("parent_id") is None)
check("group list omits unauthorized parent row", all(g["id"] != parent_id for g in groups))
search = load("projectguest-search.json")
matches = [row for row in search if row["is_match"]]
headers = (tmp / "projectguest-search.headers").read_text().lower()
check("descendant search has one bounded match and count", len(matches) == 1 and matches[0]["id"] == project_id and "x-total: 1" in headers and "x-next-page:" not in headers)
check("descendant match parent_id is null", len(matches) == 1 and matches[0].get("parent_id") is None)
check("descendant search omits private group nodes", all(not (row["kind"] == "group" and row["id"] in (parent_id, child_id)) for row in search))
check("descendant search hides every unauthorized parent_id", all(row.get("parent_id") not in (parent_id, child_id) for row in search))
for actor in ("anonymous", "outsider", "siblingowner"):
    rows = load(f"{actor}-secret-search.json")
    actor_headers = (tmp / f"{actor}-secret-search.headers").read_text().lower()
    check(f"{actor} search and counts hide private nodes", rows == [] and "x-total: 0" in actor_headers and "x-next-page:" not in actor_headers)
children = load("readable-parent-children.json")
check("accessible children preserve readable parent IDs", all(row.get("parent_id") == agents_id for row in children))
check("accessible direct children are unchanged", {row["id"] for row in children} == {adapters_id, agents_project_id, sibling_id})
namespaces = load("nestedowner-namespaces.json")
selected = [n for n in namespaces if n["id"] == child_id]
check("New project namespace remains selectable", len(selected) == 1)
check("New project namespace filters unauthorized ancestors", bool(selected) and [a["id"] for a in selected[0]["namespace_ancestors"]] == [root_id, child_id])
check("New project namespace marks the hidden parent", bool(selected) and selected[0]["namespace_ancestors_truncated"] is True)
summary = {"passed": sum(c["pass"] for c in checks), "failed": sum(not c["pass"] for c in checks), "results": checks}
(evidence / "partial-namespace-api.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n")
print(f"PARTIAL_NAMESPACE_API={summary['passed']}/{len(checks)}")
if summary["failed"] or len(checks) != 38:
    raise SystemExit(json.dumps(summary, ensure_ascii=False))
PY
cp "$TMP/nested-child.json" "$TMP/projectguest-secret.json" "$TMP/projectguest-search.json" "$EVIDENCE/"
pass "38/38 partial namespace API controls plus encoded paths and last Owner protection"

step bounded-metadata-queries
QUERY_STARTED="$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)"
docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U postgres -d forteria -v ON_ERROR_STOP=1 \
  -c "ALTER SYSTEM SET log_min_duration_statement = 0" -c "SELECT pg_reload_conf();" > "$TMP/query-logging-on.log"
sleep 1
[[ "$(call nestedguest GET /api/v4/groups/$SECRET_CHILD_ID '' "$TMP/query-group.json")" == 200 ]] || fail "query count group detail"
[[ "$(call projectguest GET "/api/v4/groups/$ROOT_ID/children?search=Secret%20repository&per_page=100" '' "$TMP/query-search.json")" == 200 ]] || fail "query count descendant search"
[[ "$(call projectguest GET /api/v4/projects/$SECRET_PROJECT_ID '' "$TMP/query-project.json")" == 200 ]] || fail "query count project detail"
[[ "$(call projectguest GET '/api/v4/projects?per_page=100' '' "$TMP/query-projects.json")" == 200 ]] || fail "query count project list"
docker logs --since "$QUERY_STARTED" "$NAME" > "$EVIDENCE/metadata-queries.log" 2>&1
docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U postgres -d forteria -v ON_ERROR_STOP=1 \
  -c "ALTER SYSTEM RESET log_min_duration_statement" -c "SELECT pg_reload_conf();" > "$TMP/query-logging-off.log"
python - "$EVIDENCE_NATIVE/metadata-queries.log" "$EVIDENCE_NATIVE/metadata-query-count.json" <<'PY'
import json
from pathlib import Path
import re
import sys

text = Path(sys.argv[1]).read_text()
executed = []
statement = None
for line in text.splitlines():
    if re.match(r"^\d{4}-\d{2}-\d{2} ", line):
        if statement is not None:
            executed.append("\n".join(statement))
        statement = [line] if " LOG:" in line and " execute " in line else None
    elif statement is not None:
        statement.append(line)
if statement is not None:
    executed.append("\n".join(statement))
counts = {
    "requests": 4,
    "readable_group_metadata_queries": sum("readable-group-metadata" in item for item in executed),
    "namespace_ancestor_queries": sum("namespace-ancestors" in item for item in executed),
    "effective_project_role_batch_queries": sum("effective-project-roles" in item for item in executed),
}
counts["pass"] = counts["readable_group_metadata_queries"] == 4 and counts["namespace_ancestor_queries"] == 2 and counts["effective_project_role_batch_queries"] == 1
Path(sys.argv[2]).write_text(json.dumps(counts, indent=2) + "\n")
print(json.dumps(counts, sort_keys=True))
if not counts["pass"]:
    raise SystemExit(1)
PY
pass "one batched metadata permission query per response without ancestor/row N+1"

step browser-acceptance
python - "$TMP/stage3b-fixture.json" "$ROOT_ID" "$AGENTS_ID" "$ADAPTERS_ID" "$SECRET_PARENT_ID" "$SECRET_CHILD_ID" "$SECRET_PROJECT_ID" "$DISABLED_BASE" <<'PY'
import json
import sys
root_id, agents_id, adapters_id, parent_id, child_id, project_id = map(int, sys.argv[2:8])
json.dump({
    "root_id": root_id,
    "agents_id": agents_id,
    "adapters_id": adapters_id,
    "secret_parent_id": parent_id,
    "secret_child_id": child_id,
    "secret_project_id": project_id,
    "root_path": "epd",
    "agents_path": "epd/agents",
    "adapters_path": "epd/agents/adapters",
    "sibling_path": "epd/agents/sibling",
    "private_path": "epd/agents/private-sub",
    "secret_parent_path": "epd/secret-parent",
    "secret_child_path": "epd/secret-parent/secret-child",
    "secret_project_path": "epd/secret-parent/secret-child/secret-repo",
    "paging_path": "epd/paging",
    "project_path": "epd/root-repo",
    "adapters_project_path": "epd/agents/adapters/adapters-repo",
    "owner": "owner",
    "developer": "developer",
    "reporter": "reporter",
    "nestedguest": "nestedguest",
    "nestedowner": "nestedowner",
    "projectguest": "projectguest",
    "disabled_url": sys.argv[8],
}, open(sys.argv[1], "w"))
PY
chmod 600 "$TMP/stage3b-fixture.json"
db_isolation() {
  local phase="$1"
  psql -At -c "SELECT COALESCE(json_agg(fixture), '[]'::json) FROM (
    SELECT 'group' AS kind, n.id, n.full_path AS path FROM namespaces n
      WHERE n.full_path ~ '(^|/)(created-(root|subgroup|agents)|partial-nested-repository)-(ru|en)(-|$)'
    UNION ALL
    SELECT 'project' AS kind, p.id, n.full_path || '/' || p.path AS path
      FROM projects p JOIN namespaces n ON n.id = p.namespace_id
      JOIN repositories r ON r.project_id = p.id AND r.state <> 'deleted'
      WHERE (n.full_path || '/' || p.path) ~ '(^|/)(created-(root|subgroup|agents)|partial-nested-repository)-(ru|en)(-|$)'
  ) AS fixture;" > "$TMP/db-isolation-$phase.json"
  python - "$TMP/db-isolation-$phase.json" "$EVIDENCE_NATIVE/db-isolation-$phase-$LOCALE.json" \
    "$phase" "$LOCALE" "$RUN_ID" <<'PY'
import json
from pathlib import Path
import re
import sys

rows = json.loads(Path(sys.argv[1]).read_text())
phase, locale, run_id = sys.argv[3:6]
pattern = re.compile(r"(?:^|/)(?:created-(?:root|subgroup|agents)|partial-nested-repository)-(ru|en)(?:-|$)", re.I)
current = [row for row in rows if (match := pattern.search(row["path"])) and match.group(1).lower() == locale]
other = [row for row in rows if row not in current]
result = {
    "source": "postgresql",
    "phase": phase,
    "locale": locale,
    "run_id": run_id,
    "current_locale": current,
    "other_locale": other,
    "active_fixtures": rows,
    "pass": not rows,
}
Path(sys.argv[2]).write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n")
print(f"DB_ISOLATION phase={phase} locale={locale} current={len(current)} other={len(other)}")
if rows:
    raise SystemExit(json.dumps(result, ensure_ascii=False))
PY
}

step browser-isolation-preflight
db_isolation before
set -o pipefail
FORTERIA_BASE_URL="$BASE" FORTERIA_LOCALE="$LOCALE" FORTERIA_TARGET_ROLE=general \
  FORTERIA_TARGET_RUN_ID="$RUN_ID" FORTERIA_TARGET_CONTAINER="$NAME" \
  FORTERIA_TARGET_CONTAINER_ID="$(docker inspect "$NAME" --format '{{.Id}}')" \
  FORTERIA_STAGE3B_FIXTURE="$TMP/stage3b-fixture.json" \
  FORTERIA_STAGE3B_REGISTRY="$TMP/stage3b-registry.json" \
  FORTERIA_STAGE3B_EVIDENCE="$EVIDENCE_NATIVE" STAGE3B_PASSWORD="$TEST_PASSWORD" \
  npm --prefix "$ROOT_NATIVE/web" run test:browser:stage3b 2>&1 | tee "$EVIDENCE/playwright-$LOCALE.log"
grep -Eq '(^|[[:space:]])5 passed([[:space:]]|$)' "$EVIDENCE/playwright-$LOCALE.log" || fail "Stage 3B $LOCALE browser suite did not report 5 passed"
step browser-cleanup-read-back
db_isolation after
pass "production browser acceptance, ID-based cleanup and DB/API isolation in $LOCALE"

step disposable-resource-cleanup
docker rm -f "$NAME" "$DISABLED_NAME" > "$EVIDENCE/cleanup-containers.txt"
docker volume rm "$CONFIG_VOLUME" "$DATA_VOLUME" "$DISABLED_CONFIG_VOLUME" "$DISABLED_DATA_VOLUME" > "$EVIDENCE/cleanup-volumes.txt"
for container in "$NAME" "$DISABLED_NAME"; do
  if docker container inspect "$container" > /dev/null 2>&1; then fail "owned container remains: $container"; fi
done
for volume in "$CONFIG_VOLUME" "$DATA_VOLUME" "$DISABLED_CONFIG_VOLUME" "$DISABLED_DATA_VOLUME"; do
  if docker volume inspect "$volume" > /dev/null 2>&1; then fail "owned volume remains: $volume"; fi
done
printf 'CLEANUP_STATUS=PASS\nCONTAINERS=%s,%s\nVOLUMES=%s,%s,%s,%s\n' \
  "$NAME" "$DISABLED_NAME" "$CONFIG_VOLUME" "$DATA_VOLUME" "$DISABLED_CONFIG_VOLUME" "$DISABLED_DATA_VOLUME" > "$EVIDENCE/cleanup.txt"
printf 'STAGE3B_RESULT=PASS\nLOCALE=%s\nPASSED=5\nRUN_ID=%s\nIMAGE=%s\nIMAGE_ID=%s\nOCI_REVISION=%s\nEVIDENCE=%s\nCLEANUP=PASS\n' \
  "$LOCALE" "$RUN_ID" "$IMAGE" "$IMAGE_ID" "$ACTUAL_REVISION" "$EVIDENCE" | tee "$EVIDENCE/result.txt"
pass "owned disposable containers and volumes removed for $LOCALE"
