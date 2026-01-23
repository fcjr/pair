# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

`pair` is a companion tool for Claude Code that watches external file changes and injects diffs into Claude's context, preventing sync issues between Claude and the user's editor.

## Build Commands

```bash
go build -o pair                    # Build binary
GOOS=linux GOARCH=amd64 go build   # Cross-compile for Linux
GOOS=darwin GOARCH=amd64 go build  # Cross-compile for macOS
GOOS=windows GOARCH=amd64 go build # Cross-compile for Windows
go fmt ./...                        # Format code
```

## Architecture

```
Claude Code Session
    ├── SessionStart Hook → Spawns pair watcher (background)
    ├── UserPromptSubmit Hook → Reads pending diffs → Injects into context
    └── SessionEnd Hook → Stops watcher & cleanup
            ↓
    /tmp/pair/<session-id>/
        ├── pending-changes.md (accumulated diffs)
        ├── watcher.pid
        └── queue.lock
```

### Key Components

**Commands (cmd/):**
- `watch.go` - Long-running watcher process that monitors files, generates diffs, appends to queue with debouncing
- `hook.go` - Claude Code hook integration (`hook start`, `hook prompt`, `hook stop`)
- `install.go` / `uninstall.go` - Manages hooks in `~/.claude/settings.json`
- `status.go` - Shows watcher status for a session
- `clear.go` - Clears pending changes

**Internal Packages (internal/):**
- `watcher/` - File system watcher using fsnotify with debouncing and ignore pattern filtering
- `differ/` - Diff generation with SHA256 state tracking, LCS algorithm for line-based diffs
- `queue/` - Thread-safe pending changes file management with file locking
- `config/` - Optional `~/.pair/config.yaml` loading with default ignore patterns

**Platform-Specific Code:**
- `cmd/process_unix.go` - Linux/macOS process management (signal handling, process groups)
- `cmd/process_windows.go` - Windows process management
- `internal/queue/lock_unix.go` / `lock_windows.go` - Platform-specific file locking

### Session State

Each Claude session gets its own directory:
- Linux/macOS: `/tmp/pair/<session-id>/`
- Windows: `%TEMP%\pair\<session-id>\`

## Tech Stack

- Go 1.23+
- Cobra (CLI framework)
- fsnotify (file watching)
- yaml.v3 (configuration)

## Development Workflow

```bash
go build -o pair     # Build
./pair install       # Install hooks into Claude settings
./pair status --session-id <id>  # Verify status
```
