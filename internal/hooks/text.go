package hooks

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	codeSpan      = regexp.MustCompile("`{1,3}[^`]*`{1,3}")
	markdownNoise = regexp.MustCompile("[*_#>`]")
	// sentenceEnd is punctuation that may end a sentence, with any closing
	// quote or bracket, followed by space or the end of the text.
	sentenceEnd = regexp.MustCompile(`(?:[.!?…]+["'”’)\]]*(?:\s+|$))|\n\s*`)
)

// abbreviations are written with a period that does not end a sentence.
var abbreviations = []string{"e.g", "i.e", "cf", "vs", "dr", "mr", "mrs", "ms", "prof", "sr", "jr"}

func stripMarkdown(text string) string {
	text = codeSpan.ReplaceAllString(strings.TrimSpace(text), " ")
	text = markdownNoise.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}

// splitSentences cuts text into trimmed sentences. A period inside a number or
// a file name is not followed by space, so it never splits.
func splitSentences(text string) []string {
	var sentences []string
	start := 0
	add := func(end int) {
		if sentence := strings.TrimSpace(text[start:end]); sentence != "" {
			sentences = append(sentences, sentence)
		}
		start = end
	}
	for _, match := range sentenceEnd.FindAllStringIndex(text, -1) {
		if endsSentence(text[start:match[0]], text[match[0]:match[1]], text[match[1]:]) {
			add(match[1])
		}
	}
	add(len(text))
	return sentences
}

// endsSentence reports whether the punctuation between before and after closes
// a sentence.
func endsSentence(before, punctuation, after string) bool {
	if strings.Contains(punctuation, "\n") {
		return true
	}
	next, _ := utf8.DecodeRuneInString(after)
	mark := strings.TrimSpace(punctuation)
	// "why?" and left
	if strings.ContainsAny(mark, `"'”’)]`) && unicode.IsLower(next) {
		return false
	}
	if !strings.HasPrefix(mark, ".") {
		return true
	}
	words := strings.Fields(before)
	if len(words) == 0 {
		return true
	}
	word := strings.ToLower(strings.TrimLeft(words[len(words)-1], `"'“‘([`))
	switch {
	case slices.Contains(abbreviations, word):
		return false
	case word == "etc":
		return !unicode.IsLower(next)
	}
	// A list marker: "1. Build it."
	isNumber := word != "" && strings.Trim(word, "0123456789") == ""
	return !(isNumber && len(words) == 1)
}

// closingQuestion is the last sentence of text if it asks something, else "".
// It is the part the listener has to act on, and summaries tend to drop it.
func closingQuestion(text string) string {
	sentences := splitSentences(text)
	if len(sentences) > 0 && strings.HasSuffix(sentences[len(sentences)-1], "?") {
		return sentences[len(sentences)-1]
	}
	return ""
}

// truncateKeepLastSentence shortens text to about maxChars characters by
// cutting before its last sentence, never inside it: a spoken snippet that
// drops its own conclusion is worse than one that runs a little long.
func truncateKeepLastSentence(text string, maxChars int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	sentences := splitSentences(text)
	if len(sentences) == 0 {
		return strings.TrimRightFunc(string(runes[:maxChars]), unicode.IsSpace) + "..."
	}
	last := sentences[len(sentences)-1]
	budget := maxChars - utf8.RuneCountInString(last) - len(" ... ")
	if budget <= maxChars/3 {
		return last
	}

	var head []string
	used := 0
	for _, sentence := range sentences[:len(sentences)-1] {
		length := utf8.RuneCountInString(sentence) + 1
		if used+length > budget {
			break
		}
		head = append(head, sentence)
		used += length
	}
	lead := strings.Join(head, " ")
	if lead == "" {
		lead = strings.TrimRightFunc(string(runes[:budget]), unicode.IsSpace) + "..."
	}
	if strings.HasSuffix(lead, last) {
		return lead
	}
	return lead + " ... " + last
}
