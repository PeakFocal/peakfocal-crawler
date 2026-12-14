// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func buildBinary(t *testing.T, dir, pkg, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(dir, name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, pkg)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	b, err := cmd.CombinedOutput()
	require.NoError(t, err, string(b))
	return out
}

var progressRE = regexp.MustCompile(`^running: (\d+) done`)

// TestKillAndResume is the Phase 1 crash-safety criterion, run against
// the real binaries: start the standalone fixture, crawl it with the
// CLI, kill the CLI process outright mid-crawl, then resume the file and
// check the crawl finishes with every page exactly once and that at most
// about two seconds of results were lost.
func TestKillAndResume(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binaries")
	}
	bin := t.TempDir()
	cli := buildBinary(t, bin, "github.com/PeakFocal/peakfocal-crawler/cmd/peakfocal", "peakfocal")
	fix := buildBinary(t, bin, "github.com/PeakFocal/peakfocal-crawler/cmd/fixture", "fixture")
	const pages = 3000
	const rate = 300.0

	ctx := t.Context()
	fixCmd := exec.CommandContext(ctx, fix, "-addr", "127.0.0.1:0", "-external-addr", "127.0.0.1:0", "-generated", strconv.Itoa(pages))
	fixOut, err := fixCmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, fixCmd.Start())
	t.Cleanup(func() { _ = fixCmd.Process.Kill(); _ = fixCmd.Wait() })
	line, err := bufio.NewReader(fixOut).ReadString('\n')
	require.NoError(t, err)
	base := strings.TrimPrefix(strings.Fields(line)[0], "main=")

	file := filepath.Join(t.TempDir(), "killed.peakfocal")
	crawl := exec.CommandContext(ctx, cli, "crawl", base+"/gen/0", "-o", file, "--include", "/gen/", "--no-external",
		"--workers", "10", "--per-host", "10", "--rate", strconv.Itoa(int(rate)))
	stderr, err := crawl.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, crawl.Start())
	sc := bufio.NewScanner(stderr)
	var reported int
	var reportedAt time.Time
	for sc.Scan() {
		if m := progressRE.FindStringSubmatch(sc.Text()); m != nil {
			reported, _ = strconv.Atoi(m[1])
			reportedAt = time.Now()
			if reported >= 600 {
				break
			}
		}
	}
	require.GreaterOrEqual(t, reported, 600, "progress lines on stderr")
	killedAt := time.Now()
	require.NoError(t, crawl.Process.Kill(), "kill the CLI outright (SIGKILL on Unix)")
	go func() { _, _ = io.Copy(io.Discard, stderr) }()
	_ = crawl.Wait()

	count := func(filters ...string) int64 {
		t.Helper()
		args := []string{"query", file, "--count", "--limit", "1", "--json"}
		for _, f := range filters {
			args = append(args, "--filter", f)
		}
		out, err := exec.CommandContext(ctx, cli, args...).Output()
		require.NoError(t, err)
		var res query.Result
		require.NoError(t, json.Unmarshal(out, &res))
		return res.Total
	}
	committed := count("state=done")
	// Results done by the moment of the kill, estimated from the last
	// progress line and the rate cap.
	doneAtKill := float64(reported) + rate*killedAt.Sub(reportedAt).Seconds()
	lostSeconds := (doneAtKill - float64(committed)) / rate
	t.Logf("killed after %d reported done; %d committed; at most %.2f s of results lost", reported, committed, lostSeconds)
	assert.LessOrEqual(t, lostSeconds, 2.0, "crash safety: at most 2 seconds of results lost")
	assert.Less(t, committed, int64(pages), "killed before the end")

	resume := exec.CommandContext(ctx, cli, "resume", file, "--json", "-q")
	out, err := resume.Output()
	require.NoError(t, err, string(out))
	assert.Equal(t, int64(pages), count("state=done", "url^="+base+"/gen/"), "every page fetched")
	assert.Equal(t, int64(pages), count("url^="+base+"/gen/"), "no duplicate URLs")
	assert.Zero(t, count("state:in:queued,fetching,failed"))
}
