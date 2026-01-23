package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/fcjr/pair/internal/config"
	"github.com/fcjr/pair/internal/queue"
	"github.com/spf13/cobra"
)

var hookCmd = &cobra.Command{
	Use:   "hook",
	Short: "Hook commands for Claude Code integration",
	Long:  `Commands called by Claude Code hooks to manage the file watcher.`,
}

var hookStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the file watcher (called by SessionStart hook)",
	Long: `Spawns the file watcher in the background.
Reads CLAUDE_SESSION_ID and CLAUDE_PROJECT_DIR from environment.`,
	RunE: runHookStart,
}

var hookPromptCmd = &cobra.Command{
	Use:   "prompt",
	Short: "Output pending diffs (called by UserPromptSubmit hook)",
	Long: `Reads pending diffs and outputs them to stdout, then clears the queue.
Reads CLAUDE_SESSION_ID from environment.`,
	RunE: runHookPrompt,
}

var hookStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the file watcher (called by SessionEnd hook)",
	Long: `Stops the watcher process and cleans up temp files.
Reads CLAUDE_SESSION_ID from environment.`,
	RunE: runHookStop,
}

func init() {
	hookCmd.AddCommand(hookStartCmd)
	hookCmd.AddCommand(hookPromptCmd)
	hookCmd.AddCommand(hookStopCmd)
}

func getSessionID() (string, error) {
	sessionID := os.Getenv("CLAUDE_SESSION_ID")
	if sessionID == "" {
		return "", fmt.Errorf("CLAUDE_SESSION_ID environment variable not set")
	}
	return sessionID, nil
}

func getProjectDir() (string, error) {
	projectDir := os.Getenv("CLAUDE_PROJECT_DIR")
	if projectDir == "" {
		// Fall back to current working directory
		return os.Getwd()
	}
	return projectDir, nil
}

func runHookStart(cmd *cobra.Command, args []string) error {
	sessionID, err := getSessionID()
	if err != nil {
		return err
	}

	projectDir, err := getProjectDir()
	if err != nil {
		return err
	}

	// Check if watcher is already running
	pidPath := config.PIDPath(sessionID)
	if pidData, err := os.ReadFile(pidPath); err == nil {
		pid, _ := strconv.Atoi(string(pidData))
		if pid > 0 && isProcessRunning(pid) {
			// Watcher already running
			return nil
		}
	}

	// Find our own executable
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to find executable: %w", err)
	}

	// Spawn watcher in background
	watchCmd := exec.Command(executable, "watch",
		"--session-id", sessionID,
		"--dir", projectDir)

	// Detach from parent process (platform-specific)
	setDetachedProcess(watchCmd)

	// Redirect output to /dev/null or a log file
	watchCmd.Stdout = nil
	watchCmd.Stderr = nil
	watchCmd.Stdin = nil

	if err := watchCmd.Start(); err != nil {
		return fmt.Errorf("failed to start watcher: %w", err)
	}

	// Detach the process so it continues after we exit
	if err := watchCmd.Process.Release(); err != nil {
		return fmt.Errorf("failed to release watcher process: %w", err)
	}

	return nil
}

func runHookPrompt(cmd *cobra.Command, args []string) error {
	sessionID, err := getSessionID()
	if err != nil {
		return err
	}

	q := queue.New(sessionID)

	// Read and clear pending changes
	diffs, err := q.ReadAndClear()
	if err != nil {
		return fmt.Errorf("failed to read pending changes: %w", err)
	}

	if diffs != "" {
		// Output formatted diffs to stdout
		fmt.Print(formatOutput(diffs))
	}

	return nil
}

func runHookStop(cmd *cobra.Command, args []string) error {
	sessionID, err := getSessionID()
	if err != nil {
		return err
	}

	// Read PID file
	pidPath := config.PIDPath(sessionID)
	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		if os.IsNotExist(err) {
			// No watcher running, nothing to do
			return nil
		}
		return fmt.Errorf("failed to read PID file: %w", err)
	}

	pid, err := strconv.Atoi(string(pidData))
	if err != nil {
		return fmt.Errorf("invalid PID: %w", err)
	}

	// Terminate the process (platform-specific)
	if err := terminateProcess(pid); err != nil {
		// Process might already be dead
		if !errors.Is(err, os.ErrProcessDone) {
			fmt.Fprintf(os.Stderr, "pair: warning: failed to stop watcher: %v\n", err)
		}
	}

	// Clean up temp directory
	q := queue.New(sessionID)
	q.Cleanup()

	return nil
}

func formatOutput(diffs string) string {
	if diffs == "" {
		return ""
	}

	return fmt.Sprintf(`=== External File Changes Detected ===

The following files were modified outside of Claude Code. Use the pair_edit MCP tool
to write changes to these files - this keeps state synchronized and avoids re-reading.

%s
=== End of External Changes ===
`, diffs)
}
