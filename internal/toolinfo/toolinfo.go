// Package toolinfo inspects a Go installation without running its binaries.
package toolinfo

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func GoExecutable() string {
	if runtime.GOOS == "windows" {
		return "go.exe"
	}
	return "go"
}

func Check(root, want string) error {
	info, err := os.Lstat(filepath.Join(root, "bin", GoExecutable()))
	if err != nil {
		return fmt.Errorf("check Go binary: %w", err)
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		return fmt.Errorf("bin/%s is not an executable regular file", GoExecutable())
	}
	name := filepath.Join(root, "VERSION")
	info, err = os.Lstat(name)
	if err != nil {
		return fmt.Errorf("read VERSION: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("VERSION is not a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return fmt.Errorf("read VERSION: %w", err)
	}
	defer func() { _ = file.Close() }()
	line, err := bufio.NewReader(io.LimitReader(file, 256)).ReadString('\n')
	if err != nil && err != io.EOF {
		return fmt.Errorf("read VERSION: %w", err)
	}
	if got := strings.TrimSpace(line); got != "go"+want {
		return fmt.Errorf("VERSION contains %q, expected %q", got, "go"+want)
	}
	return nil
}
