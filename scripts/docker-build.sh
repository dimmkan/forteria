#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${FORTERIA_VERSION:-0.1.0}"
REVISION="${FORTERIA_REVISION:-$(git -C "$ROOT" rev-parse HEAD)}"
docker build --build-arg "VERSION=$VERSION" --build-arg "REVISION=$REVISION" --tag "forteria:$VERSION" "$ROOT"
