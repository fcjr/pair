package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install hooks into Claude Code settings",
	Long: `Adds pair hooks to ~/.claude/settings.json.

This enables automatic file change detection when using Claude Code.`,
	RunE: runInstall,
}

type Hook struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type HookEntry struct {
	Hooks []Hook `json:"hooks"`
}

type HooksConfig struct {
	SessionStart     []HookEntry `json:"SessionStart,omitempty"`
	UserPromptSubmit []HookEntry `json:"UserPromptSubmit,omitempty"`
	SessionEnd       []HookEntry `json:"SessionEnd,omitempty"`
}

type Settings struct {
	Hooks   HooksConfig            `json:"hooks,omitempty"`
	Unknown map[string]interface{} `json:"-"`
}

var installMCPOnly bool

func init() {
	installCmd.Flags().BoolVar(&installMCPOnly, "mcp-only", false, "Only install MCP configuration (skip hooks)")
}

func runInstall(cmd *cobra.Command, args []string) error {
	// Find executable path
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to find executable: %w", err)
	}

	// Resolve symlinks
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return fmt.Errorf("failed to resolve executable path: %w", err)
	}

	// Install MCP configuration
	if err := installMCPConfig(executable); err != nil {
		return err
	}

	// If --mcp-only flag is set, skip hooks installation
	if installMCPOnly {
		return nil
	}

	// Get settings path
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("failed to create settings directory: %w", err)
	}

	// Read existing settings
	var rawSettings map[string]interface{}
	if data, err := os.ReadFile(settingsPath); err == nil {
		if err := json.Unmarshal(data, &rawSettings); err != nil {
			return fmt.Errorf("failed to parse settings: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to read settings: %w", err)
	}

	if rawSettings == nil {
		rawSettings = make(map[string]interface{})
	}

	// Create hooks config
	hooksConfig := map[string]interface{}{
		"SessionStart": []map[string]interface{}{
			{
				"hooks": []map[string]interface{}{
					{
						"type":    "command",
						"command": executable + " hook start",
					},
				},
			},
		},
		"UserPromptSubmit": []map[string]interface{}{
			{
				"hooks": []map[string]interface{}{
					{
						"type":    "command",
						"command": executable + " hook prompt",
					},
				},
			},
		},
		"SessionEnd": []map[string]interface{}{
			{
				"hooks": []map[string]interface{}{
					{
						"type":    "command",
						"command": executable + " hook stop",
					},
				},
			},
		},
	}

	// Check if hooks already exist
	if existingHooks, ok := rawSettings["hooks"].(map[string]interface{}); ok {
		// Merge with existing hooks
		for key, value := range hooksConfig {
			if existingEntries, ok := existingHooks[key].([]interface{}); ok {
				// Check if our hook is already present
				found := false
				for _, entry := range existingEntries {
					if entryMap, ok := entry.(map[string]interface{}); ok {
						if hooks, ok := entryMap["hooks"].([]interface{}); ok {
							for _, hook := range hooks {
								if hookMap, ok := hook.(map[string]interface{}); ok {
									if cmd, ok := hookMap["command"].(string); ok {
										if containsPair(cmd) {
											found = true
											// Update command with current executable path
											hookMap["command"] = hooksConfig[key].([]map[string]interface{})[0]["hooks"].([]map[string]interface{})[0]["command"]
											break
										}
									}
								}
							}
						}
					}
				}
				if !found {
					// Append our hook
					existingHooks[key] = append(existingEntries, value.([]map[string]interface{})[0])
				}
			} else {
				existingHooks[key] = value
			}
		}
	} else {
		rawSettings["hooks"] = hooksConfig
	}

	// Write settings
	data, err := json.MarshalIndent(rawSettings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write settings: %w", err)
	}

	fmt.Println("pair hooks installed successfully!")
	fmt.Printf("Settings updated: %s\n", settingsPath)
	fmt.Println("\nThe following hooks have been configured:")
	fmt.Println("  - SessionStart: Spawns file watcher")
	fmt.Println("  - UserPromptSubmit: Injects pending diffs")
	fmt.Println("  - SessionEnd: Stops watcher and cleans up")

	return nil
}

func containsPair(cmd string) bool {
	return strings.Contains(cmd, "pair hook")
}

func installMCPConfig(executable string) error {
	// Get current working directory for the MCP config
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	mcpConfigPath := filepath.Join(cwd, ".mcp.json")

	// Read existing MCP config if it exists
	var rawConfig map[string]interface{}
	if data, err := os.ReadFile(mcpConfigPath); err == nil {
		if err := json.Unmarshal(data, &rawConfig); err != nil {
			return fmt.Errorf("failed to parse existing MCP config: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to read MCP config: %w", err)
	}

	if rawConfig == nil {
		rawConfig = make(map[string]interface{})
	}

	// Create or update mcpServers section
	mcpServers, ok := rawConfig["mcpServers"].(map[string]interface{})
	if !ok {
		mcpServers = make(map[string]interface{})
	}

	// Add pair MCP server configuration
	mcpServers["pair"] = map[string]interface{}{
		"command": executable,
		"args":    []string{"mcp"},
	}

	rawConfig["mcpServers"] = mcpServers

	// Write updated config
	data, err := json.MarshalIndent(rawConfig, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize MCP config: %w", err)
	}

	if err := os.WriteFile(mcpConfigPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write MCP config: %w", err)
	}

	fmt.Printf("MCP configuration installed: %s\n", mcpConfigPath)
	fmt.Println("  - pair: Exposes pair_edit tool for synchronized file writes")

	return nil
}
