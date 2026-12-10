package cmd

import (
	"archive/zip"
	"bytes"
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

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/internal/toolchain"
	"github.com/serious-snow/govm/pkg/version"
)

func TestInstallVersionSelectors(t *testing.T) {
	for _, tt := range []struct {
		selector, want string
		floating       bool
	}{
		{"1.26", "1.26.12", true},
		{"latest", "1.27.5", true},
		{"go1.26.2", "1.26.2", false},
		{"1.28rc1", "1.28rc1", false},
		{"1.20", "1.20.1", true},
	} {
		t.Run(tt.selector, func(t *testing.T) {
			a, root, _ := setupApplication(t)
			fakeInstall(t, root, "1.26.1")
			if err := a.load(); err != nil {
				t.Fatal(err)
			}
			if err := a.store.SaveCatalog(state.Catalog{Go: []*state.GoRelease{{Version: *version.New("1.26.1")}}}); err != nil {
				t.Fatal(err)
			}
			payload := testGoZip(t, tt.want)
			sum := fmt.Sprintf("%x", sha256.Sum256(payload))
			var files []map[string]string
			for _, v := range []string{"1.26.2", "1.28rc1", "1.27.5", "1.26.12", "1.26.13beta1", "1.20", "1.20.1"} {
				files = append(files, map[string]string{
					"filename": "go" + v + ".zip", "version": "go" + v,
					"os": runtime.GOOS, "arch": runtime.GOARCH, "kind": "archive", "sha256": sum,
				})
			}
			var requests, downloads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/" && r.URL.Query().Get("include") == "all":
					requests.Add(1)
					_ = json.NewEncoder(w).Encode([]map[string]any{{"files": files}})
				case r.URL.Path == "/go"+tt.want+".zip":
					downloads.Add(1)
					_, _ = w.Write(payload)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			a.downloadURL = server.URL + "/"
			if err := runTestCLI(t, a, "install", tt.selector); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(root, ".install", tt.want, "go", "bin", toolchain.GoExecutable())
			if contents, err := os.ReadFile(binary); err != nil || string(contents) != "fixture" {
				t.Fatalf("missing or incorrect installed %s: %q, %v", tt.want, contents, err)
			}
			if err := runTestCLI(t, a, "install", tt.selector); err != nil {
				t.Fatalf("installing twice: %v", err)
			}
			wantRequests := int32(1)
			if tt.floating {
				wantRequests++
			}
			if requests.Load() != wantRequests || downloads.Load() != 1 {
				t.Fatalf("installing twice fetched %d catalogues and %d archives", requests.Load(), downloads.Load())
			}
		})
	}
}

func TestFloatingInstallFailsWhenCatalogCannotRefresh(t *testing.T) {
	a, root, _ := setupApplication(t)
	fakeInstall(t, root, "1.26.1")
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveCatalog(state.Catalog{Go: []*state.GoRelease{{Version: *version.New("1.26.1")}}}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	a.downloadURL = server.URL + "/"
	for _, selector := range []string{"1.26", "latest"} {
		if err := runTestCLI(t, a, "install", selector); err == nil || !strings.Contains(err.Error(), "503") {
			t.Errorf("install %s: expected catalogue error, got %v", selector, err)
		}
	}
}

func testGoZip(t *testing.T, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	header := &zip.FileHeader{Name: "go/bin/" + toolchain.GoExecutable()}
	header.SetMode(0o755)
	entry, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprint(entry, "fixture"); err != nil {
		t.Fatal(err)
	}
	entry, err = zw.Create("go/VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(entry, "go"+version); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
