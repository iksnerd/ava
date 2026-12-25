package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateModel(t *testing.T) {
	cases := []struct {
		model   string
		wantErr bool
	}{
		{"base", false},
		{"tiny", false},
		{"small", false},
		{"large", true},
		{"", true},
	}
	for _, tc := range cases {
		err := validateModel(tc.model)
		if (err != nil) != tc.wantErr {
			t.Errorf("validateModel(%q) error = %v, wantErr %v", tc.model, err, tc.wantErr)
		}
	}
}

func TestSelectModelFile(t *testing.T) {
	cases := []struct {
		modelName string
		want      string
	}{
		{"tiny", tinyModel},
		{"base", baseModel},
		{"small", smallModel},
		{"", baseModel},
		{"anything-else", baseModel},
	}
	for _, tc := range cases {
		if got := selectModelFile(tc.modelName); got != tc.want {
			t.Errorf("selectModelFile(%q) = %q, want %q", tc.modelName, got, tc.want)
		}
	}
}

func TestResolveModelPrefersAnInstalledSmallModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if got := resolveModel(""); got != "base" {
		t.Errorf("with no small model: resolveModel(\"\") = %q, want base", got)
	}

	path := filepath.Join(home, modelDirRel, smallModel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := resolveModel(""); got != "base" {
		t.Errorf("with a truncated small model: resolveModel(\"\") = %q, want base", got)
	}
	if err := f.Truncate(whisperModels["small"].size); err != nil { // sparse
		t.Fatal(err)
	}
	if got := resolveModel(""); got != "small" {
		t.Errorf("with the small model installed: resolveModel(\"\") = %q, want small", got)
	}
	if got := resolveModel("base"); got != "base" {
		t.Errorf("an explicit --model must win, got %q", got)
	}
}
