//go:build windows

package queue

import (
	"fmt"
	"os"
	"time"
)

func acquireLock(lockPath string) (*os.File, error) {
	// On Windows, we use exclusive file creation as a simple lock mechanism
	deadline := time.Now().Add(5 * time.Second)
	for {
		lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0644)
		if err == nil {
			return lockFile, nil
		}

		if !os.IsExist(err) {
			return nil, fmt.Errorf("failed to create lock file: %w", err)
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timeout acquiring lock")
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func releaseLock(lockFile *os.File) {
	if lockFile != nil {
		name := lockFile.Name()
		lockFile.Close()
		os.Remove(name)
	}
}
