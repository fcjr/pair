# pair

A companion tool for [Claude Code](https://claude.ai/code) that watches external file changes and injects diffs into Claude's context, preventing sync issues between your editor and Claude.

## The Problem

When using Claude Code alongside an external editor (VS Code, Neovim, etc.), Claude can lose track of changes you make outside its context. This leads to:

- Claude overwriting your changes
- Merge conflicts in Claude's mental model
- Wasted context re-reading files Claude already knew about

## The Solution

`pair` runs a background watcher that:

1. Detects file changes made outside Claude Code
2. Generates diffs and queues them
3. Injects those diffs into Claude's context on your next prompt
4. Provides an MCP tool (`pair_edit`) for synchronized writes

Claude stays in sync with your editor without manual intervention.

## Installation

### Homebrew (macOS/Linux)

```bash
brew install fcjr/fcjr/pair
```

### Scoop (Windows)

```powershell
scoop bucket add fcjr https://github.com/fcjr/scoop-fcjr
scoop install pair
```

### Go

```bash
go install github.com/fcjr/pair@latest
```

### From Source

```bash
git clone https://github.com/fcjr/pair
cd pair
go build -o pair
```

### Binary Releases

Download pre-built binaries from the [releases page](https://github.com/fcjr/pair/releases).

## Quick Start

```bash
# Install hooks into Claude Code
pair install

# That's it. Start a new Claude Code session and pair runs automatically.
```

The `install` command:
- Adds lifecycle hooks to `~/.claude/settings.json`
- Creates `.mcp.json` in your current directory with the `pair_edit` tool

## How It Works

```
Claude Code Session
    |
    +-- SessionStart hook
    |       |
    |       +-> Spawns: pair watch --session-id <id> --dir <project>
    |                   (background process monitoring filesystem)
    |
    +-- You edit files in VS Code / Neovim / etc.
    |       |
    |       +-> pair detects changes, generates diffs, queues them
    |
    +-- UserPromptSubmit hook
    |       |
    |       +-> pair hook prompt
    |       |       |
    |       |       +-> Reads queued diffs
    |       |       +-> Outputs to stdout (injected into Claude's context)
    |       |       +-> Clears queue
    |       |
    |       +-> Claude sees: "External File Changes Detected: <diffs>"
    |
    +-- Claude writes files using pair_edit MCP tool
    |       |
    |       +-> File written + watcher state updated atomically
    |       +-> No spurious "external change" diffs
    |
    +-- SessionEnd hook
            |
            +-> Stops watcher, cleans up temp files
```

### Session State

Each Claude session maintains isolated state:

```
/tmp/pair/<session-id>/
    pending-changes.md   # Queued diffs waiting for next prompt
    watcher.pid          # Background process ID
    queue.lock           # File lock for concurrent access
```

## Configuration

Create `~/.pair/config.yaml` to customize behavior:

```yaml
# Additional patterns to ignore (merged with defaults)
ignore:
  - "*.log"
  - "tmp/"
  - "coverage/"

# Debounce delay in milliseconds (default: 100)
debounce_ms: 150

# Maximum lines per diff output (default: 500)
max_diff_lines: 1000
```

### Default Ignore Patterns

```
.git/  node_modules/  __pycache__/  .venv/  venv/
*.pyc  *.pyo  .DS_Store  .pair/  vendor/
*.swp  *.swo  *~
```

## Commands

### `pair install`

Installs hooks into Claude Code settings and creates MCP configuration.

```bash
pair install              # Install hooks + MCP config
pair install --mcp-only   # Only install MCP config (skip hooks)
```

### `pair uninstall`

Removes pair hooks from Claude Code settings.

```bash
pair uninstall
```

### `pair status`

Shows watcher status for a session.

```bash
pair status --session-id <id>
```

### `pair clear`

Clears pending changes without outputting them.

```bash
pair clear --session-id <id>
```

### `pair watch`

Starts the file watcher (called automatically by hooks).

```bash
pair watch --session-id <id> --dir <path>
```

### `pair hook`

Hook commands called by Claude Code lifecycle events.

```bash
pair hook start   # SessionStart: spawns watcher
pair hook prompt  # UserPromptSubmit: outputs diffs
pair hook stop    # SessionEnd: stops watcher
```

### `pair mcp`

Runs the MCP server (called automatically via `.mcp.json`).

```bash
pair mcp
```

### `pair version`

Prints version information.

```bash
pair version
```

## MCP Tools

### `pair_edit`

Writes content to a file while keeping the watcher's state synchronized. Use this when Claude needs to write to files that have pending external changes.

```json
{
  "file_path": "/absolute/path/to/file",
  "new_content": "file contents here"
}
```

This prevents the watcher from generating a spurious diff for Claude's own writes.

## Requirements

- Claude Code CLI
- Go 1.23+ (for building from source)

## Development

```bash
# Build
go build -o pair

# Format
go fmt ./...

# Test locally
./pair install
./pair status --session-id test-123

# Cross-compile
GOOS=darwin GOARCH=arm64 go build -o pair-darwin-arm64
GOOS=linux GOARCH=amd64 go build -o pair-linux-amd64
GOOS=windows GOARCH=amd64 go build -o pair-windows-amd64.exe
```

## License

MIT
