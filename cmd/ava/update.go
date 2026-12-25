package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/buildinfo"
	"github.com/iksnerd/ava/internal/selfupdate"
)

func newUpdateCmd() *cobra.Command {
	var source string
	var force, check, asJSON bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update ava to the latest release",
		Long: "Download the latest release for this Mac, check it against the release's\n" +
			"published SHA-256 checksum, and replace the running ava with it. Nothing on\n" +
			"disk changes unless the checksum matches.\n\n" +
			"A binary built from source (`dev`, or a commit after a tag) is not replaced\n" +
			"unless you pass --force. The Kokoro engine is embedded in the binary, so\n" +
			"updating ava updates it; run `ava setup` again only if a release says to.\n\n" +
			"Source: --source, then AVA_DOWNLOAD_BASE, then the GitHub release (--check\n" +
			"always asks GitHub). A source is\n" +
			"a URL that serves checksums.txt and the archives, to try a build before it\n" +
			"is released.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON && !check {
				return fmt.Errorf("--json goes with --check")
			}
			if check {
				return checkForUpdate(cmd, asJSON)
			}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			if source == "" {
				source = os.Getenv("AVA_DOWNLOAD_BASE")
			}
			res, err := selfupdate.Run(cmd.Context(), selfupdate.Options{
				Current: buildinfo.Get(),
				Exe:     exe,
				GOOS:    runtime.GOOS,
				GOARCH:  runtime.GOARCH,
				Force:   force,
				Source:  source,
				Client:  &http.Client{Timeout: 5 * time.Minute},
				Out:     cmd.OutOrStdout(),
			})
			if err == nil && res.Updated {
				hintStaleEngine(cmd.OutOrStdout(), setupEngineURL)
			}
			return err
		},
	}
	cmd.Flags().StringVar(&source, "source", "", "Base URL serving checksums.txt and the archives (default: AVA_DOWNLOAD_BASE, then the GitHub release)")
	cmd.Flags().BoolVar(&force, "force", false, "Reinstall the same version, go back to an older one, or replace a build made from source")
	cmd.Flags().BoolVar(&check, "check", false, "Only say whether a newer release exists; download nothing")
	cmd.Flags().BoolVar(&asJSON, "json", false, `With --check, print {"current":version,"latest":version,"available":bool}`)
	cmd.MarkFlagsMutuallyExclusive("check", "force")
	cmd.MarkFlagsMutuallyExclusive("check", "source")
	return cmd
}

// updateAnswer is what `--check --json` prints. The menu bar app's
// UpdateChecker.swift decodes it.
type updateAnswer struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
}

func checkForUpdate(cmd *cobra.Command, asJSON bool) error {
	res, err := selfupdate.Check(cmd.Context(), selfupdate.Options{
		Current: buildinfo.Get(),
		Client:  &http.Client{Timeout: 15 * time.Second},
	})
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	switch {
	case asJSON:
		return json.NewEncoder(out).Encode(updateAnswer{res.From, res.To, res.Available})
	case res.Available:
		fmt.Fprintf(out, "ava %s is available (running %s). Run `ava update`.\n", res.To, res.From)
	case res.To == "":
		fmt.Fprintf(out, "%s is not a release build, so there is nothing to compare.\n", res.From)
	default:
		fmt.Fprintf(out, "ava %s is up to date (latest release %s)\n", res.From, res.To)
	}
	return nil
}
