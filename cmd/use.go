package cmd

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) useCommand() *cli.Command {
	return &cli.Command{
		Name:      "use",
		Aliases:   []string{"u"},
		Usage:     "Activate a <version>",
		UsageText: a.getCmdLine("use", "<version>"),
		Action: func(_ context.Context, c *cli.Command) error {
			requested := trimVersion(c.Args().First())
			if requested == "" {
				return cli.ShowSubcommandHelp(c)
			}
			if err := a.useVersion(requested); err != nil {
				return err
			}
			if a.getenv("CI") == "" && isTerminal(a.stdin) && isTerminal(a.stdout) && isTerminal(a.stderr) && !a.shimOnPath() {
				a.Errorf("默认 Go 版本已设置。运行 %s，让 go 命令使用 govm 选定的版本。\n", a.getCmdLine("setup"))
			}
			return nil
		},
	}
}

func (a *application) useVersion(requested string) error {
	selected, err := a.resolveInstalledVersion(requested)
	if err != nil {
		return err
	}
	if selected == "" {
		return fmt.Errorf("未安装 Go %s，请执行：%s", requested, a.getCmdLine("install", requested))
	}
	goRoot := filepath.Join(a.store.InstallPath, selected, "go")
	return toolchain.Activate(a.store.LinkPath, goRoot)
}
