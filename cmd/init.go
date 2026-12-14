package cmd

import (
	"context"
	"errors"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/config"
)

func (a *application) initCommand() *cli.Command {
	return &cli.Command{
		Name:        "init",
		Usage:       "Create a .govm.yaml in the current directory",
		UsageText:   a.getCmdLine("init", "[version|major.minor|go.mod|go.work]"),
		Description: "Follow the go directive in go.mod by default, or pass go.work to follow the workspace.",
		Action: func(_ context.Context, c *cli.Command) error {
			args := c.Args()
			if args.Len() > 1 {
				return errors.New("govm init accepts at most one Go version or file selector")
			}
			name, err := config.InitProject(args.First())
			if err != nil {
				return err
			}
			a.Printf("已创建 %s\n", name)
			return nil
		},
	}
}
