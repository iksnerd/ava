package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/testutil"
)

// runUninstall runs `make uninstall` against a scratch HOME. The stubs stand in
// for everything that would reach the real machine: the app lookup and quit,
// and the engine, which the control script looks for on engineURL.
func runUninstall(t *testing.T, engineURL string, appRunning bool) (out, ava string, quits string, err error) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("the uninstall target is macOS only")
	}
	home, stub := t.TempDir(), t.TempDir()
	ava = filepath.Join(home, ".local", "bin", "ava")
	if err := os.MkdirAll(filepath.Dir(ava), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteExec(t, ava, "#!/bin/sh\nexit 0\n")

	running := filepath.Join(stub, "app-running")
	if appRunning {
		if err := os.WriteFile(running, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	quits = filepath.Join(stub, "quits")
	testutil.WriteExec(t, filepath.Join(stub, "lsappinfo"),
		"#!/bin/sh\n[ -f "+running+" ] && echo 'ASN:0x0-0x1:'\nexit 0\n")
	testutil.WriteExec(t, filepath.Join(stub, "osascript"),
		"#!/bin/sh\necho \"$*\" >> "+quits+"\nrm -f "+running+"\n")

	cmd := exec.Command("make", "-C", filepath.Join("..", ".."), "uninstall")
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + stub + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"AVA_ENGINE_URL=" + engineURL,
		"AVA_ENGINE_PID_FILE=" + filepath.Join(home, "engine.pid"),
	}
	b, err := cmd.CombinedOutput()
	return string(b), ava, quits, err
}

func TestUninstallQuitsTheAppAndRemovesTheBinary(t *testing.T) {
	out, ava, quits, err := runUninstall(t, "http://127.0.0.1:1", true)
	if err != nil {
		t.Fatalf("make uninstall: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(quits); !strings.Contains(string(got), "xyz.iksnerd.ava") {
		t.Errorf("the running app was not asked to quit: %q\n%s", got, out)
	}
	if _, err := os.Stat(ava); !os.IsNotExist(err) {
		t.Errorf("ava was left behind:\n%s", out)
	}
}

func TestUninstallFailsWhileTheEngineStillAnswers(t *testing.T) {
	// A server the control script did not start, so it leaves it running.
	engine := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer engine.Close()

	out, ava, quits, err := runUninstall(t, engine.URL, false)
	if err == nil || strings.Contains(out, "Uninstalled") {
		t.Fatalf("uninstall reported success with the engine running (err = %v):\n%s", err, out)
	}
	if _, err := os.Stat(ava); err != nil {
		t.Errorf("a failed uninstall removed ava: %v", err)
	}
	if _, err := os.Stat(quits); err == nil {
		t.Error("asked an app that is not running to quit")
	}
}
