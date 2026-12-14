// SPDX-License-Identifier: Apache-2.0

//go:build linux

package render

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"syscall"
	"time"
)

func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// killProfileProcesses kills processes started with --user-data-dir=dir
// (browser helpers that outlived the browser), scanning /proc until it
// finds none for a few passes.
func killProfileProcesses(dir string) {
	want := []byte("--user-data-dir=" + dir)
	deadline := time.Now().Add(2 * time.Second)
	for quiet := 0; quiet < 3 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return
		}
		found := 0
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err != nil || pid == os.Getpid() {
				continue
			}
			cmd, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
			if err != nil {
				continue
			}
			for arg := range bytes.SplitSeq(cmd, []byte{0}) {
				if bytes.Equal(arg, want) {
					_ = syscall.Kill(pid, syscall.SIGKILL)
					found++
					break
				}
			}
		}
		if found == 0 {
			quiet++
		} else {
			quiet = 0
		}
	}
}

// guardBrowser does nothing on Linux: chromedp gives the browser
// PR_SET_PDEATHSIG, which kills it when this process dies, and the
// browser also exits when its DevTools pipe closes (doc.go).
func guardBrowser(string, *slog.Logger) (stop func()) { return func() {} }
