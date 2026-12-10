// Package state owns the on-disk layout and persisted metadata of govm.
package state

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serious-snow/govm/config"
	"github.com/serious-snow/govm/internal/localfile"
	"github.com/serious-snow/govm/internal/toolinfo"
	"github.com/serious-snow/govm/pkg/version"
)

type Catalog struct {
	Govm GovmRelease  `json:"govm"`
	Go   []*GoRelease `json:"go"`
}

type GoRelease struct {
	Filename string          `json:"filename"`
	Version  version.Version `json:"version"`
	Sha256   string          `json:"sha256"`
	Size     int             `json:"size"`
}

type GovmRelease struct {
	Version string `json:"version"`
	Size    int    `json:"size"`
}

type Store struct {
	Config      config.Config
	CachePath   string
	InstallPath string
	LinkPath    string
	BinPath     string
	root        string
	legacyCache []string
}

func Open(root, cacheOverride, installOverride string) (*Store, error) {
	return open(root, cacheOverride, installOverride, true)
}

// OpenReadOnly resolves local paths without initializing files or directories.
func OpenReadOnly(root, cacheOverride, installOverride string) (*Store, error) {
	return open(root, cacheOverride, installOverride, false)
}

func open(root, cacheOverride, installOverride string, initialize bool) (*Store, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	configPath := filepath.Join(root, "conf.yaml")
	readConfig := config.ReadConfig
	if initialize {
		if err := os.MkdirAll(root, 0o755); err != nil {
			return nil, err
		}
		readConfig = config.InitConfig
	}
	cfg, err := readConfig(root, configPath)
	if err != nil && (initialize || !errors.Is(err, os.ErrNotExist)) {
		return nil, err
	}
	cachePath, err := filepath.Abs(cmp.Or(cacheOverride, cfg.CachePath))
	if err != nil {
		return nil, err
	}
	installPath, err := filepath.Abs(cmp.Or(installOverride, cfg.InstallPath))
	if err != nil {
		return nil, err
	}
	if initialize {
		for _, dir := range []string{cachePath, installPath} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
	}
	configuredCache, err := filepath.Abs(cfg.CachePath)
	if err != nil {
		return nil, err
	}
	return &Store{
		Config: cfg, CachePath: cachePath, InstallPath: installPath, LinkPath: filepath.Join(root, "go"),
		root: root, BinPath: filepath.Join(root, "bin"),
		legacyCache: []string{cachePath, configuredCache, filepath.Join(root, ".cache")},
	}, nil
}

func (s *Store) Catalog() (Catalog, error) {
	name := filepath.Join(s.CachePath, "version.json")
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return Catalog{}, nil
	}
	if err != nil {
		return Catalog{}, err
	}
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		// Older releases stored just the array of Go releases.
		var releases []*GoRelease
		if legacyErr := json.Unmarshal(data, &releases); legacyErr != nil {
			return Catalog{}, fmt.Errorf("parse %s: %w", name, err)
		}
		c = Catalog{Go: releases}
	}
	return c, nil
}

func (s *Store) SaveCatalog(c Catalog) error {
	return saveJSON(filepath.Join(s.CachePath, "version.json"), c)
}

type Installation struct {
	Version *version.Version
	Problem string
}

func versionDir(name string) *version.Version {
	v := version.New(name)
	if v.Major <= 0 || v.Minor < 0 || v.GetPatch() < 0 || v.String() != name {
		return nil
	}
	return v
}

func (s *Store) inspect(v *version.Version) Installation {
	installation := Installation{Version: v}
	if err := toolinfo.Check(filepath.Join(s.InstallPath, v.String(), "go"), v.String()); err != nil {
		installation.Problem = err.Error()
	}
	return installation
}

func (s *Store) Inspect(name string) (Installation, bool, error) {
	v := versionDir(name)
	if v == nil {
		return Installation{}, false, nil
	}
	info, err := os.Lstat(filepath.Join(s.InstallPath, name))
	if errors.Is(err, os.ErrNotExist) {
		return Installation{}, false, nil
	}
	if err != nil {
		return Installation{}, false, err
	}
	if !info.IsDir() {
		return Installation{}, false, nil
	}
	return s.inspect(v), true, nil
}

func (s *Store) Installed() ([]Installation, error) {
	entries, err := os.ReadDir(s.InstallPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var installed []Installation
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if v := versionDir(entry.Name()); v != nil {
			installed = append(installed, s.inspect(v))
		}
	}
	slices.SortFunc(installed, func(a, b Installation) int { return version.Compare(*b.Version, *a.Version) })
	return installed, nil
}

func (s *Store) Active() version.Version {
	target, err := os.Readlink(s.LinkPath)
	if err != nil {
		return version.Version{}
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(s.LinkPath), target)
	}
	if filepath.Base(target) == "go" {
		target = filepath.Dir(target)
	}
	rel, err := filepath.Rel(s.InstallPath, target)
	if err != nil || !filepath.IsLocal(rel) || rel != filepath.Base(rel) {
		return version.Version{}
	}
	return *version.New(strings.TrimPrefix(rel, "go"))
}

func saveJSON(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return localfile.Write(name, append(data, '\n'))
}
