// SPDX-License-Identifier: Apache-2.0

//go:build chrome && windows

package render

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
)

// browserProcesses lists processes whose command line contains marker,
// using CIM through PowerShell (available on every supported Windows).
// PowerShell's own command line contains the marker, so its $PID is
// excluded.
func browserProcesses(marker string) ([]int, error) {
	script := "Get-CimInstance Win32_Process | Where-Object { $_.ProcessId -ne $PID -and $_.CommandLine -and $_.CommandLine.Contains('" +
		strings.ReplaceAll(marker, "'", "''") + "') } | ForEach-Object { $_.ProcessId }"
	out, err := exec.CommandContext(context.Background(), "powershell", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, line := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(line); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

func processAlive(pid int) bool {
	out, err := exec.CommandContext(context.Background(), "tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH", "/FO", "CSV").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "\""+strconv.Itoa(pid)+"\"")
}
