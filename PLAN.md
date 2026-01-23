# Pair: File Change Watcher for Claude Code

## Goal
Create a companion tool that watches for external file changes and automatically injects diffs into Claude Code's context, preventing Claude from getting out of sync with user edits.

## Architecture

```
┌───────────────────────────────────────────────────────────────┐
│                      Claude Code Session                       │
├───────────────────────────────────────────────────────────────┤
│                                                               │
│  SessionStart Hook ──► Spawns pair watcher (background) │
│                                                               │
│  UserPromptSubmit Hook ──► Reads pending diffs ──► Injects    │
│                                                               │
│  SessionEnd Hook ──► Stops watcher process                    │
│                                                               │
└───────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────┐    ┌─────────────────────┐
│  pair watcher │───►│  /tmp/pair/   │
│  (background proc)  │    │  <session-id>/      │
│                     │    │  pending-changes.md │
└─────────────────────┘    └─────────────────────┘
```

**Key insight:** The watcher is session-scoped, not global. It starts when Claude starts and watches the specific project directory.

## Components

### 1. Go Binary (`pair`)

**Main features:**
- Watch directory recursively using `fsnotify`
- Debounce rapid changes (100ms)
- Generate unified diffs for modified files
- Track file state to detect actual changes
- Write pending diffs to session-specific temp directory
- Clean shutdown on SIGTERM/SIGINT

**CLI interface:**
```bash
# Start watching (called by SessionStart hook)
pair watch --session-id <id> --dir /path/to/project

# Install hooks into Claude Code
pair install

# Check if watcher is running for a session
pair status --session-id <id>

# Clear pending changes for a session
pair clear --session-id <id>
```

**Session isolation:**
Each Claude session gets its own temp directory containing:
- `pending-changes.md` - accumulated diffs
- `watcher.pid` - PID for cleanup

**Temp directory locations (cross-platform):**
- Linux: `/tmp/pair/<session-id>/`
- macOS: `/tmp/pair/<session-id>/` (or `$TMPDIR`)
- Windows: `%TEMP%\pair\<session-id>\`

Uses `os.TempDir()` for portability.

**Ignore patterns (default):**
- `.git/`
- `node_modules/`
- `__pycache__/`
- `.venv/`, `venv/`
- `*.pyc`, `*.pyo`
- `.DS_Store`

**Configuration file:** `~/.pair/config.yaml` (optional)
```yaml
ignore:
  - "vendor/"
  - "dist/"
debounce_ms: 100
max_diff_lines: 500
```

### 2. Hook Commands (built into Go binary)

The Go binary handles all hook logic directly - no bash scripts needed.

```bash
# Called by SessionStart hook - spawns watcher in background
pair hook start

# Called by UserPromptSubmit hook - outputs pending diffs, clears queue
pair hook prompt

# Called by SessionEnd hook - stops watcher, cleans up
pair hook stop
```

Each hook command reads `$CLAUDE_SESSION_ID` and `$CLAUDE_PROJECT_DIR` from the environment (provided by Claude Code).

### 3. Hook Configuration

Added to `~/.claude/settings.json` by `pair install`:
```json
{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [{
          "type": "command",
          "command": "pair hook start"
        }]
      }
    ],
    "UserPromptSubmit": [
      {
        "hooks": [{
          "type": "command",
          "command": "pair hook prompt"
        }]
      }
    ],
    "SessionEnd": [
      {
        "hooks": [{
          "type": "command",
          "command": "pair hook stop"
        }]
      }
    ]
  }
}
```

**Benefits of Go-native hooks:**
- Single binary, no scripts to maintain
- Cross-platform (Windows compatible)
- Better error handling
- Easier distribution

## Cross-Platform Support

| Feature | Linux | macOS | Windows |
|---------|-------|-------|---------|
| File watching | fsnotify | fsnotify | fsnotify |
| Temp directory | `os.TempDir()` | `os.TempDir()` | `os.TempDir()` |
| Home directory | `os.UserHomeDir()` | `os.UserHomeDir()` | `os.UserHomeDir()` |
| Background process | `exec.Cmd.Start()` | `exec.Cmd.Start()` | `exec.Cmd.Start()` |
| Process termination | SIGTERM | SIGTERM | `Process.Kill()` |
| Path handling | `filepath.Join()` | `filepath.Join()` | `filepath.Join()` |

**Implementation notes:**
- Use `os.TempDir()` instead of hardcoded `/tmp/`
- Use `os.UserHomeDir()` instead of `~`
- Use `filepath.Join()` for all path construction
- For process termination: use `Process.Signal(syscall.SIGTERM)` on Unix, `Process.Kill()` on Windows
- fsnotify works on all three platforms natively

## File Structure

```
pair/
├── go.mod
├── go.sum
├── main.go                    # CLI entry point (cobra root)
├── cmd/
│   ├── root.go               # Root command setup
│   ├── watch.go              # Watch command (long-running watcher)
│   ├── hook.go               # Hook subcommands (start, prompt, stop)
│   ├── status.go             # Status command
│   ├── clear.go              # Clear command
│   └── install.go            # Install hooks command
└── internal/
    ├── watcher/
    │   └── watcher.go        # fsnotify wrapper with debouncing
    ├── differ/
    │   └── differ.go         # Diff generation
    ├── queue/
    │   └── queue.go          # Pending changes file management
    └── config/
        └── config.go         # Configuration loading
```

## Dependencies

```go
require (
    github.com/fsnotify/fsnotify v1.7+
    github.com/spf13/cobra v1.8+
    github.com/sergi/go-diff v1.3+  // For unified diffs
    gopkg.in/yaml.v3 v3.0+          // For config
)
```

## Output Format

When diffs are injected, Claude sees:

```
=== External File Changes Detected ===

--- a/src/main.go
+++ b/src/main.go
@@ -10,3 +10,4 @@
 func main() {
     fmt.Println("Hello")
+    fmt.Println("World")
 }

--- a/README.md (new file)
+++ b/README.md
@@ -0,0 +1,3 @@
+# My Project
+
+Description here.

=== End of External Changes ===
```

## Future Improvements

**MCP tool for diff-aware edits (v2):**
If re-reading files after seeing diffs proves cumbersome, add an MCP server that provides:
- `pair_edit` tool - accepts file path + new content, skips old_string validation
- Only available when pair watcher is running (has full context)
- Claude uses this instead of Edit when it has seen the diff
- Maintains safety by requiring pair to be active

**Filter Claude's changes (v3):**
Currently shows all diffs, letting Claude recognize its own changes. Future enhancement:
- Add `PostToolUse` hook for Write/Edit tools
- Record files Claude modifies in session state
- Exclude those files from diff output
- Requires tracking file timestamps or hashes

**Other ideas:**
- Web UI to view change history
- Slack/Discord notifications for large changes
- Integration with git to show branch context
