package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Ignore       []string `yaml:"ignore"`
	DebounceMS   int      `yaml:"debounce_ms"`
	MaxDiffLines int      `yaml:"max_diff_lines"`
}

var DefaultIgnorePatterns = []string{
	".git/",
	"node_modules/",
	"__pycache__/",
	".venv/",
	"venv/",
	"*.pyc",
	"*.pyo",
	".DS_Store",
	".pair/",
	"vendor/",
	"*.swp",
	"*.swo",
	"*~",
}

func DefaultConfig() *Config {
	return &Config{
		Ignore:       DefaultIgnorePatterns,
		DebounceMS:   100,
		MaxDiffLines: 500,
	}
}

func ConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".pair", "config.yaml")
}

func Load() (*Config, error) {
	cfg := DefaultConfig()

	configPath := ConfigPath()
	if configPath == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	var userConfig Config
	if err := yaml.Unmarshal(data, &userConfig); err != nil {
		return nil, err
	}

	// Merge user config with defaults
	if len(userConfig.Ignore) > 0 {
		cfg.Ignore = append(cfg.Ignore, userConfig.Ignore...)
	}
	if userConfig.DebounceMS > 0 {
		cfg.DebounceMS = userConfig.DebounceMS
	}
	if userConfig.MaxDiffLines > 0 {
		cfg.MaxDiffLines = userConfig.MaxDiffLines
	}

	return cfg, nil
}

func TempDir(sessionID string) string {
	return filepath.Join(os.TempDir(), "pair", sessionID)
}

func PendingChangesPath(sessionID string) string {
	return filepath.Join(TempDir(sessionID), "pending-changes.md")
}

func PIDPath(sessionID string) string {
	return filepath.Join(TempDir(sessionID), "watcher.pid")
}

func LockPath(sessionID string) string {
	return filepath.Join(TempDir(sessionID), "queue.lock")
}
