package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) unuseCommand() *cli.Command {
	return &cli.Command{
		Name:      "unuse",
		Aliases:   []string{"uu"},
		Usage:     "Deactivated current use version",
		UsageText: a.getCmdLine("unuse"),
		Action: func(_ context.Context, _ *cli.Command) error {
			return toolchain.Deactivate(a.store.LinkPath)
		},
	}
}
