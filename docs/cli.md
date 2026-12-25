# CLI reference

Every command `ava` accepts. For the MCP server see
[`mcp.md`](mcp.md); for `ava monitor` see [`monitor.md`](monitor.md).

← [Back to the README](../README.md)

## Dictate

The bare command records, transcribes, copies, and pastes.

```bash
ava
```

| Flag | Default | Does |
|---|---|---|
| `--model` | `small` if installed, else `base` | `tiny` (74MB, fastest), `base` (141MB) or `small` (181MB, most accurate, slowest) |
| `--lang` | `en` | Language code: `en`, `es`, `fr`, `de`, … |
| `--beam-size` | whisper's (5) | Beam width; lower is faster and less accurate. See [tuning](tuning.md#whispercpp-speech-to-text) |
| `--context` | none | Path to a context file (see below) |
| `--output` | none | Also write the transcript to this file |
| `--dir` | none | Change to this directory before anything else, so a relative `--context` or `--output` path resolves from it. It does not move where the text is pasted |
| `--no-paste` | off | Copy to the clipboard but don't paste |
| `--no-sound` | off | No audio cues |
| `--verbose` | `true` | Status messages; `--quiet` is the inverse |
| `--version`, `-v` | none | Print the version and exit (`--version --json` for `{"version":...}`) |

```bash
ava --dir ~/projects/app --lang en --model base --output transcript.txt
```

A recording ends after 1.2 seconds of quiet, or at 120 seconds, and what was captured is transcribed. Speech that other sessions ask for while the mic is open plays afterwards.

Ctrl+C while recording stops the recording and transcribes what was captured. A second Ctrl+C cancels instead. While transcribing, the first Ctrl+C only says that it is still working and the second cancels. SIGTERM, or closing the terminal (SIGHUP), cancels at any point before the text is delivered.

## Speak

Kokoro through the local server, falling back to macOS `say` when it's down.

**If the Kokoro engine is not running, `speak` starts it.** That is a Python
process of about 1.2 GB, and it keeps running after the command returns. Stop it
with `ava engine stop`, or `ava engine stop --keep-autostart` to stop it without
disarming auto-start for the hooks (see [Engine server](#engine-server)). With no
engine script to start, `speak` uses `say` and says so on stderr.

Speech goes through the same mute switch, activity markers and playback lock as
the voice hooks, so speech from different sources queues instead of overlapping.
While the menu bar app's global Mute is on, `speak` prints a notice and plays
nothing.

```bash
ava speak "build finished"
git log -1 --format=%s | ava speak     # no arguments: reads stdin
ava speak --voice bf_emma --speed 0.9 "slower, british"
ava speak --async "don't wait for playback"
ava speak --out scene1.wav "Once upon a time"   # save a WAV, play nothing
ava speak --out scene1.wav --timings scene1.json --split sentence < script.txt
ava speak --out-dir scenes < script.txt        # a WAV per line, plus a manifest
```

| Flag | Does |
|---|---|
| `--voice` | A voice id from `ava voices`; several comma-separated ids blend as an average ([tuning](tuning.md#blending-is-an-average-and-it-is-not-limited-to-two)) |
| `--speed` | Rate multiplier, overriding the configured one |
| `--async` | Return as soon as playback starts |
| `--out` | Save the speech as a WAV file instead of playing it. Ignores the mute, has no `say` fallback (a down engine is an error and leaves no file), and cannot be combined with `--async` |
| `--timings` | With `--out`, also write where each segment of the text sits in the audio, as JSON: `[{"start_ms": 0, "end_ms": 2000, "text": "…"}]`. Both files come from one synthesis, so the times are exact |
| `--split` | With `--out` or `--out-dir`, how segments are cut: `line` (the default) or `sentence` |
| `--out-dir` | Speak each non-blank line of the text into its own WAV in this directory, numbered `001.wav`, `002.wav`, and write `manifest.json` last. Cannot be combined with `--out`, `--timings` or `--async` |
| `--server-url` | Point at an mlx-engine somewhere other than `127.0.0.1:8765` |
| `--trace` | Print how long each stage took to stderr: settings load, engine check, engine auto-start (only if it happened), synthesis, playback wait, and the total. Stdout is unchanged |

A script that needs more than `--out` can talk to the engine directly: see [the engine API](engine-api.md).

`--out-dir` reads the script the way `speak` always does, from stdin or the arguments, and does not take a file name (`ava speak lines.txt` would say the words "lines.txt"), so use `< script.txt`. The manifest is a list of `{"line", "file", "text", "duration_ms", "segments"}`, where `line` is the line's number in the script with blank lines counted and `segments` are the caption times within that file. Everything is rendered before anything is written, so a failing line writes no files and the error names it. Files with the same names are overwritten, so regenerating a script replaces the old scenes.

```bash
ava stop       # cancel speech from any source, including the hooks
ava voices     # ids, accents, and which one is current (--json for scripts)
```

## Transcribe a file

```bash
ava transcribe meeting.wav
ava transcribe --lang es clip.wav
ava transcribe --output notes.txt meeting.wav
ava transcribe --format srt --output meeting.srt meeting.wav
```

Takes a WAV file. Same `--model`, `--lang` and `--beam-size` as dictation.

`--output` writes the transcript to that file as well as printing it. If the
file cannot be written (a missing directory, no permission), `ava transcribe`
reports the error and exits non-zero.

`--format` is `text` (the default), or `srt`, `vtt` or `json` for captions that
carry each segment's start and end time. `json` is an array of `start_ms`,
`end_ms` and `text`.

`--trace` prints the wall-clock time of each stage to stderr, one line per
stage and a final total, and leaves stdout alone:

```
trace  audio check       0 ms
trace  model resolve     0 ms
trace  whisper-cli     312 ms
trace  whisper load     98 ms
trace  whisper encode  171 ms
trace  whisper decode   23 ms
trace  output write      0 ms
trace  total           314 ms
```

The `whisper load`, `encode` and `decode` lines are whisper-cli's own figures,
shown when it reports them. They are part of the `whisper-cli` time, not
added to it.

## Narrate an accessibility tree

Renders a Chrome accessibility tree as the announcements a screen reader would
make, and speaks them. Feed it
[chrome-devtools MCP](https://github.com/ChromeDevTools/chrome-devtools-mcp)'s
`take_snapshot` output.

```bash
ava a11y snapshot.txt
ava a11y --mode headings --quiet snapshot.txt   # print, don't speak
pbpaste | ava a11y --mode links
```

| Flag | Does |
|---|---|
| `--mode` | `reading` (default), `headings`, `links`, `landmarks`, `forms` |
| `--quiet` | Print the announcements without speaking them |
| `--voice`, `--speed`, `--server-url` | As for `speak` |

It also reports what only shows up when a page is heard in order: unlabeled
controls, several links that announce identically, skipped heading levels.
Those findings always cover the whole page, even when `--mode` narrated part
of it. For rule-based violations, run chrome-devtools' `lighthouse_audit`.

## Installing on another machine

```bash
curl -fsSL https://raw.githubusercontent.com/iksnerd/ava/main/scripts/install.sh | bash
ava setup
```

From a checkout, `bash scripts/install.sh [tag]` does the same. Pass a tag to pin
a version: `… | bash -s v0.6.2`. It verifies the checksum before extracting and
installs `ava` to `~/.local/bin`; `AVA_BIN` overrides that. It uses `gh` when
`gh` is installed and signed in, and plain `curl`, which needs no account,
otherwise.

Use it rather than a browser download: the binaries are unsigned, and macOS
blocks a browser-downloaded copy. [Getting started](getting-started.md#3-install-ava)
has the checklist and the way around that block.

## Setup

```bash
ava setup                 # tools + speech model + Kokoro engine and its model
ava setup --skip-engine   # dictation only: no uv, Kokoro engine or model
ava setup --no-warmup     # skip the closing warm-up
ava setup --check         # what is still missing; installs nothing, exits 1 until done
ava setup --check --json  # {"ok":bool,"missing":[...],"stale_engine":bool}
```

It installs everything that is not the binary, about 1.7 GB in all: `sox`,
`whisper-cli` and `uv` via Homebrew, the whisper.cpp `base.en` model (~141 MB),
the Kokoro TTS engine (about 1.2 GB of Python) and its model with every voice
(339 MB), so speech needs no network afterwards. Each step is skipped when it is
already done, so re-running is cheap, and re-running is how you refresh the
engine after installing a newer binary. `--check` uses the same rules to decide
what is done; the menu bar app runs it at startup to decide whether to offer its
Set up button.

When it finishes, setup warms the caches so your first real use is quick: one
transcription of a second of silence, and, if the Kokoro engine is already
running, one short synthesis. Output is discarded, nothing is started, and a
failure only prints a line. `--no-warmup` skips it; `--check` never runs it.
After `ava update`, a running engine older than the new binary gets a one-line
hint to restart it.

`make setup` does the same from a checkout. A downloaded binary carries the
engine inside it (~600 KB of scripts, `server.py` and a `uv.lock`) and installs
it into `~/Library/Application Support/ava/engine/`. `AVA_ENGINE_DIR` overrides
that, mainly to exercise the install against a throwaway directory.

**The install path has a length budget.** espeak-ng, which Kokoro phonemizes
through, keeps its data path in a 160-byte buffer and truncates past it; the
server then starts, loads the model and dies on a missing `phontab` against a
path that names neither the length nor the directory. `setup` measures this up
front and refuses rather than letting you find out after `uv` has resolved a
gigabyte. With the default path that data path is 123 bytes plus the length of
your username.

Apple Silicon only for the engine step; on Intel it is skipped with a note, and
speech uses the macOS `say` voice.

### Just the model

```bash
ava setup-model               # base.en (~141 MB)
ava setup-model --model tiny  # tiny.en (~74 MB), for --model tiny
ava setup-model --model small # small.en, quantized (~181 MB), used by default once installed
```

Downloads one whisper.cpp model to `~/.local/share/whisper-cpp/` and nothing
else; `setup` only fetches `base`. The download comes from a pinned Hugging
Face revision and is checked against its sha256 before it is installed. An
existing file of the right size is left alone, and one of the wrong size (an
interrupted download) is fetched again.

## Update

```bash
ava update          # install the latest release, if it is newer
ava update --force  # reinstall, go back to an older release, or replace a build made from source
```

Finds the latest release on GitHub, downloads the archive for this Mac, checks it
against the release's `checksums.txt`, and only then replaces the running `ava`
(a file written beside it and renamed over it, so a failed update leaves the old
one in place). A build made from source, which reports `dev` or a commit after a
tag, is not replaced without `--force`. The Kokoro engine is embedded in the
binary, so it updates with it.

`--source <url>` (or `AVA_DOWNLOAD_BASE`) points at a host that serves
`checksums.txt` and the archives under their release names, to try a build
before it is released. Versions before the one that added `update` have to be
installed by hand once.

`ava update --check` only asks whether a newer release exists, and `--json`
prints `{"current", "latest", "available"}`. A build made from source is never
offered one.

## Uninstall

```bash
ava uninstall          # list what would be removed; exits non-zero
ava uninstall --yes    # remove it
```

See [uninstall.md](uninstall.md) for what it leaves in place.

## Engine server

```bash
ava engine start    # background the mlx-engine Kokoro TTS server
ava engine status
ava engine status --check   # quiet; exits 1 when not running
ava engine status --json    # {"running":bool,"pid":N|null}
ava engine stop
ava engine stop --keep-autostart   # temporary stop; hooks stay armed
```

These drive `scripts/mlx-engine-server.sh`, which owns the Python venv. The
script is found in this order: `--script`, then `MLX_ENGINE_SCRIPT`, then
`scripts/` under the working directory, then the bundle `ava setup` installed.
`make start-engine`, `make stop-engine` and `make status-engine` wrap the same
three commands.

The auto-start that `ava speak` or the MCP `speak` tool triggers when the server
is down uses the same lookup, minus `--script`. A release install needs nothing
extra. Set `MLX_ENGINE_SCRIPT` only to point an installed binary at a checkout's
engine:

```bash
export MLX_ENGINE_SCRIPT="$HOME/src/ava/scripts/mlx-engine-server.sh"
```

With no script found, speech falls back to macOS `say` and says so on stderr.

`stop` also disarms on-demand auto-start (`engineAutoStart` in the config), so
the server stays stopped instead of the next hook bringing it back up; `start`
re-arms it, and `stop` says which it did. See
[`claude-code-voice-hooks.md`](claude-code-voice-hooks.md#settings).

Use `stop --keep-autostart` when the stop is temporary. After a plain `stop`,
every later hook speaks through macOS `say` until something re-arms auto-start.

## Claude Code hooks

```bash
ava hooks install         # register the Stop and Notification hooks in Claude Code's settings.json
ava hooks status          # what is registered
ava hooks status --check  # quiet; exits 1 unless both are registered
ava hooks status --json   # {"installed":bool,"stop":command|null,"notification":command|null}
ava hooks uninstall       # remove ava's entries, and only those
```

The settings file is `$CLAUDE_CONFIG_DIR/settings.json`, else
`~/.claude/settings.json`. `ava hooks stop` and `ava hooks notify` are the
commands Claude Code runs: each reads the hook's JSON payload on stdin, returns
at once, writes nothing to stdout and always exits 0. See
[`claude-code-voice-hooks.md`](claude-code-voice-hooks.md).

## MCP server

```bash
ava mcp             # stdio; see docs/mcp.md
```

`--server-url` points it at an mlx-engine other than `127.0.0.1:8765`, as for
`speak`.

## Shell completion

```bash
ava completion zsh > "${fpath[1]}/_ava"
```

Cobra generates the script; `bash`, `fish` and `powershell` work too, and
`ava completion <shell> --help` has the loading instructions for
each. `--voice` completes to the Kokoro voice ids.

## Why there is only one transcription engine

`ava` transcribes with whisper.cpp and nothing else. Voxtral 4B served by
mlx-engine was measured on the same 20-second sample and is not offered: 17.0s
warm against 1.26s (126.7s cold), a 2.9GB model against 141MB, and about 4GB
held in memory (11GB while loading), for a near-identical transcript. Voxtral is
used in [`ava monitor`](monitor.md), which streams, where the wrapper here
transcribes a complete file per subprocess.

## Context files

A context file gives whisper.cpp vocabulary hints, which helps with
names, jargon and acronyms it would otherwise mangle.

```bash
# Global, applies everywhere
echo "Go, Golang, func, struct, goroutine, defer" > ~/.whisper-context

# One project's vocabulary, passed explicitly
echo "useEffect, useState, Redux, async, await" > app.whisper-context
ava --context app.whisper-context
```

Only dictation uses context: `ava transcribe` and the MCP `transcribe` tool read
no context file.

`ava` reads `~/.whisper-context` on its own. A file in the current directory is
not picked up by name: pass it with `--context path/to/file`, which takes
precedence over the global one.

whisper.cpp takes at most 224 tokens of context, roughly 900 characters, and
drops the earliest words of a longer file. `ava` warns when a file is probably
over that, and when a `--context` file cannot be read.
