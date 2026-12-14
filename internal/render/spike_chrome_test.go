// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package render

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

// TestSpikeRenderAndExit is the Phase 0 chromedp spike: launch the
// installed browser headless, render a page built entirely by JavaScript,
// shut down, and check no browser process is left. It runs twice: once
// with a graceful close and once by cancelling the allocator context, the
// path a stopped crawl takes.
func TestSpikeRenderAndExit(t *testing.T) {
	for _, graceful := range []bool{true, false} {
		name := "cancel"
		if graceful {
			name = "graceful"
		}
		t.Run(name, func(t *testing.T) { spike(t, graceful) })
	}
}

func spike(t *testing.T, graceful bool) {
	bin, err := FindBrowser(context.Background(), HostSystem(runtime.GOOS), "")
	if err != nil {
		t.Fatalf("rendering tests need a browser: %v (set %s)", err, EnvBrowser)
	}
	site := fixturesite.NewServer(t, nil)
	profile := t.TempDir() // unique marker in every browser process's command line

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(bin),
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(412, 732),
	)
	if os.Getenv(EnvNoSandbox) == "1" {
		opts = append(opts, chromedp.NoSandbox)
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer allocCancel()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	runCtx, runCancel := context.WithTimeout(ctx, 30*time.Second)
	defer runCancel()
	require.NoError(t, chromedp.Do(runCtx,
		chromedp.Navigate(site.URL+"/js/app"),
		chromedp.WaitVisible(chromedp.CSS("#root h1")),
	))
	title, err := chromedp.Run(runCtx, chromedp.Title())
	require.NoError(t, err)
	h1, err := chromedp.Run(runCtx, chromedp.Text(chromedp.CSS("#root h1")))
	require.NoError(t, err)
	body, err := chromedp.Run(runCtx, chromedp.Text(chromedp.CSS("#root")))
	require.NoError(t, err)
	require.Equal(t, "Client-side app", title, "title set by JavaScript")
	require.Equal(t, "Client-side app", h1)
	require.Contains(t, body, "exists only after JavaScript runs")

	proc := chromedp.FromContext(ctx).Browser.Process()
	require.NotNil(t, proc)
	pid := proc.Pid
	before, err := browserProcesses(profile)
	require.NoError(t, err)
	require.Contains(t, before, pid, "process scan must see the browser it launched")
	t.Logf("browser %s pid %d, %d processes with the profile marker", bin, pid, len(before))

	if graceful {
		require.NoError(t, chromedp.Cancel(ctx))
	}
	allocCancel()

	// A CIM scan through PowerShell can take seconds on a cold Windows
	// runner, so allow more time there.
	wait := 5 * time.Second
	if runtime.GOOS == "windows" {
		wait = 20 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		left, err := browserProcesses(profile)
		require.NoError(t, err)
		if len(left) == 0 && !processAlive(pid) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("browser processes left behind: %v (root %d alive: %v)", left, pid, processAlive(pid))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// containsMarker reports whether a command line names the profile dir.
func containsMarker(cmdline, marker string) bool {
	return strings.Contains(cmdline, marker)
}
