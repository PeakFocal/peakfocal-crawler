// SPDX-License-Identifier: Apache-2.0

//go:build chrome && darwin

package render

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// browserProcesses lists processes whose command line contains marker.
func browserProcesses(marker string) ([]int, error) {
	out, err := exec.CommandContext(context.Background(), "ps", "-axww", "-o", "pid=,stat=,command=").Output()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[1], "Z") || !containsMarker(line, marker) {
			continue
		}
		if pid, err := strconv.Atoi(f[0]); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
