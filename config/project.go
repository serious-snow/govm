package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"

	"github.com/serious-snow/govm/pkg/version"
)

type Project struct {
	Path    string
	Version string
}

const projectFilename = ".govm.yaml"

// ProjectVersionFromGoMod reads the Go version declared in the working directory's go.mod.
func ProjectVersionFromGoMod() (string, error) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return "", fmt.Errorf("pass an explicit version to govm init: %w", err)
	}
	mod, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return "", err
	}
	if mod.Go == nil {
		return "", errors.New("go.mod has no go directive; pass a version to govm init")
	}
	selected := mod.Go.Version
	if strings.Count(selected, ".") == 2 {
		selected = strings.TrimSuffix(selected, ".0")
	}
	return selected, nil
}

// InitProject creates a project configuration in the working directory.
func InitProject(rawVersion string) (string, error) {
	selected, err := parseProjectVersion(rawVersion)
	if err != nil {
		return "", err
	}
	name, err := filepath.Abs(projectFilename)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintf(file, "go: %q\n", "go"+selected)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(name))
	}
	return name, nil
}

// FindProject loads the closest project configuration to the working directory.
func FindProject() (Project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return Project{}, err
	}
	for {
		name := filepath.Join(dir, projectFilename)
		_, err := os.Lstat(name)
		if !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return Project{}, err
			}
			selected, err := readProjectVersion(name)
			if err != nil {
				return Project{}, fmt.Errorf("%s: %w", name, err)
			}
			return Project{Path: name, Version: selected}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Project{}, nil
		}
		dir = parent
	}
}

func readProjectVersion(name string) (string, error) {
	info, err := os.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("project configuration must be a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	var cfg struct {
		Go string `yaml:"go"`
	}
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return "", err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return "", errors.New("expected a single YAML document")
	}
	return parseProjectVersion(cfg.Go)
}

func parseProjectVersion(rawVersion string) (string, error) {
	selected := strings.TrimPrefix(strings.TrimSpace(rawVersion), "go")
	v := version.New(selected)
	if v.Major <= 0 || v.String() != selected || v.Minor < 0 || v.GetPatch() < 0 {
		return "", fmt.Errorf("invalid go version %q (expected e.g. go1.27 or go1.27.3)", rawVersion)
	}
	return selected, nil
}
