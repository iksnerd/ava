package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exe = "/opt/bin/ava"

func settingsFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func change(t *testing.T, do func(path, exe string) (bool, error), path string) bool {
	t.Helper()
	changed, err := do(path, exe)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

const installed = `{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "/opt/bin/ava hooks stop"
          }
        ]
      }
    ],
    "Notification": [
      {
        "matcher": "^(?!idle_prompt$)",
        "hooks": [
          {
            "type": "command",
            "command": "/opt/bin/ava hooks notify"
          }
        ]
      }
    ]
  }
}
`

func TestInstallCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude", "settings.json")
	if !change(t, Install, path) {
		t.Error("reported no change")
	}
	if got := read(t, path); got != installed {
		t.Errorf("got:\n%s", got)
	}
}

func TestInstallKeepsEverythingElseInOrder(t *testing.T) {
	before := `{
    "zeta": 1.50,
    "hooks": {
        "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "guard <in >out && x"}]}],
        "Stop": [{"matcher": "", "hooks": [{"type": "command", "command": "say done", "timeout": 5}]}]
    },
    "alpha": {"b": "é", "a": null}
}`
	path := settingsFile(t, before)
	change(t, Install, path)
	got := read(t, path)

	order := []string{`"zeta": 1.50`, `"PreToolUse"`, `guard <in >out && x`, `"Stop"`, `say done`, `"timeout": 5`,
		`/opt/bin/ava hooks stop`, `"Notification"`, `"alpha"`, `"b": "é"`, `"a": null`}
	at := 0
	for _, want := range order {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, got)
		}
		at += i
	}
	if !strings.Contains(got, "\n    \"zeta\"") {
		t.Errorf("indentation changed:\n%s", got)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
}

func TestInstallIsIdempotentAndBacksUpOnce(t *testing.T) {
	path := settingsFile(t, `{"model":"opus"}`)
	backup := path + backupSuffix
	change(t, Install, path)
	first := read(t, path)
	if got := read(t, backup); got != `{"model":"opus"}` {
		t.Errorf("backup %q", got)
	}
	if change(t, Install, path) || read(t, path) != first {
		t.Error("a second install changed the file")
	}
	change(t, Uninstall, path)
	if got := read(t, backup); got != `{"model":"opus"}` {
		t.Errorf("the backup was overwritten: %q", got)
	}
}

func TestInstallReplacesEarlierAvaEntries(t *testing.T) {
	path := settingsFile(t, `{"hooks":{
		"Stop":[
			{"hooks":[{"type":"command","command":"bash /srv/me/ava/scripts/hook-stop.sh"}]},
			{"matcher":"x","hooks":[{"type":"command","command":"bash \"/srv/me/my clone/scripts/hook-stop.sh\""},{"type":"command","command":"keep-me"}]},
			{"hooks":[{"type":"command","command":"'/old place/ava' hooks stop"}]}
		],
		"Notification":[
			{"hooks":[{"type":"command","command":"/usr/local/bin/ava hooks notify"},{"type":"command","command":"keep-too"}]}
		]
	}}`)
	change(t, Install, path)
	got := read(t, path)
	for _, gone := range []string{"hook-stop.sh", "old place", "/usr/local/bin/ava"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q survived:\n%s", gone, got)
		}
	}
	for _, once := range []string{"/opt/bin/ava hooks stop", "/opt/bin/ava hooks notify", "keep-me", "keep-too", `"matcher": "x"`} {
		if n := strings.Count(got, once); n != 1 {
			t.Errorf("%q appears %d times:\n%s", once, n, got)
		}
	}
	if change(t, Install, path) {
		t.Error("a second install changed the file")
	}
}

func TestInstallKeepsACorrectEntryWhereItIs(t *testing.T) {
	path := settingsFile(t, `{"hooks":{
		"Stop":[{"hooks":[{"type":"command","command":"/opt/bin/ava hooks stop","timeout":9},{"type":"command","command":"after"}]}],
		"Notification":[{"matcher":"^(?!idle_prompt$)","hooks":[{"type":"command","command":"/opt/bin/ava hooks notify"}]},{"hooks":[{"type":"command","command":"later"}]}]
	}}`)
	before := read(t, path)
	if change(t, Install, path) || read(t, path) != before {
		t.Errorf("rewrote a correct file:\n%s", read(t, path))
	}
}

func TestInstallLeavesOtherScriptsOfTheSameName(t *testing.T) {
	scripts := filepath.Join(t.TempDir(), "other", "scripts")
	if err := os.MkdirAll(scripts, 0755); err != nil {
		t.Fatal(err)
	}
	other := "bash " + filepath.Join(scripts, "hook-stop.sh")
	path := settingsFile(t, `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"`+other+`"}]}]}}`)
	change(t, Install, path)
	if !strings.Contains(read(t, path), other) {
		t.Errorf("removed a script that is not ava's:\n%s", read(t, path))
	}
}

func TestInstallQuotesAPathWithSpaces(t *testing.T) {
	path := settingsFile(t, `{}`)
	self := "/srv/x y/it's/ava"
	if _, err := Install(path, self); err != nil {
		t.Fatal(err)
	}
	if want := `'/srv/x y/it'\\''s/ava' hooks stop`; !strings.Contains(read(t, path), want) {
		t.Errorf("want %s in:\n%s", want, read(t, path))
	}
	if changed, err := Install(path, self); err != nil || changed {
		t.Errorf("second install: changed %v, err %v", changed, err)
	}
	status, err := ReadStatus(path, self)
	if err != nil || status.Stop == "" || status.Notification == "" {
		t.Errorf("status %+v, %v", status, err)
	}
}

func TestInstallFollowsASymlink(t *testing.T) {
	target := settingsFile(t, `{}`)
	link := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	change(t, Install, link)
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a file")
	}
	// The target had no final newline, so it still has none.
	if read(t, target) != strings.TrimSuffix(installed, "\n") {
		t.Errorf("target:\n%s", read(t, target))
	}
}

func TestBadSettingsAreRefusedUntouched(t *testing.T) {
	for name, body := range map[string]string{
		"invalid JSON":        `{"secret": "hunter2",`,
		"empty":               ``,
		"two values":          `{} {}`,
		"not an object":       `["hunter2"]`,
		"hooks not an object": `{"hooks": []}`,
		"event not an array":  `{"hooks": {"Stop": {"hunter2": 1}}}`,
		"group not an object": `{"hooks": {"Stop": ["hunter2"]}}`,
		"group without hooks": `{"hooks": {"Notification": [{"matcher": "x"}]}}`,
		"hook not an object":  `{"hooks": {"Stop": [{"hooks": ["hunter2"]}]}}`,
		"duplicate hooks":     `{"hooks": {}, "hooks": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := settingsFile(t, body)
			for _, do := range []func(string, string) (bool, error){Install, Uninstall} {
				_, err := do(path, exe)
				if err == nil {
					t.Fatal("accepted")
				}
				if strings.Contains(err.Error(), "hunter2") {
					t.Errorf("error shows the file: %v", err)
				}
			}
			if read(t, path) != body {
				t.Error("the file changed")
			}
			if _, err := os.Stat(path + backupSuffix); err == nil {
				t.Error("backed up a file it did not change")
			}
		})
	}
}

func TestUninstallRemovesOnlyAvasEntries(t *testing.T) {
	path := settingsFile(t, `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"keep-me"},{"type":"command","command":"/opt/bin/ava hooks stop"}]}],"Notification":[{"matcher":"m","hooks":[{"type":"command","command":"bash /srv/me/ava/scripts/hook-notify.sh"}]}]}}`)
	change(t, Uninstall, path)
	want := `{
  "model": "opus",
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "keep-me"
          }
        ]
      }
    ]
  }
}
`
	if got := strings.TrimSuffix(read(t, path), "\n") + "\n"; got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestUninstallOfAnInstallLeavesAnEmptyObject(t *testing.T) {
	path := settingsFile(t, installed)
	change(t, Uninstall, path)
	if got := read(t, path); got != "{}\n" {
		t.Errorf("got %q", got)
	}
}

func TestUninstallWithoutASettingsFileWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if change(t, Uninstall, path) {
		t.Error("reported a change")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("created a settings file")
	}
}

func TestReadStatus(t *testing.T) {
	path := settingsFile(t, installed)
	got, err := ReadStatus(path, exe)
	want := Status{Stop: "/opt/bin/ava hooks stop", Notification: "/opt/bin/ava hooks notify"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	got, err = ReadStatus(filepath.Join(t.TempDir(), "none.json"), exe)
	if err != nil || got != (Status{}) {
		t.Errorf("no file: got %+v, %v", got, err)
	}
}

func TestSettingsPath(t *testing.T) {
	t.Setenv("HOME", "/srv/me")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if got, err := SettingsPath(); err != nil || got != "/srv/me/.claude/settings.json" {
		t.Errorf("got %q, %v", got, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/elsewhere")
	if got, err := SettingsPath(); err != nil || got != "/elsewhere/settings.json" {
		t.Errorf("got %q, %v", got, err)
	}
}
