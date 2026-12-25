package stt

import (
	"testing"
)

func TestIsNonSpeech(t *testing.T) {
	for _, s := range []string{"♪", " ♪ ♪ \n", "[BLANK_AUDIO]", "[MUSIC]\n♫", "[ Silence ]"} {
		if !IsNonSpeech(s) {
			t.Errorf("IsNonSpeech(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "hello", "[MUSIC] hello ♪", "(laughs)", "1 [x] 2"} {
		if IsNonSpeech(s) {
			t.Errorf("IsNonSpeech(%q) = true, want false", s)
		}
	}
}
