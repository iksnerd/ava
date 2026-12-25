#!/bin/bash
# Speak text through `ava speak`: Kokoro on the local mlx-engine, falling back
# to macOS `say`, under the global mute and the shared playback lock.
#
# Usage: speak.sh "text to speak" [voice]
#
# The menu bar app's entry point. Everything past the mute check belongs to
# internal/speaker: a second player here would miss fixes made to that one.
#
# Returns at once (`--async`), so it never stalls its caller.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

TEXT="$1"
VOICE="${2:-}"

if [ -z "$TEXT" ]; then
    echo "Usage: $0 \"text to speak\" [voice]" >&2
    exit 1
fi

# `ava speak` warns on stderr while muted; stay quiet instead.
if voice_is_muted; then
    exit 0
fi

find_ava
if [ -z "$AVA" ]; then
    echo "speak.sh: no ava binary to speak with. Run \`make build\` in this checkout," >&2
    echo "or install a release (see docs/getting-started.md)." >&2
    exit 1
fi

args=(speak --async)
[ -n "$VOICE" ] && args+=(--voice "$VOICE")
exec "$AVA" "${args[@]}" -- "$TEXT"
