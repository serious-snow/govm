package cmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/pkg/version"
)

func (a *application) upgradeCommand() *cli.Command {
	return &cli.Command{
		Name:      "upgrade",
		Usage:     "Upgrade installed Go versions or govm itself",
		UsageText: a.getCmdLine("upgrade", "[--dry-run]", "[--remove-old]", "[<version>|govm]"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "dry-run", Usage: "preview changes without applying them", Local: true},
			&cli.BoolFlag{Name: "remove-old", Usage: "uninstall replaced Go versions unless held", Local: true},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() > 1 {
				return errors.New("govm upgrade accepts at most one version or govm")
			}
			v := c.Args().First()
			dryRun := c.Bool("dry-run")
			removeOld := c.Bool("remove-old")
			if v == "govm" {
				if removeOld {
					return errors.New("--remove-old only applies to Go toolchain upgrades")
				}
				return a.upgradeGOVM(ctx, Version, dryRun, os.Executable)
			}
			return a.upgrade(ctx, trimVersion(v), dryRun, removeOld)
		},
	}
}

type goUpgrade struct {
	target     string
	switchFrom string
	remove     []string
	held       []string
	install    bool
}

func (s goUpgrade) hasChanges() bool {
	return s.install || s.switchFrom != "" || len(s.remove) != 0
}

func (a *application) upgrade(ctx context.Context, v string, dryRun, removeOld bool) error {
	if err := a.readLocalInstallVersion(); err != nil {
		return err
	}
	catalog, err := a.store.Catalog()
	if err != nil {
		return fmt.Errorf("读取缓存版本列表失败（可运行 govm update 恢复）：%w", err)
	}
	if len(catalog.Go) == 0 {
		return errors.New("本机没有缓存的 Go 版本目录，请先运行 govm update")
	}
	a.remoteVersion = catalog

	if dryRun {
		a.holdVersions, err = a.store.PreviewHolds()
	} else {
		err = a.readHolds(ctx)
	}
	if err != nil {
		return err
	}
	groups := a.getUpgradeableList()
	if v != "" {
		if !a.isInInstall(v) {
			return fmt.Errorf("未安装 Go %s", v)
		}
		if !dryRun && a.isHold(v) {
			return fmt.Errorf("已保留 Go %s", v)
		}
		groups = filterUpgrade(groups, v)
	}
	plan := a.planGoUpgrades(groups, removeOld)
	if dryRun {
		if len(groups) == 0 && v != "" && a.isHold(v) {
			a.Printf("保留 Go %s (hold)\n", v)
		}
		a.printGoUpgradePlan(plan)
	}
	if !slices.ContainsFunc(plan, goUpgrade.hasChanges) {
		a.Println("没有可升级的版本")
		return nil
	}
	if dryRun {
		return nil
	}
	var errs []error
	for _, step := range plan {
		if err := a.upgradeTo(ctx, step); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
	}
	return errors.Join(errs...)
}

func filterUpgrade(groups map[string][]*version.Version, v string) map[string][]*version.Version {
	for target, sources := range groups {
		for _, source := range sources {
			if source.String() == v {
				return map[string][]*version.Version{target: {source}}
			}
		}
	}
	return nil
}

func (a *application) planGoUpgrades(groups map[string][]*version.Version, removeOld bool) []goUpgrade {
	var plan []goUpgrade
	active := a.store.Active().String()
	for _, target := range slices.Sorted(maps.Keys(groups)) {
		step := goUpgrade{target: target}
		for _, source := range groups[target] {
			v := source.String()
			if a.isHold(v) {
				step.held = append(step.held, v)
				continue
			}
			step.install = !a.isInInstall(target)
			if v == active {
				step.switchFrom = v
			}
			if removeOld {
				step.remove = append(step.remove, v)
			}
		}
		plan = append(plan, step)
	}
	return plan
}

func (a *application) printGoUpgradePlan(plan []goUpgrade) {
	for _, step := range plan {
		if step.install {
			a.Printf("安装 Go %s\n", step.target)
		}
		if step.switchFrom != "" {
			a.Printf("切换全局默认 Go %s -> %s\n", step.switchFrom, step.target)
		}
		for _, v := range step.remove {
			a.Printf("卸载 Go %s，清理对应缓存\n", v)
		}
		for _, v := range step.held {
			a.Printf("保留 Go %s (hold)\n", v)
		}
		if step.hasChanges() && len(step.remove) == 0 {
			a.Println("保留旧版本（未指定 --remove-old）")
		}
	}
}

func (a *application) upgradeTo(ctx context.Context, step goUpgrade) error {
	if step.install {
		if err := a.installRelease(ctx, step.target, false); err != nil {
			return err
		}
		a.Printf("已安装 Go %s\n", step.target)
	}
	if step.switchFrom != "" && len(step.remove) == 0 && a.store.Active().String() == step.switchFrom {
		if err := a.useVersion(step.target); err != nil {
			return err
		}
		a.Printf("切换全局默认 Go %s -> %s\n", step.switchFrom, step.target)
	}
	var errs []error
	for _, v := range step.remove {
		if err := a.uninstallVersion(ctx, v, step.target); err != nil {
			errs = append(errs, err)
			continue
		}
		a.Printf("Go %s -> %s\n", v, step.target)
	}
	return errors.Join(errs...)
}

func (a *application) getUpgradeableList() map[string][]*version.Version {
	latest := make(map[string]*version.Version)
	for _, release := range a.remoteVersion.Go {
		if release == nil {
			continue
		}
		v := &release.Version
		key := v.MinorVersion()
		if current := latest[key]; current == nil || v.Greater(*current) {
			latest[key] = v
		}
	}
	result := make(map[string][]*version.Version)
	for _, installed := range a.localInstallVersions {
		if v := latest[installed.MinorVersion()]; v != nil && v.Greater(*installed) {
			result[v.String()] = append(result[v.String()], installed)
		}
	}
	return result
}
