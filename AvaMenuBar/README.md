# Ava menu bar app

A macOS menu bar app (SwiftUI `MenuBarExtra`) for Ava's dictation and voice stack.

## What it does

The panel, top to bottom:

- **Header**: what Ava is doing (Recording, Speaking, Muted, Engine stopped or Ready) and the mute button. Mute is one global switch: it silences the Claude Code hooks, Read Aloud and the voice preview and test phrase. The **Toggle Ava Mute** Service flips it from any app or a global shortcut.
- **Update notice**: shown only when a newer Ava has been released, with a **Download** link. The app asks the bundled `ava update --check` at most once a day.
- **Set up Ava**: shown only when `ava setup --check` finds something missing. It runs `ava setup` and reports progress. Without Homebrew it links to brew.sh.
- **Dictate**: runs `ava` to record, transcribe with whisper.cpp and paste at the cursor. It reads **Stop** while running; Stop ends the recording and the text is still transcribed and pasted. Disabled when no `ava` binary is found.
- **Stop Speaking**: appears while anything is speaking and cancels it, queued speech included.
- **Voice**: the voice, by name and grouped by accent, with a preview button, speed and volume.
- **Claude updates** (collapsed): how long the spoken messages may be, and optional summarizing of long ones with a local Ollama model.
- **Footer**: the Kokoro engine's status with Start or Stop, and a **⋯** menu with **Speak a Test Phrase**, **Keyboard Settings…** and **Quit Ava**.

Voice changes apply to the next spoken message. On macOS 26 the buttons use Liquid Glass; earlier versions get the bordered style. The panel backs the system glass with the window colour, so text stays readable over a dark window.

It also adds **Read Aloud with Ava**, a macOS Service that speaks the selected text in any app that supports Services (TextEdit, Notes, Mail, Safari; not Chrome or Electron apps).

The menu bar icon shows the state: a muted speaker while muted, a filled waveform while speaking, a microphone while dictating from the app, a plain waveform otherwise.

## Get it

Download `Ava.dmg` from the [latest release](https://github.com/iksnerd/ava/releases/latest) and follow [the menu bar app guide](../docs/menu-bar-app.md).

## Build and run from source

Needs the Xcode Command Line Tools (`swift`). `build-app.sh` also needs Go and `uv`, which fetches `dmgbuild` and Pillow for the disk image.

```bash
swift run AvaMenuBar        # dev build; needs a repo checkout and `make build` for Dictate
scripts/build-app.sh        # release build, installs /Applications/Ava.app, writes .build/Ava.dmg
```

The app has no launch-at-login setting. Add `/Applications/Ava.app` under System Settings, General, Login Items.

`make release-dmg` builds the `.dmg` from a clean, tagged checkout and attaches it to that GitHub release with an updated `checksums.txt`.

## How packaging works

`build-app.sh` builds the release binary and `ava`, then assembles `Ava.app`. It writes `Info.plist` itself, including the two `NSServices` entries.

| In the bundle | Purpose |
|---|---|
| `Resources/scripts/` (without `.venv` and `__pycache__`) | the shell side: `speak.sh`, `stop-speaking.sh`, `mlx-engine-server.sh` |
| `Resources/ava` | the Dictate binary and `ava setup` |

`Paths.swift` uses the bundled `Resources/` when it exists. Without it (`swift run`) it falls back to the checkout's `scripts/`, then `bin/ava`, then `~/.local/bin/ava`.

`mlx-engine/` is not bundled; its virtualenv is too large. The app uses the engine installed by `ava setup` (`~/Library/Application Support/ava/engine`, or `$AVA_ENGINE_DIR`), also when built from a checkout. Start and speech auto-start run it. With no engine, Start reports it and speech falls back to macOS `say`. Dictate does not need the engine.

### Disk image

`build-dmg.sh` makes `.build/Ava.dmg` with [dmgbuild](https://dmgbuild.readthedocs.io/), so it needs no Finder scripting. `make-dmg-background.py` draws the window and `dmg-settings.py` places the icons; the two must agree on the icon positions. The volume is named `Ava <version>`.

### Signing

The app and `.dmg` are ad-hoc signed (`codesign -s -`), not notarized, because there is no Apple Developer ID. Gatekeeper blocks a downloaded copy. Either:

- System Settings, Privacy & Security, scroll down, **Open Anyway**, then confirm; or
- `xattr -cr /Applications/Ava.app`.

## Services

macOS adds new Services disabled. Turn them on under System Settings, Keyboard, Keyboard Shortcuts, Services: **Read Aloud with Ava** is under Text, **Toggle Ava Mute** under General. This is also where you bind a shortcut. **Keyboard Settings…** in the panel's ⋯ menu opens the Keyboard pane; macOS does not allow a link straight to the Services list.

A freshly installed app can take a minute to appear in other apps' Services menus. Relaunching Ava (it calls `NSUpdateDynamicServices()` at launch) or logging out and back in refreshes it.

## Settings storage

Changes are written, debounced, to `~/Library/Application Support/ava/config.json`. The shell scripts and `ava` read the same file, and missing fields take the defaults in `scripts/voice-defaults.json`. The app polls the file once a second, so a mute toggled from outside (the Service, `ava`) shows up in the panel.

## Code map

`Sources/AvaMenuBar/`:

```
AvaMenuBarApp.swift          entry point; hides the Dock icon; menu bar icon state
SettingsView.swift           the panel: layout, error banner, Dictate and Stop Speaking
PanelHeader.swift            status line and mute
SetupCard.swift              the Set up Ava card
VoiceSection.swift           voice, preview, speed, volume
ClaudeUpdatesSection.swift   spoken-message limits and LLM summary
PanelFooter.swift            engine status, Start/Stop and the ⋯ menu
Components.swift             glass button and menu styles, panelCard, SectionTitle, SliderRow
UpdateChecker.swift          asks `ava update --check` once a day
DictationController.swift    starts and stops the `ava` dictation process
VoiceSettings.swift          load, save and merge config.json; polls for outside changes
ServerController.swift       polls the engine's /health; Start and Stop
Speech.swift                 runs scripts/speak.sh and stop-speaking.sh
SpeechService.swift          NSServices handlers: Read Aloud, Toggle Mute
SpeechActivityMonitor.swift  polls the activity marker behind the speaking indicator
SetupController.swift        runs `ava setup --check` and `ava setup`
OllamaStatus.swift           checks Ollama and the configured model for summarizing
Paths.swift                  script and binary lookup; PATH hardening
Protocol.swift               generated from internal/protocol/protocol.json; do not edit
```

Other files: `Resources/AppIcon.icns`, `scripts/build-app.sh`, `scripts/build-dmg.sh`, `scripts/dmg-settings.py`, `scripts/make-dmg-background.py`, `scripts/check-config-contract.py`.

A GUI app launched by launchd inherits only `/usr/bin:/bin:/usr/sbin:/sbin`, so `sox` in Homebrew's directory is not on its PATH. `VoicePaths.hardenedEnvironment` prepends `/opt/homebrew/bin`, `/usr/local/bin` and `~/.local/bin` for every process the app spawns.

## Testing

There are no Swift unit tests. CI runs `swift build --package-path AvaMenuBar` and `make check-swift-config`, which checks that `VoiceSettings.swift` resolves the config the same way as the bash and Go readers. `make check-swift-config` needs `swift` and is not part of `make lint`.
