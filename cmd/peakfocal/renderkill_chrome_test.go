// SPDX-License-Identifier: Apache-2.0

//go:build chrome && !windows

package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// processesWith lists processes whose command line contains marker, from
// ps (Linux and macOS), ignoring zombies.
func processesWith(t *testing.T, marker string) []string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "ps", "-eo", "pid=,stat=,args=").Output()
	require.NoError(t, err)
	var found []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[1], "Z") || !strings.Contains(line, marker) {
			continue
		}
		found = append(found, f[0]+" "+strings.Join(f[2:], " "))
	}
	return found
}

// killWith kills the processes whose command line contains marker. A
// test that finds survivors would otherwise leave them running on the
// machine of whoever ran it.
func killWith(t *testing.T, marker string) {
	t.Helper()
	for _, p := range processesWith(t, marker) {
		if pid, err := strconv.Atoi(strings.Fields(p)[0]); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

var renderedRE = regexp.MustCompile(`, (\d+) rendered`)

// startRenderingCrawl starts the CLI rendering the fixture's generated
// pages with TMPDIR set to tmp, waits until it reports rendered pages and
// its browser is visible, and returns the command.
func startRenderingCrawl(t *testing.T, cli, base, file, tmp string) (*exec.Cmd, []string) {
	t.Helper()
	crawl := exec.CommandContext(t.Context(), cli, "crawl", base+"/gen/0", "-o", file, "--include", "/gen/", "--no-external",
		"--render", "all", "--render-tabs", "2", "--workers", "4", "--rate", "20")
	crawl.Env = append(os.Environ(), "TMPDIR="+tmp)
	t.Cleanup(func() { killWith(t, tmp) })
	stderr, err := crawl.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, crawl.Start())
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		if m := renderedRE.FindStringSubmatch(sc.Text()); m != nil {
			if n, _ := strconv.Atoi(m[1]); n >= 3 {
				break
			}
		}
	}
	go func() {
		for sc.Scan() {
		}
	}()
	procs := processesWith(t, tmp)
	require.NotEmpty(t, procs, "the browser started by the CLI must be visible before the test kills it")
	return crawl, procs
}

// profiles lists the throwaway browser profiles in dir (Chrome may leave
// temporary files of its own there too, which are not checked).
func profiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), brand.Binary+"-render-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func waitGone(t *testing.T, marker string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		left := processesWith(t, marker)
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("browser processes survived the CLI: %v", left)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestNoBrowserSurvivesTheCLI is R9 end to end: SIGKILL of the CLI while
// it renders leaves no browser process (the DevTools pipe closes, and on
// Linux PR_SET_PDEATHSIG fires), a resume removes the dead run's profile,
// and an interrupt (Ctrl-C) closes the browser too.
func TestNoBrowserSurvivesTheCLI(t *testing.T) {
	bin := t.TempDir()
	cli := buildBinary(t, bin, "github.com/PeakFocal/peakfocal-crawler/cmd/peakfocal", "peakfocal")
	fix := buildBinary(t, bin, "github.com/PeakFocal/peakfocal-crawler/cmd/fixture", "fixture")
	fixCmd := exec.CommandContext(t.Context(), fix, "-addr", "127.0.0.1:0", "-external-addr", "127.0.0.1:0", "-generated", "40")
	fixOut, err := fixCmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, fixCmd.Start())
	t.Cleanup(func() { _ = fixCmd.Process.Kill(); _ = fixCmd.Wait() })
	line, err := bufio.NewReader(fixOut).ReadString('\n')
	require.NoError(t, err)
	base := strings.TrimPrefix(strings.Fields(line)[0], "main=")

	t.Run("SIGKILL", func(t *testing.T) {
		tmp := t.TempDir()
		file := filepath.Join(t.TempDir(), "killed.peakfocal")
		crawl, procs := startRenderingCrawl(t, cli, base, file, tmp)
		t.Logf("%d browser processes before the kill", len(procs))
		require.NoError(t, crawl.Process.Signal(syscall.SIGKILL))
		_ = crawl.Wait()
		waitGone(t, tmp, 5*time.Second)
		require.NotEmpty(t, profiles(t, tmp), "a killed CLI cannot remove its profile")

		// A resume removes the stale profile and finishes the crawl.
		resume := exec.CommandContext(t.Context(), cli, "resume", file, "-q", "--json")
		resume.Env = append(os.Environ(), "TMPDIR="+tmp)
		out, err := resume.CombinedOutput()
		require.NoError(t, err, string(out))
		waitGone(t, tmp, 5*time.Second)
		assert.Empty(t, profiles(t, tmp), "profiles of dead runs are swept and the resume removed its own")
	})

	t.Run("interrupt", func(t *testing.T) {
		tmp := t.TempDir()
		file := filepath.Join(t.TempDir(), "stopped.peakfocal")
		crawl, _ := startRenderingCrawl(t, cli, base, file, tmp)
		require.NoError(t, crawl.Process.Signal(os.Interrupt))
		done := make(chan error, 1)
		go func() { done <- crawl.Wait() }()
		select {
		case err := <-done:
			t.Logf("the CLI exited after the interrupt: %v", err)
		case <-time.After(15 * time.Second):
			_ = crawl.Process.Kill()
			t.Fatal("the CLI did not exit after an interrupt")
		}
		waitGone(t, tmp, 5*time.Second)
		assert.Empty(t, profiles(t, tmp), "a clean exit removes the profile")
	})
}
