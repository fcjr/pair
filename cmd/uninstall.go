package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove hooks from Claude Code settings",
	Long: `Removes pair hooks from ~/.claude/settings.json.

This disables automatic file change detection.`,
	RunE: runUninstall,
}

func runUninstall(cmd *cobra.Command, args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")

	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("No settings file found. Nothing to uninstall.")
			return nil
		}
		return fmt.Errorf("failed to read settings: %w", err)
	}

	var rawSettings map[string]interface{}
	if err := json.Unmarshal(data, &rawSettings); err != nil {
		return fmt.Errorf("failed to parse settings: %w", err)
	}

	hooks, ok := rawSettings["hooks"].(map[string]interface{})
	if !ok {
		fmt.Println("No hooks configured. Nothing to uninstall.")
		return nil
	}

	modified := false
	for _, hookType := range []string{"SessionStart", "UserPromptSubmit", "SessionEnd"} {
		if entries, ok := hooks[hookType].([]interface{}); ok {
			filtered := filterOutPairHooks(entries)
			if len(filtered) != len(entries) {
				modified = true
			}
			if len(filtered) == 0 {
				delete(hooks, hookType)
			} else {
				hooks[hookType] = filtered
			}
		}
	}

	if !modified {
		fmt.Println("No pair hooks found. Nothing to uninstall.")
		return nil
	}

	// Remove hooks key entirely if empty
	if len(hooks) == 0 {
		delete(rawSettings, "hooks")
	}

	data, err = json.MarshalIndent(rawSettings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write settings: %w", err)
	}

	fmt.Println("pair hooks uninstalled successfully!")
	fmt.Printf("Settings updated: %s\n", settingsPath)

	return nil
}

func filterOutPairHooks(entries []interface{}) []interface{} {
	var result []interface{}
	for _, entry := range entries {
		entryMap, ok := entry.(map[string]interface{})
		if !ok {
			result = append(result, entry)
			continue
		}

		hooks, ok := entryMap["hooks"].([]interface{})
		if !ok {
			result = append(result, entry)
			continue
		}

		var filteredHooks []interface{}
		for _, hook := range hooks {
			hookMap, ok := hook.(map[string]interface{})
			if !ok {
				filteredHooks = append(filteredHooks, hook)
				continue
			}

			cmd, ok := hookMap["command"].(string)
			if !ok || !containsPair(cmd) {
				filteredHooks = append(filteredHooks, hook)
			}
		}

		if len(filteredHooks) > 0 {
			entryMap["hooks"] = filteredHooks
			result = append(result, entryMap)
		}
	}
	return result
}
