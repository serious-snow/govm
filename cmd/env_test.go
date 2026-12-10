//go:build !windows

package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetShimPathPrependsOnce(t *testing.T) {
	homeDir := t.TempDir()
	dir := filepath.Join(homeDir, "govm's state", "bin")
	a, _, _ := setupApplication(t)
	a.homeDir = homeDir
	a.getenv = func(key string) string {
		if key == "SHELL" {
			return "/bin/zsh"
		}
		return ""
	}
	for range 2 {
		if err := a.setEnv(dir); err != nil {
			t.Fatal(err)
		}
	}
	profile := filepath.Join(homeDir, ".zshrc")
	data, err := os.ReadFile(profile)
	if err != nil || strings.Count(string(data), "export PATH=") != 1 {
		t.Fatalf("expected a single PATH entry in %s, got %q, %v", profile, data, err)
	}
	child := exec.CommandContext(t.Context(), "/bin/sh", "-c", `. "$1"; printf '%s' "$PATH"`, "sh", profile)
	child.Env = []string{"PATH=/usr/bin:/bin"}
	got, err := child.CombinedOutput()
	if want := dir + ":/usr/bin:/bin"; string(got) != want || err != nil {
		t.Fatalf("PATH = %q, %v, want %q", got, err, want)
	}
}
