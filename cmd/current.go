package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/config"
	"github.com/serious-snow/govm/internal/toolchain"
)

type toolchainSelection struct {
	Version    string `json:"version"`
	Executable string `json:"executable"`
	Source     string `json:"source"`
	SourcePath string `json:"sourcePath"`
	root       string
}

func (a *application) currentCommand() *cli.Command {
	return &cli.Command{
		Name:      "current",
		Usage:     "Show the Go toolchain selected for the current directory",
		UsageText: a.getCmdLine("current", "[--json]"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "json", Usage: "print JSON", Local: true},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return errors.New("govm current does not accept arguments")
			}
			selected, err := a.currentToolchain()
			if err != nil {
				return err
			}
			if c.Bool("json") {
				return json.NewEncoder(a.stdout).Encode(selected)
			}
			_, err = fmt.Fprintf(a.stdout, "Go %s\n来源 %s (%s)\n路径 %s\n", selected.Version, selected.Source, selected.SourcePath, selected.Executable)
			return err
		},
	}
}

func (a *application) currentToolchain() (toolchainSelection, error) {
	project, err := config.FindProject()
	if err != nil {
		return toolchainSelection{}, err
	}
	if err := a.openStore(true); err != nil {
		return toolchainSelection{}, err
	}
	return a.selectToolchain(project)
}

func (a *application) selectToolchain(project config.Project) (toolchainSelection, error) {
	var selected toolchainSelection
	if project.Path != "" {
		v, err := a.findInstalledVersion(project.Version, isMinorVersion(project.Version))
		if err != nil {
			return toolchainSelection{}, fmt.Errorf("%s: %w（运行 govm install 修复）", project.Path, err)
		}
		if v == "" {
			return toolchainSelection{}, fmt.Errorf("%s: 本机缺少 Go %s，请运行 govm install", project.Path, project.Version)
		}
		selected = toolchainSelection{Version: v, Source: "project", SourcePath: project.Path}
		if project.GoModPath != "" {
			selected.Source, selected.SourcePath = "go.mod", project.GoModPath
		}
	} else {
		active := a.store.Active()
		if active.Major <= 0 {
			return toolchainSelection{}, errors.New("请运行 govm install <版本> 安装 Go，再运行 govm use <版本> 设置默认版本")
		}
		v := active.String()
		item, exists, err := a.store.Inspect(v)
		if err != nil {
			return toolchainSelection{}, err
		}
		if !exists || item.Problem != "" {
			return toolchainSelection{}, fmt.Errorf("默认 Go %s 不可用，请运行 govm install %s 或 govm use <版本>", v, v)
		}
		selected = toolchainSelection{Version: v, Source: "global", SourcePath: a.store.LinkPath}
	}
	selected.root = filepath.Join(a.store.InstallPath, selected.Version, "go")
	selected.Executable = filepath.Join(selected.root, "bin", toolchain.GoExecutable())
	return selected, nil
}
