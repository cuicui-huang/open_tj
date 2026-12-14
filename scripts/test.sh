#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

go test -race ./...
go vet ./...
if [[ "$(uname -s)" == "Darwin" ]]; then
  GOOS=darwin GOARCH=arm64 go vet ./...
  GOOS=darwin GOARCH=amd64 go vet ./...
fi

pnpm --dir frontend run build
pnpm --dir frontend test
