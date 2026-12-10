package toolchain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func Activate(link, target string) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a Go installation directory", target)
	}
	previous, err := readLink(link)
	if err != nil {
		return err
	}
	if previous == target {
		return nil
	}
	stage, err := os.MkdirTemp(filepath.Dir(link), ".activate-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	newLink := filepath.Join(stage, "go")
	if err := os.Symlink(target, newLink); err != nil {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("create Go symlink (enable Developer Mode or use an elevated shell): %w", err)
		}
		return err
	}
	if runtime.GOOS != "windows" || previous == "" {
		return os.Rename(newLink, link)
	}
	// Windows does not allow renaming a directory symlink over an existing one.
	if err := os.Remove(link); err != nil {
		return err
	}
	if err := os.Rename(newLink, link); err != nil {
		return errors.Join(err, os.Symlink(previous, link))
	}
	return nil
}

func Deactivate(link string) error {
	target, err := readLink(link)
	if err != nil || target == "" {
		return err
	}
	return os.Remove(link)
}

func readLink(link string) (string, error) {
	info, err := os.Lstat(link)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", fmt.Errorf("refusing to replace %s: not a symlink", link)
	}
	return os.Readlink(link)
}
