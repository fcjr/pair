package cmd

import (
	"fmt"
	"os"
	"strconv"

	"github.com/fcjr/pair/internal/config"
	"github.com/fcjr/pair/internal/queue"
	"github.com/spf13/cobra"
)

var statusSessionID string

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check if watcher is running for a session",
	Long:  `Shows the status of the watcher for the specified session.`,
	RunE:  runStatus,
}

func init() {
	statusCmd.Flags().StringVar(&statusSessionID, "session-id", "", "Claude session ID (required)")
	statusCmd.MarkFlagRequired("session-id")
}

func runStatus(cmd *cobra.Command, args []string) error {
	pidPath := config.PIDPath(statusSessionID)

	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("Status: Not running")
			fmt.Printf("Session: %s\n", statusSessionID)
			return nil
		}
		return fmt.Errorf("failed to read PID file: %w", err)
	}

	pid, err := strconv.Atoi(string(pidData))
	if err != nil {
		fmt.Println("Status: Unknown (invalid PID)")
		return nil
	}

	// Check if process is running (platform-specific)
	if !isProcessRunning(pid) {
		fmt.Println("Status: Not running (process dead)")
		fmt.Printf("Session: %s\n", statusSessionID)
		fmt.Printf("Last PID: %d\n", pid)
		return nil
	}

	fmt.Println("Status: Running")
	fmt.Printf("Session: %s\n", statusSessionID)
	fmt.Printf("PID: %d\n", pid)

	// Show pending changes count
	q := queue.New(statusSessionID)
	if content, err := q.Read(); err == nil && content != "" {
		lines := 0
		for _, c := range content {
			if c == '\n' {
				lines++
			}
		}
		fmt.Printf("Pending changes: ~%d lines\n", lines)
	} else {
		fmt.Println("Pending changes: none")
	}

	return nil
}
