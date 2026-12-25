# Claude Code voice hooks

[← Back to the README](../README.md)

Wires Claude Code's `Notification` and `Stop` hooks to speak through the local
`mlx-engine` server, so you hear when Claude needs a decision or has finished a
turn without watching the terminal.

## Setup

The hooks live in this repo's `scripts/` directory, so they need a checkout,
even if `ava` itself came from a release.

1. **Install `ava`** on an Apple Silicon Mac with
   [Homebrew](https://brew.sh), unless you have it already:

   ```bash
   curl -fsSL https://raw.githubusercontent.com/iksnerd/ava/main/scripts/install.sh | bash
   ```

2. **Install what `ava` and the hooks call:**

   ```bash
   ~/.local/bin/ava setup
   brew install jq uv
   ```

3. **Clone the repo** to a folder you will keep, and build the hooks' Python
   environment. The hooks use the installed `ava`; if you run `make build`, the
   checkout's `bin/ava` wins over it.

   ```bash
   git clone https://github.com/iksnerd/ava.git
   cd ava
   make setup-voice-hooks
   ```

4. **Register the hooks** in `~/.claude/settings.json` (global, not
   per-project, so they fire in every Claude Code session). Replace
   `/path/to/ava` with your checkout, and merge with any hooks already there:

```json
{
  "hooks": {
    "Stop": [
      { "hooks": [{ "type": "command", "command": "bash /path/to/ava/scripts/hook-stop.sh" }] }
    ],
    "Notification": [
      {
        "matcher": "^(?!idle_prompt$)",
        "hooks": [{ "type": "command", "command": "bash /path/to/ava/scripts/hook-notify.sh" }]
      }
    ]
  }
}
```

5. **Check the voice:** `bash /path/to/ava/scripts/speak.sh "Hooks are set up"`.
   If you hear nothing, check that Ava is not muted.
6. **Check the hooks:** restart Claude Code, ask it anything, and wait for
   "Claude finished". `/hooks` inside Claude Code lists what it loaded.

The `matcher` skips the `idle_prompt` notification, which Claude Code sends about
a minute after a turn ends if you have not typed: the `Stop` hook has already
announced that turn. Permission requests and the other notifications are still
spoken. Remove the line to hear the reminder too.

Both hooks prefix what they speak with the repo's name (from the hook payload's
`cwd`), such as "my-app: Claude finished: ...", so overlapping sessions stay
distinguishable. They run in the background, so slow speech or summarization
never stalls Claude Code.

The scripts in `scripts/` are thin entry points: `speak.sh` checks the mute and
hands off to `ava speak --async`, and `hook-stop.sh` and `hook-notify.sh` do
their text processing in `scripts/voice_hooks/`. `repo-name.sh` resolves the repo
name, and `mlx-engine-server.sh` starts and stops the engine.

## Settings

Every setting below lives in `~/Library/Application Support/ava/config.json`
(edited live by the menu bar app) with `voice-defaults.json` as the
fallback for anything not yet in that file. An environment variable of the
matching name always overrides both, for one-off testing:

```bash
TTS_SPEED=1.0 ./scripts/speak.sh "test at normal speed"
```

| Config key | Env override | Default | Meaning |
|---|---|---|---|
| `muted` | none | `false` | Global kill switch, described below the table |
| `speed` | `TTS_SPEED` | 1.3 | Kokoro playback speed |
| `volume` | `TTS_VOLUME` | 1.0 | `afplay` volume |
| `voice` | none (2nd argument to `speak.sh`) | `af_heart` | Kokoro voice name |
| `sayRate` | `TTS_SAY_RATE` | 220 | `say` fallback words/min |
| `stopMaxChars` | `TTS_STOP_MAX_CHARS` | 600 | Length cap for Stop-hook messages |
| `notifyMaxChars` | `TTS_NOTIFY_MAX_CHARS` | 500 | Length cap for Notification messages |
| `llmSummary` | none | `false` | Summarize over-length Stop messages with Ollama instead of truncating |
| `summaryModel` | none | `qwen2.5:3b` | Ollama model used when `llmSummary` is on. If it is not installed, summarization falls back to truncation |
| `engineAutoStart` | none | `true` | Whether a hook may start `mlx-engine` on demand. `ava engine stop` and the menu bar Stop button set it to `false`; `engine start` sets it back. While off, speech falls back to macOS `say` |

A length cap of `0` or less means unlimited (the menu bar app's "No limit"
toggle sets it).

**Mute.** While `muted` is on, `speak.sh` exits before starting the server,
calling Ollama or playing anything, for every caller: both hooks, `Read Aloud`
and the menu bar app's Test/Preview buttons. `ava speak`, `a11y` and the MCP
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

## How `hook-stop.sh` decides what to say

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
- With the cap unlimited, the full message is spoken and never truncated.

If the `voice_hooks` call itself fails (venv not synced, `uv` not on `PATH`),
both hooks speak the raw message instead of staying silent. If you hear whole
responses or markdown noise, run `make setup-voice-hooks`.

## Requires

- `mlx-engine` running (auto-started on demand): see `../mlx-engine/README.md`.
- `jq`, `curl`, `python3`, `uv` on `PATH`.
- `make setup-voice-hooks` run once (creates `scripts/voice_hooks/.venv`).
- [Ollama](https://ollama.com) running locally, only if `llmSummary` is
  enabled (`ollama pull qwen2.5:3b` or whichever model `summaryModel` names).
