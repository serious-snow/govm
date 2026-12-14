package cmd

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/serious-snow/govm/config"
	"github.com/serious-snow/govm/internal/toolchain"
)

func projectConfig(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".govm.yaml"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectGoMod(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestInitFromGoMod(t *testing.T) {
	for _, tt := range []struct{ directive, want string }{
		{"1.26", "1.26"}, {"1.26.0", "1.26.0"}, {"1.26.1", "1.26.1"},
	} {
		t.Run(tt.directive, func(t *testing.T) {
			a, root, _ := setupApplication(t)
			project := t.TempDir()
			t.Chdir(project)
			gomod := fmt.Sprintf("module example.com/app\n\ngo %s // minimum version\n\ntoolchain go1.27.3\n", tt.directive)
			projectGoMod(t, project, gomod)
			if err := runTestCLI(t, a, "init"); err != nil {
				t.Fatal(err)
			}
			if err := runTestCLI(t, a, "init", "1.27.3"); err == nil {
				t.Fatal("init overwrote an existing project configuration")
			}
			data, err := os.ReadFile(".govm.yaml")
			if err != nil || string(data) != "go: go.mod\n" {
				t.Fatalf("project configuration = %q, %v, want go: go.mod", data, err)
			}
			cfg, err := config.FindProject()
			if err != nil || cfg.Version != tt.want {
				t.Fatalf("generated project version = %q, %v, want %s", cfg.Version, err, tt.want)
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("init touched global state: %v", err)
			}
		})
	}
}

func TestInitRequiresValidGoModOrExplicitVersion(t *testing.T) {
	for _, tt := range []struct{ name, contents string }{
		{"missing file", ""},
		{"missing directive", "module example.com/app\n"},
		{"invalid directive", "module example.com/app\n\ngo invalid\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, _, _ := setupApplication(t)
			project := t.TempDir()
			t.Chdir(project)
			if tt.contents != "" {
				projectGoMod(t, project, tt.contents)
			}
			if err := runTestCLI(t, a, "init"); err == nil || !strings.Contains(err.Error(), "pass an explicit version") || !strings.Contains(err.Error(), "go.mod") {
				t.Fatalf("init error = %v, want go.mod path and explicit version hint", err)
			}
			if err := runTestCLI(t, a, "init", "1.26.12"); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.FindProject()
			if err != nil || cfg.Version != "1.26.12" {
				t.Fatalf("explicit project version = %q, %v, want 1.26.12", cfg.Version, err)
			}
		})
	}
}

func TestProjectInstallPrefersLocalAndExplicitSelectorRefreshes(t *testing.T) {
	a, root, out := setupApplication(t)
	project := t.TempDir()
	projectConfig(t, project, "go: go.mod\n")
	subdir := filepath.Join(project, "nested")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	projectGoMod(t, subdir, "module example.com/other\n\ngo 1.28.0\n")
	t.Chdir(subdir)

	const latest = "1.27.5"
	payload := testGoZip(t, latest)
	filename := "go" + latest + ".zip"
	var catalogRequests, downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			catalogRequests.Add(1)
			_ = json.NewEncoder(w).Encode([]struct{ Files []map[string]string }{{Files: []map[string]string{{
				"filename": filename, "version": "go" + latest, "kind": "archive",
				"os": runtime.GOOS, "arch": runtime.GOARCH, "sha256": fmt.Sprintf("%x", sha256.Sum256(payload)),
			}}}})
		case "/" + filename:
			downloads.Add(1)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	a.downloadURL = server.URL + "/"
	fakeInstall(t, root, "1.27.0")
	fakeInstall(t, root, "1.27.1")
	fakeInstall(t, root, "1.27.2")
	broken := fakeInstall(t, root, "1.27.4")
	if err := os.Remove(filepath.Join(broken, "VERSION")); err != nil {
		t.Fatal(err)
	}
	fakeInstall(t, root, "1.27.6rc1")
	fakeInstall(t, root, "1.28rc1")
	fakeInstall(t, root, "1.28.0")
	fakeInstall(t, root, "1.28.2")
	fakeInstall(t, root, "1.29.0")
	for _, tt := range []struct{ directive, want string }{
		{"1.27.0", "1.27.2"},
		{"1.27.1", "1.27.2"},
		{"1.27.3", "1.28.2"},
		{"1.28rc1", "1.28.2"},
	} {
		projectGoMod(t, project, "module example.com/app\n\ngo "+tt.directive+"\n")
		out.Reset()
		if err := runTestCLI(t, a, "install"); err != nil {
			t.Fatal(err)
		}
		if catalogRequests.Load() != 0 || downloads.Load() != 0 || !strings.Contains(out.String(), tt.want) {
			t.Fatalf("project should reuse %s offline: %q; catalog requests %d, downloads %d", tt.want, out, catalogRequests.Load(), downloads.Load())
		}
	}
	projectConfig(t, subdir, "invalid: config\n")
	if err := runTestCLI(t, a, "install", "1.27"); err != nil {
		t.Fatal(err)
	}
	if catalogRequests.Load() != 1 || downloads.Load() != 1 {
		t.Fatalf("explicit selector should refresh and install %s: catalog requests %d, downloads %d", latest, catalogRequests.Load(), downloads.Load())
	}
	if err := runTestCLI(t, a, "install"); err == nil || !strings.Contains(err.Error(), filepath.Join(subdir, ".govm.yaml")) {
		t.Fatalf("expected nearest invalid configuration error, got %v", err)
	}
}

func TestProjectInstallRefreshesIfNoUsableLocalMatch(t *testing.T) {
	a, root, _ := setupApplication(t)
	project := t.TempDir()
	t.Chdir(project)
	fakeInstall(t, root, "1.27.0")
	fakeInstall(t, root, "1.28rc1")
	broken := fakeInstall(t, root, "1.28.1")
	if err := os.Remove(filepath.Join(broken, "VERSION")); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	a.downloadURL = server.URL + "/"
	projectGoMod(t, project, "module example.com/app\n\ngo 1.28.0\n")
	for _, cfg := range []string{"go: go1.28\n", "go: go1.27.3\n", "go: go.mod\n"} {
		projectConfig(t, project, cfg)
		if err := runTestCLI(t, a, "install"); err == nil || !strings.Contains(err.Error(), "503") {
			t.Errorf("configuration %q without matching local version: expected catalogue error, got %v", cfg, err)
		}
	}
}

func TestProjectInstallDownloadsCompatibleVersion(t *testing.T) {
	a, root, _ := setupApplication(t)
	project := t.TempDir()
	t.Chdir(project)
	projectConfig(t, project, "go: go.mod\n")
	projectGoMod(t, project, "module example.com/app\n\ngo 1.27.2\n")
	fakeInstall(t, root, "1.27.1")
	const want = "1.27.4"
	payload := testGoZip(t, want)
	catalog := []struct{ Files []map[string]string }{{}}
	for _, v := range []string{"1.28.3", "1.27.1", "1.27.2", want, "1.26.9"} {
		catalog[0].Files = append(catalog[0].Files, map[string]string{
			"filename": "go" + v + ".zip", "version": "go" + v, "kind": "archive",
			"os": runtime.GOOS, "arch": runtime.GOARCH, "sha256": fmt.Sprintf("%x", sha256.Sum256(payload)),
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_ = json.NewEncoder(w).Encode(catalog)
		case "/go" + want + ".zip":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	a.downloadURL = server.URL + "/"
	if err := runTestCLI(t, a, "install"); err != nil {
		t.Fatal(err)
	}
	selected, err := a.currentToolchain()
	if err != nil || selected.Version != want {
		t.Fatalf("current version = %q, %v, want %s", selected.Version, err, want)
	}
}

func TestCurrentProjectSelectionAndMissingVersion(t *testing.T) {
	a, root, out := setupApplication(t)
	exact := fakeInstall(t, root, "1.27.0")
	latestPatch := fakeInstall(t, root, "1.27.3")
	fakeInstall(t, root, "1.27.4rc1")
	project := t.TempDir()
	subdir := filepath.Join(project, "nested")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(subdir)
	projectConfig(t, project, "go: go.mod\n")
	projectGoMod(t, project, "module example.com/app\n\ngo 1.27.1\n")
	projectConfig(t, subdir, "go: go1.27.0\n")
	for _, tt := range []struct{ dir, version, executableRoot, source, sourceFile string }{
		{subdir, "1.27.0", exact, "project", ".govm.yaml"},
		{project, "1.27.3", latestPatch, "go.mod", "go.mod"},
	} {
		t.Chdir(tt.dir)
		out.Reset()
		if err := runTestCLI(t, a, "current", "--json"); err != nil {
			t.Fatal(err)
		}
		var got toolchainSelection
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := toolchainSelection{
			Version:    tt.version,
			Executable: filepath.Join(tt.executableRoot, "bin", toolchain.GoExecutable()),
			Source:     tt.source,
			SourcePath: filepath.Join(tt.dir, tt.sourceFile),
		}
		if got != want {
			t.Errorf("current in %s = %+v, want %+v", tt.dir, got, want)
		}
	}
	projectConfig(t, project, "go: go1.27.1\n")
	out.Reset()
	if err := runTestCLI(t, a, "current", "--json"); err == nil || !strings.Contains(err.Error(), "govm install") || out.Len() != 0 {
		t.Fatalf("missing toolchain: got stdout %q and error %v, want only an install hint", out, err)
	}
}

func TestShimSelectsToolchainFromChdirFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture is a Unix shell script")
	}
	a, root, out := setupApplication(t)
	workspace := t.TempDir()
	origin, target := filepath.Join(workspace, "origin"), filepath.Join(workspace, "target")
	nested := filepath.Join(target, "nested")
	for _, dir := range []string{origin, nested} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(origin)
	if err := os.WriteFile("origin-marker", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	projectConfig(t, origin, "go: go1.27.1\n")
	projectConfig(t, target, "go: go1.27.3\n")
	goRoot := fakeInstall(t, root, "1.27.3")
	const script = "#!/bin/sh\n[ -f origin-marker ] || exit 42\nprintf '%s\\n' 'selected 1.27.3' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(goRoot, "bin", toolchain.GoExecutable()), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "target", "nested")
	for _, args := range [][]string{{"-C", dir, "version"}, {"version", "-C=" + dir}, {"work", "sync", "--C", dir}} {
		out.Reset()
		if err := a.runShim(t.Context(), args); err != nil {
			t.Fatalf("go %v: %v", args, err)
		}
		if want := "selected 1.27.3\n" + strings.Join(args, "\n") + "\n"; out.String() != want {
			t.Errorf("go %v: output %q, want %q", args, out, want)
		}
	}
}

func TestShimChdirFlagPositionAndErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if dir, err := shimProjectDir([]string{"run", "main.go", "-C", file}); dir != "." || err != nil {
		t.Fatalf("a program argument changed the project directory: %q, %v", dir, err)
	}
	for _, args := range [][]string{{"-C"}, {"version", "-C="}, {"-C", file}, {"-C", filepath.Join(t.TempDir(), "missing")}} {
		if dir, err := shimProjectDir(args); err == nil {
			t.Errorf("go %v: got directory %q, want an error", args, dir)
		}
	}
}

func TestInstallShimCanRefresh(t *testing.T) {
	dir := t.TempDir()
	shim := filepath.Join(dir, toolchain.GoExecutable())
	for _, want := range []string{"first govm binary", "updated govm binary"} {
		source := filepath.Join(t.TempDir(), "govm")
		if err := os.WriteFile(source, []byte(want), 0o755); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := installShim(source, shim); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := os.ReadFile(shim); string(got) != want || err != nil {
			t.Fatalf("installed shim = %q, %v, want %q", got, err, want)
		}
	}
}
