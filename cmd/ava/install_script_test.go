package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/testutil"
)

// fakeRelease writes the two assets a GoReleaser release publishes: the
// archive under its real name and a checksums.txt that names it.
func fakeRelease(t *testing.T, version string) string {
	t.Helper()
	return fakeReleaseHolding(t, version, "ava")
}

// fakeReleaseHolding is fakeRelease with the archive's one file named member.
func fakeReleaseHolding(t *testing.T, version, member string) string {
	t.Helper()
	dir := t.TempDir()
	name := "ava_" + version + "_darwin_arm64.tar.gz"
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\necho ava " + version + "\n")
	tw.WriteHeader(&tar.Header{Name: member, Mode: 0755, Size: int64(len(body))})
	tw.Write(body)
	tw.Close()
	gz.Close()
	f.Close()

	data, _ := os.ReadFile(filepath.Join(dir, name))
	sum := sha256.Sum256(data)
	os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(hex.EncodeToString(sum[:])+"  "+name+"\n"), 0644)
	return dir
}

// stubCurl returns a directory holding a curl that serves the release from
// disk, for `curl -fsSL -o <out> <url>`; with no -o it prints nothing and fails
// like an unreachable API.
func stubCurl(t *testing.T, release string) string {
	t.Helper()
	stub := t.TempDir()
	script := `#!/bin/bash
out=""; url=""; write=""
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift 2;; -w) write="$2"; shift 2;; -*) shift;; *) url="$1"; shift;; esac; done
case "$url" in
https://github.com/*/releases/latest) [ -f "` + release + `/latest-tag" ] && [ -n "$write" ] && { printf '%s' "https://github.com/iksnerd/ava/releases/tag/$(cat "` + release + `/latest-tag")"; exit 0; } ;;
esac
src="` + release + `/$(basename "$url")"
[ -f "$src" ] || { echo "curl: (22) 404 $url" >&2; exit 22; }
cp "$src" "$out"
`
	testutil.WriteExec(t, filepath.Join(stub, "curl"), script)
	return stub
}

// runInstall runs install.sh with system dirs only on PATH: no Homebrew, so no
// gh, like a fresh Mac, and BIN_DIR not on it.
func runInstall(stub, bin string, args ...string) (string, error) {
	cmd := exec.Command("bash", append([]string{filepath.Join("..", "..", "scripts", "install.sh")}, args...)...)
	cmd.Env = []string{"HOME=" + filepath.Dir(bin), "PATH=" + stub + ":/usr/bin:/bin:/usr/sbin:/sbin", "AVA_BIN=" + bin}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Anonymous GitHub API requests stop after 60 an hour, so the latest version
// comes from the releases page's redirect, never from api.github.com.
func TestInstallScriptFindsTheLatestReleaseWithoutTheAPI(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("install.sh only installs on Apple Silicon macOS")
	}
	release := fakeRelease(t, "9.9.9")
	if err := os.WriteFile(filepath.Join(release, "latest-tag"), []byte("v9.9.9"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runInstall(stubCurl(t, release), t.TempDir())
	if err != nil || !strings.Contains(out, "ava 9.9.9") {
		t.Fatalf("install of the latest release: %v\n%s", err, out)
	}
}

// The README's one-liner runs install.sh through curl on a machine that
// may have no gh at all. That path saved the archive as ava.tar.gz, while
// checksums.txt names the real file, so the check verified nothing and the
// install refused: the first command a new user runs failed.
func TestInstallScriptWorksWithCurlAlone(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("install.sh only installs on Apple Silicon macOS")
	}
	release := fakeRelease(t, "9.9.9")

	stub := stubCurl(t, release)

	bin := t.TempDir()
	out, err := runInstall(stub, bin, "v9.9.9")
	if err != nil {
		t.Fatalf("install.sh with curl alone failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(bin, "ava")); err != nil {
		t.Errorf("ava was not installed:\n%s", out)
	}
	if !strings.Contains(out, "Checksum verified") {
		t.Errorf("install did not verify the checksum:\n%s", out)
	}
}

// ~/.local/bin is not on macOS's default PATH, so a bare `ava setup` would not
// run. An upgrade must also say the old engine needs a restart.
func TestInstallScriptNextStepsWorkWhenBinDirIsNotOnPath(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("install.sh only installs on Apple Silicon macOS")
	}
	stub := stubCurl(t, fakeRelease(t, "9.9.9"))
	bin := t.TempDir()

	first, err := runInstall(stub, bin, "v9.9.9")
	if err != nil {
		t.Fatalf("install: %v\n%s", err, first)
	}
	for _, want := range []string{"Next: " + bin + "/ava setup", "echo 'export PATH=", "open a new terminal", "ava 9.9.9"} {
		if !strings.Contains(first, want) {
			t.Errorf("first install does not say %q:\n%s", want, first)
		}
	}
	if strings.Contains(first, "engine stop") {
		t.Errorf("a first install has no engine to restart:\n%s", first)
	}

	upgrade, err := runInstall(stub, bin, "v9.9.9")
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, upgrade)
	}
	if want := bin + "/ava engine stop && " + bin + "/ava engine start"; !strings.Contains(upgrade, want) {
		t.Errorf("upgrade does not say %q:\n%s", want, upgrade)
	}
}

// The ava already installed passes the version check, so an archive without
// one must not reach it and report an upgrade that never happened.
func TestInstallScriptFailsWhenTheArchiveHasNoAva(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("install.sh only installs on Apple Silicon macOS")
	}
	bin := t.TempDir()
	testutil.WriteExec(t, filepath.Join(bin, "ava"), "#!/bin/sh\necho ava 1.0.0\n")

	out, err := runInstall(stubCurl(t, fakeReleaseHolding(t, "9.9.9", "README.md")), bin, "v9.9.9")
	if err == nil || !strings.Contains(out, "no ava binary") {
		t.Fatalf("err = %v, want the missing binary explained:\n%s", err, out)
	}
}

func TestInstallScriptExplainsAFailedTagLookup(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("install.sh only installs on Apple Silicon macOS")
	}
	out, err := runInstall(stubCurl(t, t.TempDir()), t.TempDir())
	if err == nil || !strings.Contains(out, "Could not work out the latest tag") {
		t.Fatalf("err = %v, want the failed lookup explained:\n%s", err, out)
	}
}
