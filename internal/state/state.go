package state

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fcjr/pair/internal/config"
)

// FileState represents the state of a file after being written by the MCP server
type FileState struct {
	Path      string `json:"path"`
	Hash      string `json:"hash"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"`
}

// StateManager manages shared state between MCP server and watcher
type StateManager struct {
	sessionID string
	stateDir  string
}

// New creates a new StateManager for the given session
func New(sessionID string) *StateManager {
	return &StateManager{
		sessionID: sessionID,
		stateDir:  StateDirPath(sessionID),
	}
}

// StateDirPath returns the state directory path for a session
func StateDirPath(sessionID string) string {
	return filepath.Join(config.TempDir(sessionID), "state")
}

// EnsureDir creates the state directory if it doesn't exist
func (sm *StateManager) EnsureDir() error {
	return os.MkdirAll(sm.stateDir, 0755)
}

// stateFilePath returns the path to a state file for a given file path
func (sm *StateManager) stateFilePath(filePath string) string {
	// Hash the file path to create a unique filename
	hash := sha256.Sum256([]byte(filePath))
	return filepath.Join(sm.stateDir, fmt.Sprintf("%x.json", hash[:8]))
}

// hashContent computes a SHA256 hash of content (first 8 bytes as hex)
func hashContent(content []byte) string {
	hash := sha256.Sum256(content)
	return fmt.Sprintf("%x", hash[:8])
}

// Save saves file state after a write operation
func (sm *StateManager) Save(filePath string, content []byte) error {
	if err := sm.EnsureDir(); err != nil {
		return fmt.Errorf("failed to ensure state directory: %w", err)
	}

	stateFile := sm.stateFilePath(filePath)

	// Acquire lock
	lockFile, err := acquireLock(stateFile + ".lock")
	if err != nil {
		return fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer releaseLock(lockFile)

	state := FileState{
		Path:      filePath,
		Hash:      hashContent(content),
		Content:   string(content),
		Timestamp: time.Now().UnixNano(),
	}

	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	// Write atomically using temp file + rename
	tmpFile := stateFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return fmt.Errorf("failed to write temp state file: %w", err)
	}

	if err := os.Rename(tmpFile, stateFile); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("failed to rename state file: %w", err)
	}

	return nil
}

// Load loads file state for a given path
func (sm *StateManager) Load(filePath string) (*FileState, error) {
	stateFile := sm.stateFilePath(filePath)

	// Acquire lock
	lockFile, err := acquireLock(stateFile + ".lock")
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer releaseLock(lockFile)

	data, err := os.ReadFile(stateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	var state FileState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to unmarshal state: %w", err)
	}

	return &state, nil
}

// Delete removes the state file for a given path
func (sm *StateManager) Delete(filePath string) error {
	stateFile := sm.stateFilePath(filePath)

	// Acquire lock
	lockFile, err := acquireLock(stateFile + ".lock")
	if err != nil {
		return fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer releaseLock(lockFile)

	if err := os.Remove(stateFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove state file: %w", err)
	}

	return nil
}

// ListAll returns all file states in the state directory
func (sm *StateManager) ListAll() ([]*FileState, error) {
	entries, err := os.ReadDir(sm.stateDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read state directory: %w", err)
	}

	var states []*FileState
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		stateFile := filepath.Join(sm.stateDir, entry.Name())

		// Acquire lock for reading
		lockFile, err := acquireLock(stateFile + ".lock")
		if err != nil {
			continue // Skip if can't lock
		}

		data, err := os.ReadFile(stateFile)
		releaseLock(lockFile)

		if err != nil {
			continue
		}

		var state FileState
		if err := json.Unmarshal(data, &state); err != nil {
			continue
		}

		states = append(states, &state)
	}

	return states, nil
}

// Cleanup removes all state files and the state directory
func (sm *StateManager) Cleanup() error {
	return os.RemoveAll(sm.stateDir)
}
