#!/usr/bin/env bash
set -euo pipefail
NAME="${FORTERIA_CONTAINER:-forteria-stage0}"
VERSION="${FORTERIA_VERSION:-0.1.0}"
PORT="${FORTERIA_PORT:-8080}"
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -p "127.0.0.1:$PORT:8080" -v forteria-config:/etc/forteria -v forteria-data:/var/lib/forteria --stop-timeout 45 "forteria:$VERSION"
printf 'Started %s; readiness: http://127.0.0.1:%s/health/ready\n' "$NAME" "$PORT"
