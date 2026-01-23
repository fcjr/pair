package config

import (
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// EventChannelBuffer is the size of the watcher event channel
	EventChannelBuffer = 100

	// LockTimeout is how long to wait for file locks
	LockTimeout = 5 * time.Second

	// LockRetryInterval is how often to retry acquiring a lock
	LockRetryInterval = 10 * time.Millisecond

	// BinaryDetectionBytes is bytes to read for binary file detection
	BinaryDetectionBytes = 512

	// MaxLCSLines is the maximum number of lines for LCS diff computation
	// Files larger than this will use a simpler diff format
	MaxLCSLines = 1000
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

func ConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pair", "config.yaml"), nil
}

func Load() (*Config, error) {
	cfg := DefaultConfig()

	configPath, err := ConfigPath()
	if err != nil {
		// Can't determine home directory, use defaults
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
