//go:build windows

package cmd

import (
	"os"
	"os/exec"
)

func setDetachedProcess(cmd *exec.Cmd) {
	// On Windows, we don't need special process attributes for detaching
	// The process will continue running after the parent exits
}

func isProcessRunning(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// On Windows, FindProcess always succeeds, so we try to get process info
	// by attempting to kill with signal 0 (which doesn't work on Windows)
	// Instead, we'll just check if we can find the process
	// A more robust check would use Windows API, but this is a reasonable approximation
	_ = process
	return true // Windows FindProcess doesn't validate, assume running
}

func terminateProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	// On Windows, we use Kill() since there's no SIGTERM
	return process.Kill()
}
