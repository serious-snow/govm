package config

import (
	"errors"
	"fmt"
	goversion "go/version"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"

	"github.com/serious-snow/govm/pkg/version"
)

type Project struct {
	Path      string
	Version   string
	GoModPath string
}

const (
	projectFilename = ".govm.yaml"
	goModSelector   = "go.mod"
)

func projectVersionFromGoMod(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	mod, err := modfile.Parse(name, data, nil)
	if err != nil {
		return "", err
	}
	if mod.Go == nil {
		return "", fmt.Errorf("%s has no go directive", name)
	}
	if !goversion.IsValid("go" + mod.Go.Version) {
		return "", fmt.Errorf("%s: invalid go version %q", name, mod.Go.Version)
	}
	selected, err := parseProjectVersion(mod.Go.Version)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return selected, nil
}

// InitProject creates a project configuration in the working directory. An empty version follows go.mod.
func InitProject(rawVersion string) (string, error) {
	name, err := filepath.Abs(projectFilename)
	if err != nil {
		return "", err
	}
	selector := goModSelector
	if rawVersion == "" {
		if _, err := projectVersionFromGoMod(filepath.Join(filepath.Dir(name), goModSelector)); err != nil {
			return "", fmt.Errorf("pass an explicit version to govm init: %w", err)
		}
	} else {
		selected, err := parseProjectVersion(rawVersion)
		if err != nil {
			return "", err
		}
		selector = fmt.Sprintf("%q", "go"+selected)
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintf(file, "go: %s\n", selector)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(name))
	}
	return name, nil
}

// FindProject loads the closest project configuration to the working directory.
func FindProject() (Project, error) {
	return FindProjectFrom(".")
}

// FindProjectFrom loads the closest project configuration to dir.
func FindProjectFrom(dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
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
			project, err := readProject(name)
			if err != nil {
				return Project{}, fmt.Errorf("%s: %w", name, err)
			}
			return project, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Project{}, nil
		}
		dir = parent
	}
}

func readProject(name string) (Project, error) {
	info, err := os.Stat(name)
	if err != nil {
		return Project{}, err
	}
	if !info.Mode().IsRegular() {
		return Project{}, errors.New("project configuration must be a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = file.Close() }()
	var cfg struct {
		Go string `yaml:"go"`
	}
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Project{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Project{}, errors.New("expected a single YAML document")
	}
	project := Project{Path: name}
	if strings.TrimSpace(cfg.Go) == goModSelector {
		project.GoModPath = filepath.Join(filepath.Dir(name), goModSelector)
		project.Version, err = projectVersionFromGoMod(project.GoModPath)
	} else {
		project.Version, err = parseProjectVersion(cfg.Go)
	}
	return project, err
}

func parseProjectVersion(rawVersion string) (string, error) {
	selected := strings.TrimPrefix(strings.TrimSpace(rawVersion), "go")
	v := version.New(selected)
	if v.Major <= 0 || v.String() != selected || v.Minor < 0 || v.GetPatch() < 0 {
		return "", fmt.Errorf("invalid go version %q (expected e.g. go1.27 or go1.27.3)", rawVersion)
	}
	return selected, nil
}
