package hooks

import (
	"slices"
	"strings"
	"testing"
)

func TestShortTextIsUnchanged(t *testing.T) {
	if got := truncateKeepLastSentence("Short message.", 500); got != "Short message." {
		t.Errorf("got %q", got)
	}
}

func TestLongTextKeepsHeadAndLastSentence(t *testing.T) {
	text := "This is the first sentence of a fairly long response that goes on and on " +
		"with lots of extra padding words here to make it longer than the budget " +
		"allows for sure. This is the middle sentence which adds a bit more detail " +
		"and context to the situation at hand. This is the final sentence that " +
		"matters most and should always be heard."
	got := truncateKeepLastSentence(text, 200)
	if !strings.HasSuffix(got, "This is the final sentence that matters most and should always be heard.") {
		t.Errorf("lost the last sentence: %q", got)
	}
	if !strings.HasPrefix(got, "This is the first sentence") {
		t.Errorf("lost the lead-in: %q", got)
	}
}

func TestTinyBudgetReturnsOnlyTheLastSentence(t *testing.T) {
	text := "This is the first sentence of a fairly long response that goes on and on. " +
		"This is the final sentence that matters most."
	if got := truncateKeepLastSentence(text, 60); got != "This is the final sentence that matters most." {
		t.Errorf("got %q", got)
	}
}

func TestAbbreviationsAreNotSentenceEnds(t *testing.T) {
	text := "We support many formats, e.g. JSON and YAML, and Dr. Smith reviewed the " +
		"design. The final sentence explains why this matters for the rollout plan " +
		"going forward into next quarter."
	got := splitSentences(text)
	if len(got) != 2 || got[0] != "We support many formats, e.g. JSON and YAML, and Dr. Smith reviewed the design." {
		t.Fatalf("split into %q", got)
	}
	last := "The final sentence explains why this matters for the rollout plan going forward into next quarter."
	if short := truncateKeepLastSentence(text, 90); !strings.HasSuffix(short, last) {
		t.Errorf("got %q", short)
	}
}

func TestSplitSentences(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Use tabs, i.e. Go style. Done.", []string{"Use tabs, i.e. Go style.", "Done."}},
		{"It took 1.5 seconds. Done.", []string{"It took 1.5 seconds.", "Done."}},
		{"I edited main.go and go.mod. Done.", []string{"I edited main.go and go.mod.", "Done."}},
		{"Tests pass. ava now speaks.", []string{"Tests pass.", "ava now speaks."}},
		{"Logs, caches etc. were removed. Done!", []string{"Logs, caches etc. were removed.", "Done!"}},
		{"1. Build it. 2. Ship it.", []string{"1. Build it.", "2. Ship it."}},
		{`He asked "why?" and left. Really?`, []string{`He asked "why?" and left.`, "Really?"}},
		{"Is it done?! Yes... Good", []string{"Is it done?!", "Yes...", "Good"}},
		{"first line\nsecond line", []string{"first line", "second line"}},
		{"   ", nil},
	}
	for _, c := range cases {
		if got := splitSentences(c.text); !slices.Equal(got, c.want) {
			t.Errorf("splitSentences(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

func TestTextWithoutSentenceEndsIsKeptWhole(t *testing.T) {
	text := strings.Repeat("a", 1000)
	if got := truncateKeepLastSentence(text, 50); got != text {
		t.Errorf("got %d characters, want all %d", len(got), len(text))
	}
}

func TestStripMarkdownRemovesCodeSpansAndNoise(t *testing.T) {
	got := stripMarkdown("Run `make build` then check **bold** and # headers > quotes")
	if got != "Run then check bold and headers quotes" {
		t.Errorf("got %q", got)
	}
}
