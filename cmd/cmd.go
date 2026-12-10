// Package cmd implements the govm command-line interface.
package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fatih/color"
	"github.com/google/go-github/v66/github"
	"github.com/mattn/go-isatty"
	"github.com/urfave/cli/v3"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/internal/toolchain"
	"github.com/serious-snow/govm/pkg/version"
)

// Version is set at build time for release binaries.
var Version = "dev"

type application struct {
	name        string
	stdin       io.Reader
	stdout      io.Writer
	stderr      io.Writer
	getenv      func(string) string
	getHome     func() (string, error)
	gitClient   *github.Client
	downloadURL string

	store                *state.Store
	homeDir              string
	remoteVersion        state.Catalog
	installations        []state.Installation
	localInstallVersions []*version.Version
	holdVersions         []string
	noSuggest            bool
	noColor              bool
}

func Run() error { return RunContext(context.Background(), os.Args) }

func RunContext(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"govm"}
	}
	a := &application{
		name: filepath.Base(args[0]), stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		getenv: os.Getenv, getHome: os.UserHomeDir, gitClient: github.NewClient(nil),
		downloadURL: toolchain.DownloadURL,
	}
	if a.name == "go" || (os.PathSeparator == '\\' &&
		(strings.EqualFold(a.name, "go") || strings.EqualFold(a.name, toolchain.GoExecutable()))) {
		return a.runShim(ctx, args[1:])
	}
	return a.command().Run(ctx, args)
}

func (a *application) command() *cli.Command {
	commands := []*cli.Command{
		a.cacheCommand(), a.execCommand(), a.holdCommand(), a.installCommand(),
		a.listCommand(), a.setupCommand(), a.unholdCommand(), a.uninstallCommand(), a.unuseCommand(),
		a.updateCommand(), a.upgradeCommand(), a.useCommand(),
	}
	for _, command := range commands {
		a.prepareAction(command, command.Name == "upgrade")
	}
	a.registerVersionCompletions(commands)
	return &cli.Command{
		Name: a.name, Usage: "Manage Go versions", Version: Version,
		Description: "Install, activate, and run managed Go toolchains.",
		Reader:      a.stdin, Writer: a.stdout, ErrWriter: a.stderr,
		// Return errors to the process entry point without printing or exiting here.
		ExitErrHandler:         func(context.Context, *cli.Command, error) {},
		UseShortOptionHandling: true, Suggest: true,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletion,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "no-colors", Usage: "disable colors"},
			&cli.BoolFlag{Name: "no-suggest", Usage: "disable expansion of major.minor version selectors"},
		},
		Commands: append(commands, a.currentCommand(), a.doctorCommand(), a.initCommand()),
	}
}

func (a *application) prepareAction(command *cli.Command, canPreview bool) {
	if action := command.Action; action != nil {
		command.Action = func(ctx context.Context, c *cli.Command) error {
			a.noSuggest = c.Bool("no-suggest")
			a.noColor = c.Bool("no-colors") || a.getenv("NO_COLOR") != "" || !isTerminal(a.stdout)
			if err := a.openStore(canPreview && c.Bool("dry-run")); err != nil {
				return err
			}
			return action(ctx, c)
		}
	}
	for _, subcommand := range command.Commands {
		a.prepareAction(subcommand, canPreview)
	}
}

func (a *application) load() error {
	return a.openStore(false)
}

func (a *application) openStore(readOnly bool) error {
	root := a.getenv("GOVM_HOME")
	home, err := a.getHome()
	if err != nil && root == "" {
		return err
	}
	a.homeDir = home
	if root == "" {
		root = filepath.Join(home, ".govm")
	}
	open := state.Open
	if readOnly {
		open = state.OpenReadOnly
	}
	a.store, err = open(root, a.getenv("GOVM_CACHE_PATH"), a.getenv("GOVM_INSTALL_PATH"))
	if err != nil {
		return err
	}
	return nil
}

func (a *application) readCatalog() {
	catalog, err := a.store.Catalog()
	a.remoteVersion = catalog
	if err != nil {
		a.Errorf("读取缓存版本列表失败（可运行 govm update 恢复）：%v\n", err)
	}
}

func (a *application) readHolds(ctx context.Context) error {
	var err error
	a.holdVersions, err = a.store.Holds(ctx)
	return err
}

func (a *application) saveLocalRemoteVersion() error { return a.store.SaveCatalog(a.remoteVersion) }

func (a *application) readLocalInstallVersion() error {
	installations, err := a.store.Installed()
	if err != nil {
		return err
	}
	a.installations = installations
	a.localInstallVersions = a.localInstallVersions[:0]
	for _, item := range installations {
		if item.Problem == "" {
			a.localInstallVersions = append(a.localInstallVersions, item.Version)
		}
	}
	return nil
}

func (a *application) isInInstall(v string) bool {
	return slices.ContainsFunc(a.localInstallVersions, func(installed *version.Version) bool { return installed.String() == v })
}

func (a *application) isHold(v string) bool { return slices.Contains(a.holdVersions, v) }

func (a *application) findRelease(v string) *state.GoRelease {
	for _, release := range a.remoteVersion.Go {
		if release != nil && release.Version.String() == v {
			return release
		}
	}
	return nil
}

func trimVersion(v string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "go"), "v")
}

func (a *application) getCmdLine(args ...string) string {
	return strings.Join(append([]string{a.name}, args...), " ")
}

func (a *application) printCmdLine(args ...string) { a.Println(a.getCmdLine(args...)) }

func (a *application) color(attribute color.Attribute) *color.Color {
	c := color.New(attribute)
	if a.noColor {
		c.DisableColor()
	} else {
		c.EnableColor()
	}
	return c
}

func (a *application) printInfo(msg string) { a.Println(a.color(color.FgGreen).Sprint(msg)) }

func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

func formatSize(size int64) string {
	value := float64(size)
	units := [...]string{"B", "KB", "MB", "GB"}
	i := 0
	for value >= 1024 && i < len(units)-1 {
		value /= 1024
		i++
	}
	return fmt.Sprintf("%.2f%s", value, units[i])
}

func (a *application) isMinorSelector(requested string) bool {
	return !a.noSuggest && isMinorVersion(requested)
}

func isMinorVersion(s string) bool {
	v := version.New(s)
	return v.Major > 0 && v.Minor >= 0 && s == v.MinorVersion()
}

func (a *application) resolveInstalledVersion(requested string) (string, error) {
	return a.findInstalledVersion(requested, a.isMinorSelector(requested))
}

func (a *application) findInstalledVersion(requested string, minor bool) (string, error) {
	if minor {
		if err := a.readLocalInstallVersion(); err != nil {
			return "", err
		}
		// Installed versions are sorted newest first.
		for _, installed := range a.localInstallVersions {
			if !installed.RC && !installed.Beta && installed.MinorVersion() == requested {
				return installed.String(), nil
			}
		}
	} else {
		item, exists, err := a.store.Inspect(requested)
		if err != nil {
			return "", err
		}
		if exists {
			if item.Problem != "" {
				return "", fmt.Errorf("安装不完整的 Go %s：%s，请重新安装", requested, item.Problem)
			}
			return requested, nil
		}
	}
	return "", nil
}

func GetMinorGroup(list []*version.Version) map[string][]*version.Version {
	groups := make(map[string][]*version.Version)
	for _, v := range list {
		key := v.MinorVersion()
		groups[key] = append(groups[key], v)
	}
	return groups
}
