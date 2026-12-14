#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
NAME="${FORTERIA_CONTAINER:-forteria-stage1}"
PORT="${FORTERIA_PORT:-18080}"
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
  DOCKER+=(--context "$DOCKER_CONTEXT")
fi
"${DOCKER[@]}" exec -i "$NAME" bash -s <<'CHECK'
set -euo pipefail
gitaly --version
gitaly configuration validate < /etc/forteria/gitaly.toml
gitlab-workhorse -version
psql -h /var/lib/forteria/run/postgresql -U forteria -d forteria -v ON_ERROR_STOP=1 -c 'SELECT 1'
database="forteria_check_$$"
createdb -h /var/lib/forteria/run/postgresql -U postgres "$database"
trap 'dropdb -h /var/lib/forteria/run/postgresql -U postgres --if-exists "$database"' EXIT
psql -h /var/lib/forteria/run/postgresql -U postgres -d "$database" -v ON_ERROR_STOP=1 -c 'CREATE TABLE environment_check(id integer PRIMARY KEY); INSERT INTO environment_check VALUES (1); SELECT * FROM environment_check;'
dropdb -h /var/lib/forteria/run/postgresql -U postgres "$database"
trap - EXIT
CHECK
curl --disable --fail --silent --show-error "http://127.0.0.1:$PORT/health/live"
curl --disable --fail --silent --show-error "http://127.0.0.1:$PORT/health/ready"
