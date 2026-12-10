package toolchain

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/internal/toolinfo"
	"github.com/serious-snow/govm/pkg/utils"
	"github.com/serious-snow/govm/pkg/utils/httpc"
	"github.com/serious-snow/govm/pkg/utils/path"
)

const DownloadURL = "https://go.dev/dl/"

func ArchiveName(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return "go" + version + "." + goos + "-" + goarch + ext
}

func Install(ctx context.Context, store *state.Store, baseURL string, release state.GoRelease, skipChecksum bool) error {
	v := release.Version.String()
	if !release.Version.Valid() || !filepath.IsLocal(v) || v != filepath.Base(v) {
		return fmt.Errorf("invalid Go version %q", v)
	}
	name := release.Filename
	if !filepath.IsLocal(name) || name != filepath.Base(name) || strings.ContainsAny(name, "/\\") {
		return fmt.Errorf("invalid download filename %q", name)
	}
	checksum := strings.ToLower(release.Sha256)
	if skipChecksum {
		checksum = ""
	} else if len(checksum) != 64 {
		return fmt.Errorf("missing or invalid SHA-256 for Go %s", v)
	}
	archive := filepath.Join(store.CachePath, name)
	if !path.FileIsExisted(archive) || (checksum != "" && !utils.CheckSha256(archive, checksum)) {
		if err := httpc.Download(ctx, baseURL+url.PathEscape(name), archive, checksum); err != nil {
			return fmt.Errorf("download Go %s: %w", v, err)
		}
	}
	return installArchive(ctx, store.InstallPath, v, archive)
}

func installArchive(ctx context.Context, installPath, version, archive string) error {
	stage, err := os.MkdirTemp(installPath, ".install-*")
	if err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	extracted := filepath.Join(stage, "new")
	if err := path.Decompress(archive, extracted); err != nil {
		return fmt.Errorf("extract Go %s: %w", version, err)
	}
	if err := toolinfo.Check(filepath.Join(extracted, "go"), version); err != nil {
		return fmt.Errorf("invalid Go archive: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target := filepath.Join(installPath, version)
	backup := filepath.Join(stage, "previous")
	err = os.Rename(target, backup)
	hadPrevious := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(extracted, target); err != nil {
		if hadPrevious {
			if restoreErr := os.Rename(backup, target); restoreErr != nil {
				keepStage = true
				return errors.Join(err, fmt.Errorf("restore previous install from %s: %w", backup, restoreErr))
			}
		}
		return err
	}
	return nil
}
