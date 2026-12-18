#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOPROXY="https://proxy.golang.org,direct"
cd "$ROOT"
unformatted="$(gofmt -l cmd internal)"
if [[ -n "$unformatted" ]]; then
  printf 'Unformatted Go files:\n%s\nRun: gofmt -w cmd internal\n' "$unformatted" >&2
  exit 1
fi
go test ./...
go vet ./...
npm --prefix web ci
npm --prefix web run format:check
npm --prefix web run lint
npm --prefix web run typecheck
npm --prefix web run test
npm --prefix web run build:i18n
