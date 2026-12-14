#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

: "${SIGN_IDENTITY:?Set SIGN_IDENTITY to your Developer ID Application identity}"
: "${NOTARY_PROFILE:?Set NOTARY_PROFILE to a notarytool Keychain profile}"
[[ "$SIGN_IDENTITY" == 'Developer ID Application:'* ]] || {
  echo 'Developer ID Application certificate required' >&2
  exit 1
}

export ARCHS="${ARCHS:-arm64 x86_64}"
bash scripts/test.sh
bash scripts/package.sh

VERSION="$(tr -d '\r\n' < "$ROOT/VERSION")"
case "$ARCHS" in
  "arm64 x86_64"|"x86_64 arm64"|universal)
    TARGET=darwin-universal
    LABEL=universal
    ;;
  arm64)
    TARGET=darwin-arm64
    LABEL=arm64
    ;;
  x86_64|amd64)
    TARGET=darwin-amd64
    LABEL=amd64
    ;;
  *)
    echo "Unsupported ARCHS: $ARCHS" >&2
    exit 1
    ;;
esac

APP="$ROOT/build/$TARGET/Open TJ.app"
ZIP_NAME="OpenTJ-$VERSION-macos-$LABEL.zip"
ZIP_PATH="$ROOT/dist/macos/$ZIP_NAME"
DMG_NAME="OpenTJ-$VERSION-macos-$LABEL.dmg"
DMG_PATH="$ROOT/dist/macos/$DMG_NAME"

xcrun notarytool submit "$ZIP_PATH" --keychain-profile "$NOTARY_PROFILE" --wait
xcrun stapler staple "$APP"
xcrun stapler validate "$APP"
spctl --assess --type execute --verbose=2 "$APP"

rm -f "$ZIP_PATH" "$ZIP_PATH.sha256"
ditto -c -k --sequesterRsrc --keepParent "$APP" "$ZIP_PATH"
(cd "$ROOT/dist/macos" && shasum -a 256 "$ZIP_NAME" > "$ZIP_NAME.sha256")

if [[ -f "$DMG_PATH" ]]; then
  codesign --force --sign "$SIGN_IDENTITY" --timestamp "$DMG_PATH"
  xcrun notarytool submit "$DMG_PATH" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$DMG_PATH"
  xcrun stapler validate "$DMG_PATH"
  (cd "$ROOT/dist/macos" && shasum -a 256 "$DMG_NAME" > "$DMG_NAME.sha256")
fi

echo "Notarized release: $ZIP_PATH"
