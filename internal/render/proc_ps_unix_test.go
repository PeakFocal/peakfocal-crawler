// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package render

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stand starts a stand-in for a browser that never exits by itself, as
// Chrome on macOS does not when its pipe closes: a shell loop started
// with --user-data-dir=dir. It is killed when the test ends.
func stand(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	c := exec.CommandContext(context.Background(), "/bin/sh", "-c", "while :; do sleep 1; done", "--user-data-dir="+dir)
	require.NoError(t, c.Start())
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	return c
}

func gone(t *testing.T, dir string, within time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		pids, err := profileProcesses(dir)
		require.NoError(t, err)
		if len(pids) == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestHasArg(t *testing.T) {
	const arg = "--user-data-dir=/tmp/p-1"
	for _, cmd := range []string{arg, "chrome " + arg, arg + " about:blank", "chrome --a " + arg + " --b"} {
		assert.True(t, hasArg(cmd, arg), cmd)
	}
	for _, cmd := range []string{"", "chrome", "chrome --user-data-dir=/tmp/p-10", "chrome x" + arg, "chrome " + arg + "0"} {
		assert.False(t, hasArg(cmd, arg), cmd)
	}
	assert.True(t, hasArg("chrome --user-data-dir=/tmp/p-10 "+arg, arg), "a longer name earlier does not hide a match")
}

func TestKillProfileProcessesPS(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	mine, theirs := stand(t, dir), stand(t, other)
	pids, err := profileProcesses(dir)
	require.NoError(t, err)
	assert.Equal(t, []int{mine.Process.Pid}, pids)

	killProfileProcessesPS(dir)
	assert.True(t, gone(t, dir, 2*time.Second), "the profile's process was killed")
	other2, err := profileProcesses(other)
	require.NoError(t, err)
	assert.Equal(t, []int{theirs.Process.Pid}, other2, "another profile's process is left alone")
}

// TestGuardKillsOnStop covers the guard's stop path: closing the pipe
// wakes it, and it kills what still runs under the profile.
func TestGuardKillsOnStop(t *testing.T) {
	dir := t.TempDir()
	stand(t, dir)
	stop, err := startGuard(dir)
	require.NoError(t, err)
	time.Sleep(200 * time.Millisecond)
	pids, err := profileProcesses(dir)
	require.NoError(t, err)
	require.Len(t, pids, 1, "the guard keeps waiting while the pipe is open, and does not list itself under the profile")
	stop()
	stop() // a second call does nothing
	assert.True(t, gone(t, dir, 3*time.Second))
}

// TestGuardOutlivesKilledParent is the point of the guard: a process
// that started a browser stand-in is SIGKILLed, and the stand-in dies
// with it. With mode "plain" (no guard) the stand-in survives, which
// shows the check can fail.
func TestGuardOutlivesKilledParent(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		survivors bool
	}{{"plain", true}, {"guard", false}} {
		t.Run(tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			t.Cleanup(func() { killProfileProcessesPS(dir) })
			h := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestGuardHelper$")
			h.Env = append(os.Environ(), "RENDER_GUARD_HELPER_DIR="+dir, "RENDER_GUARD_HELPER_MODE="+tc.mode)
			out, err := h.StdoutPipe()
			require.NoError(t, err)
			require.NoError(t, h.Start())
			line, err := bufio.NewReader(out).ReadString('\n')
			require.NoError(t, err)
			require.Equal(t, "ready", strings.TrimSpace(line))
			pids, err := profileProcesses(dir)
			require.NoError(t, err)
			require.NotEmpty(t, pids, "the stand-in runs before the kill")

			require.NoError(t, h.Process.Signal(syscall.SIGKILL))
			_ = h.Wait()
			if tc.survivors {
				time.Sleep(1500 * time.Millisecond)
				left, err := profileProcesses(dir)
				require.NoError(t, err)
				assert.NotEmpty(t, left, "without a guard the stand-in outlives its parent")
				return
			}
			assert.True(t, gone(t, dir, 5*time.Second), "the guard killed the stand-in after its parent was killed")
		})
	}
}

// TestGuardHelper is the process TestGuardOutlivesKilledParent kills: it
// starts a stand-in (and, in guard mode, the guard), reports ready and
// waits to be killed. It does nothing in an ordinary test run.
func TestGuardHelper(t *testing.T) {
	dir := os.Getenv("RENDER_GUARD_HELPER_DIR")
	if dir == "" {
		t.Skip("helper process of TestGuardOutlivesKilledParent")
	}
	if os.Getenv("RENDER_GUARD_HELPER_MODE") == "guard" {
		_, err := startGuard(dir)
		require.NoError(t, err)
	}
	c := exec.CommandContext(context.Background(), "/bin/sh", "-c", "while :; do sleep 1; done", "--user-data-dir="+dir)
	require.NoError(t, c.Start())
	_, err := os.Stdout.WriteString("ready\n")
	require.NoError(t, err)
	select {} // until SIGKILL
}
