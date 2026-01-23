//go:build windows

package state

import (
	"fmt"
	"os"
	"time"

	"github.com/fcjr/pair/internal/config"
	"golang.org/x/sys/windows"
)

func acquireLock(lockPath string) (*os.File, error) {
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open lock file: %w", err)
	}

	// Try to acquire exclusive lock with timeout using Windows LockFileEx
	deadline := time.Now().Add(config.LockTimeout)
	for {
		// LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY = 0x03
		ol := &windows.Overlapped{}
		err := windows.LockFileEx(
			windows.Handle(lockFile.Fd()),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0,
			1,
			0,
			ol,
		)
		if err == nil {
			return lockFile, nil
		}

		if time.Now().After(deadline) {
			lockFile.Close()
			return nil, fmt.Errorf("timeout acquiring lock")
		}

		time.Sleep(config.LockRetryInterval)
	}
}

func releaseLock(lockFile *os.File) {
	if lockFile != nil {
		ol := &windows.Overlapped{}
		windows.UnlockFileEx(windows.Handle(lockFile.Fd()), 0, 1, 0, ol)
		lockFile.Close()
	}
}
