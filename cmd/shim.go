package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) shimPath() string {
	return filepath.Join(a.store.BinPath, toolchain.GoExecutable())
}

func (a *application) shimOnPath() bool {
	first, err := exec.LookPath(toolchain.GoExecutable())
	return err == nil && pathEqual(first, a.shimPath())
}

func (a *application) setupCommand() *cli.Command {
	return &cli.Command{
		Name:  "setup",
		Usage: "Set up the go command for project version selection",
		Action: func(_ context.Context, _ *cli.Command) error {
			source, err := os.Executable()
			if err != nil {
				return err
			}
			source, err = filepath.EvalSymlinks(source)
			if err != nil {
				return err
			}
			shim := a.shimPath()
			if err := os.MkdirAll(a.store.BinPath, 0o755); err != nil {
				return err
			}
			if err := installShim(source, shim); err != nil {
				return fmt.Errorf("install %s: %w", shim, err)
			}
			a.Printf("已安装 Go 代理 %s\n", shim)
			if a.shimOnPath() {
				return nil
			}
			return a.setEnv(a.store.BinPath)
		},
	}
}

func (a *application) runShim(ctx context.Context, args []string) error {
	selected, err := a.currentToolchain()
	if err != nil {
		return err
	}
	return toolchain.Run(ctx, selected.root, append([]string{"go"}, args...), a.stdin, a.stdout, a.stderr)
}

func pathEqual(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (os.PathSeparator == '\\' && strings.EqualFold(a, b))
}
