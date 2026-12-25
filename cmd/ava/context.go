package main

import (
	"fmt"
	"os"
)

// noContextPrompt is the whisper-cli initial prompt used when no context
// file is loaded.
const noContextPrompt = ". "

// contextCharsMax approximates whisper's 224-token limit on the initial
// prompt, at about four characters a token.
const contextCharsMax = 224 * 4

// loadContextPrompt resolves the transcription context prompt: an explicit
// --context file takes priority, then the per-user global context file
// (globalContextPath, normally ~/.whisper-context), falling back to no
// context. status is a human-readable line for --verbose output, empty if
// nothing was loaded. warning is what the user should hear even when quiet:
// the file they named was not read, or part of the context will not be used.
func loadContextPrompt(contextFile, globalContextPath string) (prompt, status, warning string) {
	if contextFile != "" {
		content, err := os.ReadFile(contextFile)
		if err != nil {
			return noContextPrompt, "", fmt.Sprintf("Transcribing without context: %v", err)
		}
		return string(content) + " " + noContextPrompt, fmt.Sprintf("📂 Context loaded: %s", contextFile),
			contextLengthWarning(contextFile, content)
	}
	if globalContextPath != "" {
		if content, err := os.ReadFile(globalContextPath); err == nil {
			return string(content) + " " + noContextPrompt, "🌍 Global context loaded: ~/.whisper-context",
				contextLengthWarning(globalContextPath, content)
		}
	}
	return noContextPrompt, "", ""
}

func contextLengthWarning(path string, content []byte) string {
	if len(content) <= contextCharsMax {
		return ""
	}
	return fmt.Sprintf("%s is probably over whisper's 224-token limit (%d characters); "+
		"the earliest words are dropped.", path, len(content))
}
