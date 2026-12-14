#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

VERSION="$(tr -d '\r\n' < "$ROOT/VERSION")"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]{1,2}\.[0-9]{1,2}$ ]] || {
  echo "Invalid VERSION: $VERSION" >&2
  exit 1
}

if [[ -z "${JAVA_HOME:-}" ]] && command -v brew >/dev/null && brew --prefix openjdk@17 >/dev/null 2>&1; then
  JAVA_HOME="$(brew --prefix openjdk@17)/libexec/openjdk.jdk/Contents/Home"
  export JAVA_HOME
fi
if [[ -z "${ANDROID_HOME:-}" ]] && [[ -d "$HOME/Library/Android/sdk" ]]; then
  export ANDROID_HOME="$HOME/Library/Android/sdk"
fi
SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
[[ -d "$SDK" ]] || { echo "ANDROID_HOME not found" >&2; exit 1; }

BUILD_TOOLS_DIR="$(ls -d "$SDK/build-tools"/* 2>/dev/null | sort -V | tail -n 1 || true)"
[[ -n "$BUILD_TOOLS_DIR" && -x "$BUILD_TOOLS_DIR/aapt2" && -x "$BUILD_TOOLS_DIR/zipalign" ]] || {
  echo "Android SDK build-tools with aapt2 & zipalign required" >&2
  exit 1
}

copy_with_sha() {
  local src="$1" dir="$2" name="$3"
  mkdir -p "$dir"
  cp "$src" "$dir/$name"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$dir" && sha256sum "$name" > "$name.sha256")
  else
    (cd "$dir" && shasum -a 256 "$name" > "$name.sha256")
  fi
  printf 'Android %s: %s/%s\n' "$MODE" "$dir" "$name"
}

MODE="${1:-debug}"
case "$MODE" in
  debug)
    go tool mygo build -debug -platform android
    copy_with_sha "$ROOT/build/android/open-tj-$VERSION.apk" \
      "$ROOT/dist/android/debug" "OpenTJ-$VERSION-android-debug.apk"
    ;;
  release)
    go tool mygo build -platform android
    APK_SRC="$ROOT/build/android/open-tj-$VERSION.apk"
    AAB_SRC="$ROOT/build/android/open-tj-$VERSION.aab"
    [[ -s "$APK_SRC" ]] || { echo "Missing $APK_SRC" >&2; exit 1; }

    BADGING="$("$BUILD_TOOLS_DIR/aapt2" dump badging "$APK_SRC")"
    if [[ "$BADGING" == *"application-debuggable"* ]]; then
      echo "Refusing to package a debuggable APK as release" >&2
      exit 1
    fi
    "$BUILD_TOOLS_DIR/zipalign" -P 16 -c 4 "$APK_SRC"

    copy_with_sha "$APK_SRC" "$ROOT/dist/android/unsigned" "OpenTJ-$VERSION-android-unsigned.apk"
    if [[ -s "$AAB_SRC" ]]; then
      copy_with_sha "$AAB_SRC" "$ROOT/dist/android/unsigned" "OpenTJ-$VERSION-android-unsigned.aab"
    fi
    ;;
  *)
    echo "Usage: $0 [debug|release]" >&2
    exit 1
    ;;
esac
