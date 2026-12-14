// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package render

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

func testBrowser(t *testing.T) string {
	t.Helper()
	bin, err := FindBrowser(context.Background(), HostSystem(runtime.GOOS), "")
	if err != nil {
		t.Fatalf("rendering tests need a browser: %v (set %s)", err, EnvBrowser)
	}
	return bin
}

// fetchRaw gets a fixture page the way the crawler does, for the
// document the browser is given.
func fetchRaw(t *testing.T, u string) Request {
	t.Helper()
	f, err := httpGet(t, nil, u)
	require.NoError(t, err)
	return Request{URL: u, Status: f.status, Header: f.header, Body: f.body}
}

func startPool(t *testing.T, ctx context.Context, o Options) *Pool {
	t.Helper()
	o.BrowserPath = testBrowser(t)
	o.TempDir = t.TempDir()
	o.NoSandbox = os.Getenv(EnvNoSandbox) == "1"
	if o.Policy == nil {
		o.Policy = netpolicy.New(config.PolicyLocal, netpolicy.Options{})
	}
	p, err := Start(ctx, o)
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestPoolRendersFixturePages(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	allow := func(_ context.Context, u *url.URL) (bool, string) {
		if strings.HasPrefix(u.Path, "/private/") {
			return false, "line 5: Disallow: /private/"
		}
		return true, ""
	}
	p := startPool(t, t.Context(), Options{Tabs: 2, BlockMedia: true, Allow: allow, Screenshot: true})

	t.Run("built by JavaScript", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/app"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Contains(t, res.HTML, "<title>Client-side app</title>")
		assert.Contains(t, res.HTML, "exists only after JavaScript runs")
		assert.True(t, strings.HasPrefix(res.HTML, "<!DOCTYPE html>"), res.HTML[:40])
		assert.Equal(t, site.URL+"/js/app", res.FinalURL)
		assert.Positive(t, res.LoadMS)
		assert.NotEmpty(t, res.BrowserVersion)
		assert.Equal(t, "mobile", res.Viewport)
		assert.NotEmpty(t, res.Screenshot)
		var ax AXTree
		require.NoError(t, json.Unmarshal(res.AXTree, &ax))
		var heading bool
		for _, n := range ax.Nodes {
			if n.Role == "heading" && n.Name == "Client-side app" {
				heading = true
			}
		}
		assert.True(t, heading, "the accessibility tree has the rendered heading")
	})
	t.Run("console errors", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/console-error"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Equal(t, 2, res.ConsoleErrors, "%+v", res.Console)
		var texts []string
		for _, c := range res.Console {
			texts = append(texts, c.Text)
		}
		assert.Contains(t, strings.Join(texts, "\n"), "deliberate console error")
		assert.Contains(t, strings.Join(texts, "\n"), "deliberate uncaught error")
	})
	t.Run("robots.txt blocks a subresource", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/blocked-resource"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Equal(t, 1, res.BlockedRequests, "%+v", res.Requests)
		require.NotEmpty(t, res.Requests)
		assert.Equal(t, OutcomeBlocked, res.Requests[0].Outcome)
		assert.Contains(t, res.Requests[0].Reason, ReasonRobots)
		assert.Contains(t, res.Requests[0].URL, "/private/tracker.js")
	})
	t.Run("images skipped", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/images/gallery"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Zero(t, res.BlockedRequests)
		skipped := 0
		for _, r := range res.Requests {
			if r.Outcome == OutcomeSkipped {
				skipped++
			}
		}
		assert.Positive(t, skipped)
	})
	t.Run("content fetched after load", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/fetch-content"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Contains(t, res.HTML, "Text fetched from the API after load.")
	})
	t.Run("dialog dismissed", func(t *testing.T) {
		start := time.Now()
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/alert"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		assert.Less(t, time.Since(start), 5*time.Second, "the dialog did not stall the page")
		assert.Contains(t, res.HTML, "<title>After the dialog</title>")
		require.NotEmpty(t, res.Console)
		assert.Equal(t, "dialog", res.Console[0].Type)
		assert.Contains(t, res.Console[0].Text, "fixture: dialog")
	})
	t.Run("late content within the wait cap", func(t *testing.T) {
		res, err := p.Render(t.Context(), fetchRaw(t, site.URL+"/js/slow-render"))
		require.NoError(t, err)
		require.Equal(t, StatusOK, res.Status, res.Error)
		// The network is idle long before the 1.5 s timer fires, so the
		// documented wait strategy does not wait for it.
		assert.NotContains(t, res.HTML, "<div id=\"late\"><p>Late content arrived.</p>")
	})
}

func TestPoolTimeoutIsAFailure(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	p := startPool(t, t.Context(), Options{Timeout: 300 * time.Millisecond, WaitCap: 200 * time.Millisecond})
	// /slow/page answers slowly; without a stored body the browser
	// requests it and the hard timeout ends the render.
	res, err := p.Render(t.Context(), Request{URL: site.URL + "/slow/page"})
	require.NoError(t, err)
	assert.Equal(t, StatusTimeout, res.Status)
	assert.Contains(t, res.Error, "did not finish")
	assert.Empty(t, res.HTML, "a failed render is never an empty page")
}
