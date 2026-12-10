package cmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/pkg/version"
)

func (a *application) upgradeCommand() *cli.Command {
	return &cli.Command{
		Name:      "upgrade",
		Usage:     "Upgrade installed Go versions or govm itself",
		UsageText: a.getCmdLine("upgrade", "[<version>|govm]"),
		Action: func(ctx context.Context, c *cli.Command) error {
			v := c.Args().First()
			if v == "govm" {
				return a.upgradeGOVM(ctx)
			}
			return a.upgrade(ctx, trimVersion(v))
		},
	}
}

func (a *application) upgrade(ctx context.Context, v string) error {
	if err := a.readLocalInstallVersion(); err != nil {
		return err
	}
	if err := a.readHolds(ctx); err != nil {
		return err
	}
	a.readCatalog()
	groups := a.getUpgradeableList()
	if v != "" {
		if !a.isInInstall(v) {
			return fmt.Errorf("未安装 Go %s", v)
		}
		if a.isHold(v) {
			return fmt.Errorf("已保留 Go %s", v)
		}
		groups = filterUpgrade(groups, v)
	}
	if len(groups) == 0 {
		a.Println("没有可升级的版本")
		return nil
	}
	var errs []error
	for _, target := range slices.Sorted(maps.Keys(groups)) {
		if err := a.upgradeTo(ctx, target, groups[target]); err != nil {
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

func (a *application) upgradeTo(ctx context.Context, target string, sources []*version.Version) error {
	sources = slices.DeleteFunc(sources, func(source *version.Version) bool { return a.isHold(source.String()) })
	if len(sources) == 0 {
		return nil
	}
	if !a.isInInstall(target) {
		if err := a.installRelease(ctx, target, false); err != nil {
			return err
		}
		if err := a.readLocalInstallVersion(); err != nil {
			return err
		}
	}
	var errs []error
	for _, source := range sources {
		if err := a.uninstallVersion(ctx, source.String(), target); err != nil {
			errs = append(errs, err)
			continue
		}
		a.Printf("Go %s -> %s\n", source, target)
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
