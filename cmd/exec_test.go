package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serious-snow/govm/internal/toolchain"
)

func setupApplication(t *testing.T) (*application, string, *bytes.Buffer) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "govm")
	stdout := new(bytes.Buffer)
	a := &application{
		name: "govm", stdin: strings.NewReader(""), stdout: stdout, stderr: new(bytes.Buffer),
		downloadURL: "http://127.0.0.1:0/",
		getHome:     func() (string, error) { return "", errors.New("no home directory") },
		getenv: func(key string) string {
			if key == "GOVM_HOME" {
				return root
			}
			return ""
		},
	}
	return a, root, stdout
}

func runTestCLI(t *testing.T, a *application, args ...string) error {
	t.Helper()
	return a.command().Run(t.Context(), append([]string{a.name}, args...))
}

func fakeInstall(t *testing.T, root, version string) string {
	t.Helper()
	goRoot := filepath.Join(root, ".install", version, "go")
	if err := os.MkdirAll(filepath.Join(goRoot, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goRoot, "VERSION"), []byte("go"+version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goRoot, "bin", toolchain.GoExecutable()), []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	return goRoot
}

func TestHelpDoesNotInitializeState(t *testing.T) {
	a, root, _ := setupApplication(t)
	for _, args := range [][]string{{"--help"}, {"--version"}, {"exec", "--help"}, {"cache", "help"}} {
		if err := runTestCLI(t, a, args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("help initialized %s: %v", root, err)
	}
}

func TestInstalledListAndHoldAreLocal(t *testing.T) {
	a, root, out := setupApplication(t)
	goRoot := fakeInstall(t, root, "1.22.10")
	if err := runTestCLI(t, a, "l", "-i"); err != nil || !strings.Contains(out.String(), "1.22.10") {
		t.Fatalf("list: %q, %v", out, err)
	}
	if err := runTestCLI(t, a, "hold", "go1.22.10"); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "ui", "1.22.10"); err == nil {
		t.Fatal("uninstalled held Go version")
	}
	if _, err := os.Stat(goRoot); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "unhold", "1.22.10"); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "ui", "1.22.10"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(goRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("install still present: %v", err)
	}
}

func TestExecVersionSelection(t *testing.T) {
	a, root, _ := setupApplication(t)
	goRoot := fakeInstall(t, root, "1.22.10")
	fakeInstall(t, root, "1.22")
	fakeInstall(t, root, "1.22.1")
	fakeInstall(t, root, "1.22.11rc1")
	wantPath := filepath.Join(goRoot, "bin", toolchain.GoExecutable())
	for _, requested := range []string{"1.22.10", "v1.22.10", "go1.22.10", "1.22"} {
		err := runTestCLI(t, a, "e", requested, "go", "version")
		if err == nil || !strings.Contains(err.Error(), wantPath) {
			t.Fatalf("%s: expected attempted execution at %q, got %v", requested, wantPath, err)
		}
	}
	exactPath := filepath.Join(root, ".install", "1.22", "go", "bin", toolchain.GoExecutable())
	for _, args := range [][]string{
		{"--no-suggest", "exec", "1.22", "go", "version"},
		{"exec", "--no-suggest", "1.22", "go", "version"},
	} {
		err := runTestCLI(t, a, args...)
		if err == nil || !strings.Contains(err.Error(), exactPath) {
			t.Fatalf("%v: want exact version at %q, got %v", args, exactPath, err)
		}
	}
	if err := os.Remove(wantPath); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "exec", "1.22.10", "go", "version"); err == nil || !strings.Contains(err.Error(), "安装不完整") {
		t.Fatalf("expected broken installation error, got %v", err)
	}
}

func TestExecIsolatesToolchainEnvironment(t *testing.T) {
	const childEnv = "GOVM_TEST_EXEC_CHILD"
	if root := os.Getenv(childEnv); root != "" {
		if os.Getenv("GOTOOLCHAIN") != "local" || os.Getenv("GOROOT") != root ||
			!strings.HasPrefix(os.Getenv("PATH"), filepath.Join(root, "bin")+string(os.PathListSeparator)) {
			t.Fatalf("wrong child environment: GOTOOLCHAIN=%q GOROOT=%q PATH=%q", os.Getenv("GOTOOLCHAIN"), os.Getenv("GOROOT"), os.Getenv("PATH"))
		}
		if os.Args[len(os.Args)-1] != "--no-suggest" {
			t.Fatalf("child argument lost: %v", os.Args)
		}
		os.Exit(42)
	}
	a, root, out := setupApplication(t)
	goRoot := fakeInstall(t, root, "1.22.10")
	t.Setenv(childEnv, goRoot)
	t.Setenv("GOTOOLCHAIN", "auto")
	parentPath, parentRoot, parentToolDir := os.Getenv("PATH"), os.Getenv("GOROOT"), os.Getenv("GOTOOLDIR")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	err = runTestCLI(t, a, "exec", "1.22.10", exe, "-test.run=^"+t.Name()+"$", "--", "--no-suggest")
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 42 {
		t.Fatalf("exec: %v\n%s\n%s", err, out, a.stderr)
	}
	if os.Getenv("GOTOOLCHAIN") != "auto" || os.Getenv("PATH") != parentPath || os.Getenv("GOROOT") != parentRoot || os.Getenv("GOTOOLDIR") != parentToolDir {
		t.Fatal("exec mutated the parent environment")
	}
}
