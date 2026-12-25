package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Dictation shares its temp root with ava monitor, whose call transcripts
// are kept there. Cleaning up used to be os.RemoveAll on the whole root, so
// dictating during a monitored call unlinked the call's transcript.
func TestDictationCleanupLeavesMonitorTranscriptsAlone(t *testing.T) {
	root := t.TempDir()
	transcript := filepath.Join(root, "transcript-2026-09-22.txt")
	if err := os.WriteFile(transcript, []byte("the call so far"), 0644); err != nil {
		t.Fatal(err)
	}

	dir, cleanup, err := newDictationDir(root)
	if err != nil {
		t.Fatalf("newDictationDir: %v", err)
	}
	if filepath.Dir(dir) != root {
		t.Errorf("dictation dir %s is not under %s", dir, root)
	}
	os.WriteFile(filepath.Join(dir, "prompt.wav"), []byte("audio"), 0644)
	cleanup()

	if _, err := os.Stat(transcript); err != nil {
		t.Errorf("cleanup removed ava monitor's transcript: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("cleanup left the dictation dir behind: %v", err)
	}
}

// Two dictations at once used to share one prompt.wav and overwrite it.
func TestConcurrentDictationsGetSeparateDirs(t *testing.T) {
	root := t.TempDir()
	a, cleanA, err := newDictationDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanA()
	b, cleanB, err := newDictationDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanB()
	if a == b {
		t.Errorf("two dictations share %s, so they overwrite each other's recording", a)
	}
}

// A dictation that was SIGKILLed never removes its directory, and the
// recording in it. The next one does, once it is too old to be in use.
func TestANewDictationRemovesStaleOnes(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	entry := func(name string, isDir bool, modified time.Time) string {
		t.Helper()
		path := filepath.Join(root, name)
		var err error
		if isDir {
			err = os.Mkdir(path, 0o755)
		} else {
			err = os.WriteFile(path, nil, 0o644)
		}
		if err == nil {
			err = os.Chtimes(path, modified, modified)
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	stale := entry("dictate-stale", true, old)
	kept := []string{
		entry("dictate-recent", true, time.Now()),
		entry("dictate-file", false, old),
		entry("monitor-logs", true, old),
		entry("transcript.txt", false, old),
	}

	_, cleanup, err := newDictationDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale dictation directory is still there: %v", err)
	}
	for _, path := range kept {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(path), err)
		}
	}
}
