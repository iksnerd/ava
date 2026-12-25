// Package hooks is what Claude Code's Stop and Notification hooks say, and how
// they are registered in its settings.
package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/iksnerd/ava/internal/voiceconfig"
)

const (
	// An unlimited cap still summarizes a genuinely long reply, when summaries
	// are on: above the trigger, to about the budget.
	unlimitedSummaryTriggerChars = 800
	unlimitedSummaryBudgetChars  = 600

	transcriptTailLines = 200
)

// Announcer turns a hook's payload into the sentence to speak.
type Announcer struct {
	Settings      voiceconfig.Settings
	OllamaURL     string
	OllamaTimeout time.Duration
}

// NewAnnouncer uses the local Ollama daemon.
func NewAnnouncer(settings voiceconfig.Settings) Announcer {
	return Announcer{Settings: settings, OllamaURL: "http://127.0.0.1:11434", OllamaTimeout: 12 * time.Second}
}

// StopMessage is what to say when Claude Code finishes a turn. A payload or
// transcript that cannot be read still announces that it finished.
func (a Announcer) StopMessage(ctx context.Context, payload []byte) string {
	fields := payloadFields(payload)
	// The payload carries the reply itself. The transcript is written
	// asynchronously and may still end at the previous message, so it is only
	// the fallback for a Claude Code without that field.
	text := stringField(fields, "last_assistant_message")
	if text == "" {
		var err error
		text, err = lastTranscriptText(stringField(fields, "transcript_path"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "hooks: %v\n", err)
		}
	}
	message := "Claude finished."
	if snippet := a.snippet(ctx, text); snippet != "" {
		message = "Claude finished: " + snippet
	}
	return withRepo(ctx, stringField(fields, "cwd"), message)
}

// NotifyMessage is what to say for a Claude Code notification.
func (a Announcer) NotifyMessage(ctx context.Context, payload []byte) string {
	fields := payloadFields(payload)
	message := stringField(fields, "message")
	if message == "" {
		message = "Claude needs your attention."
	}
	if maxChars := a.Settings.NotifyMaxChars; maxChars > 0 {
		message = truncateIfOver(message, maxChars)
	}
	return withRepo(ctx, stringField(fields, "cwd"), message)
}

func truncateIfOver(message string, maxChars int) string {
	if utf8.RuneCountInString(message) <= maxChars {
		return message
	}
	return truncateKeepLastSentence(message, maxChars)
}

func (a Announcer) snippet(ctx context.Context, text string) string {
	clean := stripMarkdown(text)
	maxChars := a.Settings.StopMaxChars
	isUnlimited := maxChars <= 0
	fitsUnder, budget := maxChars, maxChars
	if isUnlimited {
		fitsUnder, budget = unlimitedSummaryTriggerChars, unlimitedSummaryBudgetChars
	}
	if utf8.RuneCountInString(clean) <= fitsUnder {
		return clean
	}

	if a.Settings.LLMSummary {
		// The question is read word for word after the summary, so the model
		// is not given it: its paraphrase would be said as well.
		question := closingQuestion(clean)
		body := strings.TrimSpace(strings.TrimSuffix(clean, question))
		summary, err := a.summarize(ctx, body, budget)
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "hooks: summary failed: %v\n", err)
		case summary != "":
			return strings.TrimSpace(summary + " " + question)
		}
	}
	// "No limit" is a promise never to truncate.
	if isUnlimited {
		return clean
	}
	return truncateKeepLastSentence(clean, maxChars)
}

// payloadFields is empty for a payload that is not a JSON object.
func payloadFields(payload []byte) map[string]any {
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		fmt.Fprintf(os.Stderr, "hooks: payload: %v\n", err)
	}
	return fields
}

func stringField(fields map[string]any, key string) string {
	value, _ := fields[key].(string)
	return value
}

// lastTranscriptText is the last assistant text block near the end of the
// transcript. Each content block tends to land as its own entry, so it does not
// assume they are grouped under one message. A line that does not parse, such
// as a half-written one, means the file is behind, so nothing is taken from it.
func lastTranscriptText(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("transcript: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(lastLines(data, transcriptTailLines)))
	text := ""
	for {
		var entry map[string]any
		if err := decoder.Decode(&entry); errors.Is(err, io.EOF) {
			return text, nil
		} else if err != nil {
			return "", fmt.Errorf("transcript: %w", err)
		}
		if entry["type"] != "assistant" {
			continue
		}
		message, _ := entry["message"].(map[string]any)
		blocks, _ := message["content"].([]any)
		for _, block := range blocks {
			if fields, _ := block.(map[string]any); fields["type"] == "text" {
				text = stringField(fields, "text")
			}
		}
	}
}

func lastLines(data []byte, count int) []byte {
	end := len(bytes.TrimSuffix(data, []byte("\n")))
	for range count {
		end = bytes.LastIndexByte(data[:end], '\n')
		if end < 0 {
			return data
		}
	}
	return data[end+1:]
}

// withRepo prefixes message with the name of the repo at cwd, so overlapping
// sessions stay distinguishable.
func withRepo(ctx context.Context, cwd, message string) string {
	if name := repoName(ctx, cwd); name != "" {
		return name + ": " + message
	}
	return message
}

// repoName is the git repo's directory name, else the directory's own; "" when
// cwd is not a directory.
func repoName(ctx context.Context, cwd string) string {
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return ""
	}
	// An error means cwd is not in a git repo, or there is no git to ask.
	if root, err := exec.CommandContext(ctx, "git", "-C", cwd, "rev-parse", "--show-toplevel").Output(); err == nil {
		cwd = strings.TrimSpace(string(root))
	}
	return filepath.Base(cwd)
}
