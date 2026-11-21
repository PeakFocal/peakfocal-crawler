// SPDX-License-Identifier: Apache-2.0

//go:build chrome && linux

package render

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// browserProcesses scans /proc for processes whose command line contains
// marker. Zombies are ignored: they hold no resources and vanish once reaped.
func browserProcesses(marker string) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		cmd, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil {
			continue // exited while scanning
		}
		if !containsMarker(strings.ReplaceAll(string(cmd), "\x00", " "), marker) {
			continue
		}
		if isZombie(pid) {
			continue
		}
		out = append(out, pid)
	}
	return out, nil
}

func isZombie(pid int) bool {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return true
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	return i < 0 || i+2 >= len(s) || s[i+2] == 'Z'
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	return !isZombie(pid)
}
