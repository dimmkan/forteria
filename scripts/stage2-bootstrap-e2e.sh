#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_NATIVE="$ROOT"
if pwd -W >/dev/null 2>&1; then ROOT_NATIVE="$(cd "$ROOT" && pwd -W)"; fi
IMAGE="${FORTERIA_IMAGE:?set FORTERIA_IMAGE to the reviewed image}"
PORT="${FORTERIA_PORT:-18088}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="forteria-stage2-bootstrap-$RUN_ID"
CONFIG_VOLUME="forteria-stage2-bootstrap-config-$RUN_ID"
DATA_VOLUME="forteria-stage2-bootstrap-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-bootstrap.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
EVIDENCE="$ROOT/.cache/stage2-bootstrap-$RUN_ID"
mkdir -p "$EVIDENCE"
chmod 700 "$EVIDENCE"
PATTERNS="$TMP/secret-patterns"
: > "$PATTERNS"
chmod 600 "$PATTERNS"
FAIL_CAPTURED=0
on_error() {
  local code="$1" line="$2" command="$3"
  [[ "$FAIL_CAPTURED" == 1 ]] && return
  FAIL_CAPTURED=1
  printf 'BOOTSTRAP_FAILURE_EXIT=%s\nBOOTSTRAP_FAILURE_LINE=%s\nBOOTSTRAP_FAILURE_STEP=%s\n' "$code" "$line" "${CURRENT_STEP:-startup}" > "$EVIDENCE/failure.txt"
  docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1 || true
  python -c 'import pathlib,sys; secret=pathlib.Path(sys.argv[1]).read_text(); [(p.write_text(p.read_text(errors="replace").replace(secret,"<redacted>")) if p.exists() else None) for p in map(pathlib.Path,sys.argv[2:])]' "$TMP/password" "$EVIDENCE/container.log" 2>/dev/null || true
  printf 'BOOTSTRAP_EVIDENCE=%s\nBOOTSTRAP_TEMP_PRESERVED=%s\n' "$EVIDENCE" "$TMP" >&2
}
trap 'on_error "$?" "$LINENO" "$BASH_COMMAND"' ERR
trap 'if [[ "$?" -eq 0 ]]; then rm -rf "$TMP"; else printf "BOOTSTRAP_TEMP_PRESERVED=%s\n" "$TMP" >&2; fi' EXIT
json_string() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" | head -n 1; }
psql() { docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 "$@"; }
wait_ready() {
  local attempts=0
  until curl --disable --silent --fail "$BASE/health/ready" > "$TMP/ready.json"; do
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || return 1; sleep 2
  done
}
issue_pre_auth() {
  local key="$1" status credential token
  status="$(curl --disable --silent --output "$TMP/$key.csrf.json" --dump-header "$TMP/$key.csrf.headers" --write-out '%{http_code}' -c "$TMP/$key.cookies" "$BASE/auth/csrf")"
  [[ "$status" == 200 ]] || return 1
  grep -Eiq '^Cache-Control: no-store' "$TMP/$key.csrf.headers"
  grep -Eiq 'Secure' "$TMP/$key.csrf.headers"
  grep -Eiq 'HttpOnly' "$TMP/$key.csrf.headers"
  grep -Eiq 'SameSite=Lax' "$TMP/$key.csrf.headers"
  token="$(json_string csrf_token < "$TMP/$key.csrf.json")"
  credential="$(awk -F '\t' '/forteria_pre_auth_session/{print $NF}' "$TMP/$key.cookies" | tail -n 1)"
  [[ "$token" == forteria_csrf_* && "$credential" == forteria_pre_auth_session_* ]] || return 1
  printf '%s\n%s\n' "$token" "$credential" >> "$PATTERNS"
}
post_with_pre_auth() {
  local key="$1" payload="$2" output="$3" credential token
  credential="$(awk -F '\t' '/forteria_pre_auth_session/{print $NF}' "$TMP/$key.cookies" | tail -n 1)"
  token="$(json_string csrf_token < "$TMP/$key.csrf.json")"
  printf 'header = "Cookie: forteria_pre_auth_session=%s"\nheader = "X-CSRF-Token: %s"\n' "$credential" "$token" |
    curl --disable --silent --show-error --config - -c "$TMP/$key.cookies" -H 'Content-Type: application/json' --data-binary "@$payload" \
      --dump-header "$TMP/$key.login.headers" --output "$output" --write-out '%{http_code}' "$BASE/auth/login"
}
authenticated_get() {
  local credential="$1" output="$2"
  printf 'header = "Cookie: forteria_session=%s"\n' "$credential" |
    curl --disable --silent --show-error --config - --output "$output" --write-out '%{http_code}' "$BASE/api/v4/user"
}

CURRENT_STEP=fresh-production
docker run -d --name "$NAME" --publish "127.0.0.1:$PORT:8080" \
  --volume "$CONFIG_VOLUME:/etc/forteria" --volume "$DATA_VOLUME:/var/lib/forteria" \
  --env FORTERIA_EXTERNAL_URL="https://127.0.0.1:$PORT" \
  --stop-timeout 45 "$IMAGE" > "$TMP/container-id"
wait_ready
curl --disable --silent --fail "$BASE/auth/config" > "$TMP/config.json"
grep -q '"signup_enabled":false' "$TMP/config.json"
printf 'signup_enabled=false\n' > "$EVIDENCE/result.txt"

CURRENT_STEP=cli-password-stdin
python -c 'import json,secrets,sys; password=secrets.token_urlsafe(24); open(sys.argv[1],"w").write(password); json.dump({"login":"bootstrap","password":password,"next":"/"},open(sys.argv[2],"w")); json.dump({"username":"bootstrap","password":password},open(sys.argv[3],"w"))' \
  "$TMP/password" "$TMP/login-payload.json" "$TMP/browser-credentials.json"
chmod 600 "$TMP/password" "$TMP/login-payload.json" "$TMP/browser-credentials.json"
printf '%s\n' "$(cat "$TMP/password")" >> "$PATTERNS"
docker exec -i "$NAME" forteriactl user create --username bootstrap --password-stdin < "$TMP/password" > "$TMP/user.json"
[[ "$(psql -Atc "SELECT password_hash IS NOT NULL AND starts_with(password_hash, '\$argon2id\$v=19\$m=65536,t=3,p=2\$') AND array_length(string_to_array(password_hash, '\$'), 1)=6 AND length(split_part(password_hash, '\$', 5))=22 AND length(split_part(password_hash, '\$', 6))=43 AND split_part(password_hash, '\$', 5) ~ '^[A-Za-z0-9+/=]+$' AND split_part(password_hash, '\$', 6) ~ '^[A-Za-z0-9+/=]+$' FROM users WHERE username='bootstrap'")" == t ]]
printf 'cli_password_stdin=PASS\nargon2id_full_hash=PASS\n' >> "$EVIDENCE/result.txt"

CURRENT_STEP=http-login-negative-and-rotation
issue_pre_auth wrong
python -c 'import json,secrets,sys; json.dump({"login":"bootstrap","password":secrets.token_urlsafe(24),"next":"/"},open(sys.argv[1],"w"))' "$TMP/wrong-payload.json"
chmod 600 "$TMP/wrong-payload.json"
SESSIONS_BEFORE="$(psql -Atc "SELECT count(*) FROM browser_sessions")"
[[ "$(post_with_pre_auth wrong "$TMP/wrong-payload.json" "$TMP/wrong.json")" == 401 ]]
[[ "$(psql -Atc "SELECT count(*) FROM browser_sessions")" == "$SESSIONS_BEFORE" ]]
issue_pre_auth valid
OLD_PREAUTH="$(awk -F '\t' '/forteria_pre_auth_session/{print $NF}' "$TMP/valid.cookies" | tail -n 1)"
OLD_CSRF="$(json_string csrf_token < "$TMP/valid.csrf.json")"
[[ "$(post_with_pre_auth valid "$TMP/login-payload.json" "$TMP/login.json")" == 200 ]]
grep -Eiq 'Secure' "$TMP/valid.login.headers"
grep -Eiq 'HttpOnly' "$TMP/valid.login.headers"
grep -Eiq 'SameSite=Lax' "$TMP/valid.login.headers"
AUTH_COOKIE="$(awk -F '\t' '/forteria_session/{print $NF}' "$TMP/valid.cookies" | tail -n 1)"
AUTH_CSRF="$(json_string csrf_token < "$TMP/login.json")"
printf '%s\n%s\n' "$AUTH_COOKIE" "$AUTH_CSRF" >> "$PATTERNS"
[[ "$(authenticated_get "$AUTH_COOKIE" "$TMP/current.json")" == 200 ]]
printf 'wrong_password=401\nlogin=200\nauthenticated_user=200\nsecure_cookie_flags=PASS\n' >> "$EVIDENCE/result.txt"
SESSIONS_AFTER_LOGIN="$(psql -Atc "SELECT count(*) FROM browser_sessions")"
printf 'header = "Cookie: forteria_pre_auth_session=%s"\nheader = "X-CSRF-Token: %s"\n' "$OLD_PREAUTH" "$OLD_CSRF" |
  curl --disable --silent --config - -H 'Content-Type: application/json' --data-binary "@$TMP/login-payload.json" \
    --output "$TMP/replay.json" --write-out '%{http_code}' "$BASE/auth/login" > "$TMP/replay.status"
[[ "$(cat "$TMP/replay.status")" == 403 ]]
[[ "$(psql -Atc "SELECT count(*) FROM browser_sessions")" == "$SESSIONS_AFTER_LOGIN" ]]
printf 'pre_auth_replay=403\n' >> "$EVIDENCE/result.txt"

CURRENT_STEP=http-logout
printf 'header = "Cookie: forteria_session=%s"\n' "$AUTH_COOKIE" |
  curl --disable --silent --config - -X POST --output "$TMP/logout-no-csrf.json" --write-out '%{http_code}' "$BASE/auth/logout" > "$TMP/logout-no-csrf.status"
[[ "$(cat "$TMP/logout-no-csrf.status")" == 403 ]]
printf 'header = "Cookie: forteria_session=%s"\nheader = "X-CSRF-Token: %s"\n' "$AUTH_COOKIE" "$AUTH_CSRF" |
  curl --disable --silent --config - -X POST --output "$TMP/logout.json" --write-out '%{http_code}' "$BASE/auth/logout" > "$TMP/logout.status"
[[ "$(cat "$TMP/logout.status")" == 204 ]]
[[ "$(authenticated_get "$AUTH_COOKIE" "$TMP/after-logout.json")" == 401 ]]
printf 'logout_without_csrf=403\nlogout=204\nrevoked_session=401\n' >> "$EVIDENCE/result.txt"

CURRENT_STEP=browser-ui
mkdir -p "$EVIDENCE/browser"
BROWSER_EVIDENCE="$EVIDENCE/browser"
if pwd -W >/dev/null 2>&1; then BROWSER_EVIDENCE="$(cd "$BROWSER_EVIDENCE" && pwd -W)"; fi
node "$ROOT_NATIVE/scripts/testdata/bootstrap-browser.mjs" "$BASE" "$TMP/browser-credentials.json" "$BROWSER_EVIDENCE"
printf 'browser_login_logout=PASS\n' >> "$EVIDENCE/result.txt"

CURRENT_STEP=secret-and-process-scan
docker logs "$NAME" > "$EVIDENCE/container.log" 2>&1
docker top "$NAME" -eo pid,args > "$EVIDENCE/container-processes.txt"
docker inspect "$NAME" --format '{{json .Config.Env}}' > "$EVIDENCE/container-environment.txt"
powershell.exe -NoProfile -Command 'Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -match "forteria|docker|bootstrap" } | Select-Object ProcessId,CommandLine | Format-List' > "$EVIDENCE/host-processes.txt"
if grep -F -q -f "$PATTERNS" "$EVIDENCE/container.log" "$EVIDENCE/container-processes.txt" "$EVIDENCE/container-environment.txt" "$EVIDENCE/host-processes.txt"; then
  printf 'credential found in logs or process inspection\n' >&2
  false
fi
if grep -R -F -q -f "$PATTERNS" "$EVIDENCE"; then
  printf 'credential found in evidence\n' >&2
  false
fi
printf 'password_in_argv_processes=false\npassword_in_environment=false\npassword_in_logs=false\npassword_in_evidence=false\n' >> "$EVIDENCE/result.txt"
printf 'STAGE2_BOOTSTRAP_E2E_RESULT=PASS\nCONTAINER=%s\nCONFIG_VOLUME=%s\nDATA_VOLUME=%s\nBASE_URL=%s\nEVIDENCE=%s\n' \
  "$NAME" "$CONFIG_VOLUME" "$DATA_VOLUME" "$BASE" "$EVIDENCE"
