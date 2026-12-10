package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/config"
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
	project, err := config.FindProject()
	if err != nil {
		return err
	}
	if err := a.load(); err != nil {
		return err
	}
	selected, err := a.shimVersion(project)
	if err != nil {
		return err
	}
	goRoot := filepath.Join(a.store.InstallPath, selected, "go")
	return toolchain.Run(ctx, goRoot, append([]string{"go"}, args...), a.stdin, a.stdout, a.stderr)
}

func (a *application) shimVersion(project config.Project) (string, error) {
	if project.Path != "" {
		selected, err := a.resolveInstalledVersion(project.Version)
		if err != nil {
			return "", fmt.Errorf("%s: %w（运行 govm install 修复）", project.Path, err)
		}
		if selected == "" {
			return "", fmt.Errorf("%s: 本机缺少 Go %s，请运行 govm install", project.Path, project.Version)
		}
		return selected, nil
	}
	active := a.store.Active()
	if active.Major <= 0 {
		return "", errors.New("请运行 govm install <版本> 安装 Go，再运行 govm use <版本> 设置默认版本")
	}
	selected := active.String()
	item, exists, err := a.store.Inspect(selected)
	if err != nil {
		return "", err
	}
	if !exists || item.Problem != "" {
		return "", fmt.Errorf("默认 Go %s 不可用，请运行 govm install %s 或 govm use <版本>", selected, selected)
	}
	return selected, nil
}

func pathEqual(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (os.PathSeparator == '\\' && strings.EqualFold(a, b))
}
