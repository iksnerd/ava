package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/speaker"
	"github.com/iksnerd/ava/internal/voiceconfig"
	"github.com/iksnerd/ava/pkg/mlx"
)

// newSpeakCmd speaks text through the same path the Claude Code hooks and
// the menu bar app use: Kokoro on the local mlx-engine, falling back to
// macOS `say`, under the global mute and the shared playback lock.
// scripts/speak.sh hands off to it with --async, so the menu bar app speaks
// through this too.
func newSpeakCmd() *cobra.Command {
	var (
		voice     string
		speed     float64
		async     bool
		out       string
		timings   string
		split     string
		outDir    string
		serverURL string
		trace     bool
	)

	cmd := &cobra.Command{
		Use:   "speak [text...]",
		Short: "Speak text out loud via the local Kokoro TTS server",
		Long: "Speak text out loud on this Mac, on-device.\n\n" +
			"With no arguments it reads stdin, so a command's output can be piped\n" +
			"straight in without shell quoting. Blocks until playback finishes\n" +
			"unless --async is passed. Silent while the menu bar app's global\n" +
			"Mute is on, which it warns about rather than pretending to speak.\n\n" +
			"With --out the audio is saved as a WAV instead of played: the mute does\n" +
			"not apply, and there is no macOS `say` fallback, so a down engine is an\n" +
			"error rather than a file in a different voice. --timings also writes\n" +
			"where each segment of the text sits in the audio, for captions.\n\n" +
			"With --out-dir each non-blank line becomes its own WAV (001.wav, 002.wav,\n" +
			"...) with a manifest.json of their durations. Existing files of the same\n" +
			"names are overwritten, and nothing is written if any line fails.",
		Example: "  ava speak \"build finished\"\n" +
			"  git log -1 --format=%s | ava speak\n" +
			"  ava speak --voice bf_emma --speed 0.9 \"slower, british\"\n" +
			"  ava speak --out scene1.wav \"Once upon a time\"\n" +
			"  ava speak --out scene1.wav --timings scene1.json --split sentence < script.txt\n" +
			"  ava speak --out-dir scenes < script.txt",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			var tr *tracer
			if trace {
				tr = newTracer(cmd.ErrOrStderr())
				defer tr.Flush()
			}
			newSpeaker := func() *speaker.Speaker {
				spk := speaker.New(serverURL)
				if tr != nil {
					spk.Trace = tr.Add
				}
				return spk
			}

			text, err := readSpeakText(args, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if err := validateVoice(voice); err != nil {
				return err
			}
			if err := validateServerURL(serverURL); err != nil {
				return err
			}
			file, err := fileArgs{out, timings, split, outDir, async}.options()
			if err != nil {
				return err
			}
			if toFiles(file) {
				file.Voice, file.Speed = voice, speed
				return newSpeaker().Speak(cmd.Context(), text, file)
			}
			warnIfMuted(cmd)
			if async {
				return spawnDetached(detachedSpeakArgs(text, voice, speed, serverURL))
			}
			return newSpeaker().Speak(cmd.Context(), text, speaker.Options{
				Voice: voice,
				Speed: speed,
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&voice, "voice", "", "Kokoro voice id, or several comma-separated to blend as an average (default: the configured voice)")
	flags.Float64Var(&speed, "speed", 0, speedUsage)
	flags.BoolVar(&async, "async", false, "Return immediately instead of waiting for playback to finish")
	flags.StringVar(&out, "out", "", "Save the speech to this WAV file instead of playing it")
	flags.StringVar(&timings, "timings", "", "With --out, also write where each segment of the text sits in the audio, as JSON (start_ms, end_ms, text)")
	flags.StringVar(&outDir, "out-dir", "", "Speak each line of the text into its own WAV in this directory, with a manifest.json of durations and segments")
	flags.StringVar(&split, "split", "", "With --out or --out-dir, how segments are cut: line (default) or sentence")
	flags.StringVar(&serverURL, "server-url", "", serverURLUsage)
	flags.BoolVar(&trace, "trace", false, traceUsage)

	_ = cmd.MarkFlagFilename("out", "wav")
	_ = cmd.MarkFlagFilename("timings", "json")
	_ = cmd.MarkFlagDirname("out-dir")
	_ = cmd.RegisterFlagCompletionFunc("split",
		func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return []string{"line", "sentence"}, cobra.ShellCompDirectiveNoFileComp
		})

	// Shell completion for --voice: the ids are a closed set this binary
	// already knows, so there is no reason to make anyone look them up.
	_ = cmd.RegisterFlagCompletionFunc("voice",
		func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			var out []string
			for _, v := range voiceconfig.Voices() {
				out = append(out, v.ID+"\t"+v.Description)
			}
			return out, cobra.ShellCompDirectiveNoFileComp
		})

	return cmd
}

// fileArgs are the arguments that send speech to files instead of the
// speakers. The CLI flags and the MCP tool's parameters both fill one, so the
// two refuse the same things.
type fileArgs struct {
	out, timings, split, outDir string
	async                       bool
}

// options validates the arguments and returns the speaker options they set:
// a WAV (out), the segment times beside it (timings), how fine the segments
// are (split), or a directory of WAVs, one per line (outDir). It runs before
// synthesis so a long script is not spoken only to be thrown away. Nothing set
// returns the zero value.
func (a fileArgs) options() (speaker.Options, error) {
	pattern, err := speaker.SplitPattern(a.split)
	if err != nil {
		return speaker.Options{}, err
	}
	switch {
	case a.outDir != "":
		if a.out != "" || a.timings != "" {
			return speaker.Options{}, fmt.Errorf("--out-dir writes its own files and a manifest: do not pass --out or --timings with it")
		}
		if a.async {
			return speaker.Options{}, fmt.Errorf("out_dir cannot be combined with async: the files must exist when the call returns")
		}
		return speaker.Options{OutDir: a.outDir, SplitPattern: pattern}, nil
	case a.out != "":
		if a.async {
			return speaker.Options{}, fmt.Errorf("out cannot be combined with async: the file must exist when the call returns")
		}
		for _, path := range []string{a.out, a.timings} {
			if path == "" {
				continue
			}
			if err := checkOutDir(path); err != nil {
				return speaker.Options{}, err
			}
		}
		return speaker.Options{Out: a.out, Timings: a.timings, SplitPattern: pattern}, nil
	case a.timings != "" || a.split != "":
		return speaker.Options{}, fmt.Errorf("timings and split go with a WAV: pass --out or --out-dir (the out or out_dir parameter) as well")
	}
	return speaker.Options{}, nil
}

// toFiles reports whether the options send speech to files.
func toFiles(o speaker.Options) bool { return o.Out != "" || o.OutDir != "" }

// checkOutDir fails before synthesis when the file could not be written
// anyway, so a long script is not synthesized only to be thrown away.
func checkOutDir(path string) error {
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("cannot write %s: directory %s does not exist", path, dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("cannot write %s: %s is not a directory", path, dir)
	}
	return nil
}

// readSpeakText takes the text from the arguments, or from stdin when there
// are none. Speaking nothing is an error rather than a silent success:
// a hook that pipes in an empty transcript should say so, not look like it
// worked.
func readSpeakText(args []string, stdin io.Reader) (string, error) {
	if len(args) > 0 {
		return strings.Join(args, " "), nil
	}

	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("failed to read text from stdin: %w", err)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", fmt.Errorf("nothing to speak: pass the text as arguments or pipe it in")
	}
	return text, nil
}

// validateVoice rejects an unknown voice id instead of letting the engine do
// it. The engine's rejection is indistinguishable from the engine being down,
// so internal/speaker falls back to macOS `say` — meaning a typo in --voice
// used to speak the whole message in a completely different voice and exit 0.
// The ids are a closed set this binary already ships for shell completion.
//
// An empty value means "use the configured voice" and is left alone. Two
// comma-separated ids are a blend, so each side is checked.
func validateVoice(voice string) error {
	if voice == "" {
		return nil
	}
	known := make(map[string]bool, len(voiceconfig.Voices()))
	for _, v := range voiceconfig.Voices() {
		known[v.ID] = true
	}
	for _, id := range strings.Split(voice, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			return fmt.Errorf("invalid --voice %q: empty id in the blend", voice)
		}
		if !known[id] {
			return fmt.Errorf(
				"unknown voice %q (run `ava voices` to list the %d available)",
				id, len(known))
		}
	}
	return nil
}

// detachedSpeakArgs is the child's command line for `speak --async`: the same
// speech, synchronous, with the text after "--" so text starting with a dash
// is not read as a flag.
func detachedSpeakArgs(text, voice string, speed float64, serverURL string) []string {
	args := []string{"speak"}
	if voice != "" {
		args = append(args, "--voice", voice)
	}
	if speed != 0 {
		args = append(args, "--speed", strconv.FormatFloat(speed, 'f', -1, 64))
	}
	if serverURL != "" {
		args = append(args, "--server-url", serverURL)
	}
	return append(args, "--", text)
}

// spawnDetached runs this binary with args in a new session, detached from
// the caller's terminal, and returns without waiting.
//
// `speak --async` used to start a goroutine inside this process and return,
// and the process exited with the goroutine still running: nothing was ever
// spoken. Async only works where the process outlives the call, which for
// the CLI means a second process. (The MCP server is long-lived, so it keeps
// speaker.Options.Async.) A variable so tests can see what would be launched
// without launching it.
var spawnDetached = func(args []string) error { return startDetached(args, nil) }

// startDetached is spawnDetached with stdin written to the child, when there
// is any, for text too large to be an argument.
func startDetached(args []string, stdin []byte) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find own binary to run in the background: %w", err)
	}
	cmd := exec.Command(self, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var pipe io.WriteCloser
	if stdin != nil {
		if pipe, err = cmd.StdinPipe(); err != nil {
			return fmt.Errorf("start background speaker: %w", err)
		}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background speaker: %w", err)
	}
	if pipe != nil {
		_, writeErr := pipe.Write(stdin)
		if err := errors.Join(writeErr, pipe.Close()); err != nil {
			return fmt.Errorf("send the text to the background speaker: %w", err)
		}
	}
	return cmd.Process.Release()
}

// validateServerURL rejects a --server-url that cannot be an engine, so a typo
// fails here naming itself, not after an auto-start as "did not come up".
// Empty means the default.
func validateServerURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid --server-url %q: want an http or https URL such as %s", raw, mlx.DefaultServerURL)
	}
	return nil
}
