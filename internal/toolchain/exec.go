// Package toolchain implements operations on managed Go installations.
package toolchain

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/serious-snow/govm/internal/toolinfo"
)

func GoExecutable() string { return toolinfo.GoExecutable() }

func Run(ctx context.Context, goRoot string, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("missing command to execute")
	}
	bin := filepath.Join(goRoot, "bin")
	command := args[0]
	isGo := command == "go" || (runtime.GOOS == "windows" &&
		(strings.EqualFold(command, "go") || strings.EqualFold(command, "go.exe")))
	if isGo {
		// A bare go command must never fall back to another Go on PATH.
		command = filepath.Join(bin, GoExecutable())
		if _, err := os.Stat(command); err != nil {
			return err
		}
	} else if filepath.Base(command) == command {
		if managed, err := exec.LookPath(filepath.Join(bin, command)); err == nil {
			command = managed
		}
	}

	child := exec.CommandContext(ctx, command, args[1:]...)
	child.Stdin, child.Stdout, child.Stderr = stdin, stdout, stderr
	child.Env = append(child.Environ(),
		"GOROOT="+goRoot,
		"GOTOOLDIR="+filepath.Join(goRoot, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GOTOOLCHAIN=local",
	)
	return child.Run()
}
