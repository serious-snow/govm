package cmd

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/urfave/cli/v3"
)

//go:embed completion/bash.sh
var bashCompletion string

//go:embed completion/govm.ps1
var powershellCompletion string

func configureCompletion(c *cli.Command) {
	c.Hidden = false
	for _, shell := range c.Commands {
		var script string
		switch shell.Name {
		case "bash":
			script = bashCompletion
		case "pwsh":
			script = powershellCompletion
		default:
			continue
		}
		shell.Action = func(_ context.Context, c *cli.Command) error {
			_, err := io.WriteString(c.Root().Writer, script)
			return err
		}
	}
}

func (a *application) registerVersionCompletions(commands []*cli.Command) {
	for _, command := range commands {
		switch command.Name {
		case "use", "exec", "hold", "unhold", "uninstall", "upgrade":
			command.ShellComplete = a.completeVersion
		}
	}
}

func (a *application) completeVersion(ctx context.Context, c *cli.Command) {
	args := c.Args()
	if args.Present() {
		if strings.HasPrefix(args.Get(args.Len()-1), "-") && (c.Name != "exec" || args.Len() == 1) {
			cli.DefaultCompleteWithFlags(ctx, c)
		}
		return
	}
	if c.Name == "upgrade" {
		_, _ = fmt.Fprintln(c.Root().Writer, "govm")
	}
	if err := a.openStore(true); err != nil {
		return
	}
	if c.Name == "unhold" {
		if holds, err := a.store.PreviewHolds(); err == nil {
			for _, v := range holds {
				_, _ = fmt.Fprintln(c.Root().Writer, v)
			}
		}
		return
	}
	installed, err := a.store.Installed()
	if err != nil {
		return
	}
	for _, v := range installed {
		if v.Problem == "" || c.Name == "uninstall" || c.Name == "hold" {
			_, _ = fmt.Fprintln(c.Root().Writer, v.Version)
		}
	}
}
