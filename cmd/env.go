//go:build !windows

package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (a *application) setEnv(dir string) error {
	if a.homeDir == "" {
		return fmt.Errorf("add %s at the start of PATH in your shell configuration", dir)
	}
	var profile string
	switch filepath.Base(a.getenv("SHELL")) {
	case "zsh":
		profile = ".zshrc"
	case "bash":
		profile = ".bashrc"
		if _, err := os.Stat(filepath.Join(a.homeDir, ".bash_profile")); err == nil {
			// Login Bash reads .bash_profile instead of .bashrc.
			profile = ".bash_profile"
		}
	case "sh", "dash", "ksh", ".":
		profile = ".profile"
	default:
		return fmt.Errorf("add %s at the start of PATH in your shell configuration", dir)
	}
	name := filepath.Join(a.homeDir, profile)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	const limit = 10 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("%s is too large to update safely", name)
	}
	quotedPath := "'" + strings.ReplaceAll(dir, "'", "'\\''") + "'"
	line := "export PATH=" + quotedPath + ":\"$PATH\""
	if strings.Contains(string(data), line) {
		return nil
	}
	if _, err := fmt.Fprintln(f, "\n"+line); err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	a.printInfo(fmt.Sprintf("已更新 %s，请重新打开终端", name))
	return nil
}

func replaceExecutable(next, current string) error {
	return os.Rename(next, current)
}

func installShim(source, shim string) error {
	if target, err := os.Readlink(shim); err == nil {
		if target == source {
			return nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(shim), ".govm-shim-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	staged := filepath.Join(dir, filepath.Base(shim))
	if err := os.Symlink(source, staged); err != nil {
		return err
	}
	return os.Rename(staged, shim)
}

func updateShim(_, _ string) error { return nil }
