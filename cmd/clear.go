package cmd

import (
	"fmt"

	"github.com/fcjr/pair/internal/queue"
	"github.com/spf13/cobra"
)

var clearSessionID string

var clearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear pending changes for a session",
	Long:  `Clears all pending changes without outputting them.`,
	RunE:  runClear,
}

func init() {
	clearCmd.Flags().StringVar(&clearSessionID, "session-id", "", "Claude session ID (required)")
	clearCmd.MarkFlagRequired("session-id")
}

func runClear(cmd *cobra.Command, args []string) error {
	q := queue.New(clearSessionID)

	if err := q.Clear(); err != nil {
		return fmt.Errorf("failed to clear pending changes: %w", err)
	}

	fmt.Println("Pending changes cleared.")
	return nil
}
