// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"
	"os"
)

// ErrLocked is returned when another process (or another Store in this
// one) has the crawl file open read-write.
var ErrLocked = errors.New("crawl file is open read-write elsewhere")

// LockSuffix names the lock file beside a crawl file.
const LockSuffix = ".lock"

// acquireLock takes an exclusive, non-blocking OS lock on path+LockSuffix.
// The operating system releases it when the process exits, so a crash
// never leaves a stale lock behind.
func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path+LockSuffix, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return f, nil
}
