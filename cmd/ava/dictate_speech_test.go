package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/testutil"
	"github.com/iksnerd/ava/internal/ttscontrol"
	"github.com/iksnerd/ava/internal/ttsproto"
)

// whisper answers silence with punctuation or a marker rather than nothing,
// which used to be reported as "Copied" and replaced the user's clipboard.
func TestDictationDeliversOnlyTranscriptsWithWords(t *testing.T) {
	cases := []struct {
		transcript string
		delivered  bool
	}{
		{".", false},
		{". . .", false},
		{"[BLANK_AUDIO]", false},
		{"(silence).", false},
		{"Hello there.", true},
		{"42", true},
		{"(laughs) no", true},
		{"Да.", true},
	}
	for _, tc := range cases {
		t.Run(tc.transcript, func(t *testing.T) {
			// A sox that "records": $6 is the output file in the recorder's call.
			soxDir := t.TempDir()
			sox := "#!/bin/sh\nhead -c 2000 /dev/zero > \"$6\"\n"
			if err := os.WriteFile(filepath.Join(soxDir, "sox"), []byte(sox), 0755); err != nil {
				t.Fatal(err)
			}
			testutil.PrependPath(t, "testdata/bin")
			testutil.PrependPath(t, soxDir)

			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv(ttscontrol.ActivityDirEnv, t.TempDir())
			t.Setenv(ttsproto.LockPathEnv, filepath.Join(t.TempDir(), "playback.lock"))
			model := filepath.Join(home, ".local/share/whisper-cpp", selectModelFile("base"))
			if err := os.MkdirAll(filepath.Dir(model), 0755); err != nil {
				t.Fatal(err)
			}
			for path, content := range map[string]string{
				model: "model",
				filepath.Join(home, "fixture-whisper-stdout"): tc.transcript,
			} {
				if err := os.WriteFile(path, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}

			var copied []string
			real := systemClipboard
			t.Cleanup(func() { systemClipboard = real })
			systemClipboard = clipboardOps{
				copy:  func(s string) error { copied = append(copied, s); return nil },
				paste: func() {},
			}

			err := run(options{modelName: "base", noPaste: true, noSound: true})

			if tc.delivered {
				if err != nil || len(copied) != 1 || copied[0] != tc.transcript {
					t.Errorf("err = %v, copied = %q, want %q copied", err, copied, tc.transcript)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "no speech detected") {
				t.Errorf("err = %v, want \"no speech detected\"", err)
			}
			if len(copied) != 0 {
				t.Errorf("clipboard was overwritten with %q", copied)
			}
		})
	}
}
