package state

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenUsesConfigDefaultsAndOverrides(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "conf.yaml")
	install := filepath.Join(root, "toolchains")
	cache := filepath.Join(root, "downloads")
	yaml := []byte("autoSetEnv: false\n")
	if err := os.WriteFile(configPath, yaml, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root, "", install)
	if err != nil {
		t.Fatal(err)
	}
	if s.CachePath != filepath.Join(root, ".cache") || s.InstallPath != install ||
		s.Config.InstallPath != filepath.Join(root, ".install") {
		t.Fatalf("wrong paths: %+v", s)
	}
	s, err = Open(root, cache, "")
	if err != nil || s.CachePath != cache || s.InstallPath != filepath.Join(root, ".install") {
		t.Fatalf("wrong cache override: %+v, %v", s, err)
	}
	if got, err := os.ReadFile(configPath); err != nil || !bytes.Equal(got, yaml) {
		t.Fatalf("config changed: %q, %v", got, err)
	}
}

func TestOpenPreservesInvalidConfig(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "conf.yaml")
	invalid := []byte("[unclosed")
	if err := os.WriteFile(p, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, "", ""); err == nil {
		t.Fatal("opened malformed config")
	}
	if got, err := os.ReadFile(p); err != nil || !bytes.Equal(got, invalid) {
		t.Fatalf("config changed: %q, %v", got, err)
	}
}

func TestClearArchivesPreservesOtherCacheData(t *testing.T) {
	s, err := Open(t.TempDir(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	const archive = "go1.26.0.linux-amd64.tar.gz"
	for _, name := range []string{archive, "version.json", "hold.json", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(s.CachePath, name), []byte("1234"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.ArchiveSize(); err != nil || got != 4 {
		t.Fatalf("cache size: %d, %v", got, err)
	}
	if err := s.ClearArchives(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ArchiveSize(); err != nil || got != 0 {
		t.Fatalf("cleared cache size: %d, %v", got, err)
	}
	for _, name := range []string{"version.json", "hold.json", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(s.CachePath, name)); err != nil {
			t.Fatal(err)
		}
	}
}
