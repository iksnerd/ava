package main

import (
	"fmt"
	"os/exec"
)

// checkDependencies verifies the external tools recording and transcription
// need are present before recording starts.
func checkDependencies() error {
	for _, bin := range []string{"sox", "whisper-cli"} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s is not installed. Run: brew install %s", bin, setupToolFormulae[bin])
		}
	}
	return nil
}
