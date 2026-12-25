#!/bin/bash
# Installs the ava CLI binary from a GitHub release.
#
# Run it rather than downloading in a browser, and Gatekeeper never enters the
# picture: macOS attaches com.apple.quarantine only when an app that opts into
# it does the download, which browsers do and curl and gh do not. Verified on
# macOS 27 — and verified the other way too: quarantine *does* survive
# `tar xzf` there, so extracting a browser-downloaded archive in a terminal
# does not launder it, whatever older advice says.
#
# That matters more than it sounds. The binary is unsigned (signing for
# distribution needs an Apple Developer Program membership this project does
# not have), and a quarantined unsigned binary run from a shell is killed
# outright: exit 137, no message on stdout or stderr, nothing to search for.
#
# Usage:
#   bash scripts/install.sh              # latest release
#   bash scripts/install.sh v0.7.0       # a specific tag (0.6.0 or later)
#   AVA_BIN=~/bin bash scripts/install.sh
set -euo pipefail

REPO="iksnerd/ava"
BIN_DIR="${AVA_BIN:-$HOME/.local/bin}"
TAG="${1:-}"

if [ "$(uname -s)" != "Darwin" ] || [ "$(uname -m)" != "arm64" ]; then
    echo "❌ ava is macOS on Apple Silicon only."
    echo "   It shells out to afplay, pbcopy, osascript and sox, and the TTS"
    echo "   engine is MLX, which has no Intel build."
    exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# gh first, when it is signed in. gh that is installed but never signed in
# refuses to download even from a public repo, so it falls through to curl,
# which needs nothing.
if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
    echo "⬇️  Fetching the release with gh..."
    # A release tagged before the GoReleaser job existed carries notes and no
    # binaries, and gh's own "no assets to download" does not say which release
    # it looked at or what to do about it.
    if ! gh release download ${TAG:+"$TAG"} --repo "$REPO" --dir "$tmp" \
        --pattern '*.tar.gz' --pattern 'checksums.txt' 2>"$tmp/gh.err"; then
        if grep -q "no assets" "$tmp/gh.err"; then
            echo "❌ Release ${TAG:-(latest)} has no binaries attached."
            echo "   Releases tagged before the build job existed carry notes only."
            echo "   Pick a newer tag, or see CONTRIBUTING.md on cutting a release."
        else
            sed 's/^/   /' "$tmp/gh.err"
        fi
        exit 1
    fi
elif command -v curl >/dev/null 2>&1; then
    # Where the latest-release page redirects, not the API, which stops
    # anonymous callers after 60 requests an hour. `|| true` so a failed curl
    # reaches the message below instead of ending the script under set -e.
    [ -n "$TAG" ] || TAG="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" |
        sed -n 's#.*/releases/tag/##p')" || true
    if [ -z "$TAG" ]; then
        echo "❌ Could not work out the latest tag. Check the network and re-run,"
        echo "   or pass a tag: bash scripts/install.sh vX.Y.Z"
        exit 1
    fi
    version="${TAG#v}"
    echo "⬇️  Downloading $TAG..."
    base="https://github.com/$REPO/releases/download/$TAG"
    # Keep the published file name: checksums.txt lists the archive by that
    # name, and saving it as anything else left the check nothing to verify.
    asset="ava_${version}_darwin_arm64.tar.gz"
    curl -fsSL -o "$tmp/$asset" "$base/$asset"
    curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
else
    echo "❌ Neither gh nor curl is available to download with."
    exit 1
fi

archive="$(find "$tmp" -name '*.tar.gz' -maxdepth 1 | head -1)"
if [ -z "$archive" ]; then
    echo "❌ The release carried no .tar.gz. Has a release been published yet?"
    exit 1
fi

# Verify before extracting, not after: an archive that fails its checksum
# should never have had its contents on disk.
if [ -f "$tmp/checksums.txt" ]; then
    echo "🔍 Verifying checksum..."
    (cd "$tmp" && shasum -a 256 -c --ignore-missing checksums.txt >/dev/null) || {
        echo "❌ Checksum mismatch — refusing to install."
        exit 1
    }
    echo "✅ Checksum verified."
else
    echo "⚠️  No checksums.txt in the release; installing unverified."
fi

# An ava already there may have started an engine that is still running.
is_upgrade=false
[ -e "$BIN_DIR/ava" ] && is_upgrade=true

tar xzf "$archive" -C "$tmp"
# Without this an upgrade leaves the old ava in place, and it passes the
# version check below.
if [ ! -f "$tmp/ava" ]; then
    echo "❌ The release archive has no ava binary; nothing was installed."
    exit 1
fi
mkdir -p "$BIN_DIR"
install -m 0755 "$tmp/ava" "$BIN_DIR/ava"
# Belt and braces: nothing above should have set quarantine, and if
# something did, the failure it causes is a silent kill with no message.
xattr -d com.apple.quarantine "$BIN_DIR/ava" 2>/dev/null || true
echo "✅ Installed ava to $BIN_DIR"

if ! version_line="$("$BIN_DIR/ava" --version)"; then
    echo "❌ $BIN_DIR/ava was installed but does not run."
    exit 1
fi

echo ""
echo "$version_line"
# The commands printed below have to work as typed, and ~/.local/bin is not on
# macOS's default PATH.
ava_cmd="ava"
case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *)  ava_cmd="$(printf '%q' "$BIN_DIR/ava")"
        echo "⚠️  $BIN_DIR is not on your PATH. To type just \`ava\`, run this and open a new terminal:"
        echo "      echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.zshrc" ;;
esac
if [ "$is_upgrade" = true ]; then
    echo "If the Kokoro engine is running, restart it:"
    echo "      $ava_cmd engine stop && $ava_cmd engine start"
fi
echo "Next: $ava_cmd setup"
echo "   Installs sox, whisper-cli, the speech model and the Kokoro TTS engine."
