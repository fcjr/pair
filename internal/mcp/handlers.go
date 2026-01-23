package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/fcjr/pair/internal/config"
	"github.com/fcjr/pair/internal/state"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// handlePairEdit handles the pair_edit tool call
func (s *Server) handlePairEdit(ctx context.Context, req *mcp.CallToolRequest, args PairEditInput) (*mcp.CallToolResult, any, error) {
	// Validate inputs
	if args.FilePath == "" {
		return nil, nil, fmt.Errorf("file_path is required")
	}
	if args.NewContent == "" {
		return nil, nil, fmt.Errorf("new_content is required")
	}

	// Convert to absolute path if needed
	filePath := args.FilePath
	if !filepath.IsAbs(filePath) {
		filePath = filepath.Join(s.projectDir, filePath)
	}

	// Clean the path
	filePath = filepath.Clean(filePath)

	// Validate session is active (watcher running)
	if err := s.validateSessionActive(); err != nil {
		return nil, nil, fmt.Errorf("session not active: %w", err)
	}

	// Validate path is within project directory
	if err := s.validatePathWithinProject(filePath); err != nil {
		return nil, nil, err
	}

	// Validate file is not ignored
	if err := s.validateNotIgnored(filePath); err != nil {
		return nil, nil, err
	}

	// Validate content is not binary
	if err := s.validateNotBinary([]byte(args.NewContent)); err != nil {
		return nil, nil, err
	}

	// Ensure parent directory exists
	parentDir := filepath.Dir(filePath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return nil, nil, fmt.Errorf("failed to create parent directory: %w", err)
	}

	// Write the file
	content := []byte(args.NewContent)
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		return nil, nil, fmt.Errorf("failed to write file: %w", err)
	}

	// Save state so watcher knows about this change
	stateMgr := state.New(s.sessionID)
	if err := stateMgr.Save(filePath, content); err != nil {
		// Log but don't fail - the file was written successfully
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{
					Text: fmt.Sprintf("File written successfully to %s (warning: failed to sync state: %v)", filePath, err),
				},
			},
		}, nil, nil
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("File written successfully to %s", filePath),
			},
		},
	}, nil, nil
}

// validateSessionActive checks if the watcher is running for this session
func (s *Server) validateSessionActive() error {
	pidPath := config.PIDPath(s.sessionID)
	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("watcher not running (no PID file)")
		}
		return fmt.Errorf("failed to read PID file: %w", err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil {
		return fmt.Errorf("invalid PID file: %w", err)
	}

	// Check if process is running
	if !isProcessRunning(pid) {
		return fmt.Errorf("watcher process %d is not running", pid)
	}

	return nil
}

// validatePathWithinProject ensures the file path is within the project directory
func (s *Server) validatePathWithinProject(filePath string) error {
	// Get absolute paths for comparison
	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("failed to resolve file path: %w", err)
	}

	absProjectDir, err := filepath.Abs(s.projectDir)
	if err != nil {
		return fmt.Errorf("failed to resolve project directory: %w", err)
	}

	// Ensure file is under project directory
	relPath, err := filepath.Rel(absProjectDir, absFilePath)
	if err != nil {
		return fmt.Errorf("failed to compute relative path: %w", err)
	}

	// Check if the relative path escapes the project directory
	if strings.HasPrefix(relPath, "..") || filepath.IsAbs(relPath) {
		return fmt.Errorf("file path %s is outside project directory %s", filePath, s.projectDir)
	}

	return nil
}

// validateNotIgnored checks if the file matches any ignore patterns
func (s *Server) validateNotIgnored(filePath string) error {
	cfg, err := config.Load()
	if err != nil {
		// If can't load config, allow the operation
		return nil
	}

	relPath, err := filepath.Rel(s.projectDir, filePath)
	if err != nil {
		relPath = filePath
	}

	for _, pattern := range cfg.Ignore {
		// Directory pattern (ends with /)
		if strings.HasSuffix(pattern, "/") {
			dir := strings.TrimSuffix(pattern, "/")
			if strings.HasPrefix(relPath, dir+string(filepath.Separator)) ||
				relPath == dir ||
				strings.Contains(relPath, string(filepath.Separator)+dir+string(filepath.Separator)) {
				return fmt.Errorf("file matches ignore pattern: %s", pattern)
			}
		}

		// Glob pattern
		if strings.Contains(pattern, "*") {
			matched, _ := filepath.Match(pattern, filepath.Base(filePath))
			if matched {
				return fmt.Errorf("file matches ignore pattern: %s", pattern)
			}
		}

		// Exact match
		if filepath.Base(filePath) == pattern {
			return fmt.Errorf("file matches ignore pattern: %s", pattern)
		}
	}

	return nil
}

// validateNotBinary checks if the content appears to be binary
func (s *Server) validateNotBinary(content []byte) error {
	// Check for null bytes in the first portion of content
	checkLen := len(content)
	if checkLen > config.BinaryDetectionBytes {
		checkLen = config.BinaryDetectionBytes
	}

	for i := 0; i < checkLen; i++ {
		if content[i] == 0 {
			return fmt.Errorf("content appears to be binary (contains null bytes)")
		}
	}

	return nil
}
