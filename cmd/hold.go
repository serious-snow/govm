package cmd

import (
	"context"
	"fmt"
	"slices"

	"github.com/urfave/cli/v3"
)

func (a *application) holdCommand() *cli.Command {
	return &cli.Command{
		Name:      "hold",
		Usage:     "Place a version on hold",
		UsageText: a.getCmdLine("hold", "<version>"),
		Action: func(ctx context.Context, c *cli.Command) error {
			v := trimVersion(c.Args().First())
			if v == "" {
				return cli.ShowSubcommandHelp(c)
			}
			return a.store.ChangeHolds(ctx, func(holds []string) ([]string, error) {
				if slices.Contains(holds, v) {
					return holds, nil
				}
				if _, exists, err := a.store.Inspect(v); err != nil {
					return nil, err
				} else if !exists {
					return nil, fmt.Errorf("未安装 Go %s", v)
				}
				return append(holds, v), nil
			})
		},
	}
}

func (a *application) unholdCommand() *cli.Command {
	return &cli.Command{
		Name:      "unhold",
		Usage:     "Remove a version hold",
		UsageText: a.getCmdLine("unhold", "<version>"),
		Action: func(ctx context.Context, c *cli.Command) error {
			v := trimVersion(c.Args().First())
			if v == "" {
				return cli.ShowSubcommandHelp(c)
			}
			return a.store.ChangeHolds(ctx, func(holds []string) ([]string, error) {
				return slices.DeleteFunc(holds, func(held string) bool { return held == v }), nil
			})
		},
	}
}
