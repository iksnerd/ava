package recording

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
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
	sox(append([]string{in, out}, silenceEffects...)...)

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
