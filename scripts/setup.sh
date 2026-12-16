#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOPROXY="https://proxy.golang.org,direct"
cd "$ROOT"
go mod download
npm --prefix web ci
mkdir -p .cache/development/secrets .cache/development/run .cache/development/repositories
if [ ! -s .cache/development/secrets/gitaly_token ]; then openssl rand -hex 32 > .cache/development/secrets/gitaly_token; fi
if [ ! -s .cache/development/secrets/workhorse.secret ]; then openssl rand -base64 32 > .cache/development/secrets/workhorse.secret; fi
if [ ! -s .cache/development/secrets/shell_token ]; then openssl rand -hex 32 > .cache/development/secrets/shell_token; fi
chmod 600 .cache/development/secrets/*
DEV_DIR="$ROOT/.cache/development"
sed "s|/tmp/forteria-development|$DEV_DIR|g" deploy/development/gitaly.toml > .cache/development/gitaly.toml
sed "s|/tmp/forteria-development|$DEV_DIR|g" deploy/development/workhorse.toml > .cache/development/workhorse.toml
cat > .cache/development/forteria.env <<EOF
FORTERIA_HTTP_ADDR=127.0.0.1:8080
FORTERIA_DATABASE_URL='postgres://forteria@localhost:5432/forteria?sslmode=disable'
FORTERIA_GITALY_SOCKET=$DEV_DIR/run/gitaly.socket
FORTERIA_GITALY_TOKEN_FILE=$DEV_DIR/secrets/gitaly_token
FORTERIA_WORKHORSE_HEALTH_SOCKET=$DEV_DIR/run/workhorse-health.socket
FORTERIA_DEPENDENCY_TIMEOUT=2s
FORTERIA_SHUTDOWN_TIMEOUT=15s
FORTERIA_ENV=development
FORTERIA_EXTERNAL_URL=http://127.0.0.1:8080
EOF
printf 'Development dependencies and secrets are ready. Docker runtime: scripts/docker-build.sh\n'
