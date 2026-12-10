package path

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func FileIsExisted(filename string) bool {
	_, err := os.Stat(filename)
	return err == nil
}

func PathIsExisted(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func Decompress(from, to string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if filepath.Ext(from) == ".zip" {
		return extractZip(from, root)
	}
	return extractTar(from, root)
}

func extractTar(from string, root *os.Root) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	archive := tar.NewReader(gz)
	for {
		h, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := extractEntry(root, h.Name, h.FileInfo().Mode(), archive); err != nil {
			return err
		}
	}
}

func extractZip(from string, root *os.Root) error {
	archive, err := zip.OpenReader(from)
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	for _, file := range archive.File {
		if err := extractZipEntry(root, file); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(root *os.Root, file *zip.File) error {
	mode := file.Mode()
	if mode.IsDir() {
		return extractEntry(root, file.Name, mode, nil)
	}
	r, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	return extractEntry(root, file.Name, mode, r)
}

func extractEntry(root *os.Root, name string, mode os.FileMode, r io.Reader) error {
	entry := strings.TrimSuffix(name, "/")
	if entry == "." && mode.IsDir() {
		return nil
	}
	rel, err := filepath.Localize(strings.TrimPrefix(entry, "./"))
	if err != nil {
		return fmt.Errorf("invalid archive path %q: %w", name, err)
	}
	if mode.IsDir() {
		return root.MkdirAll(rel, 0o755)
	}
	if !mode.IsRegular() {
		return fmt.Errorf("unsupported archive entry %q (%v)", name, mode)
	}
	if err := root.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, r)
	return errors.Join(copyErr, f.Close())
}
