package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/urfave/cli/v3"
)

func execCommand() *cli.Command {
	return &cli.Command{
		Name:      "exec",
		Aliases:   []string{"e"},
		Usage:     "Run a command with the selected Go version (GOTOOLCHAIN=local)",
		UsageText: getCmdLine("exec", "<version>", "go version"),
		Action: func(c *cli.Context) error {
			if c.NArg() < 2 {
				return cli.ShowSubcommandHelp(c)
			}
			version := trimVersion(c.Args().Get(0))
			if !isInInstall(version) {
				suggest := suggestVersion(version, ActionExec)
				if suggest == "" {
					printError("该版本未安装，请先安装，执行：")
					printCmdLine("install", version)
					return nil
				}
				version = suggest
			}

			goRoot, err := filepath.Abs(filepath.Join(conf.InstallPath, version, "go"))
			if err != nil {
				return err
			}
			goBin := filepath.Join(goRoot, "bin")
			args := c.Args().Slice()
			command := args[1]
			goExe := "go"
			isGo := command == "go"
			if isWin {
				goExe = "go.exe"
				isGo = strings.EqualFold(command, "go") || strings.EqualFold(command, goExe)
			}
			if isGo {
				// A bare go command must not fall back to another Go on PATH.
				command = filepath.Join(goBin, goExe)
				if _, err := os.Stat(command); err != nil {
					return err
				}
			}

			goToolDir := filepath.Join(goRoot, "/pkg/tools/", runtime.GOOS+"_"+runtime.GOARCH)
			if err := os.Setenv("GOTOOLDIR", goToolDir); err != nil {
				return err
			}

			if err := os.Setenv("GOROOT", goRoot); err != nil {
				return err
			}

			newPath := goBin + string(os.PathListSeparator) + os.Getenv("PATH")
			if err := os.Setenv("PATH", newPath); err != nil {
				return err
			}

			cmd := exec.Command(command, args[2:]...)
			cmd.Env = append(cmd.Environ(), "GOTOOLCHAIN=local")
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			if err := cmd.Run(); err != nil {
				return err
			}

			return nil
		},
	}
}
