package state

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var archiveName = regexp.MustCompile(`^go[0-9][.0-9a-z-]*\.[a-z0-9]+-[a-z0-9]+\.(tar\.gz|zip)$`)

func (s *Store) cachedArchives() ([]os.DirEntry, error) {
	entries, err := os.ReadDir(s.CachePath)
	if err != nil {
		return nil, err
	}
	var archives []os.DirEntry
	for _, entry := range entries {
		if entry.Type().IsRegular() && archiveName.MatchString(entry.Name()) {
			archives = append(archives, entry)
		}
	}
	return archives, nil
}

func (s *Store) ClearArchives() error {
	archives, err := s.cachedArchives()
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range archives {
		if err := os.Remove(filepath.Join(s.CachePath, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Store) ArchiveSize() (int64, error) {
	archives, err := s.cachedArchives()
	if err != nil {
		return 0, err
	}
	var size int64
	for _, entry := range archives {
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		size += info.Size()
	}
	return size, nil
}
