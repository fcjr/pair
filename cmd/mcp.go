package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/fcjr/pair/internal/mcp"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start the MCP server",
	Long: `Starts the Model Context Protocol (MCP) server for pair.

This command is typically invoked by Claude Code via the MCP configuration.
It reads CLAUDE_SESSION_ID and CLAUDE_PROJECT_DIR from the environment
to connect to the appropriate session.

The MCP server exposes the pair_edit tool which allows Claude to write
files while keeping the watcher's state synchronized.`,
	RunE: runMCP,
}

func runMCP(cmd *cobra.Command, args []string) error {
	// Get session ID from environment
	sessionID := os.Getenv("CLAUDE_SESSION_ID")
	if sessionID == "" {
		return fmt.Errorf("CLAUDE_SESSION_ID environment variable not set")
	}

	// Get project directory from environment
	projectDir := os.Getenv("CLAUDE_PROJECT_DIR")
	if projectDir == "" {
		// Fall back to current directory if not set
		var err error
		projectDir, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
	}

	// Create MCP server
	server, err := mcp.NewServer(sessionID, projectDir)
	if err != nil {
		return fmt.Errorf("failed to create MCP server: %w", err)
	}

	// Setup context with signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		cancel()
	}()

	// Run the server
	fmt.Fprintf(os.Stderr, "pair: MCP server started for session %s\n", sessionID)
	if err := server.Run(ctx); err != nil {
		return fmt.Errorf("MCP server error: %w", err)
	}

	return nil
}
