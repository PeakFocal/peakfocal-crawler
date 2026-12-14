// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/stretchr/testify/require"
)

// TestGridFrameRate measures how smoothly the virtualised grid scrolls
// over a 1,000,000-row result. It loads the harness of frontend/bench
// (pnpm bench:build writes frontend/bench-dist; PEAKFOCAL_GRIDBENCH_DIR
// names it) in headless Chromium (PEAKFOCAL_BROWSER, or chromedp's
// discovery) and runs it with the back end answering after several
// delays. It is a proxy for the desktop app's webview (WebKitGTK on
// Linux): the grid code is the same, the engine is not. Results are
// logged; docs/BENCHMARKS.md records a run.
func TestGridFrameRate(t *testing.T) {
	dir := os.Getenv("PEAKFOCAL_GRIDBENCH_DIR")
	if dir == "" {
		t.Skip("set PEAKFOCAL_GRIDBENCH_DIR to frontend/bench-dist")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.WindowSize(1440, 900))
	if b := os.Getenv("PEAKFOCAL_BROWSER"); b != "" {
		opts = append(opts, chromedp.ExecPath(b))
	}
	actx, cancelA := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelA()
	ctx, cancel := chromedp.NewContext(actx)
	defer cancel()
	// The first Run starts the browser; its context must not time out.
	_, err := chromedp.Run(ctx, chromedp.Navigate("about:blank"))
	require.NoError(t, err)

	for _, latency := range []int{1, 30, 120} {
		_, err := chromedp.Run(ctx, chromedp.Navigate(fmt.Sprintf("%s/index.html?latency=%d", srv.URL, latency)))
		require.NoError(t, err)
		ready := false
		for deadline := time.Now().Add(20 * time.Second); !ready; time.Sleep(100 * time.Millisecond) {
			require.True(t, time.Now().Before(deadline), "the harness did not show rows")
			ready, err = chromedp.Run(ctx, chromedp.Evaluate[bool]("benchReady()"))
			require.NoError(t, err)
		}
		for _, run := range []struct{ name, js string }{
			{"idle", "idle(3)"},
			{"fling 20 rows a frame", "runBench('fling', 6, 600)"},
			{"fling 100 rows a frame", "runBench('fling', 6, 3000)"},
			{"jumps every 400 ms", "runBench('jumps', 8, 0, 400)"},
		} {
			rctx, cancelR := context.WithTimeout(ctx, 2*time.Minute)
			res, err := chromedp.Run(rctx, chromedp.Evaluate[json.RawMessage](run.js, chromedp.EvalAwaitPromise))
			cancelR()
			require.NoError(t, err, run.name)
			t.Logf("latency %3d ms  %-24s %s", latency, run.name, res)
		}
	}
}
