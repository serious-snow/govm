package cmd

import (
	"context"

	"github.com/urfave/cli/v3"
)

func (a *application) cacheCommand() *cli.Command {
	return &cli.Command{
		Name:      "cache",
		Aliases:   []string{"c"},
		Usage:     "Manage cached Go archives",
		UsageText: a.getCmdLine("cache", "[dir|clear|size]"),
		Commands: []*cli.Command{
			{
				Name: "dir", Usage: "Print cache directory",
				Action: func(_ context.Context, _ *cli.Command) error {
					a.Println(a.store.CachePath)
					return nil
				},
			},
			{
				Name: "clear", Usage: "Remove cached Go archives",
				Action: func(_ context.Context, _ *cli.Command) error { return a.store.ClearArchives() },
			},
			{
				Name: "size", Usage: "Show size of cached Go archives",
				Action: func(_ context.Context, _ *cli.Command) error {
					size, err := a.store.ArchiveSize()
					if err != nil {
						return err
					}
					a.Println(formatSize(size))
					return nil
				},
			},
		},
	}
}
