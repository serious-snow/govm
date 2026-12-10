package cmd

import (
	"context"

	"github.com/urfave/cli/v3"
)

func (a *application) updateCommand() *cli.Command {
	return &cli.Command{
		Name:      "update",
		Usage:     "Update available version list",
		UsageText: a.getCmdLine("update"),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := a.readLocalInstallVersion(); err != nil {
				return err
			}
			a.readCatalog()
			a.checkGovmUpdate(ctx)
			if err := a.reloadAvailable(ctx); err != nil {
				return err
			}
			a.printCanUpgradeCount()
			return nil
		},
	}
}

func (a *application) printCanUpgradeCount() {
	m := a.getUpgradeableList()
	canUpgradeCount := 0

	for _, versions := range m {
		canUpgradeCount += len(versions)
	}

	if canUpgradeCount == 0 {
		return
	}

	a.Printf("%d 个版本有最新版本, 执行 %s 查看更多信息\n", canUpgradeCount, a.getCmdLine("list --upgradeable"))
}
