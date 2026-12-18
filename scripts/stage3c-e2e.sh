#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
IMAGE="${FORTERIA_IMAGE:-forteria:0.4.2}"
PORT="${FORTERIA_PORT:-18110}"
RUN_ID="${FORTERIA_E2E_RUN_ID:?set FORTERIA_E2E_RUN_ID to the tracked release run ID}"
NAME="forteria-stage3c-$RUN_ID"
CONFIG_VOLUME="forteria-stage3c-config-$RUN_ID"
DATA_VOLUME="forteria-stage3c-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
EXPECTED_REVISION="${FORTERIA_EXPECTED_REVISION:-$(git -C "$ROOT_NATIVE" rev-parse HEAD)}"
EVIDENCE="${FORTERIA_STAGE3C_EVIDENCE:-$ROOT/.cache/stage3c-e2e-$RUN_ID}"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
EVIDENCE_NATIVE="$EVIDENCE"
if pwd -W >/dev/null 2>&1; then EVIDENCE_NATIVE="$(cd "$EVIDENCE" && pwd -W)"; fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage3c.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
TEST_PASSWORD="$(python -c 'import secrets; print(secrets.token_urlsafe(24))')"
PATTERNS="$TMP/secret-patterns"
printf '%s\n' "$TEST_PASSWORD" > "$PATTERNS"
chmod 600 "$PATTERNS"
CURRENT_STEP=start
CLEANED=0

fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
step() { CURRENT_STEP="$1"; printf 'STEP=%s\n' "$CURRENT_STEP"; }
json_number() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
json_string() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
ctl() { docker exec "$NAME" forteriactl "$@"; }

cleanup() {
  local status="$1"
  if [[ "$CLEANED" == 1 ]]; then return; fi
  CLEANED=1
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  docker volume rm "$CONFIG_VOLUME" "$DATA_VOLUME" >/dev/null 2>&1 || true
  if [[ "$status" == 0 ]]; then rm -rf "$TMP"; fi
  printf 'CLEANUP_STATUS=%s\nCONTAINER_REMOVED=%s\nVOLUMES_REMOVED=%s\n' \
    "$status" "$NAME" "$CONFIG_VOLUME,$DATA_VOLUME" >> "$EVIDENCE/result.txt"
}

on_error() {
  local code="$1" line="$2"
  printf 'STAGE3C_FAILURE_EXIT=%s\nSTAGE3C_FAILURE_LINE=%s\nSTAGE3C_FAILURE_STEP=%s\n' \
    "$code" "$line" "$CURRENT_STEP" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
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
  printf 'STAGE3C_FAILURE_EVIDENCE=%s\nSTAGE3C_TEMP_PRESERVED=%s\n' "$EVIDENCE" "$TMP" >&2
}
trap 'on_error "$?" "$LINENO"' ERR
trap 'cleanup "$?"' EXIT

step image-preflight
ACTUAL_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
IMAGE_ID="$(docker image inspect "$IMAGE" --format '{{.Id}}')"
[[ "$ACTUAL_REVISION" == "$EXPECTED_REVISION" ]] || fail "image revision $ACTUAL_REVISION != $EXPECTED_REVISION"
printf 'IMAGE=%s\nIMAGE_ID=%s\nOCI_REVISION=%s\nRUN_ID=%s\n' \
  "$IMAGE" "$IMAGE_ID" "$ACTUAL_REVISION" "$RUN_ID" > "$EVIDENCE/candidate.txt"

step fresh-container
docker run -d --name "$NAME" \
  --label "dev.forteria.test.run-id=$RUN_ID" \
  --label 'dev.forteria.test.target-role=general' \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_SIGNUP_ENABLED=true --env FORTERIA_EXTERNAL_URL="$BASE" \
  --stop-timeout 45 "$IMAGE" > "$EVIDENCE/container-id"
attempts=0
until curl --disable --silent --fail "$BASE/health/ready" > "$EVIDENCE/ready.json"; do
  attempts=$((attempts + 1))
  [[ "$attempts" -lt 90 ]] || fail "readiness timeout"
  sleep 2
done
curl --disable --silent --fail "$BASE/auth/config" > "$EVIDENCE/auth-config.json"
python -c 'import json,sys; assert json.load(sys.stdin) == {"signup_enabled": True}' < "$EVIDENCE/auth-config.json"

step fixture-user-and-project
status="$(curl --disable --silent --show-error -c "$TMP/preauth.cookies" -b "$TMP/preauth.cookies" \
  --output "$TMP/csrf.json" --write-out '%{http_code}' "$BASE/auth/csrf")"
[[ "$status" == 200 ]] || fail "pre-auth"
json_string csrf_token < "$TMP/csrf.json" >> "$PATTERNS"
printf '{"username":"owner","email":"owner@example.invalid","name":"owner","password":"%s"}' \
  "$TEST_PASSWORD" > "$TMP/register.json"
chmod 600 "$TMP/register.json"
status="$(curl --disable --silent --show-error -c "$TMP/owner.cookies" -b "$TMP/preauth.cookies" \
  --output "$TMP/owner.json" --write-out '%{http_code}' \
  -H "X-CSRF-Token: $(json_string csrf_token < "$TMP/csrf.json")" \
  -H 'Content-Type: application/json' --data-binary "@$TMP/register.json" "$BASE/auth/register")"
[[ "$status" == 201 ]] || fail "fixture registration"
json_string csrf_token < "$TMP/owner.json" >> "$PATTERNS"
call() {
  local method="$1" url="$2" body="$3" output="$4"
  local args=(--silent --show-error -b "$TMP/owner.cookies" --output "$output" --write-out '%{http_code}' -X "$method")
  if [[ "$method" != GET ]]; then args+=(-H "X-CSRF-Token: $(json_string csrf_token < "$TMP/owner.json")"); fi
  if [[ -n "$body" ]]; then args+=(-H 'Content-Type: application/json' --data "$body"); fi
  curl --disable "${args[@]}" "$BASE$url"
}
[[ "$(call POST /api/v4/groups '{"name":"Stage 3C fixture","path":"stage3c-fixture","visibility":"public"}' "$TMP/group.json")" == 201 ]] || fail "group fixture"
GROUP_ID="$(json_number id < "$TMP/group.json")"
[[ "$(call POST /api/v4/groups '{"name":"Nested fixture","path":"nested","visibility":"public","parent_id":'$GROUP_ID'}' "$TMP/nested.json")" == 201 ]] || fail "nested group fixture"
NESTED_ID="$(json_number id < "$TMP/nested.json")"
[[ "$(call POST /api/v4/projects '{"namespace_id":'$NESTED_ID',"name":"Stage 3C repository","path":"repository","visibility":"public"}' "$TMP/project.json")" == 201 ]] || fail "project fixture"
PROJECT_ID="$(json_number id < "$TMP/project.json")"

step real-git-fixture
ctl pat create --user owner --name stage3c --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$TMP/owner.pat.json"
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
git clone "$BASE/stage3c-fixture/nested/repository.git" "$TMP/repository" > "$TMP/clone.log" 2>&1
git -C "$TMP/repository" config user.name Stage3C
git -C "$TMP/repository" config user.email stage3c@example.invalid
git -C "$TMP/repository" checkout -B main
printf '# Stage 3C repository\n\nLocalized repository read fixture.\n' > "$TMP/repository/README.md"
git -C "$TMP/repository" add . && git -C "$TMP/repository" commit -m 'Initial Stage 3C commit' > "$TMP/commit-initial.log"
mkdir -p "$TMP/repository/docs"
printf 'Stage 3C nested file\n' > "$TMP/repository/docs/file.txt"
git -C "$TMP/repository" add . && git -C "$TMP/repository" commit -m 'Add nested file' > "$TMP/commit-nested.log"
git -C "$TMP/repository" push -u origin main > "$TMP/push-main.log" 2>&1
git -C "$TMP/repository" tag release/v1
git -C "$TMP/repository" checkout -B feature/nested
printf 'Stage 3C feature file\n' > "$TMP/repository/feature.txt"
git -C "$TMP/repository" add . && git -C "$TMP/repository" commit -m 'Add feature branch' > "$TMP/commit-feature.log"
git -C "$TMP/repository" push -u origin feature/nested > "$TMP/push-feature.log" 2>&1
git -C "$TMP/repository" push origin release/v1 > "$TMP/push-tag.log" 2>&1
unset FORTERIA_TEST_PAT
python -c 'import json,sys; json.dump({"owner":"owner","project_path":"stage3c-fixture/nested/repository","root_group_path":"stage3c-fixture","project_id":int(sys.argv[2])},open(sys.argv[1],"w"))' \
  "$TMP/stage3c-fixture.json" "$PROJECT_ID"
chmod 600 "$TMP/stage3c-fixture.json"

step bilingual-browser-runs
: > "$EVIDENCE/browser-results.txt"
for LOCALE in ru en; do
  RUN_IMAGE_ID="$(docker image inspect "$IMAGE" --format '{{.Id}}')"
  RUN_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
  [[ "$RUN_IMAGE_ID" == "$IMAGE_ID" && "$RUN_REVISION" == "$EXPECTED_REVISION" ]] || fail "candidate changed before $LOCALE run"
  set -o pipefail
  FORTERIA_BASE_URL="$BASE" FORTERIA_LOCALE="$LOCALE" \
    FORTERIA_TARGET_ROLE=general FORTERIA_TARGET_RUN_ID="$RUN_ID" \
    FORTERIA_TARGET_CONTAINER="$NAME" FORTERIA_TARGET_CONTAINER_ID="$(docker inspect "$NAME" --format '{{.Id}}')" \
    npm --prefix "$ROOT_NATIVE/web" run test:browser 2>&1 | tee "$EVIDENCE/standard-$LOCALE.log"
  grep -Eq '(^|[[:space:]])4 passed([[:space:]]|$)' "$EVIDENCE/standard-$LOCALE.log" || fail "standard $LOCALE suite did not report 4 passed"
  grep -Eq '(^|[[:space:]])2 skipped([[:space:]]|$)' "$EVIDENCE/standard-$LOCALE.log" || fail "standard $LOCALE development skips changed"
  FORTERIA_BASE_URL="$BASE" FORTERIA_LOCALE="$LOCALE" \
    FORTERIA_TARGET_ROLE=general FORTERIA_TARGET_RUN_ID="$RUN_ID" \
    FORTERIA_TARGET_CONTAINER="$NAME" FORTERIA_TARGET_CONTAINER_ID="$(docker inspect "$NAME" --format '{{.Id}}')" \
    FORTERIA_STAGE3C_FIXTURE="$TMP/stage3c-fixture.json" \
    FORTERIA_STAGE3C_EVIDENCE="$EVIDENCE_NATIVE" STAGE3C_PASSWORD="$TEST_PASSWORD" \
    npm --prefix "$ROOT_NATIVE/web" run test:browser:stage3c 2>&1 | tee "$EVIDENCE/stage3c-$LOCALE.log"
  grep -Eq '(^|[[:space:]])4 passed([[:space:]]|$)' "$EVIDENCE/stage3c-$LOCALE.log" || fail "Stage 3C $LOCALE suite did not report 4 passed"
  printf 'LOCALE=%s STANDARD=PASS:4 STAGE3C=PASS:4 IMAGE_ID=%s OCI_REVISION=%s\n' \
    "$LOCALE" "$RUN_IMAGE_ID" "$RUN_REVISION" | tee -a "$EVIDENCE/browser-results.txt"
done
printf 'STAGE3C_RESULT=PASS\nRUN_ID=%s\nIMAGE=%s\nIMAGE_ID=%s\nOCI_REVISION=%s\nCONTAINER=%s\nEVIDENCE=%s\n' \
  "$RUN_ID" "$IMAGE" "$IMAGE_ID" "$ACTUAL_REVISION" "$NAME" "$EVIDENCE" > "$EVIDENCE/result.txt"
