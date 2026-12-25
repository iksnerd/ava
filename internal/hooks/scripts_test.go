package hooks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/testutil"
)

// runHookScript runs a copy of scripts/<name> in a throwaway checkout whose
// bin/ava is stub.
func runHookScript(t *testing.T, name, stub string) string {
	t.Helper()
	root := t.TempDir()
	scripts := filepath.Join(root, "scripts")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{scripts, bin} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{name, "lib.sh"} {
		testutil.WriteExec(t, filepath.Join(scripts, file), string(testutil.RepoFile(t, "scripts", file)))
	}
	testutil.WriteExec(t, filepath.Join(bin, "ava"), stub)

	cmd := exec.Command("bash", filepath.Join(scripts, name))
	cmd.Stdin = strings.NewReader(`{"message":"hi"}`)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
	return string(out)
}

func TestHookScriptsHandOffToAva(t *testing.T) {
	for script, event := range map[string]string{"hook-stop.sh": "stop", "hook-notify.sh": "notify"} {
		got := filepath.Join(t.TempDir(), "got")
		runHookScript(t, script, "#!/bin/sh\n{ echo \"$@\"; cat; } > "+got+"\n")
		data, err := os.ReadFile(got)
		if err != nil {
			t.Fatalf("%s never called ava: %v", script, err)
		}
		if want := "hooks " + event + "\n" + `{"message":"hi"}`; string(data) != want {
			t.Errorf("%s: ava got %q, want %q", script, data, want)
		}
	}
}

// An ava older than `hooks` fails on the unknown command.
func TestHookScriptsAreSilentWithAnOldAva(t *testing.T) {
	old := "#!/bin/sh\necho 'unknown command \"hooks\"' >&2\nexit 1\n"
	for _, script := range []string{"hook-stop.sh", "hook-notify.sh"} {
		if out := runHookScript(t, script, old); out != "" {
			t.Errorf("%s printed %q", script, out)
		}
	}
}
