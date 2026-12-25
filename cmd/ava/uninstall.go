package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/enginedist"
	"github.com/iksnerd/ava/internal/hooks"
)

// ownBinary is the path ava was run by. A variable so a test can point it at
// a scratch install.
var ownBinary = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find own binary: %w", err)
	}
	return filepath.Abs(exe)
}

// uninstallPlan is what ava itself put on this machine and nothing else
// shares. Models, settings and the app are left to the user.
type uninstallPlan struct {
	settings string // Claude Code's settings.json, when it registers an ava hook
	engine   string // the engine bundle and its Python environment
	raycast  string // the Raycast script, when it runs this ava
	binary   string // this ava, unless it is the app's own
	target   string // what binary points to, when it is a symlink; it stays
}

func planUninstall() (uninstallPlan, error) {
	var plan uninstallPlan
	settings, err := hooks.SettingsPath()
	if err != nil {
		return plan, err
	}
	exe, err := ownBinary()
	if err != nil {
		return plan, err
	}
	target, err := linkTarget(exe)
	if err != nil {
		return plan, err
	}
	for _, program := range []string{exe, target} {
		if program == "" {
			continue
		}
		status, err := hooks.ReadStatus(settings, program)
		if err != nil {
			return plan, err
		}
		if status.Stop != "" || status.Notification != "" {
			plan.settings = settings
		}
	}
	engine, err := enginedist.DefaultDir()
	if err != nil {
		return plan, err
	}
	if _, err := os.Stat(engine); err == nil {
		plan.engine = engine
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return plan, err
	}
	raycast := filepath.Join(home, "raycast-scripts", "whisper-transcribe.sh")
	if script, err := os.ReadFile(raycast); err == nil && strings.Contains(string(script), exe) {
		plan.raycast = raycast
	}
	// Removing a file from inside the bundle would break its signature, and
	// it goes when the app does.
	if !strings.Contains(exe, ".app/Contents/") {
		plan.binary = exe
		plan.target = target
	}
	return plan, nil
}

// linkTarget is the file path leads to when it is a symlink, else "".
// os.Executable on macOS reports the link ava was run by, not this.
func linkTarget(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("check own binary: %w", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", nil
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("follow own binary's link: %w", err)
	}
	return target, nil
}

func (p uninstallPlan) describe(out io.Writer) {
	for _, item := range []struct{ path, what string }{
		{p.settings, "ava's Claude Code hooks, in"},
		{p.engine, "the speech engine and its Python environment,"},
		{p.raycast, "the Raycast script"},
	} {
		if item.path != "" {
			fmt.Fprintf(out, "  %s %s\n", item.what, item.path)
		}
	}
	switch {
	case p.target != "":
		fmt.Fprintf(out, "  the link %s, but not %s, which stays\n", p.binary, p.target)
	case p.binary != "":
		fmt.Fprintf(out, "  ava itself, %s\n", p.binary)
	}
}

// stopEngine stops the server started from the installed bundle and makes
// sure it is gone: deleting the environment under a live server leaves a
// process nothing can stop by name.
func stopEngine() error {
	script, ok := enginedist.InstalledScript()
	if !ok {
		return nil
	}
	if out, err := exec.Command("bash", script, "stop", "--keep-autostart").CombinedOutput(); err != nil {
		return fmt.Errorf("stop the speech engine: %w\n%s", err, out)
	}
	out, err := exec.Command("bash", script, "status").CombinedOutput()
	if err != nil {
		return fmt.Errorf("check the speech engine: %w\n%s", err, out)
	}
	if strings.Contains(string(out), "RUNNING") {
		return fmt.Errorf("the speech engine is still running; stop it and run this again:\n%s", out)
	}
	return nil
}

func (p uninstallPlan) remove() error {
	if p.engine != "" {
		if err := stopEngine(); err != nil {
			return err
		}
	}
	if p.settings != "" {
		exe, err := ownBinary()
		if err != nil {
			return err
		}
		// A hook may name the link or what it leads to.
		for _, program := range []string{exe, p.target} {
			if program == "" {
				continue
			}
			if _, err := hooks.Uninstall(p.settings, program); err != nil {
				return err
			}
		}
	}
	// The binary goes last, so a failure above leaves a way to run this again.
	if p.engine != "" {
		if err := enginedist.Remove(p.engine); err != nil {
			return err
		}
	}
	for _, path := range []string{p.raycast, p.binary} {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove %s: %w", path, err)
		}
	}
	return nil
}

func newUninstallCmd() *cobra.Command {
	var isConfirmed bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove ava, its speech engine and its hooks",
		Long: "List what ava installed and, with --yes, remove it: the Claude Code hooks, the\n" +
			"speech engine, the Raycast script and this binary. Speech models, your settings,\n" +
			"the menu bar app and the MCP registration are left in place.\n\n" +
			"Without --yes nothing is removed and the exit status is non-zero.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			plan, err := planUninstall()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !isConfirmed {
				fmt.Fprintln(out, "This would remove:")
				plan.describe(out)
				fmt.Fprintln(out, "Nothing was removed. Run `ava uninstall --yes` to do it.")
				return silentExit{}
			}
			if err := plan.remove(); err != nil {
				return err
			}
			fmt.Fprintln(out, "Removed:")
			plan.describe(out)
			fmt.Fprintln(out, "Left in place (docs/uninstall.md says how to remove them): speech models,\n"+
				"config.json, Ava.app, the MCP registration and permission grants.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&isConfirmed, "yes", false, "Remove, instead of only listing")
	return cmd
}
