#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${FORTERIA_VERSION:-0.3.0}"
REVISION="${FORTERIA_REVISION:-$(git -C "$ROOT" rev-parse HEAD)}"
DOCKER=(docker)
if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
  DOCKER+=(--context "$DOCKER_CONTEXT")
fi
"${DOCKER[@]}" build --build-arg "VERSION=$VERSION" --build-arg "REVISION=$REVISION" --tag "forteria:$VERSION" "$ROOT"
