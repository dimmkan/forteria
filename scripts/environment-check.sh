#!/usr/bin/env bash
set -euo pipefail
NAME="${FORTERIA_CONTAINER:-forteria-stage0}"
docker exec -i "$NAME" bash -s <<'CHECK'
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
curl --fail --silent --show-error "http://127.0.0.1:${FORTERIA_PORT:-8080}/health/live"
curl --fail --silent --show-error "http://127.0.0.1:${FORTERIA_PORT:-8080}/health/ready"
