// Package localfile provides safe replacement of small local state files.
package localfile

import (
	"os"
	"path/filepath"
)

// Write replaces name with a complete file using a temporary file in the same directory.
func Write(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".govm-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
