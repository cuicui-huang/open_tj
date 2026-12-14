#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(tr -d '\r\n' < "$ROOT/VERSION")"
APK="${1:-$ROOT/dist/android/release/OpenTJ-$VERSION-android.apk}"
PKG="dev.opentj"
ACT="dev.opentj/dev.opentj.MainActivity"

test -s "$APK"
adb wait-for-device
until [[ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r\n')" == "1" ]]; do
  sleep 2
done

adb install -r "$APK"
adb shell am start -W -n "$ACT"
sleep 3
pid="$(adb shell pidof "$PKG" | tr -d '\r\n')"
test -n "$pid"

# Reinstall over existing app and verify cold relaunch still succeeds.
adb shell am force-stop "$PKG"
adb install -r "$APK"
adb shell am start -W -n "$ACT"
sleep 3
pid2="$(adb shell pidof "$PKG" | tr -d '\r\n')"
test -n "$pid2"
printf 'Android smoke passed for %s (%s)\n' "$PKG" "$VERSION"
