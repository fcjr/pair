package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/fcjr/pair/internal/config"
	"github.com/fcjr/pair/internal/differ"
	"github.com/fcjr/pair/internal/queue"
	"github.com/fcjr/pair/internal/watcher"
	"github.com/spf13/cobra"
)

var (
	watchSessionID string
	watchDir       string
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Start watching a directory for file changes",
	Long: `Starts watching the specified directory for file changes.
Changes are recorded to a session-specific temp directory.

This command runs in the foreground and should be started by
the SessionStart hook.`,
	RunE: runWatch,
}

func init() {
	watchCmd.Flags().StringVar(&watchSessionID, "session-id", "", "Claude session ID (required)")
	watchCmd.Flags().StringVar(&watchDir, "dir", "", "Directory to watch (required)")
	watchCmd.MarkFlagRequired("session-id")
	watchCmd.MarkFlagRequired("dir")
}

func runWatch(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Ensure watch directory exists
	if _, err := os.Stat(watchDir); os.IsNotExist(err) {
		return fmt.Errorf("directory does not exist: %s", watchDir)
	}

	// Create watcher
	w, err := watcher.New(watchDir, cfg)
	if err != nil {
		return fmt.Errorf("failed to create watcher: %w", err)
	}

	// Create differ
	d := differ.New(watchDir, cfg)
	d.SetSessionID(watchSessionID)

	// Create queue
	q := queue.New(watchSessionID)
	if err := q.EnsureDir(); err != nil {
		return fmt.Errorf("failed to create queue directory: %w", err)
	}

	// Write PID file
	pidPath := config.PIDPath(watchSessionID)
	if err := os.WriteFile(pidPath, []byte(fmt.Sprintf("%d", os.Getpid())), 0644); err != nil {
		return fmt.Errorf("failed to write PID file: %w", err)
	}

	// Start watcher
	if err := w.Start(); err != nil {
		return fmt.Errorf("failed to start watcher: %w", err)
	}

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	fmt.Fprintf(os.Stderr, "pair: watching %s for session %s\n", watchDir, watchSessionID)

	// Event loop
	for {
		select {
		case <-sigChan:
			fmt.Fprintln(os.Stderr, "pair: shutting down")
			w.Stop()
			os.Remove(pidPath)
			return nil

		case event := <-w.Events():
			// Skip binary files
			if w.IsBinaryFile(event.Path) {
				continue
			}

			// Check for external state updates (e.g., from MCP server)
			if err := d.LoadExternalState(event.Path); err != nil {
				fmt.Fprintf(os.Stderr, "pair: error loading external state for %s: %v\n", event.Path, err)
			}

			// Generate diff
			diff, err := d.GenerateDiff(event.Path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "pair: error generating diff for %s: %v\n", event.Path, err)
				continue
			}

			if diff != "" {
				// Append to queue
				if err := q.Append(diff); err != nil {
					fmt.Fprintf(os.Stderr, "pair: error appending to queue: %v\n", err)
				}
			}
		}
	}
}
