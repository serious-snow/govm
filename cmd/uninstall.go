package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) uninstallCommand() *cli.Command {
	return &cli.Command{
		Name:      "uninstall",
		Aliases:   []string{"ui"},
		Usage:     "Uninstall a <version>",
		UsageText: a.getCmdLine("uninstall", "<version>"),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return cli.ShowSubcommandHelp(c)
			}
			return a.uninstallVersion(ctx, trimVersion(c.Args().First()), "")
		},
	}
}

func (a *application) uninstallVersion(ctx context.Context, v, replacement string) error {
	return a.store.WithHolds(ctx, func(holds []string) error {
		if slices.Contains(holds, v) {
			return fmt.Errorf("已保留 Go %s，请先执行：%s", v, a.getCmdLine("unhold", v))
		}
		if _, exists, err := a.store.Inspect(v); err != nil {
			return err
		} else if !exists {
			return fmt.Errorf("未安装 Go %s", v)
		}
		if a.store.Active().String() == v {
			if replacement != "" {
				if err := a.useVersion(replacement); err != nil {
					return err
				}
			} else if err := toolchain.Deactivate(a.store.LinkPath); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(filepath.Join(a.store.InstallPath, v)); err != nil {
			return fmt.Errorf("卸载 Go %s: %w", v, err)
		}
		name := toolchain.ArchiveName(v, runtime.GOOS, runtime.GOARCH)
		if err := os.Remove(filepath.Join(a.store.CachePath, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("已卸载 Go %s，但清理缓存失败: %w", v, err)
		}
		a.Println(v, "卸载成功")
		return nil
	})
}
