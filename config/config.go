package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/serious-snow/govm/internal/localfile"
)

type Config struct {
	CachePath   string `yaml:"cachePath"`
	InstallPath string `yaml:"installPath"`
	path        string
}

func (c Config) Sync() error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return localfile.Write(c.path, data)
}

func InitConfig(processDir, configPath string) (Config, error) {
	cfg, err := ReadConfig(processDir, configPath)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, cfg.Sync()
	}
	return cfg, err
}

// ReadConfig returns defaults and os.ErrNotExist when the file is missing.
func ReadConfig(processDir, configPath string) (Config, error) {
	defaults := Config{
		CachePath:   filepath.Join(processDir, ".cache"),
		InstallPath: filepath.Join(processDir, ".install"),
		path:        configPath,
	}
	data, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, err
	}
	if err != nil {
		return Config{}, err
	}
	cfg := defaults
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", configPath, err)
	}
	if cfg.CachePath == "" {
		cfg.CachePath = defaults.CachePath
	}
	if cfg.InstallPath == "" {
		cfg.InstallPath = defaults.InstallPath
	}
	return cfg, nil
}
