#!/usr/bin/env bash
set -euo pipefail
VERSION="${FORTERIA_VERSION:-0.1.0}"
"$(dirname "${BASH_SOURCE[0]}")/docker-build.sh"
"$(dirname "${BASH_SOURCE[0]}")/docker-run.sh"
