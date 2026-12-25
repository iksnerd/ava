package hooks

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iksnerd/ava/internal/voiceconfig"
)

// announcer has the default settings and an Ollama that must not be asked.
func announcer(t *testing.T) Announcer {
	t.Helper()
	a := NewAnnouncer(voiceconfig.Defaults())
	a.OllamaURL = ollama(t, func(http.ResponseWriter, *http.Request) {
		t.Error("asked Ollama for a summary")
	})
	return a
}

func ollama(t *testing.T, handle http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handle)
	t.Cleanup(srv.Close)
	return srv.URL
}

// summarizing has summaries on with a small cap, answered by a stub that
// records the prompt it was sent.
func summarizing(t *testing.T, summary string, prompt *string) Announcer {
	t.Helper()
	settings := voiceconfig.Defaults()
	settings.LLMSummary = true
	settings.StopMaxChars = 100
	a := NewAnnouncer(settings)
	a.OllamaURL = ollama(t, func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
			Stream bool   `json:"stream"`
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &request); err != nil || r.URL.Path != "/api/generate" ||
			request.Model != "qwen2.5:3b" || request.Stream {
			t.Errorf("request %s %s", r.URL.Path, body)
		}
		if prompt != nil {
			*prompt = request.Prompt
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"response": summary})
	})
	return a
}

func payload(t *testing.T, fields map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func transcript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func reply(text string) string {
	data, _ := json.Marshal(map[string]any{
		"type":    "assistant",
		"message": map[string]any{"content": []map[string]string{{"type": "text", "text": text}}},
	})
	return string(data)
}

func TestStopSpeaksThePayloadsReplyWhenTheTranscriptLags(t *testing.T) {
	got := announcer(t).StopMessage(t.Context(), payload(t, map[string]any{
		"transcript_path":        transcript(t, reply("The old reply.")),
		"last_assistant_message": "The new reply.",
	}))
	if got != "Claude finished: The new reply." {
		t.Errorf("got %q", got)
	}
}

func TestStopFallsBackToTheTranscript(t *testing.T) {
	toolUse := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}`
	user := `{"type":"user","message":{"content":"thanks"}}`
	got := announcer(t).StopMessage(t.Context(), payload(t, map[string]any{
		"transcript_path": transcript(t, reply("An earlier reply."), reply("The old reply."), toolUse, user),
	}))
	if got != "Claude finished: The old reply." {
		t.Errorf("got %q", got)
	}
}

func TestStopReadsOnlyTheEndOfTheTranscript(t *testing.T) {
	lines := []string{reply("Too far back.")}
	for range 200 {
		lines = append(lines, `{"type":"user"}`)
	}
	got := announcer(t).StopMessage(t.Context(), payload(t, map[string]any{"transcript_path": transcript(t, lines...)}))
	if got != "Claude finished." {
		t.Errorf("got %q", got)
	}
}

// A half-written last line means the transcript is behind, so what it does
// hold may be the previous reply.
func TestStopSaysNothingOfAHalfWrittenTranscript(t *testing.T) {
	got := announcer(t).StopMessage(t.Context(), payload(t, map[string]any{
		"transcript_path": transcript(t, reply("The old reply."), `{"type":"assist`),
	}))
	if got != "Claude finished." {
		t.Errorf("got %q", got)
	}
}

func TestStopWithNothingToSay(t *testing.T) {
	for name, data := range map[string][]byte{
		"not JSON":         []byte("oops"),
		"empty object":     []byte("{}"),
		"only a code span": payload(t, map[string]any{"last_assistant_message": "`ls`"}),
	} {
		if got := announcer(t).StopMessage(t.Context(), data); got != "Claude finished." {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestMessagesNameTheRepo(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "my-app")
	sub := filepath.Join(repo, "internal")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	stop := payload(t, map[string]any{"cwd": sub, "last_assistant_message": "Done."})
	if got := announcer(t).StopMessage(t.Context(), stop); got != "internal: Claude finished: Done." {
		t.Errorf("outside git: got %q", got)
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if got := announcer(t).StopMessage(t.Context(), stop); got != "my-app: Claude finished: Done." {
		t.Errorf("in git: got %q", got)
	}
	notify := payload(t, map[string]any{"cwd": sub, "message": "Permission needed"})
	if got := announcer(t).NotifyMessage(t.Context(), notify); got != "my-app: Permission needed" {
		t.Errorf("notify: got %q", got)
	}
	gone := payload(t, map[string]any{"cwd": filepath.Join(repo, "gone"), "message": "Hi"})
	if got := announcer(t).NotifyMessage(t.Context(), gone); got != "Hi" {
		t.Errorf("missing cwd: got %q", got)
	}
}

var longReply = strings.Repeat("First sentence goes here with plenty of words to pad it out. ", 10) +
	"This is the true final sentence."

func stopWith(t *testing.T, a Announcer, text string) string {
	t.Helper()
	got := a.StopMessage(t.Context(), payload(t, map[string]any{"last_assistant_message": text}))
	rest, ok := strings.CutPrefix(got, "Claude finished: ")
	if !ok {
		t.Fatalf("got %q", got)
	}
	return rest
}

func TestStopTruncatesOverTheCapWithoutSummaries(t *testing.T) {
	a := announcer(t)
	a.Settings.StopMaxChars = 100
	got := stopWith(t, a, longReply)
	if !strings.HasSuffix(got, "This is the true final sentence.") || got == longReply {
		t.Errorf("got %q", got)
	}
}

func TestUnlimitedStopSpeaksTheFullText(t *testing.T) {
	a := announcer(t)
	a.Settings.StopMaxChars = 0
	text := strings.Repeat("Word ", 300) + "Final sentence."
	if got := stopWith(t, a, text); got != text {
		t.Errorf("got %q", got)
	}
}

func TestUnlimitedStopSummarizesOnlyAboveTheTrigger(t *testing.T) {
	var prompt string
	a := summarizing(t, "Summed up.", &prompt)
	a.Settings.StopMaxChars = -1
	short := strings.Repeat("a", 800)
	if got := stopWith(t, a, short); got != short || prompt != "" {
		t.Errorf("at the trigger: got %q, prompt %q", got, prompt)
	}
	if got := stopWith(t, a, strings.Repeat("a", 801)); got != "Summed up." {
		t.Errorf("above the trigger: got %q", got)
	}
	if !strings.HasPrefix(prompt, "Summarize the following in under 100 words:\n\n") {
		t.Errorf("prompt %q", prompt)
	}
}

func TestSummaryIsFollowedByTheClosingQuestion(t *testing.T) {
	text := strings.Repeat("The files are split and the tests pass. ", 5) + "Do you want me to commit them?"
	got := stopWith(t, summarizing(t, "  Files are split.  ", nil), text)
	if got != "Files are split. Do you want me to commit them?" {
		t.Errorf("got %q", got)
	}
}

func TestSummaryStandsAloneWithoutAClosingQuestion(t *testing.T) {
	text := "Is it done? " + strings.Repeat("The tests pass. ", 10)
	if got := stopWith(t, summarizing(t, "Tests pass.", nil), text); got != "Tests pass." {
		t.Errorf("got %q", got)
	}
}

func TestTheModelIsNotGivenTheClosingQuestion(t *testing.T) {
	var prompt string
	stopWith(t, summarizing(t, "Done.", &prompt), strings.Repeat("The tests pass. ", 10)+"Commit them?")
	if prompt == "" || strings.Contains(prompt, "Commit them?") {
		t.Errorf("prompt %q", prompt)
	}
	if !strings.HasPrefix(prompt, "Summarize the following in under 16 words:\n\n") {
		t.Errorf("prompt %q", prompt)
	}
}

func TestAFailedSummaryFallsBackToTruncation(t *testing.T) {
	slow := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}
	for name, handle := range map[string]http.HandlerFunc{
		"timeout":        slow,
		"server error":   func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"malformed JSON": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("not json")) },
		"empty summary":  func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"response":""}`)) },
		"refused":        nil,
	} {
		t.Run(name, func(t *testing.T) {
			a := summarizing(t, "unused", nil)
			a.OllamaTimeout = 200 * time.Millisecond
			if handle != nil {
				a.OllamaURL = ollama(t, handle)
			} else {
				srv := httptest.NewServer(nil)
				srv.Close()
				a.OllamaURL = srv.URL
			}
			got := stopWith(t, a, longReply)
			if !strings.HasSuffix(got, "This is the true final sentence.") || got == longReply {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestNotify(t *testing.T) {
	long := "First part of a long notification message that goes on. Final sentence here."
	cases := []struct {
		name     string
		maxChars int
		message  string
		want     string
	}{
		{"under the cap", 500, "Claude needs your permission.", "Claude needs your permission."},
		{"unlimited", 0, long, long},
		{"over the cap", 30, long, "Final sentence here."},
		{"no message", 500, "", "Claude needs your attention."},
	}
	for _, c := range cases {
		a := announcer(t)
		a.Settings.NotifyMaxChars = c.maxChars
		if got := a.NotifyMessage(t.Context(), payload(t, map[string]any{"message": c.message})); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
