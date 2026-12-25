# Uninstalling

What each install path leaves on disk, and how to remove it.

← [Back to the README](../README.md)

## The quick part

With `ava` installed, one command lists what it would remove, and `--yes`
removes it:

```bash
ava uninstall          # list only
ava uninstall --yes
```

It removes ava's Claude Code hooks, the engine bundle and its Python
environment, the Raycast script (if it runs this `ava`) and the `ava` binary. It
stops the Kokoro server first and removes nothing if the server will not stop.
It leaves the speech models, `config.json`, `Ava.app`, the MCP registration and
permission grants: see [The rest](#the-rest).

If the `ava` you run is a symlink, only the link is removed. The program it
points to (a checkout build, Homebrew's or the app's) stays, and the command
names it.

If you installed only the menu bar app, run it from inside the app, before you
delete the app. The app keeps its own copy of `ava`:

```bash
/Applications/Ava.app/Contents/Resources/ava uninstall --yes
```

From a checkout, `make uninstall` quits the menu bar app, stops the Kokoro server
and stops with an error, removing nothing, if either is still running. It does
not remove the hooks, so run `ava hooks uninstall` first (see
[Claude Code](#claude-code)). It deletes:

- `~/.local/bin/ava`
- `~/raycast-scripts/whisper-transcribe.sh`
- `~/Library/Application Support/ava/engine/`, the engine bundle and its
  ~1.2 GB Python environment that `ava setup` installs

It prints what it leaves when it is done.

## The rest

### Models

```bash
rm ~/.local/share/whisper-cpp/ggml-base.en.bin   # 141 MB
rm ~/.local/share/whisper-cpp/ggml-tiny.en.bin   # 74 MB, if you fetched it
rm ~/.local/share/whisper-cpp/ggml-small.en-q5_1.bin   # 181 MB, if you fetched it
```

`~/.local/share/whisper-cpp/` is whisper.cpp's conventional location, not this
project's, so another whisper.cpp tool may be using the same files.

Kokoro and Voxtral live in the shared Hugging Face cache, which other tools also
read, so `make uninstall` never touches it:

```bash
rm -rf ~/.cache/huggingface/hub/models--mlx-community--Kokoro-82M-bf16                    # 339 MB
rm -rf ~/.cache/huggingface/hub/models--prince-canuma--Kokoro-82M                         # a few MB of voices, from older versions
rm -rf ~/.cache/huggingface/hub/models--mlx-community--Voxtral-Mini-4B-Realtime-2602-4bit # 2.9 GB, only if you ran ava monitor
```

### The menu bar app

```bash
rm -rf /Applications/Ava.app
rm -rf ~/Library/Application\ Support/ava   # config.json: mute, voice, speed, volume
```

Its two Services, **Read Aloud with Ava** and **Toggle Ava Mute**, are
declared inside the app bundle, so they go with it. If they linger in the
Services menu, run `/System/Library/CoreServices/pbs -flush` or log out and
back in. The CLI reads the same `config.json`, so delete it only once both are
gone.

### Claude Code

If you added the voice hooks, remove them **before** deleting `ava`, or Claude
Code keeps running a command that is gone:

```bash
ava hooks uninstall
```

With `ava` already deleted, remove the `Notification` and `Stop` entries that
end in `hooks notify` and `hooks stop` (or name `hook-notify.sh` and
`hook-stop.sh`) from `~/.claude/settings.json`. `ava hooks install` also left
`~/.claude/settings.json.ava-backup`, which you can delete.

If you registered the MCP server:

```bash
claude mcp remove -s user ava
```

This is the same whether it was registered with `~/.local/bin/ava` or with the
app's `/Applications/Ava.app/Contents/Resources/ava`.

### Permissions

System Settings → Privacy & Security → **Microphone** and **Accessibility**.
The grants belong to whatever ran the command (Terminal, Raycast, your editor,
or Ava.app), not to `ava`, so remove only the ones you gave for this.

### Dependencies

All general-purpose, so remove them only if nothing else needs them:

- `sox` and `whisper-cpp`: `brew uninstall sox whisper-cpp`
- `uv`: `ava setup` installs it with Homebrew, so `brew uninstall uv`.
  `make setup-deps` installs it with Astral's installer instead, so
  `uv self uninstall`
- BlackHole and `switchaudio-osx`, if `make setup-blackhole` installed them for
  call capture: `brew uninstall --cask blackhole-2ch` and
  `brew uninstall switchaudio-osx`

### The checkout

Deleting the repo removes everything else: `bin/`, and the virtualenvs under
`mlx-engine/` and `voxtral/`.
