package cmd

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/go-github/v66/github"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/pkg/utils/httpc"
	"github.com/serious-snow/govm/pkg/utils/path"
	"github.com/serious-snow/govm/pkg/version"
)

func (a *application) latestGovm(ctx context.Context) (*github.RepositoryRelease, *github.ReleaseAsset, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	release, _, err := a.gitClient.Repositories.GetLatestRelease(ctx, "serious-snow", "govm")
	if err != nil {
		return nil, nil, err
	}
	suffix := ".tar.gz"
	if runtime.GOOS == "windows" {
		suffix = ".zip"
	}
	want := "govm_" + runtime.GOOS + "_" + runtime.GOARCH + suffix
	for _, asset := range release.Assets {
		if asset.GetName() == want {
			return release, asset, nil
		}
	}
	return nil, nil, fmt.Errorf("release asset %s not found", want)
}

func (a *application) checkGovmUpdate(ctx context.Context) {
	if Version == "dev" {
		return
	}
	release, asset, err := a.latestGovm(ctx)
	if err != nil {
		a.Errorf("govm 检查更新失败: %v\n", err)
		return
	}
	tag := release.GetTagName()
	a.remoteVersion.Govm = state.GovmRelease{Version: tag, Size: asset.GetSize()}
	if version.New(tag).Greater(*version.New(Version)) {
		a.Printf("govm 发现新版本：%s，升级命令：%s\n", tag, a.getCmdLine("upgrade", "govm"))
	}
}

func (a *application) upgradeGOVM(ctx context.Context, currentVersion string, dryRun bool, executable func() (string, error)) error {
	if currentVersion == "dev" {
		return errors.New("development builds cannot self-upgrade")
	}
	release, asset, err := a.latestGovm(ctx)
	if err != nil {
		return err
	}
	tag := release.GetTagName()
	if !version.New(tag).Greater(*version.New(currentVersion)) {
		a.Println("govm 已是最新版本")
		return nil
	}
	if dryRun {
		a.Printf("升级 govm %s -> %s (%s)\n", currentVersion, tag, asset.GetName())
		return nil
	}
	checksum, err := releaseChecksum(ctx, release, asset.GetName())
	if err != nil {
		return fmt.Errorf("verify govm release %s: %w", tag, err)
	}
	tempDir, err := os.MkdirTemp("", "govm-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tempDir) }()
	archive := filepath.Join(tempDir, asset.GetName())
	a.Printf("正在升级 govm %s --> %s\n", currentVersion, tag)
	if err := httpc.Download(ctx, asset.GetBrowserDownloadURL(), archive, checksum); err != nil {
		return err
	}
	if err := path.Decompress(archive, tempDir); err != nil {
		return err
	}
	bin := "govm"
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	current, err := executable()
	if err != nil {
		return err
	}
	current, err = filepath.EvalSymlinks(current)
	if err != nil {
		return err
	}
	source := filepath.Join(tempDir, bin)
	if err := publishExecutable(source, current); err != nil {
		return err
	}
	if err := updateShim(source, a.shimPath()); err != nil {
		return fmt.Errorf("govm 已升级，Go 代理更新失败，请运行 govm setup：%w", err)
	}
	a.Printf("govm 升级成功：%s -> %s\n", currentVersion, tag)
	if isTerminal(a.stdout) && a.getenv("CI") == "" {
		a.printGovmReleaseNotes(release)
	}
	return nil
}

func releaseChecksum(ctx context.Context, release *github.RepositoryRelease, name string) (string, error) {
	for _, asset := range release.Assets {
		if asset.GetName() != "checksums.txt" {
			continue
		}
		body, err := httpc.Open(ctx, asset.GetBrowserDownloadURL())
		if err != nil {
			return "", err
		}
		defer func() { _ = body.Close() }()
		return archiveChecksum(body, name)
	}
	return "", errors.New("release is missing checksums.txt")
}

func archiveChecksum(r io.Reader, name string) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, 1<<20))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		sum, err := hex.DecodeString(fields[0])
		if err != nil || len(sum) != sha256.Size {
			return "", fmt.Errorf("invalid SHA-256 for %s", name)
		}
		return hex.EncodeToString(sum), nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum for %s not found", name)
}

func publishExecutable(source, current string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	f, err := os.CreateTemp(filepath.Dir(current), ".govm-upgrade-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, copyErr := io.Copy(f, in)
	if err := errors.Join(copyErr, f.Chmod(0o755), f.Close()); err != nil {
		return err
	}
	return replaceExecutable(f.Name(), current)
}
