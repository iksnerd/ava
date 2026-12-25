package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/audio"
	"github.com/iksnerd/ava/internal/buildinfo"
	"github.com/iksnerd/ava/internal/clipboard"
	"github.com/iksnerd/ava/internal/recording"
	"github.com/iksnerd/ava/pkg/stt"
	"github.com/iksnerd/ava/pkg/stt/whisper"
)

// newDictationDir makes this run's own directory under root and returns a
// cleanup that removes only that. It first removes what killed dictations left.
// root is internal/audio's TempDir, shared
// with ava monitor, which keeps its call transcripts there: removing the
// whole root, as dictation used to, unlinked a live call's transcript. A
// directory per run also keeps two dictations from sharing one prompt.wav.
func newDictationDir(root string) (dir string, cleanup func(), err error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", nil, fmt.Errorf("failed to create %s: %w", root, err)
	}
	removeStaleDictationDirs(root)
	dir, err = os.MkdirTemp(root, dictationDirPrefix+"*")
	if err != nil {
		return "", nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

const (
	dictationDirPrefix = "dictate-"
	// staleDictationAge is far past what a live dictation can reach: recording
	// is capped at two minutes and transcription takes seconds.
	staleDictationAge = time.Hour
)

// removeStaleDictationDirs removes the directories, recordings included, of
// dictations that died without cleaning up. A failure is reported and does not
// stop the dictation about to start.
func removeStaleDictationDirs(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ Could not look for old recordings in %s: %v\n", root, err)
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), dictationDirPrefix) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue // its own dictation just removed it
		}
		if err == nil && time.Since(info.ModTime()) > staleDictationAge {
			err = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ Could not remove an old recording: %v\n", err)
		}
	}
}

// options holds the parsed --flag values for the root command's RunE.
type options struct {
	contextFile string
	outputFile  string
	workDir     string
	modelName   string
	language    string
	beamSize    int
	noPaste     bool
	noSound     bool
	showStatus  bool
}

func newRootCmd() *cobra.Command {
	var opts options

	cmd := &cobra.Command{
		Use:   "ava",
		Short: "Record audio, transcribe it, and copy/paste the result",
		Long: "Ava: on-device dictation and speech for macOS.\n\n" +
			"With no command, ava dictates: it records until you stop talking, transcribes\n" +
			"with whisper.cpp, and pastes the text at your cursor.\n\n" +
			"First time on this Mac:\n" +
			"  ava setup            install sox, whisper-cli, the speech model and the Kokoro voice\n" +
			"  ava speak \"hello\"    check that speech works\n" +
			"  ava                  dictate; macOS asks once for Microphone (for the app you\n" +
			"                       run it from) and Accessibility (to paste)\n\n" +
			"Guide: https://github.com/iksnerd/ava/blob/main/docs/getting-started.md",
		Version:       buildinfo.Get(),
		Args:          noArgsSuggesting,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.contextFile, "context", "", "Path to context file (optional)")
	flags.StringVar(&opts.outputFile, "output", "", "Output file for transcription (optional)")
	flags.StringVar(&opts.workDir, "dir", "", "Run as if started from this directory (affects --context discovery)")
	flags.StringVar(&opts.modelName, "model", "", modelSizeUsage)
	flags.StringVar(&opts.language, "lang", "en", languageUsage)
	flags.IntVar(&opts.beamSize, "beam-size", 0, beamSizeUsage)
	flags.BoolVar(&opts.noPaste, "no-paste", false, "Copy to the clipboard but don't paste")
	flags.BoolVar(&opts.noSound, "no-sound", false, "Disable sound effects")
	flags.BoolVar(&opts.showStatus, "verbose", true, "Show processing status")
	// --verbose already defaults to true, so the only way to get a quiet run was
	// `--verbose=false`. Every other command in this binary spells that --quiet
	// (a11y), so offer it here too rather than having one idea with two opposite
	// spellings. --verbose stays for anything already passing it.
	var quiet bool
	flags.BoolVar(&quiet, "quiet", false, "Suppress processing status (inverse of --verbose)")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		if quiet {
			opts.showStatus = false
		}
	}

	flags.Bool("json", false, "With --version, print {\"version\":\"...\"} instead of the text line")
	cmd.SetVersionTemplate(`{{if eq (.Flags.Lookup "json").Value.String "true"}}{"version":{{printf "%q" .Version}}}{{else}}{{with .DisplayName}}{{printf "%s " .}}{{end}}{{printf "version %s" .Version}}{{end}}
`)

	cmd.AddCommand(
		newEngineCmd(),
		newSetupCmd(),
		newSetupModelCmd(),
		newMcpCmd(),
		newSpeakCmd(),
		newHooksCmd(),
		newStopCmd(),
		newVoicesCmd(),
		newTranscribeCmd(),
		newA11yCmd(),
		newMonitorCmd(),
		newUpdateCmd(),
	)

	return cmd
}

// Execute runs the root command and exits non-zero on failure.
func Execute() {
	if err := newRootCmd().Execute(); err != nil {
		if !isSilentExit(err) {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		}
		os.Exit(1)
	}
}

// soundAnnotation is how whisper marks what it heard that was not speech:
// [BLANK_AUDIO], (silence).
var soundAnnotation = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)

// hasWords reports whether a transcript holds anything that was said. Over
// silence whisper returns a lone "." or an annotation rather than nothing.
func hasWords(transcript string) bool {
	spoken := soundAnnotation.ReplaceAllString(transcript, "")
	return strings.ContainsFunc(spoken, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	})
}

// newTranscriber builds the STT client. Shared by the root command's dictation
// run and the MCP server's transcribe tool, so the two can never disagree about
// where the whisper model lives.
//
// There used to be a second engine here: mlx-engine's Voxtral /transcribe,
// behind --engine voxtral. It was removed after measuring it — on the same
// 20s sample whisper.cpp took 1.26s and Voxtral 17s warm, 127s cold including
// a 108s model load, for a near-identical transcript. mlx-engine is TTS-only
// now; Voxtral still runs in ava monitor, which needs streaming rather than
// one subprocess per complete file.
func newTranscriber(modelName string) (stt.Client, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}
	modelPath := filepath.Join(homeDir, ".local/share/whisper-cpp", selectModelFile(modelName))
	return whisper.NewClient(modelPath), nil
}

// dictationPhase is how far a dictation run has got, so an interrupt can say
// what it actually stopped.
type dictationPhase int32

const (
	phaseStarting dictationPhase = iota
	phaseRecording
	phaseTranscribing
	phaseDelivering
)

// recordingControl is what the interrupt handler needs from the recorder.
type recordingControl interface {
	Stop() // end the recording, keeping the audio captured so far
	Kill() // end it now, the mic closed, the audio unusable
}

// newInterruptHandler returns run's per-signal handler. It acts per phase:
//
//   - Recording, first SIGINT: stop recording and carry on (the banner says
//     "press Ctrl+C to stop"). It does not exit: sox finalizes the file and
//     run goes on to transcribe it. A terminal's Ctrl+C reaches sox on its
//     own as well; Stop covers a SIGINT sent to ava alone.
//   - Recording, a second SIGINT, SIGTERM or SIGHUP (a kill or a closed
//     terminal is not a request to transcribe): cancel. sox is killed so the
//     mic never stays open.
//   - Starting: cancel, nothing has been recorded.
//   - Transcribing, first SIGINT: say how to cancel and carry on. The menu
//     bar's Stop and the Raycast script's second run send one SIGINT, which
//     can arrive after the recording ended on its own. A second SIGINT, or
//     SIGTERM or SIGHUP, cancels.
//   - Delivering: nothing. The transcript is printed and being copied, so
//     "cancelled" would be false; run finishes on its own.
//
// A cancel cleans up and exits 0 (a deliberate cancel, as before).
func newInterruptHandler(phase *atomic.Int32, rec recordingControl, showStatus bool, cleanup func(), exit func(int)) func(os.Signal) {
	stopRequested := false
	cancelExplained := false
	return func(sig os.Signal) {
		var msg string
		switch dictationPhase(phase.Load()) {
		case phaseDelivering:
			return
		case phaseTranscribing:
			if sig == syscall.SIGINT && !cancelExplained {
				cancelExplained = true
				if showStatus {
					fmt.Println("\n⏳ Still transcribing. Press Ctrl+C again to cancel.")
				}
				return
			}
			msg = "Transcription cancelled."
		default:
			if sig == syscall.SIGINT && !stopRequested && dictationPhase(phase.Load()) == phaseRecording {
				stopRequested = true
				rec.Stop()
				if showStatus {
					fmt.Println("\n⏹️ Recording stopped.")
				}
				return
			}
			msg = "Recording cancelled."
		}
		rec.Kill()
		if showStatus {
			fmt.Println("\n⏹️ " + msg)
		}
		cleanup()
		exit(0)
	}
}

// run is the root command's RunE body: record, transcribe, output.
func run(opts options) error {
	opts.modelName = resolveModel(opts.modelName)
	if err := validateModel(opts.modelName); err != nil {
		return err
	}
	if err := validateBeamSize(opts.beamSize); err != nil {
		return err
	}

	// Change to working directory if specified
	if opts.workDir != "" {
		if err := os.Chdir(opts.workDir); err != nil {
			return fmt.Errorf("failed to change directory: %w", err)
		}
	}

	tmpDir, cleanup, err := newDictationDir(audio.TempDir)
	if err != nil {
		return err
	}
	defer cleanup()

	// Setup signal handling for graceful shutdown: clean up the temp
	// directory (which may hold recorded audio) before exiting, same as a
	// normal run does via the defer above.
	var phase atomic.Int32
	audioPath := filepath.Join(tmpDir, "prompt.wav")
	recorder := recording.NewRecorder(audioPath, !opts.noSound)
	handle := newInterruptHandler(&phase, recorder, opts.showStatus, cleanup, os.Exit)
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for sig := range sigs {
			handle(sig)
		}
	}()

	// Check dependencies based on engine
	if err := checkDependencies(); err != nil {
		return err
	}

	if opts.showStatus {
		fmt.Println("🎤 Starting voice transcription...")
	}

	// Step 1: Record audio
	if opts.showStatus {
		fmt.Println("🎧 Listening... (press Ctrl+C to stop)")
	}

	phase.Store(int32(phaseRecording))
	if err := recorder.Record(); err != nil {
		if errors.Is(err, recording.ErrStoppedBeforeStart) {
			if opts.showStatus {
				fmt.Println("⏹️ Recording cancelled.")
			}
			return nil
		}
		return fmt.Errorf("recording failed: %w", err)
	}

	// Check if audio was actually recorded
	fileInfo, err := os.Stat(audioPath)
	if err != nil || fileInfo.Size() < 1000 {
		// Returning nil here meant a dead microphone exited 0, so no hotkey
		// wrapper or script could tell it apart from a successful run. The
		// overwhelmingly common cause is the Microphone permission, which is
		// silent: sox "succeeds" and writes nothing.
		return fmt.Errorf("no audio recorded — if you did speak, check Microphone permission for " +
			"whatever you ran this from (System Settings → Privacy & Security → " +
			"Microphone), or pick an input device in Sound settings")
	}

	if opts.showStatus {
		fmt.Println("✅ Audio recorded.")
	}

	// Step 2: Load context
	var globalContextPath string
	if homeDir, err := os.UserHomeDir(); err == nil {
		globalContextPath = filepath.Join(homeDir, ".whisper-context")
	}
	contextPrompt, contextMsg, contextWarning := loadContextPrompt(opts.contextFile, globalContextPath)
	if contextWarning != "" {
		fmt.Fprintf(os.Stderr, "⚠️ %s\n", contextWarning)
	}
	if opts.showStatus && contextMsg != "" {
		fmt.Println(contextMsg)
	}

	// Step 3: Transcribe
	phase.Store(int32(phaseTranscribing))
	if opts.showStatus {
		fmt.Println("🧠 Transcribing audio...")
	}

	transcriber, err := newTranscriber(opts.modelName)
	if err != nil {
		return err
	}

	text, transcribeErr := transcriber.Transcribe(stt.Options{
		AudioPath:     audioPath,
		OutputPath:    filepath.Join(tmpDir, "prompt.txt"),
		ContextPrompt: contextPrompt,
		Language:      opts.language,
		BeamSize:      opts.beamSize,
	})
	if transcribeErr != nil {
		return fmt.Errorf("transcription failed: %w", transcribeErr)
	}

	if !hasWords(text) {
		// Same reasoning as "no audio recorded": exiting 0 made a silent
		// failure undetectable from outside.
		return fmt.Errorf("no speech detected in the recording — it captured " +
			"audio but no words; try speaking closer to the mic, or check the " +
			"input level in Sound settings")
	}

	// Step 4: Output. From here the text exists and is being copied, so an
	// interrupt no longer cancels anything: the run finishes delivering.
	phase.Store(int32(phaseDelivering))
	fmt.Printf("✅ Copied: %s\n", text)

	if opts.outputFile != "" {
		if err := os.WriteFile(opts.outputFile, []byte(text), 0644); err != nil {
			return fmt.Errorf("failed to write output file: %w", err)
		}
		if opts.showStatus {
			fmt.Printf("📝 Saved to: %s\n", opts.outputFile)
		}
	}

	if err := systemClipboard.deliver(text, !opts.noPaste); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ Failed to copy to clipboard: %v\n", err)
	}

	// Play completion sound
	clipboard.PlaySound("/System/Library/Sounds/Pop.aiff", !opts.noSound)

	return nil
}

// clipboardOps is the copy and paste the dictation ends with, as functions so
// a test can check which of them ran.
type clipboardOps struct {
	copy  func(text string) error
	paste func()
}

var systemClipboard = clipboardOps{
	copy:  clipboard.CopyToClipboard,
	paste: clipboard.PasteWithAppleScript,
}

// deliver always copies; paste only adds the keystroke into the focused app,
// so --no-paste still leaves the transcript on the clipboard.
func (c clipboardOps) deliver(text string, paste bool) error {
	if err := c.copy(text); err != nil {
		return err
	}
	if paste {
		c.paste()
	}
	return nil
}

// noArgsSuggesting is cobra.NoArgs with cobra's "did you mean" list added.
// An explicit Args skips cobra's own subcommand check, which is where the
// suggestions come from, so `ava vioces` would otherwise say only that the
// command is unknown.
func noArgsSuggesting(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2 // cobra's own default, which only its Find path applies
	}
	if sug := cmd.SuggestionsFor(args[0]); len(sug) > 0 {
		msg += "\n\nDid you mean this?\n"
		for _, s := range sug {
			msg += "\t" + s + "\n"
		}
	}
	return errors.New(msg)
}
