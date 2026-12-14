package cmd

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/config"
	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/internal/toolchain"
	"github.com/serious-snow/govm/pkg/version"
)

func (a *application) installCommand() *cli.Command {
	return &cli.Command{
		Name:      "install",
		Aliases:   []string{"i"},
		Usage:     "Install an exact version, the latest patch in a series, or the latest stable release",
		UsageText: a.getCmdLine("install", "[--force]", "[--ignore-sha256]", "[version|major.minor|latest]"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "reinstall an installed version", Local: true},
			&cli.BoolFlag{Name: "ignore-sha256", Aliases: []string{"i"}, Usage: "skip SHA-256 verification", Local: true},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			v := c.Args().First()
			force, skipChecksum := c.Bool("force"), c.Bool("ignore-sha256")
			if v == "" {
				project, err := config.FindProject()
				if err != nil {
					return err
				}
				if project.Path == "" {
					return cli.ShowSubcommandHelp(c)
				}
				if project.MinimumVersionPath != "" {
					return a.installProjectMinimum(ctx, project, force, skipChecksum)
				}
				a.noSuggest = false // Project series selectors also apply in exact CLI mode.
				if isMinorVersion(project.Version) {
					selected, err := a.findProjectVersion(project)
					if err != nil {
						return err
					}
					if selected != "" {
						return a.installSelected(ctx, selected, force, skipChecksum, false)
					}
				}
				return a.installVersion(ctx, project.Version, force, skipChecksum)
			}
			return a.installVersion(ctx, trimVersion(v), force, skipChecksum)
		},
	}
}

func (a *application) installProjectMinimum(ctx context.Context, project config.Project, force, skipChecksum bool) error {
	installed, err := a.findProjectVersion(project)
	if err != nil {
		return err
	}
	if installed != "" {
		return a.installSelected(ctx, installed, force, skipChecksum, false)
	}
	if err := a.reloadAvailable(ctx); err != nil {
		return err
	}
	minimum := version.New(project.Version)
	var selected *version.Version
	for _, release := range a.remoteVersion.Go {
		if release != nil && preferCompatibleVersion(&release.Version, selected, minimum) {
			selected = &release.Version
		}
	}
	if selected == nil {
		return fmt.Errorf("%s: 未找到满足 Go 最低版本 %s 的工具链", project.MinimumVersionPath, project.Version)
	}
	return a.installSelected(ctx, selected.String(), force, skipChecksum, true)
}

func (a *application) installVersion(ctx context.Context, requested string, force, skipChecksum bool) error {
	selected := requested
	floating := requested == "latest" || a.isMinorSelector(requested)
	if floating {
		if err := a.reloadAvailable(ctx); err != nil {
			return err
		}
		minor := requested
		if requested == "latest" {
			minor = ""
		}
		release := latestStableRelease(a.remoteVersion.Go, minor)
		if release == nil {
			return fmt.Errorf("未找到匹配 %q 的稳定 Go 版本", requested)
		}
		selected = release.Version.String()
	} else if v := version.New(requested); v.Major <= 0 || requested != v.String() {
		return fmt.Errorf("无效的 Go 版本 %q", requested)
	}
	return a.installSelected(ctx, selected, force, skipChecksum, floating)
}

func (a *application) installSelected(ctx context.Context, selected string, force, skipChecksum, refreshed bool) error {
	item, exists, err := a.store.Inspect(selected)
	if err != nil {
		return err
	}
	if !force && exists && item.Problem == "" {
		a.Printf("已安装 Go %s，无需重装\n", selected)
		return nil
	}
	if !refreshed {
		a.readCatalog()
		if a.findRelease(selected) == nil {
			if err := a.reloadAvailable(ctx); err != nil {
				return err
			}
		}
	}
	if err := a.installRelease(ctx, selected, skipChecksum); err != nil {
		return err
	}
	a.printInfo("安装成功，如需激活，执行：")
	a.printCmdLine("use", selected)
	return nil
}

func latestStableRelease(releases []*state.GoRelease, minor string) *state.GoRelease {
	var latest *state.GoRelease
	for _, release := range releases {
		if release == nil || release.Version.RC || release.Version.Beta ||
			(minor != "" && release.Version.MinorVersion() != minor) {
			continue
		}
		if latest == nil || release.Version.Greater(latest.Version) {
			latest = release
		}
	}
	return latest
}

func (a *application) installRelease(ctx context.Context, v string, skipChecksum bool) error {
	release := a.findRelease(v)
	if release == nil {
		return fmt.Errorf("未找到 Go %s 下载信息", v)
	}
	a.Printf("正在安装 Go %s（%s）\n", v, release.Filename)
	return toolchain.Install(ctx, a.store, a.downloadURL, *release, skipChecksum)
}
