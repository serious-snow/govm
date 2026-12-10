package cmd

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) execCommand() *cli.Command {
	return &cli.Command{
		StopOnNthArg: new(2),
		Name:         "exec",
		Aliases:      []string{"e"},
		Usage:        "Run a command with the selected Go version (GOTOOLCHAIN=local)",
		UsageText:    a.getCmdLine("exec", "<version>", "go version"),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() < 2 {
				return cli.ShowSubcommandHelp(c)
			}
			requested := trimVersion(c.Args().First())
			selected, err := a.resolveInstalledVersion(requested)
			if err != nil {
				return err
			}
			if selected == "" {
				return fmt.Errorf("未安装 Go %s，请执行：%s", requested, a.getCmdLine("install", requested))
			}
			goRoot := filepath.Join(a.store.InstallPath, selected, "go")
			return toolchain.Run(ctx, goRoot, c.Args().Slice()[1:], a.stdin, a.stdout, a.stderr)
		},
	}
}
