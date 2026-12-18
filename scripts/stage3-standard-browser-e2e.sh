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
PORT="${FORTERIA_PORT:-18093}"
RUN_ID="${FORTERIA_E2E_RUN_ID:?set FORTERIA_E2E_RUN_ID to the tracked release run ID}"
NAME="forteria-stage3-standard-$RUN_ID"
CONFIG_VOLUME="forteria-stage3-standard-config-$RUN_ID"
DATA_VOLUME="forteria-stage3-standard-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
EXPECTED_REVISION="${FORTERIA_EXPECTED_REVISION:-$(git -C "$ROOT_NATIVE" rev-parse HEAD)}"
EVIDENCE="${FORTERIA_STANDARD_EVIDENCE:-$ROOT/.cache/stage3-standard-$RUN_ID}"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
CURRENT_STEP=start
on_error() {
  local code="$1" line="$2"
  printf 'STANDARD_FAILURE_EXIT=%s\nSTANDARD_FAILURE_LINE=%s\nSTANDARD_FAILURE_STEP=%s\n' \
    "$code" "$line" "$CURRENT_STEP" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
  printf 'STANDARD_EVIDENCE=%s\n' "$EVIDENCE" >&2
}
trap 'on_error "$?" "$LINENO"' ERR
fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }

inspect_target() {
  docker inspect "$NAME" --format '{{.Id}}|{{index .Config.Labels "dev.forteria.test.run-id"}}|{{index .Config.Labels "dev.forteria.test.target-role"}}|{{.State.Running}}'
}

ACTUAL_REVISION="$(docker image inspect "$IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
[[ "$ACTUAL_REVISION" == "$EXPECTED_REVISION" ]] || fail "image revision $ACTUAL_REVISION != $EXPECTED_REVISION"
docker run -d --name "$NAME" \
  --label "dev.forteria.test.run-id=$RUN_ID" \
  --label 'dev.forteria.test.target-role=general' \
  --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_SIGNUP_ENABLED=true --env FORTERIA_EXTERNAL_URL="$BASE" \
  --stop-timeout 45 "$IMAGE" > "$EVIDENCE/container-id"
CONTAINER_ID="$(docker inspect "$NAME" --format '{{.Id}}')"

CURRENT_STEP=readiness
attempts=0
until curl --disable --silent --fail "$BASE/health/ready" > "$EVIDENCE/ready.json"; do
  attempts=$((attempts + 1))
  [[ "$attempts" -lt 90 ]] || fail "readiness timeout"
  sleep 2
done

CURRENT_STEP=target-preflight
curl --disable --silent --fail "$BASE/auth/config" > "$EVIDENCE/auth-config.json"
python -c 'import json,sys; config=json.load(sys.stdin); assert config == {"signup_enabled": True}, config' < "$EVIDENCE/auth-config.json"
TARGET="$(inspect_target)"
[[ "$TARGET" == "$CONTAINER_ID|$RUN_ID|general|true" ]] || fail "target identity or run ID changed before suite"
printf 'STANDARD_PLAYWRIGHT_TARGET baseURL=%s role=general signup_enabled=true run_id=%s container=%s container_id=%s\n' \
  "$BASE" "$RUN_ID" "$NAME" "$CONTAINER_ID" | tee "$EVIDENCE/target.txt"

CURRENT_STEP=playwright
set -o pipefail
FORTERIA_BASE_URL="$BASE" FORTERIA_TARGET_ROLE=general \
  FORTERIA_TARGET_RUN_ID="$RUN_ID" FORTERIA_TARGET_CONTAINER="$NAME" \
  FORTERIA_TARGET_CONTAINER_ID="$CONTAINER_ID" \
  npm --prefix "$ROOT_NATIVE/web" run test:browser 2>&1 | tee "$EVIDENCE/playwright.log"
grep -Eq '(^|[[:space:]])4 passed([[:space:]]|$)' "$EVIDENCE/playwright.log" || fail "standard suite did not report 4 passed"
grep -Eq '(^|[[:space:]])2 skipped([[:space:]]|$)' "$EVIDENCE/playwright.log" || fail "standard suite did not report 2 development-only skips"

CURRENT_STEP=target-postcheck
[[ "$(inspect_target)" == "$TARGET" ]] || fail "target identity or run ID changed after suite"
printf 'STANDARD_PLAYWRIGHT_RESULT=PASS\nPASSED=4\nDEVELOPMENT_ONLY_SKIPPED=2\nRUN_ID=%s\nCONTAINER=%s\nCONTAINER_ID=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\nBASE_URL=%s\nTARGET_ROLE=general\nSIGNUP_ENABLED=true\nEVIDENCE=%s\n' \
  "$RUN_ID" "$NAME" "$CONTAINER_ID" "$CONFIG_VOLUME" "$DATA_VOLUME" "$BASE" "$EVIDENCE" | tee "$EVIDENCE/result.txt"
