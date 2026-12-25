.PHONY: build test test-mlx-engine test-voxtral install-hooks uninstall-hooks vet fmt fmt-check lint check-paths check-names check-docs check-protocol generate-protocol check-enginedist generate-enginedist check-swift-config release-snapshot release-notes release-dmg install-raycast install-bin uninstall setup-deps setup-model setup setup-voxtral setup-voice-hooks setup-blackhole start-engine stop-engine status-engine clean help

BINARY_NAME=ava
BUILD_DIR=bin
RAYCAST_DIR=$(HOME)/raycast-scripts
PY_PROJECTS := mlx-engine voxtral scripts/voice_hooks
INSTALL_BIN_DIR=$(HOME)/.local/bin
# git describe so a build can name the exact commit it came from; a tarball
# with no .git falls back to the tag-less form, and `go install` gets its
# version from the module proxy instead (see internal/buildinfo).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS=-ldflags "-X github.com/iksnerd/ava/internal/buildinfo.Version=$(VERSION)"
BINARY_PATH=$(BUILD_DIR)/$(BINARY_NAME)

help:
	@echo "ava Makefile"
	@echo ""
	@echo "Commands:"
	@echo "  make setup              - setup-deps + setup-model: everything dictation and Kokoro need"
	@echo "  make check-swift-config - Check VoiceSettings.swift resolves the config like bash and Go (needs swift)"
	@echo "  make check-paths        - Fail if any tracked file hardcodes a home directory"
	@echo "  make generate-protocol  - Regenerate the shared constants from internal/protocol/protocol.json"
	@echo "  make check-protocol     - Fail if a generated constants file is stale"
	@echo "  make generate-enginedist - Refresh the engine bundle embedded in the binary"
	@echo "  make check-enginedist   - Fail if the embedded engine bundle is stale"
	@echo "  make release-snapshot   - Build the release artifacts locally, publishing nothing"
	@echo "  make release-notes      - Print the newest CHANGELOG.md section (for --release-notes)"
	@echo "  make release-dmg        - Build Ava.dmg from the checked-out tag and attach it to that release"
	@echo "  make check-names        - Fail if a tracked filename breaks another checkout"
	@echo "  make check-docs         - Fail if a make target or script is documented nowhere"
	@echo "  make install-hooks      - Enable the pre-commit hook (CI only runs on tags)"
	@echo "  make setup-deps         - Install system dependencies (sox, whisper-cli, uv)"
	@echo "  make setup-model        - Download Whisper model to ~/.local/share/whisper-cpp/"
	@echo "  make setup-voxtral      - Python venv for ava monitor's realtime streaming (Voxtral)"
	@echo "  make setup-voice-hooks  - Create Python venv for the voice-hook text/summarization CLIs"
	@echo "  make setup-blackhole    - Install BlackHole loopback driver to capture system/call audio"
	@echo "  make build              - Build the binary to bin/"
	@echo "  make test               - Run all tests (Go, voice-hooks, mlx-engine, voxtral)"
	@echo "  make vet                - go vet the Go code"
	@echo "  make fmt                - Format Go (gofmt) and Python (ruff format), in place"
	@echo "  make fmt-check          - Check formatting without modifying files (CI-safe)"
	@echo "  make lint               - vet, fmt-check, the check-* guards (not check-swift-config) and ruff check"
	@echo "  make start-engine       - Start the mlx-engine Kokoro TTS server in the background"
	@echo "  make stop-engine        - Stop the mlx-engine Kokoro TTS server"
	@echo "  make status-engine      - Check if the mlx-engine Kokoro TTS server is running"
	@echo "  make install-raycast    - Install a Raycast script for the installed ava (includes model setup)"
	@echo "  make install-bin        - Install binary to ~/.local/bin (includes model setup)"
	@echo "  make uninstall          - Remove the installed binaries, Raycast script and engine bundle"
	@echo "  make clean              - Remove bin/ directory"
	@echo ""

start-engine: build
	@$(BINARY_PATH) engine start

stop-engine: build
	@$(BINARY_PATH) engine stop

status-engine: build
	@$(BINARY_PATH) engine status

build:
	@echo "🔨 Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	@cd cmd/ava && go build $(LDFLAGS) -o ../../$(BINARY_PATH)
	@echo "✅ Built: ./$(BINARY_PATH)"

test:
	@echo "🧪 Running tests..."
	@go test -v ./...
	@cd scripts/voice_hooks && uv run pytest
	@$(MAKE) --no-print-directory test-mlx-engine
	@$(MAKE) --no-print-directory test-voxtral
	@echo "✅ Tests passed"

# mlx-engine's HTTP contract, stubbing MLX so this needs neither Apple Silicon
# nor the 146-package torch/CUDA lock. Deliberately NOT `cd mlx-engine && uv run
# pytest`: that resolves the whole environment for tests that never touch a
# model. See mlx-engine/tests/conftest.py.
test-mlx-engine:
	@echo "🧪 mlx-engine HTTP contract..."
	@cd mlx-engine && uvx --with fastapi --with httpx --with pytest --with python-multipart \
		pytest tests/ -q -p no:warnings

# realtime.py's pure parts — the high-pass filter and --device resolution — with
# sounddevice stubbed so no audio hardware is needed. scipy and numpy are real:
# the filter is what is under test.
test-voxtral:
	@echo "🧪 voxtral filter + device resolution..."
	@cd voxtral && uvx --with numpy --with scipy --with pytest \
		pytest tests/ -q -p no:warnings

vet:
	@echo "🔍 Vetting Go code..."
	@go vet ./...
	@echo "✅ Vet passed"

fmt:
	@echo "🎨 Formatting Go code..."
	@gofmt -w .
	@echo "🎨 Formatting Python code (mlx-engine, voxtral, scripts/voice_hooks)..."
	@for d in $(PY_PROJECTS); do (cd $$d && uv run ruff format .) || exit 1; done
	@echo "✅ Formatted"

fmt-check:
	@echo "🎨 Checking Go formatting..."
	@test -z "$$(gofmt -l .)" || (echo "❌ Not gofmt'd:" && gofmt -l . && exit 1)
	@echo "🎨 Checking Python formatting (mlx-engine, voxtral, scripts/voice_hooks)..."
	@for d in $(PY_PROJECTS); do (cd $$d && uv run ruff format --check .) || exit 1; done
	@echo "✅ Formatting clean"

check-swift-config:
	@echo "🔍 Checking VoiceSettings.swift against the config contract..."
	@python3 AvaMenuBar/scripts/check-config-contract.py

check-paths:
	@bash scripts/check-portable-paths.sh

check-names:
	@bash scripts/check-filenames.sh

generate-protocol:
	@go run ./internal/protocol/gen

check-protocol:
	@go run ./internal/protocol/gen -check

generate-enginedist:
	@go run ./internal/enginedist/gen

check-enginedist:
	@go run ./internal/enginedist/gen -check

# Build exactly what a tag would publish, without publishing it. The --clean
# is what makes the check meaningful: a stale dist/ from an earlier run is
# indistinguishable from a successful build of the current tree.
release-snapshot:
	@goreleaser release --snapshot --clean

# The newest CHANGELOG.md section, for `goreleaser release --release-notes`.
# The changelog is written by hand and is the release notes; GoReleaser's own
# commit-list generator is disabled so the two cannot contradict each other.
# Builds the menu bar app's .dmg from the checked-out tag and attaches it to
# that tag's GitHub release, which CI has already published with the CLI.
# Built here, not in CI: packaging runs build-app.sh, which also installs the
# app on this Mac. checksums.txt is re-uploaded with the .dmg's line added, so
# one file still verifies every asset.
release-dmg:
	@tag="$$(git describe --tags --exact-match 2>/dev/null)" || { echo "❌ Check out a release tag first (git checkout vX.Y.Z)."; exit 1; }; \
	[ -z "$$(git status --porcelain)" ] || { echo "❌ The tree has changes; the .dmg must be built from the tag alone."; exit 1; }; \
	bash AvaMenuBar/scripts/build-app.sh && \
	tmp="$$(mktemp -d)" && \
	gh release download "$$tag" --pattern checksums.txt --dir "$$tmp" && \
	{ grep -v ' Ava.dmg$$' "$$tmp/checksums.txt" || true; } > "$$tmp/checksums.new" && \
	(cd AvaMenuBar/.build && shasum -a 256 Ava.dmg) >> "$$tmp/checksums.new" && \
	mv "$$tmp/checksums.new" "$$tmp/checksums.txt" && \
	gh release upload "$$tag" AvaMenuBar/.build/Ava.dmg "$$tmp/checksums.txt" --clobber && \
	rm -rf "$$tmp" && \
	echo "✅ Attached Ava.dmg to $$tag"

release-notes:
	@awk '/^## /{n++} n==1' CHANGELOG.md | tail -n +2

check-docs:
	@bash scripts/check-doc-coverage.sh

# CI only runs on version tags, so this hook is the pre-merge signal. It checks
# the staged snapshot rather than the working tree — see .githooks/pre-commit.
install-hooks:
	@git config core.hooksPath .githooks
	@echo "✅ core.hooksPath -> .githooks (pre-commit active)"
	@echo "   Skip a run with: git commit --no-verify"

uninstall-hooks:
	@git config --unset core.hooksPath || true
	@echo "✅ hooks disabled"

lint: vet fmt-check check-paths check-names check-protocol check-enginedist check-docs
	@echo "🔍 Linting Python code (mlx-engine, voxtral, scripts/voice_hooks)..."
	@for d in $(PY_PROJECTS); do (cd $$d && uv run ruff check .) || exit 1; done
	@echo "✅ Lint passed"

setup-deps:
	@bash scripts/setup-deps.sh

setup-model:
	@bash scripts/setup-model.sh

setup: setup-deps setup-model
	@echo ""
	@echo "✅ All setup complete! Ready to build and run."

setup-voxtral:
	@bash scripts/setup-voxtral.sh

setup-voice-hooks:
	@bash scripts/setup-voice-hooks.sh

setup-blackhole:
	@bash scripts/setup-blackhole.sh

define RAYCAST_SCRIPT
#!/bin/bash

# @raycast.schemaVersion 1
# @raycast.title Dictate with Ava
# @raycast.description Dictate into the focused app, on-device. Run again to stop.
# @raycast.mode silent
# @raycast.icon 🎙️
# @raycast.packageName Voice
# @raycast.author iksnerd

# Raycast does not put Homebrew (sox, whisper-cli) on PATH.
export PATH="$$PATH:/opt/homebrew/bin"
pidfile="$${TMPDIR:-/tmp}/ava-dictate.pid"

# A second run while recording stops it, and the first run transcribes. During
# transcription one more run is ignored and another cancels.
# The command must be bare ava, so a reused pid can never hit `ava mcp`.
pid="$$(cat "$$pidfile" 2>/dev/null)"
if [ -n "$$pid" ] && [ "$$(ps -p "$$pid" -o command= 2>/dev/null)" = "$(INSTALL_BIN_DIR)/$(BINARY_NAME)" ]; then
    kill -INT "$$pid"
    echo "⏹️ Stopping"
    exit 0
fi

echo $$$$ > "$$pidfile"
exec $(INSTALL_BIN_DIR)/$(BINARY_NAME) 2>&1
endef
export RAYCAST_SCRIPT

# The script runs the installed binary, so it does not depend on this
# checkout's build; `make install-bin` or a release puts ava there.
install-raycast: setup-model
	@echo "📦 Installing Raycast commands..."
	@mkdir -p $(RAYCAST_DIR)

	@echo "-> Creating whisper-transcribe.sh"
	@printf '%s\n' "$$RAYCAST_SCRIPT" > $(RAYCAST_DIR)/whisper-transcribe.sh
	@chmod +x $(RAYCAST_DIR)/whisper-transcribe.sh


	@echo "✅ Installed all scripts to: $(RAYCAST_DIR)"
	@echo ""
	@echo "Next steps:"
	@echo "1. Open Raycast Settings (Cmd+,)"
	@echo "2. Go to Extensions"
	@echo "3. Click '(+) Add Script Directory'"
	@echo "4. Select: $(RAYCAST_DIR)"
	@echo "5. Reload Raycast (Cmd+Shift+R)"

install-bin: build setup-model
	@echo "📦 Installing binary..."
	@mkdir -p $(INSTALL_BIN_DIR)
	@# install, not cp: cp rewrites the file in place, and macOS kills a running
	@# process (a long-lived `ava mcp`) whose binary changes under it.
	@install -m 0755 $(BINARY_PATH) $(INSTALL_BIN_DIR)/$(BINARY_NAME)
	@echo "✅ Installed: $(INSTALL_BIN_DIR)/$(BINARY_NAME)"
	@echo ""
	@echo "Setup complete! You can now use:"
	@echo "  $(BINARY_NAME)"
	@echo ""
	@echo "Optional: Add to your PATH in ~/.zshrc or ~/.bash_profile:"
	@echo "  export PATH=\"$(INSTALL_BIN_DIR):\$$PATH\""
# Only what nothing else could be using. The whisper models, the Hugging Face
# cache (shared with every MLX tool), Ava.app and its config are left alone and
# listed instead; docs/uninstall.md covers them. The app and the engine are
# stopped first, and nothing is removed while either is still running. The
# checkout's control script is used so this works with no ava installed, and
# --keep-autostart so stopping the server does not rewrite the config.
ENGINE_DIR=$(HOME)/Library/Application Support/ava/engine
APP_BUNDLE_ID=xyz.iksnerd.ava
APP_IS_RUNNING=[ -n "$$(lsappinfo find bundleid=$(APP_BUNDLE_ID))" ]
uninstall:
	@if $(APP_IS_RUNNING); then \
		echo "Quitting Ava.app..."; \
		osascript -e 'tell application id "$(APP_BUNDLE_ID)" to quit' || exit 1; \
		for _ in $$(seq 1 50); do $(APP_IS_RUNNING) || break; sleep 0.1; done; \
		if $(APP_IS_RUNNING); then echo "❌ Ava.app is still running; quit it and re-run."; exit 1; fi; \
	fi
	@bash scripts/mlx-engine-server.sh stop --keep-autostart
	@status="$$(bash scripts/mlx-engine-server.sh status)" || exit 1; \
	case "$$status" in *RUNNING*) \
		echo "$$status"; echo "❌ The engine is still running; stop it and re-run."; exit 1 ;; \
	esac
	@for f in "$(INSTALL_BIN_DIR)/$(BINARY_NAME)" \
		"$(RAYCAST_DIR)/whisper-transcribe.sh" "$(ENGINE_DIR)"; do \
		if [ -e "$$f" ] || [ -L "$$f" ]; then rm -rf "$$f" && echo "🗑️  Removed $$f"; fi; \
	done
	@echo "✅ Uninstalled. Left in place, see docs/uninstall.md to remove them:"
	@echo "   ~/.local/share/whisper-cpp/ (whisper models)"
	@echo "   ~/.cache/huggingface/hub/models--mlx-community--* (Kokoro, Voxtral; shared cache)"
	@echo "   /Applications/Ava.app and ~/Library/Application Support/ava/config.json"
	@echo "   Voice hook and MCP entries in ~/.claude/settings.json, if you added them"
	@echo "   Microphone and Accessibility grants in System Settings"

clean:
	@echo "🧹 Cleaning up..."
	@rm -rf $(BUILD_DIR)
	@echo "✅ Cleaned"
