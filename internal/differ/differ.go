package differ

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fcjr/pair/internal/config"
	"github.com/fcjr/pair/internal/state"
)

type FileState struct {
	Hash    string
	Content string
	Exists  bool
}

// maxStateEntries limits memory by capping the number of tracked files
const maxStateEntries = 1000

type Differ struct {
	rootDir      string
	maxDiffLines int
	state        map[string]FileState
	sessionID    string
	mu           sync.RWMutex
}

func New(rootDir string, cfg *config.Config) *Differ {
	return &Differ{
		rootDir:      rootDir,
		maxDiffLines: cfg.MaxDiffLines,
		state:        make(map[string]FileState),
	}
}

// SetSessionID sets the session ID for external state synchronization
func (d *Differ) SetSessionID(sessionID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessionID = sessionID
}

// LoadExternalState checks for external state updates (e.g., from MCP server)
// and updates the internal state if the file's current content matches.
// This prevents spurious diffs when the MCP server writes a file.
func (d *Differ) LoadExternalState(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.sessionID == "" {
		return nil // No session, skip
	}

	stateMgr := state.New(d.sessionID)
	extState, err := stateMgr.Load(path)
	if err != nil {
		return err
	}
	if extState == nil {
		return nil // No external state for this file
	}

	// Read current file content
	currentContent, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// File was deleted, remove external state
			stateMgr.Delete(path)
			return nil
		}
		return err
	}

	// Check if current content matches the external state's hash
	currentHash := d.hashContent(currentContent)
	if currentHash == extState.Hash {
		// Content matches - update internal state to reflect MCP server's write
		d.state[path] = FileState{
			Hash:    currentHash,
			Content: string(currentContent),
			Exists:  true,
		}
		// Clean up the external state file since we've synced
		stateMgr.Delete(path)
	}
	// If hashes don't match, user made additional changes after MCP write,
	// so we should generate a diff showing those changes

	return nil
}

func (d *Differ) hashContent(content []byte) string {
	hash := sha256.Sum256(content)
	return fmt.Sprintf("%x", hash[:8])
}

func (d *Differ) relPath(absPath string) string {
	rel, err := filepath.Rel(d.rootDir, absPath)
	if err != nil {
		return absPath
	}
	return rel
}

func (d *Differ) GetState(path string) (FileState, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	state, ok := d.state[path]
	return state, ok
}

func (d *Differ) RecordState(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			d.state[path] = FileState{Exists: false}
			return nil
		}
		return err
	}

	d.state[path] = FileState{
		Hash:    d.hashContent(content),
		Content: string(content),
		Exists:  true,
	}

	return nil
}

func (d *Differ) GenerateDiff(path string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	relPath := d.relPath(path)
	oldState, hasOldState := d.state[path]

	// Read current content
	currentContent, err := os.ReadFile(path)
	currentExists := true
	if err != nil {
		if os.IsNotExist(err) {
			currentExists = false
		} else {
			return "", err
		}
	}

	var diff string

	if !hasOldState && currentExists {
		// New file (no previous state recorded)
		diff = d.formatNewFile(relPath, string(currentContent))
	} else if hasOldState && !oldState.Exists && currentExists {
		// File was deleted, now created
		diff = d.formatNewFile(relPath, string(currentContent))
	} else if hasOldState && oldState.Exists && !currentExists {
		// File deleted
		diff = d.formatDeletedFile(relPath, oldState.Content)
	} else if hasOldState && oldState.Exists && currentExists {
		// File modified
		currentHash := d.hashContent(currentContent)
		if currentHash == oldState.Hash {
			// No actual change
			return "", nil
		}
		diff = d.formatUnifiedDiff(relPath, oldState.Content, string(currentContent))
	} else {
		// No change or unknown state
		return "", nil
	}

	// Update state (with memory limit enforcement)
	if currentExists {
		d.state[path] = FileState{
			Hash:    d.hashContent(currentContent),
			Content: string(currentContent),
			Exists:  true,
		}
	} else {
		d.state[path] = FileState{Exists: false}
	}

	// Prune old entries if we exceed the limit
	if len(d.state) > maxStateEntries {
		d.pruneOldEntries()
	}

	// Truncate if too long
	diff = d.truncateIfNeeded(diff)

	return diff, nil
}

func (d *Differ) formatNewFile(relPath, content string) string {
	lines := strings.Split(content, "\n")
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("--- /dev/null\n"))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", relPath))
	sb.WriteString(fmt.Sprintf("@@ -0,0 +1,%d @@\n", len(lines)))

	for _, line := range lines {
		sb.WriteString("+" + line + "\n")
	}

	return sb.String()
}

func (d *Differ) formatDeletedFile(relPath, content string) string {
	lines := strings.Split(content, "\n")
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("--- a/%s\n", relPath))
	sb.WriteString(fmt.Sprintf("+++ /dev/null\n"))
	sb.WriteString(fmt.Sprintf("@@ -1,%d +0,0 @@\n", len(lines)))

	for _, line := range lines {
		sb.WriteString("-" + line + "\n")
	}

	return sb.String()
}

func (d *Differ) formatUnifiedDiff(relPath, oldContent, newContent string) string {
	// Convert to line-based diff
	oldLines := strings.Split(oldContent, "\n")
	newLines := strings.Split(newContent, "\n")

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("--- a/%s\n", relPath))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", relPath))

	// For very large files, avoid O(mn) LCS computation
	if len(oldLines) > config.MaxLCSLines || len(newLines) > config.MaxLCSLines {
		return d.formatSimpleDiff(relPath, oldLines, newLines)
	}

	// Generate hunks
	hunks := d.generateHunks(oldLines, newLines)
	for _, hunk := range hunks {
		sb.WriteString(hunk)
	}

	return sb.String()
}

// formatSimpleDiff creates a simple diff for large files without LCS computation
func (d *Differ) formatSimpleDiff(relPath string, oldLines, newLines []string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("--- a/%s\n", relPath))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", relPath))
	sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", 1, len(oldLines), 1, len(newLines)))
	sb.WriteString(fmt.Sprintf("[File too large for detailed diff: %d -> %d lines]\n", len(oldLines), len(newLines)))
	return sb.String()
}

type hunkLine struct {
	prefix string
	text   string
}

func (d *Differ) generateHunks(oldLines, newLines []string) []string {
	// Simple LCS-based diff
	lcs := d.computeLCS(oldLines, newLines)

	var hunks []string
	var currentHunk []hunkLine
	oldIdx, newIdx := 0, 0
	lcsIdx := 0
	hunkStartOld, hunkStartNew := 1, 1
	contextLines := 3

	flushHunk := func() {
		if len(currentHunk) == 0 {
			return
		}

		// Count lines
		oldCount, newCount := 0, 0
		for _, line := range currentHunk {
			switch line.prefix {
			case " ":
				oldCount++
				newCount++
			case "-":
				oldCount++
			case "+":
				newCount++
			}
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", hunkStartOld, oldCount, hunkStartNew, newCount))
		for _, line := range currentHunk {
			sb.WriteString(line.prefix + line.text + "\n")
		}
		hunks = append(hunks, sb.String())
		currentHunk = nil
	}

	addContext := func(lines []string, start, end int) {
		for i := start; i < end && i < len(lines); i++ {
			currentHunk = append(currentHunk, hunkLine{" ", lines[i]})
		}
	}

	for oldIdx < len(oldLines) || newIdx < len(newLines) {
		if lcsIdx < len(lcs) && oldIdx < len(oldLines) && newIdx < len(newLines) &&
			oldLines[oldIdx] == lcs[lcsIdx] && newLines[newIdx] == lcs[lcsIdx] {
			// Matching line
			if len(currentHunk) > 0 {
				currentHunk = append(currentHunk, hunkLine{" ", oldLines[oldIdx]})
			}
			oldIdx++
			newIdx++
			lcsIdx++
		} else {
			// Start new hunk if needed
			if len(currentHunk) == 0 {
				hunkStartOld = oldIdx + 1
				hunkStartNew = newIdx + 1
				// Add leading context
				start := oldIdx - contextLines
				if start < 0 {
					start = 0
				}
				hunkStartOld = start + 1
				hunkStartNew = newIdx - (oldIdx - start) + 1
				addContext(oldLines, start, oldIdx)
			}

			// Handle deletions
			for oldIdx < len(oldLines) &&
				(lcsIdx >= len(lcs) || oldLines[oldIdx] != lcs[lcsIdx]) {
				currentHunk = append(currentHunk, hunkLine{"-", oldLines[oldIdx]})
				oldIdx++
			}

			// Handle additions
			for newIdx < len(newLines) &&
				(lcsIdx >= len(lcs) || newLines[newIdx] != lcs[lcsIdx]) {
				currentHunk = append(currentHunk, hunkLine{"+", newLines[newIdx]})
				newIdx++
			}
		}

		// Check if we should flush the hunk (after enough context)
		if len(currentHunk) > 0 {
			contextCount := 0
			for i := len(currentHunk) - 1; i >= 0 && currentHunk[i].prefix == " "; i-- {
				contextCount++
			}
			if contextCount >= contextLines*2 && (oldIdx >= len(oldLines) || newIdx >= len(newLines) || lcsIdx >= len(lcs)) {
				flushHunk()
			}
		}
	}

	flushHunk()
	return hunks
}

func (d *Differ) computeLCS(a, b []string) []string {
	m, n := len(a), len(b)
	if m == 0 || n == 0 {
		return nil
	}

	// DP table
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				dp[i][j] = max(dp[i-1][j], dp[i][j-1])
			}
		}
	}

	// Backtrack to find LCS
	lcs := make([]string, 0, dp[m][n])
	i, j := m, n
	for i > 0 && j > 0 {
		if a[i-1] == b[j-1] {
			lcs = append([]string{a[i-1]}, lcs...)
			i--
			j--
		} else if dp[i-1][j] > dp[i][j-1] {
			i--
		} else {
			j--
		}
	}

	return lcs
}

func (d *Differ) truncateIfNeeded(diff string) string {
	lines := strings.Split(diff, "\n")
	if len(lines) <= d.maxDiffLines {
		return diff
	}

	truncated := strings.Join(lines[:d.maxDiffLines], "\n")
	truncated += fmt.Sprintf("\n\n[... truncated, %d more lines ...]", len(lines)-d.maxDiffLines)
	return truncated
}

// pruneOldEntries removes entries to stay under memory limit
// Since we don't track access time, we remove entries for non-existent files first,
// then remove arbitrary entries until under limit
func (d *Differ) pruneOldEntries() {
	// First pass: remove entries for deleted files
	for path, state := range d.state {
		if !state.Exists {
			delete(d.state, path)
		}
		if len(d.state) <= maxStateEntries/2 {
			return
		}
	}

	// Second pass: remove entries until under half the limit
	for path := range d.state {
		delete(d.state, path)
		if len(d.state) <= maxStateEntries/2 {
			return
		}
	}
}
