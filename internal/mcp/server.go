package mcp

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Server wraps the MCP server with pair-specific configuration
type Server struct {
	mcpServer  *mcp.Server
	sessionID  string
	projectDir string
}

// NewServer creates a new MCP server for pair
func NewServer(sessionID, projectDir string) (*Server, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session ID is required")
	}
	if projectDir == "" {
		return nil, fmt.Errorf("project directory is required")
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    "pair",
		Version: "1.0.0",
	}, nil)

	s := &Server{
		mcpServer:  mcpServer,
		sessionID:  sessionID,
		projectDir: projectDir,
	}

	// Register tools
	s.registerTools()

	return s, nil
}

// Run starts the MCP server on stdio
func (s *Server) Run(ctx context.Context) error {
	return s.mcpServer.Run(ctx, &mcp.StdioTransport{})
}
