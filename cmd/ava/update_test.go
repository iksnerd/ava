package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestUpdateIsACommandWithSourceAndForce(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"update", "--help"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--source", "--force", "AVA_DOWNLOAD_BASE", "checksum"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("ava update --help does not mention %q:\n%s", want, out.String())
		}
	}
}

func TestUpdateRefusesADevBuildBeforeAnyRequest(t *testing.T) {
	// The test binary reports "dev", so this also proves the command reads the
	// build's own version. The unreachable source would fail first if it did not.
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"update", "--source", "http://127.0.0.1:1/nothing"})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "not a release build") {
		t.Fatalf("err = %v, want one saying this is not a release build", err)
	}
}

// The menu bar app decodes `ava update --check --json`, and nothing else
// connects its field names to the keys printed here.
func TestUpdateCheckJSONHasTheKeysTheMenuBarDecodes(t *testing.T) {
	swift, err := os.ReadFile(filepath.Join("..", "..", "AvaMenuBar", "Sources", "AvaMenuBar", "UpdateChecker.swift"))
	if err != nil {
		t.Fatal(err)
	}
	answer := regexp.MustCompile(`(?s)struct Answer: Decodable \{(.*?)\}`).FindSubmatch(swift)
	if answer == nil {
		t.Fatal("UpdateChecker.swift has no `struct Answer: Decodable`")
	}
	fields := regexp.MustCompile(`\b(?:let|var)\s+(\w+)`).FindAllSubmatch(answer[1], -1)
	if len(fields) == 0 {
		t.Fatal("found no fields in the Swift Answer struct")
	}

	encoded, err := json.Marshal(updateAnswer{})
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(encoded, &keys); err != nil {
		t.Fatal(err)
	}
	for _, field := range fields {
		if _, isPrinted := keys[string(field[1])]; !isPrinted {
			t.Errorf("the app decodes %q, which `ava update --check --json` does not print: %s", field[1], encoded)
		}
	}
}
