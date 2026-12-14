// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !windows

package render

import (
	"errors"
	"log/slog"
	"syscall"
)

func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// killProfileProcesses kills processes started with --user-data-dir=dir
// (a browser that outlived its crawler, and its helpers). Chrome on macOS
// does not exit when its DevTools pipe closes, so this is what ends it
// after a crawler that was killed (doc.go). macOS has no /proc, so it
// lists processes with ps.
func killProfileProcesses(dir string) { killProfileProcessesPS(dir) }

// guardBrowser starts the process that kills the browser using profile
// dir if this process dies without stopping it; the returned stop ends
// the guard. If the guard cannot start, it logs why and carries on
// without one: the next start still sweeps what a killed crawler left.
func guardBrowser(dir string, log *slog.Logger) (stop func()) {
	stop, err := startGuard(dir)
	if err != nil {
		log.Warn("the browser will not be stopped if this process is killed", "error", err)
		return func() {}
	}
	return stop
}
