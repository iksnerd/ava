#!/bin/bash
# Claude Code Notification hook, for a settings.json entry that points at this
# checkout. `ava hooks install` registers `ava hooks notify` itself.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

find_ava
[ -n "$AVA" ] || exit 0
# An ava older than `hooks` rejects the command. Say nothing then, rather than
# fail the hook. The payload on stdin goes straight through.
"$AVA" hooks notify 2>/dev/null
exit 0
