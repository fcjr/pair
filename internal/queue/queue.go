package queue

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fcjr/pair/internal/config"
)

type Queue struct {
	sessionID   string
	pendingPath string
	lockPath    string
}

func New(sessionID string) *Queue {
	return &Queue{
		sessionID:   sessionID,
		pendingPath: config.PendingChangesPath(sessionID),
		lockPath:    config.LockPath(sessionID),
	}
}

func (q *Queue) EnsureDir() error {
	dir := filepath.Dir(q.pendingPath)
	return os.MkdirAll(dir, 0755)
}

func (q *Queue) Append(diff string) error {
	if diff == "" {
		return nil
	}

	if err := q.EnsureDir(); err != nil {
		return err
	}

	lockFile, err := acquireLock(q.lockPath)
	if err != nil {
		return err
	}
	defer releaseLock(lockFile)

	// Read existing content
	existing, _ := os.ReadFile(q.pendingPath)

	// Append new diff
	content := string(existing)
	if content != "" && !endsWithNewline(content) {
		content += "\n"
	}
	content += diff

	// Write atomically using temp file
	tmpPath := q.pendingPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tmpPath, q.pendingPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

func (q *Queue) Read() (string, error) {
	if err := q.EnsureDir(); err != nil {
		return "", err
	}

	lockFile, err := acquireLock(q.lockPath)
	if err != nil {
		return "", err
	}
	defer releaseLock(lockFile)

	content, err := os.ReadFile(q.pendingPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}

	return string(content), nil
}

func (q *Queue) Clear() error {
	if err := q.EnsureDir(); err != nil {
		return err
	}

	lockFile, err := acquireLock(q.lockPath)
	if err != nil {
		return err
	}
	defer releaseLock(lockFile)

	err = os.Remove(q.pendingPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

func (q *Queue) ReadAndClear() (string, error) {
	if err := q.EnsureDir(); err != nil {
		return "", err
	}

	lockFile, err := acquireLock(q.lockPath)
	if err != nil {
		return "", err
	}
	defer releaseLock(lockFile)

	content, err := os.ReadFile(q.pendingPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}

	// Clear the file
	err = os.Remove(q.pendingPath)
	if err != nil && !os.IsNotExist(err) {
		return string(content), err
	}

	return string(content), nil
}

func (q *Queue) Cleanup() error {
	dir := config.TempDir(q.sessionID)
	return os.RemoveAll(dir)
}

func endsWithNewline(s string) bool {
	return len(s) > 0 && s[len(s)-1] == '\n'
}

func FormatOutput(diffs string) string {
	if diffs == "" {
		return ""
	}

	return fmt.Sprintf(`=== External File Changes Detected ===

%s
=== End of External Changes ===
`, diffs)
}
