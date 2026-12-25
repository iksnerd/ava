package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const summarySystemPrompt = "You summarize Claude Code responses into one short sentence that will be " +
	"read aloud by a text-to-speech engine, not shown as text. Rules:\n" +
	"- Output ONLY the summary sentence itself: no preamble, no \"Summary:\", no surrounding quotes.\n" +
	"- Write it as natural spoken language: avoid or spell out anything a TTS engine would " +
	"mispronounce or read literally, such as abbreviations (say \"for example\" not \"e.g.\"), " +
	"symbols (\"and\" not \"&\"), and parentheticals.\n" +
	"- One sentence, no line breaks."

// summarize asks the local Ollama daemon for one sentence of about maxChars
// characters.
func (a Announcer) summarize(ctx context.Context, text string, maxChars int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, a.OllamaTimeout)
	defer cancel()

	body, err := json.Marshal(map[string]any{
		"model":  a.Settings.SummaryModel,
		"system": summarySystemPrompt,
		"prompt": fmt.Sprintf("Summarize the following in under %d words:\n\n%s", max(8, maxChars/6), text),
		"stream": false,
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.OllamaURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return "", fmt.Errorf("ollama answered %s", response.Status)
	}
	var answer struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		return "", fmt.Errorf("read ollama's answer: %w", err)
	}
	return strings.TrimSpace(answer.Response), nil
}
