#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

VERSION="$(tr -d '\r\n' < "$ROOT/VERSION")"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]{1,2}\.[0-9]{1,2}$ ]] || {
  echo "Invalid VERSION: $VERSION (expected major.minor.patch with 1-2 digits per segment)" >&2
  exit 1
}

command -v go >/dev/null || { echo "go is required" >&2; exit 1; }
command -v node >/dev/null || { echo "node is required" >&2; exit 1; }
command -v pnpm >/dev/null || { echo "pnpm is required" >&2; exit 1; }

if [[ -z "${JAVA_HOME:-}" ]] && command -v brew >/dev/null && brew --prefix openjdk@17 >/dev/null 2>&1; then
  JAVA_HOME="$(brew --prefix openjdk@17)/libexec/openjdk.jdk/Contents/Home"
  export JAVA_HOME
fi
if [[ -z "${ANDROID_HOME:-}" ]] && [[ -d "$HOME/Library/Android/sdk" ]]; then
  export ANDROID_HOME="$HOME/Library/Android/sdk"
fi

echo "Go: $(go version)"
echo "Node: $(node -v), pnpm: $(pnpm -v)"
pnpm --dir frontend install --frozen-lockfile || pnpm --dir frontend install
go tool mygo generate
go tool mygo doctor
