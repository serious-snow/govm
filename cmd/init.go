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
		UsageText:   a.getCmdLine("init", "[version|major.minor]"),
		Description: "Read the Go version from go.mod if no version is specified.",
		Action: func(_ context.Context, c *cli.Command) error {
			args := c.Args()
			if args.Len() > 1 {
				return errors.New("govm init accepts at most one Go version")
			}
			selected := args.First()
			if args.Len() == 0 {
				var err error
				selected, err = config.ProjectVersionFromGoMod()
				if err != nil {
					return err
				}
			}
			name, err := config.InitProject(selected)
			if err != nil {
				return err
			}
			a.Printf("已创建 %s\n", name)
			return nil
		},
	}
}
