//go:build windows

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func (a *application) setEnv(dir string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	oldPath, valueType, err := key.GetStringValue("PATH")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	paths := []string{dir}
	for _, item := range filepath.SplitList(oldPath) {
		if item != "" && !pathEqual(item, dir) {
			paths = append(paths, item)
		}
	}
	newPath := strings.Join(paths, string(os.PathListSeparator))
	if newPath == oldPath {
		return nil
	}
	if valueType == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("PATH", newPath)
	} else {
		err = key.SetStringValue("PATH", newPath)
	}
	if err != nil {
		return err
	}
	a.printInfo("已更新用户 PATH；如果新终端未生效，请注销后重新登录")
	return nil
}

func replaceExecutable(next, current string) error {
	if _, err := os.Lstat(current); errors.Is(err, os.ErrNotExist) {
		return os.Rename(next, current)
	} else if err != nil {
		return err
	}
	backup := current + ".old"
	if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A running Windows executable can be renamed but cannot be overwritten.
	if err := os.Rename(current, backup); err != nil {
		return err
	}
	if err := os.Rename(next, current); err != nil {
		if restoreErr := os.Rename(backup, current); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore executable from %s: %w", backup, restoreErr))
		}
		return err
	}
	return nil
}

func installShim(source, shim string) error {
	if info, err := os.Lstat(shim); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("shim path %s is not a regular file", shim)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return publishExecutable(source, shim)
}

func updateShim(source, shim string) error {
	if _, err := os.Lstat(shim); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return installShim(source, shim)
}
