# Claude Code voice hooks

[← Back to the README](../README.md)

Wires Claude Code's `Notification` and `Stop` hooks to speak through the local
`mlx-engine` server, so you hear when Claude needs a decision or has finished a
turn without watching the terminal.

## Setup

The hooks are part of the `ava` binary, so no clone of this repo is needed.

1. **Install `ava`** on an Apple Silicon Mac with
   [Homebrew](https://brew.sh), unless you have it already, then what it needs:

   ```bash
   curl -fsSL https://raw.githubusercontent.com/iksnerd/ava/main/scripts/install.sh | bash
   ~/.local/bin/ava setup
   ```

2. **Register the hooks:**

   ```bash
   ~/.local/bin/ava hooks install
   ```

   With only the menu bar app installed, run
   `/Applications/Ava.app/Contents/Resources/ava hooks install` instead.

3. **Check the voice:** `~/.local/bin/ava speak "Hooks are set up"`. If you hear
   nothing, check that Ava is not muted.
4. **Check the hooks:** restart Claude Code, ask it anything, and wait for
   "Claude finished". `/hooks` inside Claude Code lists what it loaded, and
   `ava hooks status` shows what is registered.

### What `ava hooks install` writes

It adds a `Stop` and a `Notification` entry to Claude Code's user settings,
`~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR/settings.json`), so they fire
in every session. The command is the full path of the `ava` you ran it with:

```json
{
  "hooks": {
    "Stop": [
      { "hooks": [{ "type": "command", "command": "/path/to/ava hooks stop" }] }
    ],
    "Notification": [
      {
        "matcher": "^(?!idle_prompt$)",
        "hooks": [{ "type": "command", "command": "/path/to/ava hooks notify" }]
      }
    ]
  }
}
```

Your other settings and hooks stay, in the order you had them. Earlier `ava`
entries are replaced, including the `hook-stop.sh` and `hook-notify.sh` ones
from a clone, so nothing is spoken twice. Before its first change it copies the
file to `settings.json.ava-backup`. A file that is not valid JSON is left alone.
Run it again after moving `ava`.

The `matcher` skips the `idle_prompt` notification, which Claude Code sends about
a minute after a turn ends if you have not typed: the `Stop` hook has already
announced that turn. Permission requests and the other notifications are still
spoken. Remove the line to hear the reminder too; running `install` again puts
it back.

`ava hooks uninstall` removes `ava`'s entries and nothing else.
`ava hooks status` takes `--json`, and `--check` to exit non-zero unless both
hooks are registered.

Both hooks prefix what they speak with the repo's name (from the hook payload's
`cwd`), such as "my-app: Claude finished: ...", so overlapping sessions stay
distinguishable. They return at once and do the work in a background process, so
slow speech or summarization never stalls Claude Code.

`scripts/hook-stop.sh` and `scripts/hook-notify.sh` remain for settings that
still point at a clone. They hand off to `ava hooks`, and say nothing if the
`ava` they find is too old to have it.

## Settings

Every setting below lives in `~/Library/Application Support/ava/config.json`
(edited live by the menu bar app) with `voice-defaults.json` as the
fallback for anything not yet in that file. An environment variable of the
matching name always overrides both, for one-off testing:

```bash
TTS_SPEED=1.0 ava speak "test at normal speed"
```

| Config key | Env override | Default | Meaning |
|---|---|---|---|
| `muted` | none | `false` | Global kill switch, described below the table |
| `speed` | `TTS_SPEED` | 1.3 | Kokoro playback speed |
| `volume` | `TTS_VOLUME` | 1.0 | `afplay` volume |
| `voice` | none (`ava speak --voice`) | `af_heart` | Kokoro voice name |
| `sayRate` | `TTS_SAY_RATE` | 220 | `say` fallback words/min |
| `stopMaxChars` | `TTS_STOP_MAX_CHARS` | 600 | Length cap for Stop-hook messages |
| `notifyMaxChars` | `TTS_NOTIFY_MAX_CHARS` | 500 | Length cap for Notification messages |
| `llmSummary` | none | `false` | Summarize over-length Stop messages with Ollama instead of truncating |
| `summaryModel` | none | `qwen2.5:3b` | Ollama model used when `llmSummary` is on. If it is not installed, summarization falls back to truncation |
| `engineAutoStart` | none | `true` | Whether a hook may start `mlx-engine` on demand. `ava engine stop` and the menu bar Stop button set it to `false`; `engine start` sets it back. While off, speech falls back to macOS `say` |

A length cap of `0` or less means unlimited (the menu bar app's "No limit"
toggle sets it).

**Mute.** While `muted` is on, nothing starts the server, calls Ollama or plays
anything: not the hooks, `Read Aloud` or the menu bar app's Test/Preview
buttons. `ava speak`, `a11y` and the MCP
`speak` tool honour it too and say so rather than reporting success. Toggle it
from the menu bar app, or system-wide with the `Toggle Ava Mute` Service (see
`../AvaMenuBar/README.md`).

## Shorter announcements

Announcements play one at a time, so with several sessions open they queue, and
a long one delays everything behind it. To keep each to a few seconds, turn on
summaries and lower the cap:

```bash
ollama pull qwen2.5:3b
```

Then set these two keys in `~/Library/Application Support/ava/config.json`,
keeping any others. Create the file if it does not exist. The menu bar app
changes the same settings.

```json
{ "llmSummary": true, "stopMaxChars": 200 }
```

## How `ava hooks stop` decides what to say

It speaks the reply Claude Code passes to the hook (`last_assistant_message`).
Only when that field is missing does it read the transcript file, which can lag
a message behind.

- A message under `stopMaxChars` is spoken verbatim.
- A longer one is summarized by the local Ollama daemon
  (`http://127.0.0.1:11434`) when `llmSummary` is on, to roughly the cap's
  spoken length. A question that ends the message is read after the summary,
  word for word.
- If summarization is off, fails or times out, the message is truncated at
  `stopMaxChars`, always keeping its last sentence.
- With the cap unlimited, the message is never truncated. With summaries on, one
  over 800 characters is still summarized.

## Requires

- `mlx-engine`, installed by `ava setup` and started on demand: see
  `../mlx-engine/README.md`. Without it the hooks speak with macOS `say`.
- [Ollama](https://ollama.com) running locally, only if `llmSummary` is
  enabled (`ollama pull qwen2.5:3b` or whichever model `summaryModel` names).
