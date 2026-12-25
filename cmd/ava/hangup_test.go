package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/iksnerd/ava/internal/testutil"
	"github.com/iksnerd/ava/internal/ttscontrol"
	"github.com/iksnerd/ava/internal/ttsproto"
)

// Closing the terminal sends SIGHUP, whose default kills ava outright: sox
// kept the mic open and the recording stayed on disk. The dictation runs in a
// child process, so the signal is a real one.
func TestHangupDuringDictationKillsSoxAndRemovesTheRecording(t *testing.T) {
	if os.Getenv("AVA_TEST_DICTATE") == "1" {
		if err := run(options{modelName: "base", noPaste: true, noSound: true}); err != nil {
			t.Fatal(err)
		}
		return
	}

	bin := t.TempDir()
	ready := filepath.Join(bin, "ready")
	// Reports its pid and output file, then "records" until killed.
	sox := "#!/bin/sh\necho \"$$ $6\" > \"$SOX_READY.partial\"\nmv \"$SOX_READY.partial\" \"$SOX_READY\"\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "sox"), []byte(sox), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.PrependPath(t, "testdata/bin")
	testutil.PrependPath(t, bin)

	child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	child.Env = append(os.Environ(),
		"AVA_TEST_DICTATE=1",
		"SOX_READY="+ready,
		"HOME="+t.TempDir(),
		ttscontrol.ActivityDirEnv+"="+t.TempDir(),
		ttsproto.LockPathEnv+"="+filepath.Join(t.TempDir(), "playback.lock"))
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() })

	var report []byte
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var err error
		if report, err = os.ReadFile(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sox never started")
		}
	}
	pidText, output, _ := strings.Cut(strings.TrimSpace(string(report)), " ")
	soxPID, err := strconv.Atoi(pidText)
	if err != nil {
		t.Fatalf("sox report %q: %v", report, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(soxPID, syscall.SIGKILL) })

	if err := child.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Errorf("ava after SIGHUP: %v, want a clean cancel", err)
	}
	if _, err := os.Stat(filepath.Dir(output)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the dictation directory %s was left behind (%v)", filepath.Dir(output), err)
	}
	// sox is reaped by init once ava is gone; give the kill a moment to land.
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(soxPID, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("sox is still running, with the mic open")
		}
	}
}
