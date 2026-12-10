package toolchain

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/pkg/version"
)

func TestInstallChecksChecksumAndPreservesExistingOnFailure(t *testing.T) {
	s, err := state.Open(t.TempDir(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	payload := tarball(t, "go/bin/"+GoExecutable(), "toolchain")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	const name = "go1.26.0.linux-amd64.tar.gz"
	root := filepath.Join(s.InstallPath, "1.26.0")
	binary := filepath.Join(root, "go", "bin", GoExecutable())
	ctx := t.Context()
	release := state.GoRelease{Filename: name, Version: *version.New("1.26.0"), Sha256: strings.Repeat("0", 64)}
	if err := Install(ctx, s, server.URL+"/", release, false); err == nil {
		t.Fatal("installed archive with mismatched checksum")
	}
	if _, err := os.Stat(filepath.Join(s.CachePath, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unverified download was cached: %v", err)
	}
	release.Sha256 = fmt.Sprintf("%x", sha256.Sum256(payload))
	if err := Install(ctx, s, server.URL+"/", release, false); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(binary); err != nil || string(got) != "toolchain" {
		t.Fatalf("installed binary: %q, %v", got, err)
	}
	// A verified but incomplete archive must not replace the installed version.
	bad := tarball(t, "go/README", "no binary")
	if err := os.WriteFile(filepath.Join(s.CachePath, name), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	release.Sha256 = fmt.Sprintf("%x", sha256.Sum256(bad))
	if err := Install(ctx, s, server.URL+"/", release, false); err == nil {
		t.Fatal("installed an archive without Go binary")
	}
	if got, err := os.ReadFile(binary); err != nil || string(got) != "toolchain" {
		t.Fatalf("existing binary changed: %q, %v", got, err)
	}
}

func tarball(t *testing.T, name, data string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	const versionFile = "go1.26.0\n"
	if err := tw.WriteHeader(&tar.Header{Name: "go/VERSION", Mode: 0o644, Size: int64(len(versionFile))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(versionFile)); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
