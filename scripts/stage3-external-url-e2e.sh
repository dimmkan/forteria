#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${FORTERIA_IMAGE:?set FORTERIA_IMAGE to the reviewed image}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
EVIDENCE="$ROOT/.cache/stage3-external-url-$RUN_ID"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
CURRENT_CASE=bootstrap
on_error() {
  local code="$1" line="$2"
  printf 'EXTERNAL_URL_FAILURE_EXIT=%s\nEXTERNAL_URL_FAILURE_LINE=%s\nEXTERNAL_URL_FAILURE_CASE=%s\n' \
    "$code" "$line" "$CURRENT_CASE" > "$EVIDENCE/failure.txt"
  if docker inspect "$CURRENT_CASE" >/dev/null 2>&1; then
    docker logs "$CURRENT_CASE" > "$EVIDENCE/$CURRENT_CASE.failure.log" 2>&1 || true
  fi
  printf 'EXTERNAL_URL_EVIDENCE=%s\n' "$EVIDENCE" >&2
}
trap 'on_error "$?" "$LINENO"' ERR
fail() { printf 'FAIL: %s\n' "$1" >&2; return 1; }
pass() { printf 'PASS: %s\n' "$1" | tee -a "$EVIDENCE/matrix.txt"; }

validate_config() {
  local environment="$1" external_url="$2"
  docker run --rm --entrypoint forteria-server \
    --env FORTERIA_ENV="$environment" \
    --env FORTERIA_SECURE_COOKIES="$([[ "$environment" == production ]] && printf true || printf false)" \
    --env FORTERIA_EXTERNAL_URL="$external_url" \
    "$IMAGE" --validate-config
}

expect_validate_rejection() {
  local environment="$1" external_url="$2" output status
  if output="$(validate_config "$environment" "$external_url" 2>&1)"; then
    status=0
  else
    status=$?
  fi
  [[ "$status" -ne 0 && "$output" == *FORTERIA_EXTERNAL_URL* ]] || fail "$environment validator accepted malformed URL"
  [[ "$output" != *review-secret* ]] || fail "validator leaked credentials"
}

accepted=(
  'without-port|https://git.example.com'
  'port-1|https://git.example.com:1'
  'port-80|https://git.example.com:80'
  'port-443|https://git.example.com:443'
  'port-65535|https://git.example.com:65535'
  'ipv4-port|https://127.0.0.1:443'
  'ipv6-without-port|https://[2001:db8::1]'
  'ipv6-port-trailing-slash|https://[2001:db8::1]:443/'
)
rejected=(
  'port-0|https://git.example.com:0'
  'port-65536|https://git.example.com:65536'
  'port-99999|https://git.example.com:99999'
  'port-empty|https://git.example.com:'
  'port-negative|https://git.example.com:-1'
  'port-signed|https://git.example.com:+80'
  'port-alpha|https://git.example.com:abc'
  'port-numeric-prefix|https://git.example.com:80abc'
  'port-leading-space|https://git.example.com: 80'
  'port-trailing-space|https://git.example.com:80 '
  'port-leading-tab|https://git.example.com:	80'
  'port-trailing-tab|https://git.example.com:80	'
  'hostname-multiple-colons|https://git.example.com:80:90'
  'ipv4-multiple-colons|https://127.0.0.1:80:90'
  'ipv6-unbracketed|https://2001:db8::1'
  'ipv6-unbracketed-port|https://2001:db8::1:443'
  'ipv6-unterminated|https://[2001:db8::1'
  'ipv6-empty-port|https://[2001:db8::1]:'
  'ipv6-excessive-port|https://[2001:db8::1]:65536'
  'ipv6-alpha-port|https://[2001:db8::1]:abc'
  'ipv6-missing-port-colon|https://[2001:db8::1]443'
  'ipv6-multiple-port-colons|https://[2001:db8::1]:80:90'
  'userinfo-malformed-port|https://user:review-secret@git.example.com:99999'
)

for environment in production development; do
  for item in "${accepted[@]}"; do
    label="${item%%|*}"
    external_url="${item#*|}"
    CURRENT_CASE="validate-$environment-accepted-$label"
    validate_config "$environment" "$external_url" >/dev/null
    pass "$CURRENT_CASE"
  done
  for item in "${rejected[@]}"; do
    label="${item%%|*}"
    external_url="${item#*|}"
    CURRENT_CASE="validate-$environment-rejected-$label"
    expect_validate_rejection "$environment" "$external_url"
    pass "$CURRENT_CASE"
  done
done
CURRENT_CASE=validate-development-accepted-http-trailing-slash
validate_config development 'http://127.0.0.1:18080/' >/dev/null
pass "$CURRENT_CASE"

for item in "${rejected[@]}"; do
  label="${item%%|*}"
  external_url="${item#*|}"
  name="forteria-external-url-$RUN_ID-rejected-$label"
  CURRENT_CASE="$name"
  docker run -d --name "$name" \
    --volume "$name-config:/etc/forteria" --volume "$name-data:/var/lib/forteria" \
    --env FORTERIA_ENV=production --env FORTERIA_SECURE_COOKIES=true \
    --env FORTERIA_EXTERNAL_URL="$external_url" "$IMAGE" >/dev/null
  exit_code="$(docker wait "$name")"
  [[ "$exit_code" -ne 0 ]] || fail "malformed startup exited zero"
  running="$(docker inspect "$name" --format '{{.State.Running}}')"
  health="$(docker inspect "$name" --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}')"
  [[ "$running" == false && "$health" != healthy ]] || fail "malformed startup became running or healthy"
  if docker exec "$name" curl --silent --fail http://127.0.0.1:8080/health/ready > "$EVIDENCE/$name.ready.json" 2> "$EVIDENCE/$name.ready-error.log"; then
    fail "malformed startup readiness succeeded"
  fi
  docker logs "$name" > "$EVIDENCE/$name.log" 2>&1
  grep -q 'FORTERIA_EXTERNAL_URL' "$EVIDENCE/$name.log" || fail "safe validation error missing"
  ! grep -q 'review-secret' "$EVIDENCE/$name.log" || fail "container log leaked credentials"
  ! grep -Eq 'initializing PostgreSQL cluster|migrations checked|starting supervised services' "$EVIDENCE/$name.log" || fail "services or migrations started"
  docker run --rm --entrypoint sh \
    --volume "$name-config:/review-config:ro" --volume "$name-data:/review-data:ro" \
    "$IMAGE" -c 'test ! -e /review-config/forteria.env && test ! -e /review-config/secrets/gitaly_token && test ! -e /review-config/gitaly.toml && test ! -e /review-data/postgresql/PG_VERSION && test ! -e /review-data/state/migrations.lock'
  printf 'case=%s exit_code=%s running=%s health=%s readiness=unavailable persistent_config=absent postgresql=absent migrations=absent services=not_started\n' \
    "$label" "$exit_code" "$running" "$health" >> "$EVIDENCE/matrix.txt"
done

wait_ready() {
  local name="$1" attempts=0
  until docker exec "$name" curl --silent --fail http://127.0.0.1:8080/health/ready > "$EVIDENCE/$name.ready.json"; do
    attempts=$((attempts + 1))
    [[ "$attempts" -lt 90 ]] || fail "readiness timeout"
    sleep 2
  done
}

start_valid() {
  local label="$1" environment="$2" external_url="$3" expected="$4"
  local name="forteria-external-url-$RUN_ID-accepted-$label"
  CURRENT_CASE="$name"
  local environment_args=(--env "FORTERIA_ENV=$environment")
  if [[ "$environment" == development ]]; then
    environment_args+=(--env FORTERIA_SECURE_COOKIES=false)
  else
    environment_args+=(--env FORTERIA_SECURE_COOKIES=true)
  fi
  if [[ "$external_url" != '<default>' ]]; then
    environment_args+=(--env "FORTERIA_EXTERNAL_URL=$external_url")
  fi
  docker run -d --name "$name" \
    --volume "$name-config:/etc/forteria" --volume "$name-data:/var/lib/forteria" \
    "${environment_args[@]}" --stop-timeout 45 "$IMAGE" >/dev/null
  wait_ready "$name"
  local attempts=0 health
  until health="$(docker inspect "$name" --format '{{.State.Health.Status}}')" && [[ "$health" == healthy ]]; do
    attempts=$((attempts + 1))
    [[ "$attempts" -lt 30 ]] || fail "valid startup not healthy"
    sleep 2
  done
  docker exec "$name" grep -F -x "FORTERIA_EXTERNAL_URL=$expected" /etc/forteria/forteria.env >/dev/null || fail "accepted external URL was not persisted exactly"
  if [[ "$environment" == production ]]; then
    docker exec "$name" sh -c 'grep -q "^FORTERIA_SECURE_COOKIES=true$" /etc/forteria/forteria.env && curl --silent -D - -o /dev/null http://127.0.0.1:8080/auth/csrf | grep -Eiq "^Set-Cookie:.*Secure"'
  fi
  docker logs "$name" > "$EVIDENCE/$name.log" 2>&1
  pass "$name healthy configured_url=$expected secure_cookies=$([[ "$environment" == production ]] && printf true || printf false)"
}

start_valid production-port-65535 production 'https://git.example.com:65535/' 'https://git.example.com:65535/'
start_valid production-ipv6-port production 'https://[2001:db8::1]:443/' 'https://[2001:db8::1]:443/'
start_valid development-default development '<default>' 'http://127.0.0.1:18080'

if grep -R -q 'review-secret' "$EVIDENCE"; then
  fail "credential found in evidence"
fi
printf 'STAGE3_EXTERNAL_URL_E2E_RESULT=PASS\nIMAGE=%s\nEVIDENCE=%s\n' "$IMAGE" "$EVIDENCE" | tee "$EVIDENCE/result.txt"
