#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export ARCHS="${ARCHS:-arm64 x86_64}"
bash scripts/build.sh

VERSION="$(tr -d '\r\n' < "$ROOT/VERSION")"
case "$ARCHS" in
  "arm64 x86_64"|"x86_64 arm64"|universal)
    TARGET=darwin-universal
    LABEL=universal
    DMG_SRC="$ROOT/build/$TARGET/open-tj-$VERSION.dmg"
    ;;
  arm64)
    TARGET=darwin-arm64
    LABEL=arm64
    DMG_SRC="$ROOT/build/$TARGET/open-tj-$VERSION-arm64.dmg"
    ;;
  x86_64|amd64)
    TARGET=darwin-amd64
    LABEL=amd64
    DMG_SRC="$ROOT/build/$TARGET/open-tj-$VERSION-amd64.dmg"
    ;;
  *)
    echo "Unsupported ARCHS: $ARCHS" >&2
    exit 1
    ;;
esac

APP="$ROOT/build/$TARGET/Open TJ.app"
[[ -d "$APP" ]] || { echo "Missing $APP" >&2; exit 1; }

codesign --verify --deep --strict "$APP"
if [[ "$TARGET" == "darwin-universal" ]]; then
  EXE="$APP/Contents/MacOS/Open TJ"
  INFO="$(lipo -info "$EXE")"
  [[ "$INFO" == *"arm64"* && "$INFO" == *"x86_64"* ]] || {
    echo "Expected universal binary with arm64 and x86_64, got: $INFO" >&2
    exit 1
  }
fi

mkdir -p "$ROOT/dist/macos"
ZIP="OpenTJ-$VERSION-macos-$LABEL.zip"
rm -f "$ROOT/dist/macos/$ZIP" "$ROOT/dist/macos/$ZIP.sha256"
ditto -c -k --sequesterRsrc --keepParent "$APP" "$ROOT/dist/macos/$ZIP"
(cd "$ROOT/dist/macos" && shasum -a 256 "$ZIP" > "$ZIP.sha256")
printf 'Packaged ZIP: %s\n' "$ROOT/dist/macos/$ZIP"

if [[ -f "$DMG_SRC" ]]; then
  DMG="OpenTJ-$VERSION-macos-$LABEL.dmg"
  cp "$DMG_SRC" "$ROOT/dist/macos/$DMG"
  (cd "$ROOT/dist/macos" && shasum -a 256 "$DMG" > "$DMG.sha256")
  printf 'Packaged DMG: %s\n' "$ROOT/dist/macos/$DMG"
fi
