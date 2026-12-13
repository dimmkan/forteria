#!/usr/bin/env bash
set -euo pipefail
NAME="${FORTERIA_CONTAINER:-forteria-stage0}"
docker stop --time 45 "$NAME"
