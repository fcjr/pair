# Implementation Tracker

## Phase 1: Project Setup
- [ ] Update `go.mod` with dependencies (fsnotify, cobra, go-diff, yaml.v3)
- [ ] Create `main.go` with cobra root command
- [ ] Create `cmd/root.go` with root command setup

## Phase 2: Core Infrastructure
- [ ] Create `internal/queue/queue.go`
  - [ ] `GetSessionDir(sessionID)` - returns `os.TempDir()/pair/<session-id>/` (cross-platform)
  - [ ] `Append(sessionID, diff)` - append diff to pending-changes.md
  - [ ] `Read(sessionID)` - read all pending diffs
  - [ ] `Clear(sessionID)` - clear the queue file
  - [ ] `WritePID(sessionID, pid)` - write watcher PID
  - [ ] `ReadPID(sessionID)` - read watcher PID
  - [ ] `Cleanup(sessionID)` - remove session directory

## Phase 3: File Watcher
- [ ] Create `internal/watcher/watcher.go`
  - [ ] `New(dir string, ignore []string)` - create watcher
  - [ ] `Start()` - begin watching (recursive)
  - [ ] `Stop()` - clean shutdown
  - [ ] Debounce events (100ms)
  - [ ] Filter ignored patterns
  - [ ] Emit file change events via channel

## Phase 4: Diff Generation
- [ ] Create `internal/differ/differ.go`
  - [ ] `Tracker` struct - tracks file states (content hash)
  - [ ] `Snapshot(dir)` - capture initial file states
  - [ ] `Diff(path)` - generate unified diff for changed file
  - [ ] Handle new files (show full content as additions)
  - [ ] Handle deleted files (show full content as deletions)
  - [ ] Handle modified files (unified diff)
  - [ ] Skip binary files
  - [ ] Truncate large diffs (500 lines default)

## Phase 5: Watch Command
- [ ] Create `cmd/watch.go`
  - [ ] `--session-id` flag (required)
  - [ ] `--dir` flag (defaults to cwd)
  - [ ] Initialize watcher and differ
  - [ ] On file change: generate diff, append to queue
  - [ ] Handle SIGTERM/SIGINT for clean shutdown
  - [ ] Write PID file on start

## Phase 6: Hook Commands
- [ ] Create `cmd/hook.go`
  - [ ] `hook start` subcommand
    - [ ] Read `$CLAUDE_SESSION_ID` and `$CLAUDE_PROJECT_DIR`
    - [ ] Fork `pair watch` as background process
    - [ ] Exit immediately (don't block Claude)
  - [ ] `hook prompt` subcommand
    - [ ] Read `$CLAUDE_SESSION_ID`
    - [ ] Read pending diffs from queue
    - [ ] Output formatted diffs to stdout
    - [ ] Clear the queue
  - [ ] `hook stop` subcommand
    - [ ] Read `$CLAUDE_SESSION_ID`
    - [ ] Read PID from session dir
    - [ ] Send SIGTERM to watcher process
    - [ ] Cleanup session directory

## Phase 7: Utility Commands
- [ ] Create `cmd/status.go`
  - [ ] `--session-id` flag
  - [ ] Check if watcher is running (PID file + process exists)
  - [ ] Show pending diff count
- [ ] Create `cmd/clear.go`
  - [ ] `--session-id` flag
  - [ ] Clear pending diffs for session

## Phase 8: Install Command
- [ ] Create `cmd/install.go`
  - [ ] Read existing `~/.claude/settings.json` (or create new)
  - [ ] Merge hook configuration
  - [ ] Write updated settings
  - [ ] Detect binary path (use absolute path in hooks)
  - [ ] Print success message with next steps

## Phase 9: Configuration (Optional)
- [ ] Create `internal/config/config.go`
  - [ ] Load `~/.pair/config.yaml` if exists
  - [ ] Default ignore patterns
  - [ ] Configurable debounce_ms
  - [ ] Configurable max_diff_lines

## Phase 10: Testing & Polish
- [ ] Manual test: build and install
- [ ] Manual test: start Claude session, verify watcher starts
- [ ] Manual test: edit file externally, verify diff appears
- [ ] Manual test: rapid saves (debouncing)
- [ ] Manual test: large file changes (truncation)
- [ ] Manual test: multiple sessions simultaneously
- [ ] Add error handling for edge cases
- [ ] Add logging (optional, for debugging)

## Phase 11: Cross-Platform Verification
- [ ] Test on Linux
- [ ] Test on macOS
- [ ] Test on Windows
- [ ] Verify temp directory paths work correctly
- [ ] Verify process termination works (SIGTERM on Unix, Kill on Windows)
- [ ] Build binaries for all platforms: `GOOS=linux`, `GOOS=darwin`, `GOOS=windows`
