#!/bin/bash
# Builds AvaMenuBar (release) and packages it as a real double-clickable
# .app bundle at .build/Ava.app — then installs it to /Applications.
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REPO_ROOT="$(cd "$DIR/.." && pwd)"
cd "$DIR"

APP_NAME="Ava"
BUNDLE_ID="xyz.iksnerd.ava"
BIN_NAME="AvaMenuBar"
APP_DIR="$DIR/.build/$APP_NAME.app"
INSTALLED_APP="/Applications/$APP_NAME.app"
DMG_PATH="$DIR/.build/$APP_NAME.dmg"
# Relative to the repo root, as the Makefile requires. Not the checkout's bin/:
# the Claude hooks prefer a binary there over the installed one.
AVA_BUILD_DIR="AvaMenuBar/.build/ava-bin"

echo "🔨 Building release binary..."
swift build -c release
RELEASE_BIN="$(swift build -c release --show-bin-path)/$BIN_NAME"

echo "🔨 Building ava (bundled for Dictate — whisper.cpp, no extra setup)..."
# -trimpath keeps this machine's paths out of a binary that ships in the .dmg.
GOFLAGS="${GOFLAGS:-} -trimpath" make -C "$REPO_ROOT" build BUILD_DIR="$AVA_BUILD_DIR"

# The app reports the same version as the ava it bundles: 0.7.1 from tag
# v0.7.1, or 0.7.1-3-gabc1234 between tags.
APP_VERSION="$(git -C "$REPO_ROOT" describe --tags --always 2>/dev/null || echo 0.0.0)"
APP_VERSION="${APP_VERSION#v}"

echo "📦 Packaging $APP_NAME.app ($APP_VERSION)..."
rm -rf "$APP_DIR"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"
cp "$RELEASE_BIN" "$APP_DIR/Contents/MacOS/$BIN_NAME"
# The debug symbol table names every object file by its path under the
# builder's home directory.
strip -S "$APP_DIR/Contents/MacOS/$BIN_NAME"
cp "$DIR/Resources/AppIcon.icns" "$APP_DIR/Contents/Resources/AppIcon.icns"

# scripts/ + the ava binary get bundled so the app works from any
# checkout (Paths.swift resolves both relative to this Resources/ dir at
# runtime, falling back to the dev-checkout path only when unbundled).
# .venv/__pycache__ and the tool caches are excluded: per-machine and
# uv-managed — voice_hooks/ syncs its own fresh on first use, same as `make
# setup-voice-hooks` today. mlx-engine/ is deliberately NOT bundled: its venv
# alone is ~1.2GB. The app runs the engine `ava setup` installed (the app's Set
# up button runs that), and `ava speak` falls back to macOS `say` without it.
rsync -a --exclude '.venv' --exclude '__pycache__' --exclude '*.pyc' \
    --exclude '.pytest_cache' --exclude '.ruff_cache' \
    "$REPO_ROOT/scripts/" "$APP_DIR/Contents/Resources/scripts/"
cp "$REPO_ROOT/$AVA_BUILD_DIR/ava" "$APP_DIR/Contents/Resources/ava"

cat > "$APP_DIR/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key>
    <string>$APP_NAME</string>
    <key>CFBundleDisplayName</key>
    <string>$APP_NAME</string>
    <key>CFBundleIdentifier</key>
    <string>$BUNDLE_ID</string>
    <key>CFBundleExecutable</key>
    <string>$BIN_NAME</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>$APP_VERSION</string>
    <key>CFBundleVersion</key>
    <string>1</string>
    <key>LSUIElement</key>
    <true/>
    <key>LSMinimumSystemVersion</key>
    <string>13.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <!-- Dictate runs ava as a child, so macOS asks for these in this app's
         name and refuses without saying why when the key is missing. -->
    <key>NSMicrophoneUsageDescription</key>
    <string>Ava records from the microphone to transcribe what you dictate.</string>
    <key>NSAppleEventsUsageDescription</key>
    <string>Ava asks System Events to paste the dictated text at your cursor.</string>
    <key>NSServices</key>
    <array>
        <dict>
            <key>NSMenuItem</key>
            <dict>
                <key>default</key>
                <string>Read Aloud with Ava</string>
            </dict>
            <key>NSMessage</key>
            <string>readAloud</string>
            <key>NSPortName</key>
            <string>$APP_NAME</string>
            <key>NSSendTypes</key>
            <array>
                <string>public.utf8-plain-text</string>
                <string>NSStringPboardType</string>
            </array>
        </dict>
        <dict>
            <key>NSMenuItem</key>
            <dict>
                <key>default</key>
                <string>Toggle Ava Mute</string>
            </dict>
            <key>NSMessage</key>
            <string>toggleMute</string>
            <key>NSPortName</key>
            <string>$APP_NAME</string>
        </dict>
    </array>
</dict>
</plist>
PLIST

echo "✍️  Ad-hoc code signing..."
codesign --force --deep -s - "$APP_DIR"

echo "🚚 Installing to $INSTALLED_APP..."
rm -rf "$INSTALLED_APP"
cp -R "$APP_DIR" "$INSTALLED_APP"
codesign --force --deep -s - "$INSTALLED_APP"

echo "💿 Creating $APP_NAME.dmg..."
"$DIR/scripts/build-dmg.sh" "$APP_DIR" "$DIR/.build" \
    "Install $APP_NAME" "Drag $APP_NAME onto Applications" \
    "Not notarized. If macOS blocks it: System Settings > Privacy & Security > Open Anyway."

echo "✅ Installed. Launch with: open -a \"$APP_NAME\""
echo "   Note: after (re)installing, 'Read Aloud with Ava' can take a"
echo "   minute to appear in other apps' right-click Services menu — relaunching"
echo "   $APP_NAME (already done via NSUpdateDynamicServices on launch) usually"
echo "   surfaces it immediately; if not, log out and back in."
echo ""
echo "📀 $APP_NAME.dmg: $DMG_PATH"
echo "   No Developer ID — this is ad-hoc signed (codesign -s -), not notarized."
echo "   On another Mac, opening it shows Gatekeeper's standard \"Apple could"
echo "   not verify ... is free of malware\" warning (verified directly: a"
echo "   quarantined copy of this exact build gets blocked this way, not the"
echo "   harsher \"is damaged\" message). The recipient can either:"
echo "     - System Settings → Privacy & Security → scroll down → \"Open"
echo "       Anyway\" next to the blocked-app notice, confirm once more, or"
echo "     - xattr -cr \"/Applications/$APP_NAME.app\" (skips the dialog"
echo "       entirely — verified this actually launches clean afterward)."
