package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/pkg/version"
)

func TestListInstalledJSONOffline(t *testing.T) {
	a, root, out := setupApplication(t)
	if err := runTestCLI(t, a, "list", "--installed", "--json"); err != nil || out.String() != "[]\n" {
		t.Fatalf("empty list = %q, %v", out, err)
	}
	out.Reset()
	fakeInstall(t, root, "1.26.12")
	broken := fakeInstall(t, root, "1.26.2")
	if err := os.WriteFile(filepath.Join(broken, "VERSION"), []byte("go1.26.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache", "version.json"), []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache", "hold.json"), []byte(`["1.26.12"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "list", "--installed", "--json"); err != nil {
		t.Fatal(err)
	}
	var rows []versionRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Version != "1.26.12" || !rows[0].Installed || !rows[0].Held || rows[0].Status != "installed" ||
		rows[1].Version != "1.26.2" || rows[1].Installed || rows[1].Status != "broken" || !strings.Contains(rows[1].Problem, "VERSION") {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if stderr := a.stderr.(interface{ String() string }).String(); stderr != "" {
		t.Fatalf("offline list should not read malformed catalogue: %q", stderr)
	}
}

func TestListJSONKeepsRefreshMessagesOffStdout(t *testing.T) {
	a, _, out := setupApplication(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"files": []map[string]string{{
			"filename": "go1.26.12.zip", "version": "go1.26.12", "os": runtime.GOOS, "arch": runtime.GOARCH, "kind": "archive",
		}}}})
	}))
	defer server.Close()
	a.downloadURL = server.URL + "/"
	if err := runTestCLI(t, a, "list", "--json"); err != nil {
		t.Fatal(err)
	}
	var rows []versionRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].Status != "available" {
		t.Fatalf("list = %q, %v", out, err)
	}
}

func TestListUpgradeableJSON(t *testing.T) {
	a, root, out := setupApplication(t)
	fakeInstall(t, root, "1.26.2")
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveCatalog(state.Catalog{Go: []*state.GoRelease{{Version: *version.New("1.26.12")}}}); err != nil {
		t.Fatal(err)
	}
	if err := runTestCLI(t, a, "list", "--upgradeable", "--json"); err != nil {
		t.Fatal(err)
	}
	var rows []versionRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].Version != "1.26.2" || rows[0].UpgradeTo != "1.26.12" {
		t.Fatalf("list = %q, %v", out, err)
	}
}
