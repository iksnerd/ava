package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/enginedist"
	"github.com/iksnerd/ava/internal/testutil"
)

// installed lays out a scratch HOME as install.sh, `ava setup`,
// `make install-raycast` and `ava hooks install` leave one. The engine script
// is a stub, so nothing on this machine is stopped.
func installed(t *testing.T, engineStatus string) (exe, raycast, engine, settings string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv(enginedist.ScriptEnv, "")

	exe = filepath.Join(home, ".local", "bin", "ava")
	raycast = filepath.Join(home, "raycast-scripts", "whisper-transcribe.sh")
	settings = filepath.Join(home, ".claude", "settings.json")
	engine, err := enginedist.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{exe, raycast, settings, filepath.Join(engine, "scripts", "x")} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteExec(t, exe, "#!/bin/sh\n")
	testutil.WriteExec(t, raycast, "#!/bin/bash\nexec "+exe+"\n")
	testutil.WriteExec(t, filepath.Join(engine, "scripts", "mlx-engine-server.sh"),
		"#!/bin/bash\n[ \"$1\" = status ] && echo '"+engineStatus+"'\nexit 0\n")
	hooksJSON := `{"model":"x","hooks":{"Stop":[{"hooks":[{"type":"command","command":"` + exe + ` hooks stop"}]}]}}`
	if err := os.WriteFile(settings, []byte(hooksJSON), 0644); err != nil {
		t.Fatal(err)
	}
	return exe, raycast, engine, settings
}

func uninstall(t *testing.T, exe string, args ...string) (string, error) {
	t.Helper()
	previous := ownBinary
	ownBinary = func() (string, error) { return exe, nil }
	t.Cleanup(func() { ownBinary = previous })
	var out bytes.Buffer
	cmd := newUninstallCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestUninstallWithoutYesOnlySaysWhatItWouldRemove(t *testing.T) {
	exe, raycast, engine, settings := installed(t, "mlx-engine server is STOPPED")

	out, err := uninstall(t, exe)
	if err == nil {
		t.Error("want a non-zero exit when nothing was removed")
	}
	for _, path := range []string{exe, raycast, engine, settings} {
		if !strings.Contains(out, path) {
			t.Errorf("the plan does not name %s:\n%s", path, out)
		}
		if !exists(path) {
			t.Errorf("removed %s without --yes", path)
		}
	}
}

func TestUninstallRemovesWhatAvaInstalled(t *testing.T) {
	exe, raycast, engine, settings := installed(t, "mlx-engine server is STOPPED")

	out, err := uninstall(t, exe, "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, path := range []string{exe, raycast, engine} {
		if exists(path) {
			t.Errorf("left %s behind", path)
		}
	}
	left, _ := os.ReadFile(settings)
	if strings.Contains(string(left), "hooks stop") || !strings.Contains(string(left), `"model"`) {
		t.Errorf("settings should keep the user's keys and lose ava's hook:\n%s", left)
	}
}

func TestUninstallRemovesNothingWhileTheEngineStillRuns(t *testing.T) {
	exe, raycast, engine, _ := installed(t, "mlx-engine server is RUNNING")

	out, err := uninstall(t, exe, "--yes")
	if err == nil {
		t.Fatalf("want an error, got:\n%s", out)
	}
	for _, path := range []string{exe, raycast, engine} {
		if !exists(path) {
			t.Errorf("removed %s with the engine running", path)
		}
	}
}

func TestUninstallKeepsTheAppsOwnBinaryAndAnotherAvasRaycastScript(t *testing.T) {
	_, raycast, _, _ := installed(t, "mlx-engine server is STOPPED")
	bundled := filepath.Join(t.TempDir(), "Ava.app", "Contents", "Resources", "ava")
	if err := os.MkdirAll(filepath.Dir(bundled), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteExec(t, bundled, "#!/bin/sh\n")

	out, err := uninstall(t, bundled, "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !exists(bundled) {
		t.Error("removed the binary inside the app bundle")
	}
	if !exists(raycast) {
		t.Error("removed a Raycast script that runs a different ava")
	}
}

// AVA_ENGINE_DIR can name a folder that holds other things, the home directory
// included, so only what the bundle put there may go.
func TestUninstallLeavesWhatElseIsInTheEngineDirectory(t *testing.T) {
	exe, _, _, _ := installed(t, "mlx-engine server is STOPPED")
	shared := t.TempDir()
	t.Setenv(enginedist.DirEnv, shared)
	if _, err := enginedist.Materialize(shared); err != nil {
		t.Fatal(err)
	}
	testutil.WriteExec(t, filepath.Join(shared, enginedist.ScriptRelPath),
		"#!/bin/bash\n[ \"$1\" = status ] && echo STOPPED\nexit 0\n")
	own := []string{filepath.Join(shared, "notes.txt"), filepath.Join(shared, "scripts", "mine.sh")}
	venv := filepath.Join(shared, "mlx-engine", ".venv", "bin", "python")
	for _, path := range append([]string{venv}, own...) {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		testutil.WriteExec(t, path, "x")
	}

	out, err := uninstall(t, exe, "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, path := range own {
		if !exists(path) {
			t.Errorf("removed %s, which ava did not put there", path)
		}
	}
	for _, path := range []string{filepath.Join(shared, "mlx-engine"), filepath.Join(shared, enginedist.ScriptRelPath)} {
		if exists(path) {
			t.Errorf("left %s behind", path)
		}
	}
}

// linkedInstall turns the scratch install's ava into a symlink to a build
// elsewhere. The build is not named "ava", so a hook naming it is only found
// by following the link.
func linkedInstall(t *testing.T, targetDir ...string) (link, target, settings string) {
	t.Helper()
	link, _, _, settings = installed(t, "mlx-engine server is STOPPED")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target = filepath.Join(append(append([]string{dir}, targetDir...), "ava-dev")...)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(link, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link, target, settings
}

func TestUninstallThroughASymlinkRemovesOnlyTheLinkAndSaysSo(t *testing.T) {
	for name, targetDir := range map[string][]string{
		"a build":           nil,
		"an app's own copy": {"Ava.app", "Contents", "Resources"},
	} {
		t.Run(name, func(t *testing.T) {
			link, target, _ := linkedInstall(t, targetDir...)

			plan, _ := uninstall(t, link)
			result, err := uninstall(t, link, "--yes")
			if err != nil {
				t.Fatalf("%v\n%s", err, result)
			}
			for _, out := range []string{plan, result} {
				if !strings.Contains(out, "the link "+link) || !strings.Contains(out, target+", which stays") {
					t.Errorf("want the link named as removed and %s as staying:\n%s", target, out)
				}
				if strings.Contains(out, "ava itself") {
					t.Errorf("claims to remove ava itself:\n%s", out)
				}
			}
			if _, err := os.Lstat(link); !os.IsNotExist(err) {
				t.Errorf("left the link behind: %v", err)
			}
			if !exists(target) {
				t.Errorf("removed %s, the link's target", target)
			}
		})
	}
}

func TestUninstallThroughASymlinkRemovesHooksNamingTheLinkOrItsTarget(t *testing.T) {
	link, target, settings := linkedInstall(t)
	hooksJSON := `{"hooks":{` +
		`"Stop":[{"hooks":[{"type":"command","command":"` + link + ` hooks stop"}]}],` +
		`"Notification":[{"hooks":[{"type":"command","command":"` + target + ` hooks notify"}]}]}}`
	if err := os.WriteFile(settings, []byte(hooksJSON), 0644); err != nil {
		t.Fatal(err)
	}

	out, err := uninstall(t, link, "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	left, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"hooks stop", "hooks notify"} {
		if strings.Contains(string(left), command) {
			t.Errorf("left %q registered:\n%s", command, left)
		}
	}
}
