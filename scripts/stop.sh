#!/usr/bin/env bash
set -euo pipefail
NAME="${FORTERIA_CONTAINER:-forteria-stage1}"
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
  DOCKER+=(--context "$DOCKER_CONTEXT")
fi
"${DOCKER[@]}" stop --time 45 "$NAME"
