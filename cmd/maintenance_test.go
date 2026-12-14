package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/internal/toolchain"
	"github.com/serious-snow/govm/pkg/version"
)

func TestDoctorReportsProblemsWithoutInitializing(t *testing.T) {
	a, root, out := setupApplication(t)
	t.Setenv("PATH", t.TempDir())
	project := t.TempDir()
	t.Chdir(project)
	projectConfig(t, project, "go: go.mod\n")
	if err := runTestCLI(t, a, "doctor"); err == nil {
		t.Fatal("doctor succeeded with missing go.mod and shim")
	}
	for _, want := range []string{"go.mod", "govm setup"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor output %q lacks %q", out, want)
		}
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("doctor initialized govm home: %v", err)
	}
}

func TestDoctorReportsShadowedShimAndProjectSelection(t *testing.T) {
	a, root, out := setupApplication(t)
	project := t.TempDir()
	t.Chdir(project)
	projectConfig(t, project, "go: go.mod\n")
	projectGoMod(t, project, "module example.com/app\n\ngo 1.27.1\n")
	selected := fakeInstall(t, root, "1.27.3")
	first := filepath.Join(fakeInstall(t, t.TempDir(), "1.26.5"), "bin", toolchain.GoExecutable())
	shim := filepath.Join(root, "bin", toolchain.GoExecutable())
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shim, []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(first)+string(os.PathListSeparator)+filepath.Dir(shim))
	if err := runTestCLI(t, a, "doctor"); err == nil {
		t.Fatal("doctor succeeded with a shadowed shim")
	}
	for _, want := range []string{first, shim, "govm 选中的工具链", filepath.Join(selected, "bin", toolchain.GoExecutable()), "来源", filepath.Join(project, "go.mod")} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor output %q lacks %q", out, want)
		}
	}
	if strings.Contains(out.String(), "govm setup") {
		t.Errorf("doctor suggested reinstalling the usable shim: %q", out)
	}
}

func TestDryRunRespectsHoldsWithoutMigration(t *testing.T) {
	a, root, out := setupApplication(t)
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	old := fakeInstall(t, root, "1.27.1")
	held := fakeInstall(t, root, "1.27.0")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(old, a.store.LinkPath); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(a.store.CachePath, "hold.json"), []byte("[\"1.27.0\"]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveCatalog(state.Catalog{Go: []*state.GoRelease{{Version: *version.New("1.27.3")}}}); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "upgrade", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	wantLines := []string{"安装 Go 1.27.3", "卸载 Go 1.27.1", "保留 Go 1.27.0 (hold)"}
	if runtime.GOOS != "windows" {
		wantLines = append(wantLines, "切换全局默认 Go 1.27.1 -> 1.27.3")
	}
	for _, want := range wantLines {
		if !strings.Contains(out.String(), want) {
			t.Errorf("preview output %q lacks %q", out, want)
		}
	}
	for _, name := range []string{filepath.Join(root, "state.json"), filepath.Join(root, "state.lock"), filepath.Join(a.store.InstallPath, "1.27.3")} {
		if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("preview created %s: %v", name, err)
		}
	}
	for _, name := range []string{old, held} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("preview changed %s: %v", name, err)
		}
	}
	if runtime.GOOS != "windows" && a.store.Active().String() != "1.27.1" {
		t.Fatal("preview changed the global version")
	}
	// Reuse an installed target to run the same plan without downloading a toolchain.
	fakeInstall(t, root, "1.27.3")
	if err := runTestCLI(t, a, "upgrade"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("upgrade did not remove the planned source: %v", err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("upgrade removed the held version: %v", err)
	}
	if runtime.GOOS != "windows" && a.store.Active().String() != "1.27.3" {
		t.Fatal("upgrade did not switch the global version")
	}
}

func TestVersionCompletionIsReadOnly(t *testing.T) {
	a, root, out := setupApplication(t)
	fakeInstall(t, root, "1.27.3")
	broken := fakeInstall(t, root, "1.26.1")
	if err := os.Remove(filepath.Join(broken, "VERSION")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"use"}, "1.27.3\n"},
		{[]string{"e"}, "1.27.3\n"},
		{[]string{"exec", "1.27.3", "go"}, ""},
		{[]string{"uninstall"}, "1.27.3\n1.26.1\n"},
	} {
		out.Reset()
		if err := runTestCLI(t, a, append(tc.args, "--generate-shell-completion")...); err != nil {
			t.Fatal(err)
		}
		if out.String() != tc.want {
			t.Errorf("%v completion = %q, want %q", tc.args, out, tc.want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "conf.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completion initialized config: %v", err)
	}
}
