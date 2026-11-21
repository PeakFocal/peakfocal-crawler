// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !windows

package render

import (
	"errors"
	"syscall"
)

func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// killProfileProcesses does nothing here: the browser exits when its
// DevTools pipe closes (see doc.go), and macOS has no /proc to scan.
func killProfileProcesses(string) {}
