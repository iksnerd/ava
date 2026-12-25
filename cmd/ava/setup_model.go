package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// modelDirRel is where whisper.cpp models live, relative to $HOME. It matches
// scripts/setup-model.sh and the path cmd/ava resolves at run time.
const modelDirRel = ".local/share/whisper-cpp"

// whisperModelRevision pins the ggerganov/whisper.cpp Hugging Face commit the
// models are fetched from. `resolve/main` is a mutable ref: whatever is there
// on the day is what gets installed, and without a checksum nothing would
// notice if it changed. Pinning the revision is what makes the sha256s in
// whisperModels checkable at all.
const whisperModelRevision = "5359861c739e955e79d9a303bcbc70fb988958b1"

const whisperModelRepo = "https://huggingface.co/ggerganov/whisper.cpp/resolve/"

// whisperModel is one downloadable model: its filename under modelDirRel and
// what the pinned revision serves for it.
type whisperModel struct {
	file   string
	size   int64
	sha256 string
}

// whisperModels maps the --model flag to what `setup-model` installs. Sizes
// and hashes are the LFS metadata of whisperModelRevision, and match
// `shasum -a 256` of the files the old unpinned download produced.
var whisperModels = map[string]whisperModel{
	"base": {baseModel, 147964211, "a03779c86df3323075f5e796cb2ce5029f00ec8869eee3fdfb897afe36c6d002"},
	"tiny": {tinyModel, 77704715, "921e4cf8686fdd993dcd081a5da5b6c365bfde1162e72b08d75ac75289920b1f"},
	// Five-bit quantized: a third of the full small.en, for much the same text.
	"small": {smallModel, 190098681, "bfdff4894dcb76bbf647d56263ea2a96645423f1669176f4844a1bf8e478ad30"},
}

func modelURL(m whisperModel) string {
	return whisperModelRepo + whisperModelRevision + "/" + m.file
}

// newSetupModelCmd downloads one whisper.cpp model and nothing else. `setup`
// does this for base.en as one of its three steps; this is the command to
// reach for when the model is the only thing missing, or for the tiny and
// small models, which `setup` does not fetch.
func newSetupModelCmd() *cobra.Command {
	var model string

	cmd := &cobra.Command{
		Use:   "setup-model",
		Short: "Download a whisper.cpp model (base, tiny or small)",
		Long: "Downloads a whisper.cpp model to ~/" + modelDirRel + "/, from a pinned\n" +
			"revision, and verifies its sha256 before installing it.\n\n" +
			"Skipped if the model is already there, so re-running is cheap.",
		Example: "  ava setup-model\n" +
			"  ava setup-model --model tiny\n" +
			"  ava setup-model --model small",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateModel(model); err != nil {
				return err
			}
			return installModel(cmd.OutOrStdout(), cmd.ErrOrStderr(), model)
		},
	}
	cmd.Flags().StringVar(&model, "model", "base", "Model to download: tiny, base or small")
	_ = cmd.RegisterFlagCompletionFunc("model",
		func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return modelNames, cobra.ShellCompDirectiveNoFileComp
		})
	return cmd
}

// installModel installs the named model into ~/.local/share/whisper-cpp.
func installModel(out, progress io.Writer, name string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	m := whisperModels[name]
	return downloadModel(out, progress, filepath.Join(home, modelDirRel), m, modelURL(m))
}

// downloadModel fetches m from url into dir unless a file of the expected size
// is already there. Split from installModel so tests can point it at a local
// server and a fake model.
func downloadModel(out, progress io.Writer, dir string, m whisperModel, url string) error {
	path := filepath.Join(dir, m.file)

	if info, err := os.Stat(path); err == nil {
		if modelPresent(path, m) {
			fmt.Fprintf(out, "✅ Model already present (%s, %s)\n", m.file, humanBytes(info.Size()))
			return nil
		}
		fmt.Fprintf(out, "⚠️  %s is %s, expected %s — downloading it again\n",
			path, humanBytes(info.Size()), humanBytes(m.size))
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	fmt.Fprintf(out, "⬇️  Downloading %s (~%s)...\n", m.file, humanBytes(m.size))
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download model: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download model: %s returned %s", url, resp.Status)
	}

	// Download to a temp file in the same directory and rename, so an
	// interrupted run cannot leave a truncated model that looks installed —
	// whisper-cli would then fail with a parse error nowhere near the cause.
	tmp, err := os.CreateTemp(dir, ".model-*.partial")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h, &downloadProgress{out: progress, file: m.file, size: m.size}), resp.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download model: %w", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != m.sha256 {
		return fmt.Errorf("download model: %s has sha256 %s, expected %s (%s received); "+
			"nothing was installed", m.file, got, m.sha256, humanBytes(n))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	fmt.Fprintf(out, "✅ Model installed (%s, sha256 verified)\n", humanBytes(n))
	return nil
}

// downloadProgress counts the bytes written to it and prints one whole line
// per tenth. No carriage returns: the menu bar app shows the latest line.
type downloadProgress struct {
	out                  io.Writer
	file                 string
	size, received, step int64
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.received += int64(len(b))
	for p.step < 10 && p.received*10 >= p.size*(p.step+1) {
		p.step++
		fmt.Fprintf(p.out, "   %s: %d%% of %s\n", p.file, p.step*10, humanBytes(p.size))
	}
	return len(b), nil
}

// modelPresent is setup's rule for skipping the download, shared with `setup
// --check`. Size, not a full hash: a truncated download is the failure that
// actually happens, and the size catches it without reading 141 MB on every
// re-run.
func modelPresent(path string, m whisperModel) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() == m.size
}
