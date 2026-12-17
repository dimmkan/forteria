#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
REAL_DOCKER="$(command -v docker)"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
EVIDENCE="${FORTERIA_HARNESS_TEST_EVIDENCE:-$PROJECT_ROOT/.cache/stage1-readiness-harness/$RUN_ID}"
NAME="forteria-stage1-readiness-harness-$RUN_ID"
HARNESS_TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-stage1-readiness-test.XXXXXXXX")"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE" "$HARNESS_TMP"
trap 'STATUS=$?; if [[ "$STATUS" -eq 0 ]]; then "$REAL_DOCKER" rm -f "$NAME" > /dev/null 2>&1; rm -rf "$HARNESS_TMP"; else printf "HARNESS_TEST_TEMP_PRESERVED=%s\n" "$HARNESS_TMP" >&2; fi; exit "$STATUS"' EXIT

awk '/^step container-start$/ { exit } { print }' "$PROJECT_ROOT/scripts/stage1-e2e.sh" > "$HARNESS_TMP/stage1-functions.sh"
# shellcheck source=/dev/null
source "$HARNESS_TMP/stage1-functions.sh"
trap - ERR
SOURCE_TMP="$TMP"
fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
curl() { printf '{"status":"ready"}\n'; }
BASE="http://127.0.0.1:1"
CURRENT_STEP=harness
DOCKER=("$HARNESS_TMP/docker-wrapper")

cat > "$HARNESS_TMP/docker-wrapper" <<'WRAPPER'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == inspect && " $* " == *'State.Health.Status'* ]]; then
  count=0
  if [[ -f "$WRAPPER_COUNT_FILE" ]]; then
    count="$(< "$WRAPPER_COUNT_FILE")"
  fi
  count=$((count + 1))
  printf '%s\n' "$count" > "$WRAPPER_COUNT_FILE"
  if [[ "$WRAPPER_MODE" == persistent || "$count" -le 2 ]]; then
    printf 'controlled transient inspect failure token=wrapper-secret\n' >&2
    exit 127
  fi
fi
exec "$REAL_DOCKER" "$@"
WRAPPER
chmod 700 "$HARNESS_TMP/docker-wrapper"
export REAL_DOCKER

"$REAL_DOCKER" run -d --name "$NAME" \
  --health-cmd=true --health-interval=1s --health-timeout=1s --health-retries=1 \
  --entrypoint sh postgres:16.16-trixie -c 'sleep 120' > "$EVIDENCE/container-id"

run_scenario() {
  local scenario="$1" mode="$2" attempts="$3"
  TMP="$HARNESS_TMP/$scenario"
  mkdir -p "$TMP"
  export WRAPPER_MODE="$mode" WRAPPER_COUNT_FILE="$HARNESS_TMP/$scenario.count"
  if (FORTERIA_DOCKER_INSPECT_ATTEMPTS="$attempts" FORTERIA_DOCKER_INSPECT_RETRY_DELAY=0 wait_ready) \
    > "$EVIDENCE/$scenario.log" 2>&1; then
    printf '0\n' > "$EVIDENCE/$scenario.exit"
  else
    printf '%s\n' "$?" > "$EVIDENCE/$scenario.exit"
  fi
  cp "$TMP/docker-inspect.log" "$EVIDENCE/$scenario-inspect.log"
}

run_scenario transient transient 8
[[ "$(< "$EVIDENCE/transient.exit")" == 0 ]]
[[ "$(< "$HARNESS_TMP/transient.count")" -ge 3 ]]
[[ "$(grep -c 'exit_code=127' "$EVIDENCE/transient-inspect.log")" == 2 ]]
grep -q 'controlled transient inspect failure' "$EVIDENCE/transient-inspect.log"
grep -q 'token=<redacted>' "$EVIDENCE/transient-inspect.log"
grep -q 'container_state=running' "$EVIDENCE/transient-inspect.log"
grep -q 'READINESS_OK.*health=healthy' "$EVIDENCE/transient.log"
if grep -R -q 'wrapper-secret' "$EVIDENCE"; then
  printf 'FAIL: wrapper credential reached evidence\n' >&2
  exit 1
fi

run_scenario persistent persistent 4
[[ "$(< "$EVIDENCE/persistent.exit")" -ne 0 ]]
[[ "$(< "$HARNESS_TMP/persistent.count")" == 4 ]]
[[ "$(grep -c 'exit_code=127' "$EVIDENCE/persistent-inspect.log")" == 4 ]]
grep -q 'FAIL: Docker healthcheck timeout after 4 inspect attempts' "$EVIDENCE/persistent.log"
if grep -q 'READINESS_OK' "$EVIDENCE/persistent.log"; then
  printf 'FAIL: exhausted inspect budget was replaced by success\n' >&2
  exit 1
fi

printf 'STAGE1_READINESS_HARNESS_TEST=PASS\ntransient_failures=2\ntransient_result=PASS\npersistent_attempts=4\npersistent_result=FAIL_AS_REQUIRED\nEVIDENCE=%s\n' "$EVIDENCE" | tee "$EVIDENCE/result.txt"
rm -rf "$SOURCE_TMP"
