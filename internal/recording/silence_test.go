package recording

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// A mic that is faint at first (a room's noise, AirPods still switching) used
// to start the stop countdown, so the recording ended before the voice did.
// This runs the recorder's own effects through real sox on synthetic audio.
func TestStopCountdownWaitsForAVoice(t *testing.T) {
	// 0.03 is a quiet talker on a MacBook microphone, whose peaks measured 0.06.
	for _, voice := range []string{"0.3", "0.03"} {
		t.Run(voice, func(t *testing.T) { checkVoiceRecorded(t, voice) })
	}
}

func checkVoiceRecorded(t *testing.T, voice string) {
	t.Helper()
	if _, err := exec.LookPath("sox"); err != nil {
		t.Skip("sox is not installed")
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	sox := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("sox", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("sox %v: %v\n%s", args, err, b)
		}
		return string(b)
	}
	// Four seconds of faint noise, then one second of "speech".
	sox("-r", "16000", "-c", "1",
		"|sox -r 16000 -c 1 -n -p synth 4 whitenoise vol 0.005",
		"|sox -r 16000 -c 1 -n -p synth 1 sine 300 vol "+voice,
		in)
	sox(append([]string{in, out}, recordingEffects...)...)

	stat := sox(out, "-n", "stat")
	m := regexp.MustCompile(`Maximum amplitude:\s+([0-9.]+)`).FindStringSubmatch(stat)
	if m == nil {
		t.Fatalf("no amplitude in sox stat output:\n%s", stat)
	}
	peak, _ := strconv.ParseFloat(m[1], 64)
	if want, _ := strconv.ParseFloat(voice, 64); peak < want*0.8 {
		t.Errorf("peak = %v, want the voice (%v) to have been recorded", peak, want)
	}
}

// The pause that ends a recording is 1.2s: a second voice after 1.6s of quiet
// is past the end.
func TestPauseEndsTheRecording(t *testing.T) {
	if _, err := exec.LookPath("sox"); err != nil {
		t.Skip("sox is not installed")
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	const voice = "|sox -r 16000 -c 1 -n -p synth 1 sine 300 vol 0.3"
	for _, args := range [][]string{
		{"-r", "16000", "-c", "1", voice, "|sox -r 16000 -c 1 -n -p synth 1.6 sine 300 vol 0", voice, "-b", "16", in},
		append([]string{in, out}, recordingEffects...),
	} {
		if b, err := exec.Command("sox", args...).CombinedOutput(); err != nil {
			t.Fatalf("sox %v: %v\n%s", args, err, b)
		}
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	// 16kHz 16-bit mono is 32000 bytes a second; both voices would be 3.6s.
	if seconds := float64(info.Size()) / 32000; seconds > 2.6 {
		t.Errorf("recorded %.1fs, want the recording to have ended at the pause", seconds)
	}
}

// A recording never runs past 120s, whether the input is a voice that never
// pauses or silence that never starts one. Both inputs here are endless.
func TestARecordingIsCapped(t *testing.T) {
	if _, err := exec.LookPath("sox"); err != nil {
		t.Skip("sox is not installed")
	}
	for name, tc := range map[string]struct {
		volume      string
		wantSeconds float64
	}{
		"endless voice":   {"0.3", 120},
		"endless silence": {"0", 0},
	} {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.wav")
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			args := append([]string{"-r", "16000", "-c", "1", "-n", "-b", "16", out, "synth", "sine", "300", "vol", tc.volume},
				recordingEffects...)
			if b, err := exec.CommandContext(ctx, "sox", args...).CombinedOutput(); err != nil {
				t.Fatalf("sox %v: %v\n%s", args, err, b)
			}
			info, err := os.Stat(out)
			if err != nil {
				t.Fatal(err)
			}
			// 16kHz 16-bit mono is 32000 bytes a second.
			if seconds := float64(info.Size()) / 32000; seconds < tc.wantSeconds-1 || seconds > tc.wantSeconds+0.1 {
				t.Errorf("recorded %.1fs, want %.0fs", seconds, tc.wantSeconds)
			}
		})
	}
}
