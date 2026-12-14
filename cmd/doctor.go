package cmd

import (
	"context"
	"errors"
	"os/exec"

	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/config"
	"github.com/serious-snow/govm/internal/toolchain"
)

func (a *application) doctorCommand() *cli.Command {
	return &cli.Command{
		Name:  "doctor",
		Usage: "Diagnose Go toolchain and PATH problems offline",
		Action: func(_ context.Context, c *cli.Command) error {
			if c.NArg() != 0 {
				return errors.New("govm doctor does not accept arguments")
			}
			return a.doctor()
		},
	}
}

func (a *application) doctor() error {
	issues := 0
	issue := func(label string, detail any) {
		issues++
		a.Printf("[!] %s: %v\n", label, detail)
	}
	project, projectErr := config.FindProject()
	if projectErr != nil {
		issue("项目配置", projectErr)
		a.Println("检查 .govm.yaml 的 go 字段或同目录 go.mod / go.work 的 go 指令")
	} else if project.Path != "" {
		a.Printf("[OK] 项目配置: %s\n", project.Path)
	} else {
		a.Println("[OK] 无项目配置，使用全局默认版本")
	}
	if err := a.openStore(true); err != nil {
		issue("govm 配置", err)
		a.Println("检查 GOVM_HOME 下的 conf.yaml 和安装目录配置")
	} else {
		first, err := exec.LookPath(toolchain.GoExecutable())
		shim := a.shimPath()
		if err == nil && pathEqual(first, shim) {
			a.Printf("[OK] PATH: %s\n", first)
		} else {
			if err != nil {
				issue("PATH", err)
			} else {
				issue("PATH 优先使用", first)
			}
			a.Printf("govm 的 Go 代理路径为 %s\n", shim)
			if _, err := exec.LookPath(shim); err != nil {
				a.Println("运行 govm setup 安装 Go 代理")
			}
			a.Printf("将 %s 放到 PATH 开头并重开终端\n", a.store.BinPath)
		}
		if projectErr == nil {
			selected, err := a.selectToolchain(project)
			if err != nil {
				issue("当前工具链", err)
			} else {
				a.Printf("[OK] govm 选中的工具链为 Go %s (%s)，来源 %s\n", selected.Version, selected.Executable, selected.SourcePath)
			}
		}
		installations, err := a.store.Installed()
		if err != nil {
			issue("安装目录", err)
		} else {
			for _, installed := range installations {
				if installed.Problem != "" {
					issue("Go "+installed.Version.String(), installed.Problem)
					a.Printf("运行 govm install --force %s 重新安装\n", installed.Version)
				}
			}
		}
	}
	if issues != 0 {
		return errors.New("govm doctor 发现需要处理的问题")
	}
	return nil
}
