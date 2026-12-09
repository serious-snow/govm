package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/serious-snow/govm/pkg/version"
)

func setupExecTest(t *testing.T) {
	t.Helper()
	oldApp, oldConf, oldVersions := app, conf, localInstallVersions
	t.Cleanup(func() { app, conf, localInstallVersions = oldApp, oldConf, oldVersions })
	conf.InstallPath = t.TempDir()
	localInstallVersions = []*version.Version{version.New("1.22.10")}
	for _, name := range []string{"PATH", "GOROOT", "GOTOOLDIR"} {
		t.Setenv(name, os.Getenv(name))
	}
}

func TestExecMissingManagedGo(t *testing.T) {
	setupExecTest(t)

	goExe := "go"
	commands := []string{"go"}
	if runtime.GOOS == "windows" {
		goExe = "go.exe"
		commands = append(commands, "GO.EXE")
		t.Setenv("PATHEXT", ".EXE")
	}
	fallback := t.TempDir()
	if err := os.WriteFile(filepath.Join(fallback, goExe), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fallback)

	wantPath := filepath.Join(conf.InstallPath, "1.22.10", "go", "bin", goExe)
	for _, requested := range []string{"1.22.10", "v1.22.10", "go1.22.10"} {
		for _, command := range commands {
			t.Run(requested+"/"+command, func(t *testing.T) {
				app = execCommand()
				err := app.Run(context.Background(), []string{"exec", requested, command, "version"})
				var pathErr *os.PathError
				if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) || pathErr.Path != wantPath {
					t.Fatalf("expected missing executable at %q, got %v", wantPath, err)
				}
			})
		}
	}
}

func TestExecUsesLocalToolchain(t *testing.T) {
	const childEnv = "GOVM_TEST_EXEC_TOOLCHAIN_CHILD"
	if os.Getenv(childEnv) == "1" {
		if got := os.Getenv("GOTOOLCHAIN"); got != "local" {
			t.Fatalf("child GOTOOLCHAIN = %q, want local", got)
		}
		return
	}

	setupExecTest(t)
	t.Setenv(childEnv, "1")
	t.Setenv("GOTOOLCHAIN", "auto")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app = execCommand()
	if err := app.Run(context.Background(), []string{"exec", "1.22.10", exe, "-test.run=^" + t.Name() + "$"}); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("GOTOOLCHAIN"); got != "auto" {
		t.Fatalf("parent GOTOOLCHAIN = %q, want auto", got)
	}
}
