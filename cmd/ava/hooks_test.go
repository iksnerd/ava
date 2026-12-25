package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iksnerd/ava/internal/voiceconfig"
)

type hookRun struct {
	launched []string
	payload  string
	spoken   []string
}

// stubHooks isolates a hook command from the user's settings and speakers.
func stubHooks(t *testing.T, config string) *hookRun {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(voiceconfig.ConfigPathEnv, path)

	run := &hookRun{}
	spawn, speak := spawnHook, speakHook
	t.Cleanup(func() { spawnHook, speakHook = spawn, speak })
	spawnHook = func(args []string, payload []byte) error {
		run.launched, run.payload = args, string(payload)
		return nil
	}
	speakHook = func(_ context.Context, text string) error {
		run.spoken = append(run.spoken, text)
		return nil
	}
	return run
}

func runHooks(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{"hooks"}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestHookCommandHandsOffAndReturns(t *testing.T) {
	for _, event := range []string{"stop", "notify"} {
		run := stubHooks(t, `{}`)
		out, err := runHooks(t, `{"message":"hi"}`, event)
		if err != nil || out != "" {
			t.Errorf("%s: out %q, err %v", event, out, err)
		}
		if want := []string{"hooks", event, "--foreground"}; !slices.Equal(run.launched, want) {
			t.Errorf("%s: launched %q, want %q", event, run.launched, want)
		}
		if run.payload != `{"message":"hi"}` || len(run.spoken) != 0 {
			t.Errorf("%s: payload %q, spoke %q in the foreground", event, run.payload, run.spoken)
		}
	}
}

func TestHookCommandDoesNothingWhileMuted(t *testing.T) {
	run := stubHooks(t, `{"muted":true}`)
	if _, err := runHooks(t, `{}`, "stop"); err != nil || run.launched != nil {
		t.Errorf("launched %q, err %v", run.launched, err)
	}
}

func TestDetachedHookSpeaks(t *testing.T) {
	for event, c := range map[string]struct{ payload, want string }{
		"stop":   {`{"last_assistant_message":"Done."}`, "Claude finished: Done."},
		"notify": {`{"message":"Permission needed"}`, "Permission needed"},
	} {
		run := stubHooks(t, `{}`)
		out, err := runHooks(t, c.payload, event, "--foreground")
		if err != nil || out != "" || !slices.Equal(run.spoken, []string{c.want}) || run.launched != nil {
			t.Errorf("%s: out %q, err %v, spoke %q, launched %q", event, out, err, run.spoken, run.launched)
		}
	}
}

func TestHookCommandSucceedsWhenItCannotHandOff(t *testing.T) {
	stubHooks(t, `{}`)
	spawnHook = func([]string, []byte) error { return os.ErrPermission }
	if out, err := runHooks(t, `{}`, "stop"); err != nil || out != "" {
		t.Errorf("out %q, err %v; a hook must not fail Claude Code's turn", out, err)
	}
}

// The child is this test binary, which writes what it was sent to a file.
func TestStartDetachedDeliversALargePayload(t *testing.T) {
	const env = "AVA_TEST_STDIN_TO"
	if to := os.Getenv(env); to != "" {
		data, _ := io.ReadAll(os.Stdin)
		_ = os.WriteFile(to+".part", data, 0644)
		_ = os.Rename(to+".part", to)
		return
	}
	got := filepath.Join(t.TempDir(), "stdin")
	t.Setenv(env, got)
	payload := bytes.Repeat([]byte("x"), 1<<20)
	if err := startDetached([]string{"-test.run=^TestStartDetachedDeliversALargePayload$"}, payload); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if data, err := os.ReadFile(got); err == nil {
			if !bytes.Equal(data, payload) {
				t.Fatalf("child read %d bytes, want %d", len(data), len(payload))
			}
			return
		}
	}
	t.Fatal("the child never wrote what it read")
}

func TestHooksInstallStatusUninstall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	if out, err := runHooks(t, "", "status", "--check"); err == nil || out != "" {
		t.Errorf("check before install: out %q, err %v", out, err)
	}
	if out, _ := runHooks(t, "", "status", "--json"); out != `{"installed":false,"stop":null,"notification":null}`+"\n" {
		t.Errorf("json before install: %q", out)
	}
	if out, err := runHooks(t, "", "install"); err != nil || !strings.Contains(out, filepath.Join(dir, "settings.json")) {
		t.Fatalf("install: out %q, err %v", out, err)
	}
	if out, err := runHooks(t, "", "status", "--check"); err != nil || out != "" {
		t.Errorf("check after install: out %q, err %v", out, err)
	}
	want := `{"installed":true,"stop":"` + self + ` hooks stop","notification":"` + self + ` hooks notify"}` + "\n"
	if out, _ := runHooks(t, "", "status", "--json"); out != want {
		t.Errorf("json after install: %q, want %q", out, want)
	}
	if out, _ := runHooks(t, "", "status"); !strings.Contains(out, self+" hooks stop") {
		t.Errorf("status: %q", out)
	}
	if _, err := runHooks(t, "", "uninstall"); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := runHooks(t, "", "status", "--check"); err == nil {
		t.Error("still installed after uninstall")
	}
}
