# Ava

On-device dictation, speech and live call transcripts for macOS. No audio and no transcript leaves the machine.

[Getting started](docs/getting-started.md) · [CLI reference](docs/cli.md) · [MCP tools](docs/mcp.md) · [Architecture](docs/architecture.md)

A Go CLI and menu bar app. [whisper.cpp](https://github.com/ggml-org/whisper.cpp) turns speech into text and [Kokoro](https://huggingface.co/mlx-community/Kokoro-82M-bf16) speaks. One mute switch and one queue cover everything that talks, so two voices never overlap.

## Install

Needs an Apple Silicon Mac and [Homebrew](https://brew.sh).

```bash
curl -fsSL https://raw.githubusercontent.com/iksnerd/ava/main/scripts/install.sh | bash
~/.local/bin/ava setup   # sox, whisper-cli, uv, the speech model and the Kokoro voice (about 1.7 GB)
ava speak "hello"        # the first run starts the engine, a few seconds
ava                      # dictate: speak, pause for a second, the text is pasted at your cursor
```

`~/.local/bin` is not on macOS's default `PATH`. To type just `ava`, run the line the installer prints and open a new terminal.

macOS asks for Microphone access (for the app you ran it from) and Accessibility (to paste; `--no-paste` leaves the text on the clipboard). `ava setup --skip-engine` installs dictation only.

For the menu bar app, download [`Ava.dmg`](https://github.com/iksnerd/ava/releases/latest/download/Ava.dmg), drag it to Applications and click **Set up Ava**. It is unsigned, so macOS asks you to confirm once ([steps](docs/menu-bar-app.md)).

## Use it

| From | What you get | Set up |
| --- | --- | --- |
| Terminal | dictation, speech, file transcription | the install above |
| Menu bar | **Dictate**, **Stop Speaking**, voice and mute | [`Ava.dmg`](docs/menu-bar-app.md) |
| A hotkey | a Raycast script that starts and stops dictation | `make install-raycast` in a [checkout](docs/install-from-source.md) |
| Claude Code | spoken notice when a turn ends or needs you | `ava hooks install`, then restart it ([guide](docs/claude-code-voice-hooks.md)) |
| Any MCP client | tools to speak and transcribe | [MCP](docs/mcp.md) |

```bash
ava                                 # dictate
ava transcribe meeting.wav          # text, SRT, WebVTT or JSON
git log -1 --format=%s | ava speak
ava speak --voice af_heart,bf_emma "a blend of two of the 28 voices"
ava stop                            # cancel speech from any source
ava engine status                   # start | status | stop the voice server
ava monitor                         # live call transcript at localhost:8766 (needs a checkout)
ava update                          # install the latest release
ava uninstall                       # list what it installed; --yes removes it
```

- Dictation stops after 1.2 seconds of silence, 120 seconds at most. With the `base.en` model on an M3 Pro, 20 seconds of audio takes about 1.3 s. `ava setup-model --model small` installs a more accurate model.
- With [chrome-devtools MCP](https://github.com/ChromeDevTools/chrome-devtools-mcp), `speak_accessibility_tree` reads a page as a screen reader would and reports repeated link text and skipped heading levels.
- `ava monitor` can label speakers and read from a loopback device ([docs](docs/monitor.md)).

Every command and flag: [`docs/cli.md`](docs/cli.md).

## When not to use it

- You want a dictation app. [VoiceInk](https://github.com/beingpax/VoiceInk) (open source), [Handy](https://github.com/cjpais/Handy) (cross-platform), [superwhisper](https://superwhisper.com) and [MacWhisper](https://goodsnooze.gumroad.com/l/macwhisper) are more polished at that, and all run locally. Ava is the layer underneath one.
- You are on Intel, Linux or Windows. On an Intel Mac only dictation works, and only [built from source](docs/install-from-source.md#intel-mac); speech needs Apple Silicon (MLX).
- You need a signed installer. The binary and the `.dmg` are unsigned.

## How it works

whisper.cpp runs once per transcription. Kokoro runs as a local server that stops after 15 idle minutes and restarts in a few seconds. The CLI, MCP server, hooks and menu bar all speak through the same Go code ([architecture](docs/architecture.md)).

## Privacy

Both engines run locally, `mlx-engine` and `ava monitor` bind `127.0.0.1`, and there is no account, telemetry or server component. The network is used to install dependencies, download model weights and look for updates: `ava update` and the menu bar app (once a day, when you open it) ask GitHub for the latest version number.

| What | Where | Cleaned up |
| --- | --- | --- |
| Dictation audio | `/tmp/voice-input/` | On exit; a crash leaves the `.wav` behind |
| Speech audio | `$TMPDIR/ava-tts-*` | After playback |
| **`ava monitor` transcripts** | `/tmp/voice-input/transcript-<ts>.txt` | **Never**, and readable by every user (`0644`) |

Use `ava monitor --log` to choose where a call transcript goes, and delete it when you are done. Accessibility permission allows any keystroke, so grant it only to a terminal or app you trust. Loopback capture records the other participants; consent law varies. With `llmSummary` on (off by default), hook text goes to a local Ollama on `127.0.0.1:11434` before it is spoken.

## Documentation

| To | Read |
| --- | --- |
| Install and check each step | [Getting started](docs/getting-started.md), [Menu bar app guide](docs/menu-bar-app.md), [Install from source](docs/install-from-source.md) |
| Look up a command or tool | [CLI](docs/cli.md), [MCP](docs/mcp.md), [Voice hooks](docs/claude-code-voice-hooks.md), [Monitor](docs/monitor.md) |
| Fix, tune or remove it | [Troubleshooting](docs/troubleshooting.md), [Tuning](docs/tuning.md), [Uninstall](docs/uninstall.md) |
| Change the code | [Architecture](docs/architecture.md), [Engine API](docs/engine-api.md), [Menu bar app](AvaMenuBar/README.md), [Kokoro server](mlx-engine/README.md) |

## Contributing

Run `make install-hooks`, then `make lint && make test` before a commit. CI runs only on version tags, so say in your pull request what you ran ([`CONTRIBUTING.md`](CONTRIBUTING.md)). Security reports: [`SECURITY.md`](SECURITY.md).

## License

MIT. Third-party components and model licences are in [`NOTICE`](NOTICE). `ava monitor --diarize` downloads a model licensed for non-commercial use only.
