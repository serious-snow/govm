package toolchain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActivateAndDeactivatePreserveNonSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "install")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "go")
	if err := os.WriteFile(link, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Activate(link, target); err == nil {
		t.Fatal("activation accepted a non-symlink")
	}
	if err := Deactivate(link); err == nil {
		t.Fatal("deactivation accepted a non-symlink")
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "keep" {
		t.Fatalf("non-symlink changed: %q, %v", got, err)
	}
}
