// SPDX-License-Identifier: Apache-2.0

//go:build windows

package render

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

func pidAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

// killProfileProcesses does nothing here: the browser exits when its
// DevTools pipe closes (see doc.go).
func killProfileProcesses(string) {}

// guardBrowser does nothing on Windows: see killProfileProcesses.
func guardBrowser(string, *slog.Logger) (stop func()) { return func() {} }
