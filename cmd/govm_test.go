package cmd

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-github/v66/github"
)

func TestArchiveChecksumRequiresExactAssetAndValidSHA256(t *testing.T) {
	const name = "govm_linux_amd64.tar.gz"
	sum := strings.Repeat("a1", 32)
	manifest := sum + "  " + name + ".extra\n" + strings.ToUpper(sum) + "  " + name + "\n"
	if got, err := archiveChecksum(strings.NewReader(manifest), name); err != nil || got != sum {
		t.Fatalf("checksum: %q, %v", got, err)
	}
	for _, invalid := range []string{"", "bad  " + name, sum + "  " + name + ".extra"} {
		if _, err := archiveChecksum(strings.NewReader(invalid), name); err == nil {
			t.Fatalf("accepted invalid manifest %q", invalid)
		}
	}
}

func TestGovmUpgradeReportsSuccessOnlyAfterPublishing(t *testing.T) {
	const old, latest = "v1.2.3", "v1.2.4"
	assetName, payload := testGovmArchive(t)
	sum := fmt.Sprintf("%x", sha256.Sum256(payload))
	for _, tt := range []struct {
		name, from, wantError, wantExecutable string
		dryRun, badChecksum, badShim, success bool
	}{
		{name: "success", from: old, wantExecutable: "new govm", success: true},
		{name: "preview", from: old, wantExecutable: "old govm", dryRun: true},
		{name: "already latest", from: latest, wantExecutable: "old govm"},
		{name: "checksum mismatch", from: old, wantExecutable: "old govm", badChecksum: true, wantError: "SHA-256 mismatch"},
		{name: "shim update failed", from: old, wantExecutable: "new govm", badShim: true, wantError: "Go 代理更新失败"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.badShim && runtime.GOOS != "windows" {
				t.Skip("only Windows refreshes a separate Go shim binary")
			}
			a, _, out := setupApplication(t)
			if err := a.openStore(tt.dryRun); err != nil {
				t.Fatal(err)
			}
			if tt.badShim {
				if err := os.MkdirAll(a.shimPath(), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			executable := filepath.Join(t.TempDir(), "installed-govm")
			if err := os.WriteFile(executable, []byte("old govm"), 0o755); err != nil {
				t.Fatal(err)
			}
			checksum := sum
			if tt.badChecksum {
				checksum = strings.Repeat("0", 64)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/serious-snow/govm/releases/latest":
					base := "http://" + r.Host
					_ = json.NewEncoder(w).Encode(github.RepositoryRelease{
						TagName: new(latest),
						Body:    new("## 用户可见变更\n- 工作区支持"),
						Assets: []*github.ReleaseAsset{
							{Name: &assetName, BrowserDownloadURL: new(base + "/archive")},
							{Name: new("checksums.txt"), BrowserDownloadURL: new(base + "/checksums")},
						},
					})
				case "/checksums", "/archive":
					if tt.dryRun || tt.from == latest {
						t.Errorf("upgrade with no changes requested %s", r.URL.Path)
					}
					if r.URL.Path == "/checksums" {
						_, _ = fmt.Fprintln(w, checksum, assetName)
					} else {
						_, _ = w.Write(payload)
					}
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			a.gitClient = github.NewClient(server.Client())
			baseURL, err := url.Parse(server.URL + "/")
			if err != nil {
				t.Fatal(err)
			}
			a.gitClient.BaseURL = baseURL

			err = a.upgradeGOVM(t.Context(), tt.from, tt.dryRun, func() (string, error) { return executable, nil })
			if tt.wantError == "" && err != nil || tt.wantError != "" && (err == nil || !strings.Contains(err.Error(), tt.wantError)) {
				t.Fatalf("upgrade error = %v, want %q", err, tt.wantError)
			}
			data, err := os.ReadFile(executable)
			if err != nil || string(data) != tt.wantExecutable {
				t.Fatalf("installed executable = %q, %v, want %q", data, err, tt.wantExecutable)
			}
			if got := out.String(); strings.Contains(got, "govm 升级成功："+old+" -> "+latest) != tt.success || strings.Contains(got, "完整发布说明") {
				t.Fatalf("unexpected non-interactive output: %q", got)
			}
		})
	}
}

func TestGovmReleaseNotesPreferCuratedHighlights(t *testing.T) {
	a, _, out := setupApplication(t)
	a.printGovmReleaseNotes(&github.RepositoryRelease{
		TagName: new("v1.2.4"),
		Body:    new("## Commits\r\n- not a highlight\r\n## 用户可见变更\r\n\r\n- 工作区支持\r\n- unsafe\x1b[2J\r\n- 升级摘要\r\n- 改进诊断\r\n- fourth\r\n"),
	})
	const link = "完整发布说明：https://github.com/serious-snow/govm/releases/tag/v1.2.4\n"
	if want := "本版变化：\n  - 工作区支持\n  - 升级摘要\n  - 改进诊断\n" + link; out.String() != want {
		t.Fatalf("release notes = %q, want %q", out, want)
	}
	out.Reset()
	a.printGovmReleaseNotes(&github.RepositoryRelease{
		TagName: new("v1.2.4"),
		Body:    new("## 用户可见变更\n### 其他变更\n- 不显示\n"),
	})
	if out.String() != link {
		t.Fatalf("empty release notes = %q, want %q", out, link)
	}
}

func testGovmArchive(t *testing.T) (string, []byte) {
	t.Helper()
	name := "govm_" + runtime.GOOS + "_" + runtime.GOARCH
	const body = "new govm"
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		entry, err := zw.Create("govm.exe")
		if err != nil {
			t.Fatal(err)
		}
		_, err = fmt.Fprint(entry, body)
		if err := errors.Join(err, zw.Close()); err != nil {
			t.Fatal(err)
		}
		return name + ".zip", buf.Bytes()
	}
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{Name: "govm", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	_, err := fmt.Fprint(tw, body)
	if err := errors.Join(err, tw.Close(), gw.Close()); err != nil {
		t.Fatal(err)
	}
	return name + ".tar.gz", buf.Bytes()
}
