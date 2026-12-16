#!/usr/bin/env bash
set -eEuo pipefail
export MSYS_NO_PATHCONV=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OLD_IMAGE="${FORTERIA_STAGE1_IMAGE:-forteria:0.2.0}"
NEW_IMAGE="${FORTERIA_IMAGE:-forteria:0.4.0}"
BASE_KIND="${FORTERIA_UPGRADE_BASE_KIND:-stage1}"
EXPECTED_BASE_REVISION="${FORTERIA_UPGRADE_BASE_REVISION:-55a6b24aa239bc74e3430546bdb933aa4841aaad}"
EXPECTED_MIGRATION_VERSION="${FORTERIA_EXPECTED_MIGRATION_VERSION:-000005}"
PORT="${FORTERIA_PORT:-18087}"
RUN_ID="${FORTERIA_E2E_RUN_ID:-$(date +%s)-$$}"
NAME="forteria-stage2-upgrade-$RUN_ID"
CONFIG="forteria-stage2-upgrade-config-$RUN_ID"
DATA="forteria-stage2-upgrade-data-$RUN_ID"
RESTORE_CONFIG="forteria-stage2-restored-config-$RUN_ID"
RESTORE_DATA="forteria-stage2-restored-data-$RUN_ID"
BASE="http://127.0.0.1:$PORT"
if ! command -v docker >/dev/null 2>&1 && [[ -x '/c/Program Files/Docker/Docker/resources/bin/docker.exe' ]]; then
  export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
fi
TMP="$(mktemp -d "${TMPDIR:-/tmp}/forteria-upgrade.XXXXXXXX")"
if pwd -W >/dev/null 2>&1; then TMP="$(cd "$TMP" && pwd -W)"; fi
chmod 700 "$TMP"
trap 'rm -rf "$TMP"' EXIT
json_number() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
json_string() { python -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
wait_ready() {
  local attempts=0
  until curl --disable --silent --fail "$BASE/health/ready" > "$TMP/ready.json"; do
    if [[ "$(docker inspect --format '{{.State.Running}}' "$NAME" 2>/dev/null || true)" == false ]]; then docker logs "$NAME"; exit 1; fi
    attempts=$((attempts + 1)); [[ "$attempts" -lt 90 ]] || { docker logs "$NAME"; exit 1; }; sleep 2
  done
}
run_image() {
  local image="$1" config="$2" data="$3"
  docker run -d --name "$NAME" --publish "127.0.0.1:$PORT:8080" \
    --volume "$config:/etc/forteria" --volume "$data:/var/lib/forteria" \
    --env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false --env FORTERIA_SIGNUP_ENABLED=true \
    --env FORTERIA_EXTERNAL_URL="$BASE" \
    --stop-timeout 45 "$image" > "$TMP/container-id"
  wait_ready
}
create_pat() {
  docker exec "$NAME" forteriactl pat create --user alice --name upgrade --scopes read_repository,write_repository --expires-at 2027-12-31T23:59:59Z > "$TMP/pat.json"
  chmod 600 "$TMP/pat.json"
  PAT="$(json_string token < "$TMP/pat.json")"
  [[ "$PAT" == forteria_pat_* ]] || exit 1
}
browser_auth() {
  local action="$1" user="$2" csrf
  curl --disable --silent --fail -b "$TMP/$user.preauth.cookies" -c "$TMP/$user.preauth.cookies" "$BASE/auth/csrf" > "$TMP/$user.preauth.json"
  csrf="$(json_string csrf_token < "$TMP/$user.preauth.json")"
  curl --disable --silent --show-error --fail -b "$TMP/$user.preauth.cookies" -c "$TMP/$user.cookies" \
    -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
    --data-binary "@$TMP/$user.$action.json" "$BASE/auth/$action" > "$TMP/$user.$action-response.json"
}
cat > "$TMP/askpass" <<'ASKPASS'
#!/usr/bin/env bash
case "$1" in *Username*) printf '%s\n' alice ;; *Password*) printf '%s\n' "$UPGRADE_PAT" ;; esac
ASKPASS
chmod 700 "$TMP/askpass"
export GIT_ASKPASS="$TMP/askpass" GIT_TERMINAL_PROMPT=0 GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0=

printf 'STEP=stage1-fixture\n'
[[ "$BASE_KIND" == stage1 || "$BASE_KIND" == stage2 ]] || { printf 'unsupported upgrade base kind\n' >&2; exit 1; }
[[ "$(docker image inspect "$OLD_IMAGE" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')" == "$EXPECTED_BASE_REVISION" ]] || {
  printf 'upgrade base image has unexpected OCI revision\n' >&2; exit 1;
}
BASE_ENV=()
if [[ "$BASE_KIND" == stage2 ]]; then
  BASE_ENV=(--env FORTERIA_ENV=development --env FORTERIA_SECURE_COOKIES=false --env FORTERIA_SIGNUP_ENABLED=true)
fi
docker run -d --name "$NAME" --publish "127.0.0.1:$PORT:8080" --volume "$CONFIG:/etc/forteria" --volume "$DATA:/var/lib/forteria" --stop-timeout 45 "${BASE_ENV[@]}" "$OLD_IMAGE" > "$TMP/container-id"
wait_ready
if [[ "$BASE_KIND" == stage2 ]]; then
  STAGE2_PASSWORD="$(python -c 'import secrets; print(secrets.token_urlsafe(24))')"
  python -c 'import json,sys; password=sys.argv[3]; json.dump({"username":"alice","email":"alice@example.invalid","name":"Alice","password":password},open(sys.argv[1],"w")); json.dump({"login":"alice","password":password,"next":"/groups"},open(sys.argv[2],"w"))' "$TMP/alice.register.json" "$TMP/alice.login.json" "$STAGE2_PASSWORD"
  python -c 'import json,sys; password=sys.argv[3]; json.dump({"username":"bob","email":"bob@example.invalid","name":"Bob","password":password},open(sys.argv[1],"w")); json.dump({"login":"bob","password":password,"next":"/groups"},open(sys.argv[2],"w"))' "$TMP/bob.register.json" "$TMP/bob.login.json" "$STAGE2_PASSWORD"
  chmod 600 "$TMP"/*.json
  browser_auth register alice
  browser_auth login alice
  browser_auth register bob
  browser_auth login bob
  ALICE_CSRF="$(json_string csrf_token < "$TMP/alice.login-response.json")"
  curl --disable --silent --show-error --fail -b "$TMP/alice.cookies" -H "X-CSRF-Token: $ALICE_CSRF" \
    -H 'Content-Type: application/json' --data '{"name":"Upgrade group","path":"upgrade-group","visibility":"private"}' \
    "$BASE/api/v4/groups" > "$TMP/upgrade-group.json"
  UPGRADE_GROUP_ID="$(json_number id < "$TMP/upgrade-group.json")"
  BOB_ID="$(json_number id < "$TMP/bob.register-response.json")"
  curl --disable --silent --show-error --fail -b "$TMP/alice.cookies" -H "X-CSRF-Token: $ALICE_CSRF" \
    -H 'Content-Type: application/json' --data '{"user_id":'$BOB_ID',"access_level":20}' \
    "$BASE/api/v4/groups/$UPGRADE_GROUP_ID/members" > "$TMP/upgrade-member.json"
fi
docker exec "$NAME" forteriactl project create --owner alice --path upgrade --name Upgrade --visibility private > "$TMP/project.json"
PROJECT_ID="$(json_number id < "$TMP/project.json")"
PROJECT_RELATIVE="$(json_string relative_path < "$TMP/project.json")"
create_pat
export UPGRADE_PAT="$PAT"
git clone "$BASE/alice/upgrade.git" "$TMP/repository" > "$TMP/clone.log" 2>&1
git -C "$TMP/repository" config user.name Upgrade
git -C "$TMP/repository" config user.email upgrade@example.invalid
git -C "$TMP/repository" checkout -B main
printf 'stage 1 fixture\n' > "$TMP/repository/README.md"
git -C "$TMP/repository" add README.md
git -C "$TMP/repository" commit -m 'Stage 1 fixture' > "$TMP/commit.log"
git -C "$TMP/repository" push -u origin main > "$TMP/push.log" 2>&1
FIXTURE_SHA="$(git -C "$TMP/repository" rev-parse HEAD)"
docker stop --time 45 "$NAME" > /dev/null
docker rm "$NAME" > /dev/null
printf 'STEP=upgrade-to-stage2\n'
run_image "$NEW_IMAGE" "$CONFIG" "$DATA"
[[ "$(docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -tAc "SELECT count(*) FROM schema_migrations WHERE version LIKE '000003%'" )" == 1 ]]
[[ "$(docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -tAc "SELECT count(*) FROM schema_migrations WHERE version LIKE '000004%'" )" == 1 ]]
[[ "$(docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -tAc "SELECT count(*) FROM schema_migrations WHERE version LIKE '$EXPECTED_MIGRATION_VERSION%'" )" == 1 ]]
[[ "$(docker exec "$NAME" psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -tAc "SELECT full_path FROM namespaces WHERE owner_id=1")" == alice ]]
if [[ "$BASE_KIND" == stage2 ]]; then
  [[ "$(curl --disable --silent -b "$TMP/alice.cookies" --output "$TMP/upgraded-user.json" --write-out '%{http_code}' "$BASE/api/v4/user")" == 200 ]]
  [[ "$(curl --disable --silent -b "$TMP/bob.cookies" --output "$TMP/upgraded-bob-user.json" --write-out '%{http_code}' "$BASE/api/v4/user")" == 200 ]]
  [[ "$(curl --disable --silent -b "$TMP/bob.cookies" --output "$TMP/upgraded-group.json" --write-out '%{http_code}' "$BASE/api/v4/groups/$UPGRADE_GROUP_ID")" == 200 ]]
  [[ "$(curl --disable --silent -b "$TMP/bob.cookies" --output "$TMP/upgraded-members.json" --write-out '%{http_code}' "$BASE/api/v4/groups/$UPGRADE_GROUP_ID/members")" == 200 ]]
  grep -q '"username":"bob"' "$TMP/upgraded-members.json"
  printf 'UPGRADE_STAGE2_GROUP_MEMBERSHIP=PASS\n'
  [[ "$(curl --disable --silent -b "$TMP/alice.cookies" -c "$TMP/alice.cookies" --output "$TMP/upgraded-csrf.json" --write-out '%{http_code}' "$BASE/auth/csrf")" == 200 ]]
  UPGRADED_CSRF="$(json_string csrf_token < "$TMP/upgraded-csrf.json")"
  [[ "$(curl --disable --silent -b "$TMP/alice.cookies" -H "X-CSRF-Token: $UPGRADED_CSRF" -H 'Content-Type: application/json' --data '{"name":"Upgraded","path":"upgraded-browser","visibility":"private"}' --output "$TMP/upgraded-group.json" --write-out '%{http_code}' "$BASE/api/v4/groups")" == 201 ]]
  printf 'UPGRADE_STAGE2_BROWSER_SESSION=PASS\n'
fi
[[ "$(docker exec "$NAME" forteriactl project get --id "$PROJECT_ID" | json_string relative_path)" == "$PROJECT_RELATIVE" ]]
git -C "$TMP/repository" fetch origin > "$TMP/upgrade-fetch.log" 2>&1
[[ "$(git -C "$TMP/repository" rev-parse origin/main)" == "$FIXTURE_SHA" ]]
printf 'after upgrade\n' >> "$TMP/repository/README.md"
git -C "$TMP/repository" add README.md
git -C "$TMP/repository" commit -m 'After stage 2 upgrade' > "$TMP/upgrade-commit.log"
git -C "$TMP/repository" push origin main > "$TMP/upgrade-push.log" 2>&1
UPGRADED_SHA="$(git -C "$TMP/repository" rev-parse HEAD)"
printf 'UPGRADE_STAGE1_PAT_GIT=PASS\n'
printf 'STEP=migration-locking\n'
docker exec "$NAME" sh -c '
  psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -c "SELECT pg_advisory_lock(741852963); SELECT pg_sleep(1)" & holder=$!
  sleep 0.2
  if psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 -c "SET lock_timeout = 100ms; SELECT pg_advisory_lock(741852963)"; then
    kill "$holder" 2>/dev/null || true
    exit 1
  fi
  wait "$holder"
' > "$TMP/migration-lock.log" 2>&1
printf 'MIGRATION_LOCK=PASS\n'
printf 'STEP=cold-backup\n'
docker stop --time 45 "$NAME" > /dev/null
docker rm "$NAME" > /dev/null
BACKUP_DIR="$ROOT/.cache/stage2-upgrade-backup-$RUN_ID"
mkdir -p "$BACKUP_DIR"
if pwd -W >/dev/null 2>&1; then
  BACKUP_DIR="$(cd "$BACKUP_DIR" && pwd -W)"
  BACKUP_DIR="${BACKUP_DIR//\\//}"
fi
docker run --rm --entrypoint tar --volume "$CONFIG:/source/config:ro" --volume "$DATA:/source/data:ro" --volume "$BACKUP_DIR:/backup" "$OLD_IMAGE" \
  -czf /backup/config-data.tar.gz -C /source config data
[[ -s "$BACKUP_DIR/config-data.tar.gz" ]] || { printf 'backup archive missing\n' >&2; exit 1; }
printf 'STEP=restore-new-volumes\n'
docker run --rm --entrypoint sh --volume "$RESTORE_CONFIG:/target/config" --volume "$RESTORE_DATA:/target/data" --volume "$BACKUP_DIR:/backup:ro" "$OLD_IMAGE" \
  -c 'tar -xzf /backup/config-data.tar.gz --strip-components=1 -C /target/config config && tar -xzf /backup/config-data.tar.gz --strip-components=1 -C /target/data data'
run_image "$NEW_IMAGE" "$RESTORE_CONFIG" "$RESTORE_DATA"
git clone "$BASE/alice/upgrade.git" "$TMP/restored-repository" > "$TMP/restored-clone.log" 2>&1
[[ "$(git -C "$TMP/restored-repository" rev-parse HEAD)" == "$UPGRADED_SHA" ]]
grep -q 'after upgrade' "$TMP/restored-repository/README.md"
printf 'COLD_BACKUP_RESTORE=PASS\n'
printf 'STEP=graceful-stop\n'
docker stop --time 45 "$NAME" > /dev/null
printf 'STAGE2_UPGRADE_E2E_RESULT=PASS\nBACKUP=%s\nRESTORED_CONTAINER=%s\n' "$BACKUP_DIR/config-data.tar.gz" "$NAME"
