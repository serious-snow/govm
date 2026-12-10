package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/toolchain"
	"github.com/serious-snow/govm/pkg/version"
)

type versionRow struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Held      bool   `json:"held"`
	Status    string `json:"status"`
	UpgradeTo string `json:"upgradeTo,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

func (a *application) listCommand() *cli.Command {
	return &cli.Command{
		Name:      "list",
		Aliases:   []string{"l"},
		Usage:     "List available, installed, or upgradeable Go versions",
		UsageText: a.getCmdLine("list", "[--installed|--upgradeable]", "[--json]"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "installed", Aliases: []string{"i"}, Usage: "show local installations, including broken ones"},
			&cli.BoolFlag{Name: "upgradeable", Aliases: []string{"u"}, Usage: "show versions with available upgrades"},
			&cli.BoolFlag{Name: "json", Usage: "write machine-readable JSON"},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			installed, upgradeable := c.Bool("installed"), c.Bool("upgradeable")
			if installed && upgradeable {
				return errors.New("--installed and --upgradeable cannot be combined")
			}
			if err := a.readLocalInstallVersion(); err != nil {
				return err
			}
			if err := a.readHolds(ctx); err != nil {
				return err
			}
			if !installed {
				a.readCatalog()
				if len(a.remoteVersion.Go) == 0 {
					if err := a.reloadAvailable(ctx); err != nil {
						return err
					}
				}
			}
			rows := a.versionRows(installed, upgradeable)
			if c.Bool("json") {
				return json.NewEncoder(a.stdout).Encode(rows)
			}
			return printVersionTable(a.stdout, rows, !installed && !upgradeable, upgradeable)
		},
	}
}

func (a *application) reloadAvailable(ctx context.Context) error {
	a.ErrorLn("正在拉取 Go 最新版本列表…")
	releases, err := toolchain.FetchCatalog(ctx, a.downloadURL, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return fmt.Errorf("列表更新失败: %w", err)
	}
	a.remoteVersion.Go = releases
	if err := a.saveLocalRemoteVersion(); err != nil {
		return fmt.Errorf("保存版本列表失败: %w", err)
	}
	a.Errorf("版本列表已更新，共 %d 个版本\n", len(releases))
	return nil
}

func (a *application) versionRows(installedOnly, upgradeable bool) []versionRow {
	local := make(map[string]versionRow, len(a.installations))
	versions := make(map[string]version.Version, len(a.installations))
	active := a.store.Active().String()
	for _, item := range a.installations {
		name := item.Version.String()
		row := versionRow{Version: name, Active: active == name, Held: a.isHold(name), Problem: item.Problem}
		if item.Problem == "" {
			row.Installed, row.Status = true, "installed"
		} else {
			row.Status = "broken"
		}
		local[name], versions[name] = row, *item.Version
	}
	if !installedOnly && !upgradeable {
		for _, release := range a.remoteVersion.Go {
			if release != nil {
				versions[release.Version.String()] = release.Version
			}
		}
	}
	upgrades := make(map[string]string)
	if upgradeable {
		for target, sources := range a.getUpgradeableList() {
			for _, source := range sources {
				upgrades[source.String()] = target
			}
		}
	}
	rows := make([]versionRow, 0, len(versions))
	for name := range versions {
		row, exists := local[name]
		if !exists {
			row = versionRow{Version: name, Held: a.isHold(name), Status: "available"}
		}
		if upgradeable {
			row.UpgradeTo = upgrades[name]
			if row.UpgradeTo == "" {
				continue
			}
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b versionRow) int {
		if cmp := version.Compare(versions[b.Version], versions[a.Version]); cmp != 0 {
			return cmp
		}
		return strings.Compare(b.Version, a.Version)
	})
	return rows
}

func printVersionTable(out io.Writer, rows []versionRow, showInstalled, upgradeable bool) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "没有匹配的版本")
		return err
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	columns := "VERSION\tSTATUS"
	if upgradeable {
		columns += "\tUPGRADE TO"
	}
	if _, err := fmt.Fprintln(w, columns); err != nil {
		return err
	}
	for _, row := range rows {
		var status []string
		switch {
		case row.Status == "broken":
			status = append(status, "broken")
		case showInstalled && row.Installed && !row.Active:
			status = append(status, "installed")
		}
		if row.Active {
			status = append(status, "default")
		}
		if row.Held {
			status = append(status, "held")
		}
		line := row.Version + "\t" + strings.Join(status, ", ")
		if upgradeable {
			line += "\t" + row.UpgradeTo
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return w.Flush()
}
