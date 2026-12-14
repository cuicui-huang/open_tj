#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Library/Android/sdk}}"
[[ -d "$SDK" ]] || { echo "ANDROID_HOME not found ($SDK)" >&2; exit 1; }

NDK_DIR="$(ls -d "$SDK/ndk"/* 2>/dev/null | sort -V | tail -n 1 || true)"
[[ -n "$NDK_DIR" ]] || { echo "Android NDK not found under $SDK/ndk" >&2; exit 1; }

PREBUILT_DIR="$(ls -d "$NDK_DIR/toolchains/llvm/prebuilt"/* 2>/dev/null | head -n 1 || true)"
ANDROID_CC="$PREBUILT_DIR/bin/aarch64-linux-android26-clang"
[[ -x "$ANDROID_CC" ]] || { echo "NDK clang not found at $ANDROID_CC" >&2; exit 1; }

CGO_ENABLED=1 GOOS=android GOARCH=arm64 CC="$ANDROID_CC" go vet ./...
go test -race ./native/android/... ./internal/platform/android/... ./internal/protocol/... ./internal/vpn/... ./internal/app/...
