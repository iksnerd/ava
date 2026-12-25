#!/bin/bash
# Make a drag-to-Applications disk image from a built .app. No Finder scripting, so no Automation prompt.
# The file is <out-dir>/<App>.dmg, with no version: `make release-dmg` uploads it
# by that name and the README links to it. The volume name carries the version.
# Usage: build-dmg.sh <path/to/App.app> <out-dir> ["Title" "Subtitle" "Footer"]
# Needs: uv (fetches dmgbuild and Pillow), tiffutil (ships with macOS).
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_PATH="$1"; OUT_DIR="$2"
NAME="$(basename "$APP_PATH" .app)"
VERSION="$(/usr/libexec/PlistBuddy -c 'Print CFBundleShortVersionString' "$APP_PATH/Contents/Info.plist")"
TITLE="${3:-Install $NAME}"; SUB="${4:-Drag $NAME onto Applications}"; FOOT="${5:-}"
ART="$OUT_DIR/dmg-art"; OUT="$OUT_DIR/$NAME.dmg"
rm -rf "$ART" "$OUT"; mkdir -p "$OUT_DIR"
uv run --quiet --with pillow python3 "$HERE/make-dmg-background.py" "$ART" "$TITLE" "$SUB" "$FOOT"
tiffutil -cathidpicheck "$ART/background.png" "$ART/background@2x.png" -out "$ART/background.tiff"
uv run --quiet --with dmgbuild dmgbuild -s "$HERE/dmg-settings.py" \
  -D app="$APP_PATH" -D background="$ART/background.tiff" "$NAME $VERSION" "$OUT"
echo "$OUT"
