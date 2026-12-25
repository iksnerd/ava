package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/hooks"
	"github.com/iksnerd/ava/internal/speaker"
	"github.com/iksnerd/ava/internal/voiceconfig"
)

// Variables so tests can see what a hook would launch and say.
var (
	spawnHook = startDetached
	speakHook = func(ctx context.Context, text string) error {
		return speaker.New("").Speak(ctx, text, speaker.Options{})
	}
)

// newHooksCmd is what Claude Code runs when it finishes a turn or wants
// attention, and the commands that register those hooks.
func newHooksCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "hooks",
		Short:         "Speak when Claude Code finishes or needs you",
		Args:          noArgsSuggesting,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newHookRunCmd("stop", "Announce a finished turn (Claude Code's Stop hook; payload on stdin)", hooks.Announcer.StopMessage),
		newHookRunCmd("notify", "Speak a notification (Claude Code's Notification hook; payload on stdin)", hooks.Announcer.NotifyMessage),
		newHooksEditCmd("install", "Register the hooks in Claude Code's settings.json", hooks.Install,
			"Registered the hooks in %s. Restart Claude Code to load them.\n", "The hooks are already registered in %s.\n"),
		newHooksEditCmd("uninstall", "Remove ava's hooks from Claude Code's settings.json", hooks.Uninstall,
			"Removed ava's hooks from %s.\n", "No ava hooks in %s.\n"),
		newHooksStatusCmd(),
	)
	return cmd
}

// newHookRunCmd returns at once, leaving the summary and the speech to a
// detached copy of itself. It writes nothing to stdout, which Claude Code
// reads, and always succeeds: a hook that fails interrupts the session.
func newHookRunCmd(event, short string, message func(hooks.Announcer, context.Context, []byte) string) *cobra.Command {
	var isForeground bool
	run := func(cmd *cobra.Command) error {
		payload, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return fmt.Errorf("read the payload: %w", err)
		}
		settings := voiceconfig.Load()
		if settings.Muted {
			return nil
		}
		if !isForeground {
			return spawnHook([]string{"hooks", event, "--foreground"}, payload)
		}
		return speakHook(cmd.Context(), message(hooks.NewAnnouncer(settings), cmd.Context(), payload))
	}
	cmd := &cobra.Command{
		Use:   event,
		Short: short,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := run(cmd); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "ava hooks %s: %v\n", event, err)
			}
		},
	}
	cmd.Flags().BoolVar(&isForeground, "foreground", false, "Do the work in this process")
	_ = cmd.Flags().MarkHidden("foreground")
	return cmd
}

func newHooksEditCmd(use, short string, edit func(path, exe string) (bool, error), changedText, unchangedText string) *cobra.Command {
	return &cobra.Command{
		Use:           use,
		Short:         short,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, exe, err := hookPaths()
			if err != nil {
				return err
			}
			changed, err := edit(path, exe)
			if err != nil {
				return err
			}
			text := unchangedText
			if changed {
				text = changedText
			}
			fmt.Fprintf(cmd.OutOrStdout(), text, path)
			return nil
		},
	}
}

// hookPaths is the settings file and this ava. The path ava was run by is kept
// unresolved: a symlink such as Homebrew's survives an upgrade, its target
// does not.
func hookPaths() (settings, exe string, err error) {
	settings, err = hooks.SettingsPath()
	if err != nil {
		return "", "", err
	}
	exe, err = os.Executable()
	if err != nil {
		return "", "", fmt.Errorf("find own binary: %w", err)
	}
	exe, err = filepath.Abs(exe)
	return settings, exe, err
}

func newHooksStatusCmd() *cobra.Command {
	var check, asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether the Claude Code hooks are registered",
		Long: "Show what is registered in Claude Code's settings.json. Exits 0 either way;\n" +
			"pass --check to get a non-zero exit unless both hooks are registered.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, exe, err := hookPaths()
			if err != nil {
				return err
			}
			status, err := hooks.ReadStatus(path, exe)
			if err != nil {
				return err
			}
			installed := status.Stop != "" && status.Notification != ""
			out := cmd.OutOrStdout()
			switch {
			case asJSON:
				orNull := func(command string) *string {
					if command == "" {
						return nil
					}
					return &command
				}
				encoder := json.NewEncoder(out)
				encoder.SetEscapeHTML(false)
				if err := encoder.Encode(struct {
					Installed    bool    `json:"installed"`
					Stop         *string `json:"stop"`
					Notification *string `json:"notification"`
				}{installed, orNull(status.Stop), orNull(status.Notification)}); err != nil {
					return err
				}
			case !check:
				orNone := func(command string) string {
					if command == "" {
						return "not registered"
					}
					return command
				}
				fmt.Fprintf(out, "Settings:     %s\nStop:         %s\nNotification: %s\n",
					path, orNone(status.Stop), orNone(status.Notification))
			}
			if check && !installed {
				return silentExit{}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "Print nothing and exit non-zero unless both hooks are registered")
	cmd.Flags().BoolVar(&asJSON, "json", false, `Print {"installed":bool,"stop":command|null,"notification":command|null} on stdout`)
	return cmd
}
