package whisper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/iksnerd/ava/internal/procutil"
	"github.com/iksnerd/ava/pkg/stt"
	"github.com/iksnerd/ava/pkg/stt/captions"
)

// DefaultTimeout bounds one transcription. base.en runs at roughly 16x real
// time, so this covers files of several hours; it exists so that a hung
// whisper-cli cannot block its caller (an MCP transcribe call, say) forever.
const DefaultTimeout = 30 * time.Minute

// Client wraps the whisper-cli command-line tool
type Client struct {
	ModelPath string
	Timeout   time.Duration

	// OnTimings, when set, is called after each run with the load, encode and
	// decode times whisper-cli reports on stderr. It is how `--trace` shows
	// where a transcription spent its time.
	OnTimings func([]Timing)

	// extraEnv are variables passed to whisper-cli beyond the base environment.
	// Only the tests set it, to hand data to their stub program. Nothing needs
	// it in production, so it is not part of the API.
	extraEnv []string
}

// NewClient creates a new Whisper client
func NewClient(modelPath string) *Client {
	return &Client{
		ModelPath: modelPath,
		Timeout:   DefaultTimeout,
	}
}

// Transcribe transcribes audio using whisper-cli. With -nt (no timestamps)
// and no -otxt/-of, whisper-cli's stdout is exactly the transcript, so it's
// captured directly rather than round-tripped through a file on disk.
func (c *Client) Transcribe(opts stt.Options) (string, error) {
	// Check if model exists
	if _, err := os.Stat(c.ModelPath); err != nil {
		// This is the first error anyone who installed the binary without the
		// repo sees, so it names the command that fixes it rather than a
		// make target they have no checkout to run.
		fix := "ava setup-model"
		for _, size := range []string{"tiny", "small"} {
			if strings.Contains(filepath.Base(c.ModelPath), size) {
				fix += " --model " + size
			}
		}
		return "", fmt.Errorf("whisper model not found at %s.\n"+
			"Download it with:\n"+
			"  %s", c.ModelPath, fix)
	}

	args := buildArgs(c.ModelPath, opts)
	if !opts.WantsTimestamps() {
		out, err := c.run(args)
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(string(out))
		warnOutput(opts, text)
		return text, nil
	}

	rendered, err := c.captions(args, opts)
	if err != nil {
		return "", err
	}
	warnOutput(opts, rendered)
	return rendered, nil
}

// warnOutput writes opts.OutputPath if one was given. A failure is a warning
// here, not an error: the dictation path passes a debug copy that must never
// abort a good transcription. `ava transcribe --output` does its own write
// and fails on error.
func warnOutput(opts stt.Options, text string) {
	if err := stt.WriteOutputIfRequested(opts, text); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ %v\n", err)
	}
}

// maxOutputBytes caps what is read from whisper-cli's stdout. A transcript of
// hours of audio is a few hundred kilobytes, so this is far above anything real
// and stops a runaway program from filling memory. RFC 0002 section 6 caps a
// plugin's stdout at 64 KB, but whisper-cli is not a plugin and a long
// recording's captions are larger than that. A variable so a test can lower it.
var maxOutputBytes = 32 << 20

// stderrKept is how much of whisper-cli's stderr an error carries. Its verbose
// model-load and timing log is long; the reason for a failure is near the start.
const stderrKept = 16 << 10

// run executes whisper-cli with args under the client's timeout and returns
// its stdout. The one place a run is started, so plain text and captions
// cannot differ in how they time out, are bounded or report a failure.
//
// It is started the way RFC 0002 sections 4 and 6 have a host start a program:
// an empty environment plus PATH, HOME, LANG and TMPDIR, in a process group of
// its own that is killed on a timeout and again after it exits, with its output
// capped.
func (c *Client) run(args []string) ([]byte, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "whisper-cli", args...)
	cmd.Env = append(procutil.BaseEnv(), c.extraEnv...)
	// Killing whisper-cli is not enough if something it started still holds
	// the output pipe (a wrapper script's child): Run() would wait on the
	// pipe regardless. WaitDelay bounds that wait after the kill.
	cmd.WaitDelay = 2 * time.Second
	// ... and whisper-cli's own children: a timeout kills the whole process
	// group, not only the program, and nothing it started is left running.
	procutil.InOwnGroup(cmd)
	procutil.KillGroupOnCancel(cmd)

	// Output past the cap cancels the context, which kills the group.
	stdout := &procutil.CappedBuffer{Max: maxOutputBytes, OnOver: cancel}
	// Stderr is kept (a bounded head of it) rather than discarded: it is the
	// diagnostic a failure needs, where a bare "exit status 1" is not.
	stderr := &procutil.HeadBuffer{Max: stderrKept}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	var timings timingScanner
	if c.OnTimings != nil {
		// The head buffer drops the tail, which is where the timings are.
		cmd.Stderr = io.MultiWriter(stderr, &timings)
		defer func() { c.OnTimings(timings.found) }()
	}

	err := cmd.Run()
	procutil.ReapGroup(cmd)
	if stdout.Over() {
		return nil, fmt.Errorf("whisper-cli output exceeded the cap of %d bytes and was stopped", maxOutputBytes)
	}
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("whisper-cli timed out after %s", timeout)
	}
	if err != nil {
		var exitErr *exec.ExitError
		if reason := strings.TrimSpace(string(stderr.Bytes())); errors.As(err, &exitErr) && reason != "" {
			return nil, fmt.Errorf("whisper-cli failed: %w: %s", err, reason)
		}
		return nil, fmt.Errorf("whisper-cli failed: %w", err)
	}
	return stdout.Bytes(), nil
}

// captions runs whisper-cli for its JSON, which carries each segment's start
// and end in milliseconds, and renders the requested format from that. An
// empty result means no speech; a run that exits 0 and writes no JSON is an
// error, because it would otherwise read as silence.
func (c *Client) captions(args []string, opts stt.Options) (string, error) {
	dir, err := os.MkdirTemp("", "ava-whisper-*")
	if err != nil {
		return "", fmt.Errorf("create temp dir for whisper-cli output: %w", err)
	}
	defer os.RemoveAll(dir)
	base := filepath.Join(dir, "out")

	if _, err := c.run(withJSONOutput(args, base)); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(base + ".json")
	if err != nil {
		return "", fmt.Errorf("whisper-cli exited cleanly but wrote no timestamps (%s.json): %w", base, err)
	}
	var parsed struct {
		Transcription []struct {
			Offsets struct {
				From int `json:"from"`
				To   int `json:"to"`
			} `json:"offsets"`
			Text string `json:"text"`
		} `json:"transcription"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("read whisper-cli timestamps: %w", err)
	}
	segments := make([]captions.Segment, len(parsed.Transcription))
	for i, s := range parsed.Transcription {
		segments[i] = captions.Segment{StartMS: s.Offsets.From, EndMS: s.Offsets.To, Text: s.Text}
	}

	switch opts.Format {
	case "srt":
		return captions.SRT(segments), nil
	case "vtt":
		return captions.VTT(segments), nil
	default:
		return captions.JSON(segments)
	}
}

// withJSONOutput swaps -nt (no timestamps on stdout) for -oj -of base, which
// makes whisper-cli write base.json with the timed segments instead.
func withJSONOutput(args []string, base string) []string {
	out := make([]string, 0, len(args)+2)
	for _, a := range args {
		if a == "-nt" {
			out = append(out, "-oj", "-of", base)
			continue
		}
		out = append(out, a)
	}
	return out
}

// buildArgs is whisper-cli's argv. Optional decoding flags are only passed
// when set, so an unset one keeps whatever default the installed whisper-cli
// has rather than a copy of it frozen here.
func buildArgs(modelPath string, opts stt.Options) []string {
	args := []string{
		"-m", modelPath,
		"-f", opts.AudioPath,
		"-t", "8", "-nt", "-sns",
		"-l", opts.Language,
		"--prompt", opts.ContextPrompt,
	}
	if opts.BeamSize > 0 {
		args = append(args, "-bs", strconv.Itoa(opts.BeamSize))
	}
	return args
}

// Timing is one stage whisper-cli reports on stderr: "load", "encode" or "decode".
type Timing struct {
	Name     string
	Duration time.Duration
}

var timingLine = regexp.MustCompile(`whisper_print_timings:\s+(load|encode|decode) time =\s+([0-9.]+) ms`)

// timingScanner collects the timing lines from a stream of stderr, which
// arrives in chunks that need not end on a line.
type timingScanner struct {
	partial string
	found   []Timing
}

func (t *timingScanner) Write(p []byte) (int, error) {
	t.partial += string(p)
	for {
		line, rest, ok := strings.Cut(t.partial, "\n")
		if !ok {
			break
		}
		t.partial = rest
		if m := timingLine.FindStringSubmatch(line); m != nil {
			if ms, err := strconv.ParseFloat(m[2], 64); err == nil {
				t.found = append(t.found, Timing{Name: m[1], Duration: time.Duration(ms * float64(time.Millisecond))})
			}
		}
	}
	return len(p), nil
}
