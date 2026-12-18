#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
NAME="${FORTERIA_CONTAINER:-forteria-stage1}"
VERSION="${FORTERIA_VERSION:-0.4.2}"
PORT="${FORTERIA_PORT:-18080}"
CONFIG_VOLUME="${FORTERIA_CONFIG_VOLUME:-forteria-stage1-config}"
DATA_VOLUME="${FORTERIA_DATA_VOLUME:-forteria-stage1-data}"
EXTERNAL_URL="${FORTERIA_EXTERNAL_URL:?set FORTERIA_EXTERNAL_URL to the trusted public origin}"
ENVIRONMENT="${FORTERIA_ENV:-production}"
SECURE_COOKIES="${FORTERIA_SECURE_COOKIES:-true}"
SIGNUP_ENABLED="${FORTERIA_SIGNUP_ENABLED:-false}"
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
  DOCKER+=(--context "$DOCKER_CONTEXT")
fi
"${DOCKER[@]}" run -d --name "$NAME" -p "127.0.0.1:$PORT:8080" -v "$CONFIG_VOLUME:/etc/forteria" -v "$DATA_VOLUME:/var/lib/forteria" --env FORTERIA_ENV="$ENVIRONMENT" --env FORTERIA_SECURE_COOKIES="$SECURE_COOKIES" --env FORTERIA_SIGNUP_ENABLED="$SIGNUP_ENABLED" --env FORTERIA_EXTERNAL_URL="$EXTERNAL_URL" --stop-timeout 45 "forteria:$VERSION"
printf 'Started %s; readiness: http://127.0.0.1:%s/health/ready\n' "$NAME" "$PORT"
