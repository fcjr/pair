package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// PairEditInput defines the input schema for the pair_edit tool
type PairEditInput struct {
	FilePath   string `json:"file_path" jsonschema:"required,description=The absolute path to the file to write"`
	NewContent string `json:"new_content" jsonschema:"required,description=The new content to write to the file"`
}

// registerTools registers all pair MCP tools
func (s *Server) registerTools() {
	// Register pair_edit tool
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "pair_edit",
		Description: "Write content to a file while keeping the pair watcher's state synchronized. Use this tool when you have seen diffs from external file changes and want to write files directly without causing spurious diffs.",
	}, s.handlePairEdit)
}
