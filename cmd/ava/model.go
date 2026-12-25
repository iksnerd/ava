package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/iksnerd/ava/pkg/mlx"
)

const (
	baseModel  = "ggml-base.en.bin"
	tinyModel  = "ggml-tiny.en.bin"
	smallModel = "ggml-small.en-q5_1.bin"
)

// modelNames are the values --model takes.
var modelNames = []string{"base", "tiny", "small"}

// validateModel checks the --model flag against the local whisper.cpp models
// ava can install.
func validateModel(model string) error {
	if !slices.Contains(modelNames, model) {
		return fmt.Errorf("invalid model: %s (use %s)", model, strings.Join(modelNames, ", "))
	}
	return nil
}

// beamSizeUsage is --beam-size's help text, shared by dictation and
// `transcribe` so the two describe it identically.
const beamSizeUsage = "Beam width for decoding; lower is faster and less accurate (0 = whisper's default, 5)"

// Flag help text shared by more than one command, so they describe the flag
// identically. The rendered --help of each command is unchanged.
const (
	serverURLUsage = "mlx-engine base URL (default " + mlx.DefaultServerURL + ")"
	speedUsage     = "Speech rate multiplier (default: the configured speed)"
	languageUsage  = "Language code: en, es, fr, de, etc."
	modelSizeUsage = "Model size: tiny, base or small; unset picks small when installed, else base"
)

// validateBeamSize rejects a negative --beam-size. Zero means "not set", so
// whisper-cli keeps its own default.
func validateBeamSize(n int) error {
	if n < 0 {
		return fmt.Errorf("invalid beam size: %d (use a positive number, or 0 for whisper's default of 5)", n)
	}
	return nil
}

// selectModelFile maps the --model flag to the whisper.cpp model filename
// under ~/.local/share/whisper-cpp/.
func selectModelFile(modelName string) string {
	switch modelName {
	case "tiny":
		return tinyModel
	case "small":
		return smallModel
	}
	return baseModel
}

// resolveModel is the model to transcribe with: the one asked for, or with
// none asked for, small when it is installed and base otherwise.
func resolveModel(model string) string {
	if model != "" {
		return model
	}
	home, err := os.UserHomeDir()
	if err == nil && modelPresent(filepath.Join(home, modelDirRel, smallModel), whisperModels["small"]) {
		return "small"
	}
	return "base"
}
