#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
IMAGE="${FORTERIA_IMAGE:?set FORTERIA_IMAGE to the reviewed image}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="forteria-stage2-lifecycle-$RUN_ID"
CONFIG_VOLUME="forteria-stage2-lifecycle-config-$RUN_ID"
DATA_VOLUME="forteria-stage2-lifecycle-data-$RUN_ID"
GITALY_COMMIT=4db0741a3c6c58a8fd81b94d8f503529a403f9e4
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-lifecycle.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
EVIDENCE="$ROOT/.cache/stage2-lifecycle-$RUN_ID"
mkdir -p "$EVIDENCE" "$TMP/control" "$TMP/source" "$TMP/instrumented"
chmod 777 "$TMP/control"
FAIL_CAPTURED=0
on_error() {
  local code="$1" line="$2" command="$3"
  [[ "$FAIL_CAPTURED" == 1 ]] && return
  FAIL_CAPTURED=1
  printf 'LIFECYCLE_FAILURE_EXIT=%s\nLIFECYCLE_FAILURE_LINE=%s\nLIFECYCLE_FAILURE_COMMAND=%s\n' "$code" "$line" "$command" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
  if [[ -f "$TMP/control/gitaly.log" ]]; then cp "$TMP/control/gitaly.log" "$EVIDENCE/gitaly.log"; fi
  printf 'LIFECYCLE_EVIDENCE=%s\nLIFECYCLE_TEMP_PRESERVED=%s\n' "$EVIDENCE" "$TMP" >&2
}
trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'if [[ "$?" -eq 0 ]]; then rm -rf "$TMP"; else printf "LIFECYCLE_TEMP_PRESERVED=%s\n" "$TMP" >&2; fi' EXIT

wait_ready() {
  local attempts=0
  until docker exec "$NAME" curl --fail --silent http://127.0.0.1:8080/health/ready > "$TMP/ready.json"; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || { printf 'readiness timeout\n' >&2; return 1; }; sleep 2
  done
}

docker_path() {
  local path="$1"
  if pwd -W >/dev/null 2>&1; then (cd "$path" && pwd -W); else (cd "$path" && pwd); fi
}

printf 'STEP=fresh-real-service\n'
docker run -d --name "$NAME" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --volume "$(docker_path "$TMP/control"):/control" \
  --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false \
  --env FORTERIA_EXTERNAL_URL="http://127.0.0.1:8080" \
  --stop-timeout 45 "$IMAGE" > "$TMP/container-id"
wait_ready

printf 'STEP=build-test-only-instrumented-gitaly\n'
curl --fail --location --silent --show-error \
  "https://gitlab.com/api/v4/projects/gitlab-org%2Fgitaly/repository/archive.tar.gz?sha=$GITALY_COMMIT" \
  --output "$TMP/gitaly.tar.gz"
tar --force-local -xzf "$TMP/gitaly.tar.gz" --strip-components=1 -C "$TMP/source"
python "$ROOT_NATIVE/scripts/testdata/gitaly-control/patch.py" "$TMP/source"
AUX_DIR="$(docker exec "$NAME" sh -c 'find /var/lib/forteria/run/gitaly -name gitaly-hooks -printf "%h\n" | head -n 1')"
[[ -n "$AUX_DIR" ]]
mkdir -p "$TMP/source/_build/bin"
docker exec "$NAME" tar -chf - -C "$AUX_DIR" . | tar --force-local -xf - -C "$TMP/source/_build/bin"
docker run --rm --name "$NAME-build" \
  --volume "$(docker_path "$TMP/source"):/src" --volume "$(docker_path "$TMP/instrumented"):/out" \
  --volume forteria-gitaly-go-mod-cache:/go/pkg/mod --volume forteria-gitaly-go-build-cache:/root/.cache/go-build \
  --workdir /src --env CGO_ENABLED=0 golang:1.26.0-bookworm \
  go build -trimpath -o /out/gitaly ./cmd/gitaly

docker exec "$NAME" s6-svc -d /run/service/gitaly
docker cp "$TMP/instrumented/gitaly" "$NAME:/usr/local/bin/forteria-test-gitaly"
docker exec "$NAME" chmod 0755 /usr/local/bin/forteria-test-gitaly
docker exec --detach --env FORTERIA_TEST_GITALY_CONTROL_DIR=/control "$NAME" \
  sh -c 'rm -f /var/lib/forteria/run/gitaly.socket; exec s6-setuidgid git /usr/local/bin/forteria-test-gitaly serve /etc/forteria/gitaly.toml >> /control/gitaly.log 2>&1'
wait_ready
docker exec "$NAME" s6-svc -d /run/service/forteria-server

printf 'STEP=all-lifecycle-integration-tests\n'
docker run --name "$NAME-tests" --volumes-from "$NAME" \
  --volume "$(docker_path "$ROOT"):/src:ro" --workdir /src \
  --volume forteria-gitaly-go-mod-cache:/go/pkg/mod --volume forteria-gitaly-go-build-cache:/root/.cache/go-build \
  --env 'FORTERIA_TEST_DATABASE_URL=postgres://forteria@localhost:5432/forteria?host=/var/lib/forteria/run/postgresql&sslmode=disable' \
  --env FORTERIA_TEST_GITALY_SOCKET=/var/lib/forteria/run/gitaly.socket \
  --env FORTERIA_TEST_GITALY_TOKEN_FILE=/etc/forteria/secrets/gitaly_token \
  --env FORTERIA_TEST_GITALY_CONTROL_DIR=/control \
  --env FORTERIA_TEST_GITALY_LOG=/control/gitaly.log \
  golang:1.26.0-bookworm go test -count=1 -v ./internal/repositories

cp "$TMP/control/gitaly.log" "$EVIDENCE/gitaly.log"
docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1
printf 'STAGE2_LIFECYCLE_E2E_RESULT=PASS\nCONTAINER=%s\nTEST_CONTAINER=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\nGITALY_SOURCE_COMMIT=%s\nEVIDENCE=%s\n' \
  "$NAME" "$NAME-tests" "$CONFIG_VOLUME" "$DATA_VOLUME" "$GITALY_COMMIT" "$EVIDENCE"
