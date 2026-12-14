// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package render

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

// waitNoBrowser fails unless every process started with a profile under
// dir has exited within the deadline.
func waitNoBrowser(t *testing.T, dir string) {
	t.Helper()
	wait := 5 * time.Second
	if runtime.GOOS == "windows" {
		wait = 20 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		left, err := browserProcesses(dir)
		require.NoError(t, err)
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("browser processes left behind: %v", left)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func newLifetimePool(t *testing.T, ctx context.Context) (*Pool, string) {
	t.Helper()
	dir := t.TempDir()
	noSandbox := os.Getenv(EnvNoSandbox) == "1"
	p, err := Start(ctx, Options{BrowserPath: testBrowser(t), TempDir: dir, NoSandbox: noSandbox,
		Policy: netpolicy.New(config.PolicyLocal, netpolicy.Options{})})
	require.NoError(t, err)
	before, err := browserProcesses(dir)
	require.NoError(t, err)
	require.NotEmpty(t, before, "the scan must see the browser it started")
	if runtime.GOOS == "linux" && !noSandbox {
		for _, pid := range before {
			cmd, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
			if err == nil {
				assert.NotContains(t, string(cmd), "--no-sandbox", "the sandbox stays on unless the explicit flag is set")
			}
		}
	}
	return p, dir
}

func TestPoolLeavesNoProcess(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 20 * time.Second})

	t.Run("close", func(t *testing.T) {
		p, dir := newLifetimePool(t, t.Context())
		res, err := p.Render(t.Context(), Request{URL: site.URL + "/about"})
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		require.NoError(t, p.Close())
		waitNoBrowser(t, dir)
		entries, _ := os.ReadDir(dir)
		assert.Empty(t, entries, "the profile is removed")
	})

	t.Run("context cancelled mid-render", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		p, dir := newLifetimePool(t, ctx)
		done := make(chan error, 1)
		go func() {
			_, err := p.Render(ctx, Request{URL: site.URL + "/slow/page"})
			done <- err
		}()
		time.Sleep(700 * time.Millisecond)
		cancel()
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(5 * time.Second):
			t.Fatal("render did not return after cancel")
		}
		waitNoBrowser(t, dir)
		require.NoError(t, p.Close())
	})

}
