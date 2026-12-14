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
	dir, err := shimProjectDir(args)
	if err != nil {
		return err
	}
	selected, err := a.currentToolchainFrom(dir)
	if err != nil {
		return err
	}
	// The managed Go command still handles -C itself. Do not change the
	// process directory here or a relative -C would be applied twice.
	return toolchain.Run(ctx, selected.root, append([]string{"go"}, args...), a.stdin, a.stdout, a.stderr)
}

func shimProjectDir(args []string) (string, error) {
	// Go accepts -C before a command or as its first flag, including after
	// a subcommand of mod or work. Flags after operands belong to the command.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		group := args[0]
		args = args[1:]
		if (group == "mod" || group == "work") && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			args = args[1:]
		}
	}
	if len(args) == 0 {
		return ".", nil
	}
	flag, dir, inline := strings.Cut(args[0], "=")
	if flag != "-C" && flag != "--C" {
		return ".", nil
	}
	if !inline && len(args) > 1 {
		dir = args[1]
	}
	if dir == "" {
		return "", fmt.Errorf("%s requires a directory", flag)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("%s %q: %w", flag, dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s %q: not a directory", flag, dir)
	}
	// Follow links before looking for the target directory's ancestors.
	return filepath.EvalSymlinks(dir)
}

func pathEqual(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (os.PathSeparator == '\\' && strings.EqualFold(a, b))
}
