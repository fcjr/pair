//go:build !windows

package queue

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/fcjr/pair/internal/config"
)

func acquireLock(lockPath string) (*os.File, error) {
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open lock file: %w", err)
	}

	// Try to acquire exclusive lock with timeout
	deadline := time.Now().Add(config.LockTimeout)
	for {
		err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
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
		syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		lockFile.Close()
	}
}
