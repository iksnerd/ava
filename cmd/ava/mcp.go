package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/iksnerd/ava/internal/a11y"
	"github.com/iksnerd/ava/internal/buildinfo"
	"github.com/iksnerd/ava/internal/speaker"
	"github.com/iksnerd/ava/internal/ttscontrol"
	"github.com/iksnerd/ava/internal/voiceconfig"
	"github.com/iksnerd/ava/pkg/stt"
)

// mcpDeps are the MCP tools' side effects, injected so the server can be
// tested over a real client session without audio hardware or a running
// mlx-engine.
type mcpDeps struct {
	Speak        func(ctx context.Context, text string, opts speaker.Options) error
	StopSpeaking func()
	// Muted reports the global mute switch, so a tool can say that nothing
	// was actually heard instead of reporting a successful speak.
	Muted      func() bool
	Transcribe func(model string, opts stt.Options) (string, error)
}

// newMcpCmd serves the local voice stack over MCP on stdio, so any MCP
// client — Claude Code in another repo, another agent — can use the same
// on-device whisper.cpp and Kokoro engines the CLI and the menu bar app use,
// without this repo's scripts/ directory being on disk.
//
// Nothing here may write to stdout: that's the JSON-RPC channel, and a
// stray Println kills the session. Diagnostics go to stderr.
func newMcpCmd() *cobra.Command {
	var serverURL string

	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve speech, transcription and accessibility-tree narration over MCP (stdio)",
		Long: "Serve the local voice stack to MCP clients over stdio.\n\n" +
			"Register it with Claude Code:\n" +
			"  claude mcp add -s user ava -- ava mcp",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			spk := speaker.New(serverURL)
			deps := mcpDeps{
				Speak:        spk.Speak,
				StopSpeaking: ttscontrol.StopSpeaking,
				Muted:        voiceconfig.Muted,
				Transcribe: func(model string, opts stt.Options) (string, error) {
					transcriber, err := newTranscriber(model)
					if err != nil {
						return "", err
					}
					return transcriber.Transcribe(opts)
				},
			}
			return newMcpServer(deps).Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}

	cmd.Flags().StringVar(&serverURL, "server-url", "", serverURLUsage)

	return cmd
}

type speakArgs struct {
	Text    string  `json:"text" jsonschema:"the text to speak"`
	Voice   string  `json:"voice,omitempty" jsonschema:"Kokoro voice id (see list_voices); several comma-separated ids blend as an average. Defaults to the user's configured voice."`
	Speed   float64 `json:"speed,omitempty" jsonschema:"speech rate multiplier; defaults to the user's configured speed"`
	Async   bool    `json:"async,omitempty" jsonschema:"return immediately instead of waiting for playback to finish"`
	Out     string  `json:"out,omitempty" jsonschema:"save the speech to this WAV file path instead of playing it; ignores the mute, has no macOS say fallback, and cannot be combined with async"`
	Timings string  `json:"timings,omitempty" jsonschema:"with out, also write where each segment of the text sits in the audio to this JSON file path (start_ms, end_ms, text)"`
	Split   string  `json:"split,omitempty" jsonschema:"with out or out_dir, how segments are cut: line (default) or sentence"`
	OutDir  string  `json:"out_dir,omitempty" jsonschema:"speak each non-blank line of text into its own WAV in this directory (001.wav, 002.wav, ...) with a manifest.json of durations and segments; excludes out and timings and cannot be combined with async"`
}

type transcribeArgs struct {
	AudioPath string `json:"audio_path" jsonschema:"path to a 16kHz mono WAV file"`
	Language  string `json:"language,omitempty" jsonschema:"language code such as en or es; defaults to en"`
	Model     string `json:"model,omitempty" jsonschema:"whisper model size: tiny, base or small; defaults to small if installed, else base"`
	BeamSize  int    `json:"beam_size,omitempty" jsonschema:"beam width for decoding; lower is faster and less accurate. Omit for whisper's default of 5"`
	Format    string `json:"format,omitempty" jsonschema:"text (default), or srt, vtt or json for captions that carry each segment's start and end time"`
}

type announceArgs struct {
	Snapshot string  `json:"snapshot" jsonschema:"the accessibility tree from chrome-devtools MCP's take_snapshot, pasted verbatim"`
	Mode     string  `json:"mode,omitempty" jsonschema:"reading (default), headings, links, landmarks or forms"`
	Speak    *bool   `json:"speak,omitempty" jsonschema:"speak the announcements out loud; defaults to true"`
	Voice    string  `json:"voice,omitempty" jsonschema:"Kokoro voice id to narrate with"`
	Speed    float64 `json:"speed,omitempty" jsonschema:"speech rate multiplier"`
}

type noArgs struct{}

// newMcpServer builds the tool surface. Every tool returns human-readable
// text rather than structured output: the caller is a model deciding what
// to do next, and "what did the page just say" is prose.
func newMcpServer(deps mcpDeps) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "ava", Version: buildinfo.Get()}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "speak",
		Description: "Speak text out loud on this Mac using the local Kokoro TTS server, " +
			"falling back to macOS `say` if that server is down. Respects the user's global " +
			"mute switch — a muted machine says nothing and the result says so.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args speakArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.Text) == "" {
			return nil, nil, fmt.Errorf("text is empty — nothing to speak")
		}
		// Same check as `ava speak`: the engine answers an unknown id by
		// falling back to `say` and reporting success, and a model calling
		// this tool is the likeliest caller to invent one.
		if err := validateVoice(args.Voice); err != nil {
			return nil, nil, err
		}
		file, err := fileArgs{args.Out, args.Timings, args.Split, args.OutDir, args.Async}.options()
		if err != nil {
			return nil, nil, err
		}
		file.Voice, file.Speed, file.Async = args.Voice, args.Speed, args.Async
		if err := deps.Speak(ctx, args.Text, file); err != nil {
			return nil, nil, err
		}
		if file.OutDir != "" {
			return textResult("wrote one WAV per line to %s, with %s listing them", file.OutDir, speaker.ManifestName), nil, nil
		}
		if file.Out != "" {
			return textResult("wrote %d characters of speech to %s", len(args.Text), file.Out), nil, nil
		}
		if deps.Muted() {
			return textResult("%s", mutedNotice), nil, nil
		}
		return textResult("spoke %d characters", len(args.Text)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "stop_speaking",
		Description: "Cancel any speech currently being synthesized or played, including speech " +
			"started by another session's Claude Code voice hooks. Safe to call when nothing is speaking.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args noArgs) (*mcp.CallToolResult, any, error) {
		deps.StopSpeaking()
		return textResult("stopped any speech in flight"), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_voices",
		Description: "List the Kokoro voices available to `speak`. All of them ship in the " +
			"model already downloaded, so any of them can be used immediately.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args noArgs) (*mcp.CallToolResult, any, error) {
		return textResult("%s", formatVoices(voiceconfig.Load().Voice)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "transcribe",
		Description: "Transcribe a WAV file on this machine to text, on-device, with whisper.cpp. " +
			"Needs no server and works on any Mac.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args transcribeArgs) (*mcp.CallToolResult, any, error) {
		model := resolveModel(args.Model)
		if err := validateModel(model); err != nil {
			return nil, nil, err
		}
		// As the CLI does: whisper-cli's answer to a missing file is its
		// whole help screen, which buries the actual problem.
		if err := checkAudioFile(args.AudioPath); err != nil {
			return nil, nil, err
		}
		if err := validateBeamSize(args.BeamSize); err != nil {
			return nil, nil, err
		}
		if err := stt.ValidateFormat(args.Format); err != nil {
			return nil, nil, err
		}
		language := args.Language
		if language == "" {
			language = defaultLanguage
		}

		text, err := deps.Transcribe(model, stt.Options{AudioPath: args.AudioPath, Language: language, BeamSize: args.BeamSize, Format: args.Format})
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(text) == "" || stt.IsNonSpeech(text) {
			// As the CLI does: whisper-cli exits 0 with nothing both for a
			// quiet recording and for a file it could not decode, and only
			// the first is "no speech".
			if err := checkAudioDecodable(args.AudioPath); err != nil {
				return nil, nil, err
			}
			return textResult("no speech detected in %s", args.AudioPath), nil, nil
		}
		return textResult("%s", text), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "speak_accessibility_tree",
		Description: "Render a Chrome accessibility tree as what a screen reader would announce, " +
			"and speak it. Pass chrome-devtools MCP's take_snapshot output verbatim. " +
			"Modes: reading (whole page in order), headings, links, landmarks, forms. " +
			"Returns the announcements as text plus findings that only show up when a page is heard.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args announceArgs) (*mcp.CallToolResult, any, error) {
		nodes := a11y.Parse(args.Snapshot)
		if len(nodes) == 0 {
			return nil, nil, fmt.Errorf("no accessibility nodes in that input — pass chrome-devtools MCP's take_snapshot output verbatim (lines like `uid=1_0 RootWebArea \"Title\"`)")
		}

		if err := validateVoice(args.Voice); err != nil {
			return nil, nil, err
		}
		mode := a11y.Mode(args.Mode)
		if args.Mode == "" {
			mode = a11y.ModeReading
		}
		utterances := a11y.Announce(nodes, mode)
		if len(utterances) == 0 {
			return textResult("nothing to announce in %s mode — the page has no matching nodes", mode), nil, nil
		}

		script := strings.Join(utterances, ". ")
		shouldSpeak := args.Speak == nil || *args.Speak
		if shouldSpeak {
			if err := deps.Speak(ctx, script, speaker.Options{Voice: args.Voice, Speed: args.Speed}); err != nil {
				return nil, nil, err
			}
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "%d announcements in %s mode:\n\n", len(utterances), mode)
		for _, u := range utterances {
			fmt.Fprintf(&sb, "  %s\n", u)
		}
		if findings := a11y.Findings(nodes); len(findings) > 0 {
			// Page-wide even when mode announced only part of it.
			sb.WriteString("\nFindings (whole page):\n")
			for _, f := range findings {
				fmt.Fprintf(&sb, "  - %s\n", f)
			}
		}
		switch {
		case !shouldSpeak:
			sb.WriteString("\n(not spoken: speak=false)")
		case deps.Muted():
			sb.WriteString("\n(" + mutedNotice + ")")
		}
		return textResult("%s", sb.String()), nil, nil
	})

	return server
}

// warnIfMuted prints the muted notice to stderr for the CLI verbs, so a muted
// machine does not turn a speak into a silent no-op that looks like a bug.
func warnIfMuted(cmd *cobra.Command) {
	if voiceconfig.Muted() {
		fmt.Fprintf(cmd.ErrOrStderr(), "⚠️  %s\n", mutedNotice)
	}
}

// mutedNotice is what every speaking tool says instead of claiming success
// the user never heard.
const mutedNotice = "voice output is muted — nothing was played; unmute in the Ava menu bar app"

func textResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(format, args...)}},
	}
}
