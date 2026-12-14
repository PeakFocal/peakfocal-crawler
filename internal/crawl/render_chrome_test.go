// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package crawl

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

func chromeHarness(t *testing.T, c config.CrawlConfig, n netpolicy.Options) *harness {
	t.Helper()
	bin, err := render.FindBrowser(context.Background(), render.HostSystem(runtime.GOOS), "")
	if err != nil {
		t.Fatalf("rendering tests need a browser: %v (set %s)", err, render.EnvBrowser)
	}
	c.Render.NoSandbox = os.Getenv(render.EnvNoSandbox) == "1"
	path := filepath.Join(t.TempDir(), "crawl.peakfocal")
	st, err := store.Create(context.Background(), path, store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := New(Options{Store: st, Writer: w, Config: c, Net: n, BrowserPath: bin})
	require.NoError(t, err)
	t.Cleanup(func() {
		eng.Close()
		_ = w.Close()
		_ = st.Close()
	})
	return &harness{st: st, w: w, eng: eng}
}

func diffOf(t *testing.T, h *harness, u string) map[string]store.RenderDiffRow {
	t.Helper()
	row := h.url(t, u)
	diffs, err := h.st.RenderDiffOf(context.Background(), row.ID)
	require.NoError(t, err)
	out := map[string]store.RenderDiffRow{}
	for _, d := range diffs {
		out[d.Field] = d
	}
	return out
}

// TestRenderedFixtureCrawl renders the fixture's JavaScript pages in a
// real browser and checks the rendered fields and diffs.
func TestRenderedFixtureCrawl(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.StartURL = config.ModeList, ""
	for _, p := range []string{"/js/app", "/js/canonical-change", "/js/noindex-injected", "/js/noindex-removed", "/js/links-only-rendered",
		"/js/console-error", "/js/blocked-resource", "/js/fetch-content", "/structured/js-injected", "/about", "/charset/latin1", "/redirect/js"} {
		c.URLs = append(c.URLs, site.URL+p)
	}
	c.Render.Mode = config.RenderAll
	c.Render.Tabs = 3
	h := chromeHarness(t, c, netpolicy.Options{})
	require.Equal(t, Completed, h.run(t, t.Context()))
	ctx := context.Background()

	app := h.url(t, site.URL+"/js/app")
	require.Equal(t, store.RenderRendered, app.RenderState)
	rf, err := h.st.PageFieldsOf(ctx, app.ID, store.SourceRendered)
	require.NoError(t, err)
	assert.Equal(t, "Client-side app", s(rf.Title))
	assert.Equal(t, "Client-side app", s(rf.H1))
	assert.Greater(t, *rf.WordCount, 20)
	d := diffOf(t, h, app.URL)
	assert.True(t, d[store.DiffTitle].OnlyRendered, "the title exists only after JavaScript")
	assert.True(t, d[store.DiffH1].OnlyRendered)
	assert.True(t, d[store.DiffWordCount].Changed)
	assert.True(t, d[store.DiffLinks].OnlyRendered)
	n := h.count(t, query.Request{View: query.ViewLinks, Filter: where("source=rendered", "source_url="+app.URL, "target_url="+site.URL+"/js/only-linked-by-js")})
	assert.Equal(t, int64(1), n, "the link built by JavaScript is stored as a rendered link")

	d = diffOf(t, h, site.URL+"/js/canonical-change")
	assert.Equal(t, "Raw title before rendering", s(d[store.DiffTitle].Raw))
	assert.Equal(t, "Rendered title after JavaScript", s(d[store.DiffTitle].Rendered))
	assert.True(t, d[store.DiffCanonical].Changed)
	assert.Equal(t, site.URL+"/js/canonical-change", s(d[store.DiffCanonical].Raw))
	assert.True(t, d[store.DiffDescription].Changed)
	assert.Equal(t, "Rendered heading", s(d[store.DiffH1].Rendered))

	d = diffOf(t, h, site.URL+"/js/noindex-injected")
	assert.True(t, d[store.DiffMetaRobots].OnlyRendered)
	assert.Equal(t, "noindex", s(d[store.DiffMetaRobots].Rendered))
	d = diffOf(t, h, site.URL+"/js/noindex-removed")
	assert.True(t, d[store.DiffMetaRobots].Changed)
	assert.Equal(t, "noindex", s(d[store.DiffMetaRobots].Raw))
	assert.Equal(t, "<nil>", s(d[store.DiffMetaRobots].Rendered))

	d = diffOf(t, h, site.URL+"/js/links-only-rendered")
	var ld linkDiffDetail
	require.NoError(t, json.Unmarshal([]byte(s(d[store.DiffLinks].Detail)), &ld))
	assert.Equal(t, 3, ld.AddedCount, "the bare page has no links before JavaScript: %+v", ld)
	assert.Contains(t, ld.Added, site.URL+"/js/only-linked-by-js")
	assert.Zero(t, ld.RemovedCount)

	cons := h.url(t, site.URL+"/js/console-error")
	diag, err := h.st.RenderDiagOf(ctx, cons.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, diag.ConsoleErrors)
	assert.Contains(t, s(diag.Console), "deliberate uncaught error")

	blocked := h.url(t, site.URL+"/js/blocked-resource")
	diag, err = h.st.RenderDiagOf(ctx, blocked.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, diag.BlockedRequests, s(diag.Requests))
	assert.Contains(t, s(diag.Requests), "robots_txt")
	assert.Zero(t, site.Hits("/private/tracker.js"), "robots.txt kept the browser off the disallowed script")

	fetched := h.url(t, site.URL+"/js/fetch-content")
	rf, err = h.st.PageFieldsOf(ctx, fetched.ID, store.SourceRendered)
	require.NoError(t, err)
	assert.Greater(t, *rf.WordCount, *fetched.WordCount, "text fetched after load is in the rendered DOM")

	sd := h.url(t, site.URL+"/structured/js-injected")
	n = h.count(t, query.Request{View: query.ViewStructuredData, Filter: where("source=rendered", "url="+sd.URL, "types=Article")})
	assert.Equal(t, int64(1), n, "JSON-LD injected by JavaScript is found in the rendered DOM")
	n = h.count(t, query.Request{View: query.ViewStructuredData, Filter: where("source=raw", "url="+sd.URL)})
	assert.Zero(t, n)

	latin := h.url(t, site.URL+"/charset/latin1")
	rf, err = h.st.PageFieldsOf(ctx, latin.ID, store.SourceRendered)
	require.NoError(t, err)
	assert.Equal(t, s(latin.Title), s(rf.Title), "the decoded raw body renders with the same text")
	assert.False(t, diffOf(t, h, latin.URL)[store.DiffTitle].Changed)

	js := h.url(t, site.URL+"/redirect/js")
	diag, err = h.st.RenderDiagOf(ctx, js.ID)
	require.NoError(t, err)
	assert.Equal(t, site.URL+"/about", s(diag.FinalURL), "a JavaScript redirect shows as the rendered final URL")

	about := h.url(t, site.URL+"/about")
	assert.False(t, diffOf(t, h, about.URL)[store.DiffTitle].Changed, "a static page renders the same")
	assert.Positive(t, h.eng.Stats().Rendered)

	// The JavaScript rules on a real browser's output (handoff section 10).
	got := ruleURLs(t, h)
	for id, paths := range map[string][]string{
		"TITLE_CHANGED_BY_JS":     {"/js/app", "/js/canonical-change"},
		"CANONICAL_CHANGED_BY_JS": {"/js/canonical-change"},
		"ROBOTS_CHANGED_BY_JS":    {"/js/noindex-removed"},
		"H1_CHANGED_BY_JS":        {"/js/app", "/js/canonical-change"},
		"LINKS_ONLY_AFTER_JS":     {"/js/app", "/js/links-only-rendered"},
		"JS_CONSOLE_ERRORS":       {"/js/console-error"},
		"BLOCKED_RESOURCES":       {"/js/blocked-resource"},
	} {
		for _, p := range paths {
			assert.Contains(t, got[id], site.URL+p, id)
		}
		assert.NotContains(t, got[id], site.URL+"/about", id)
		assert.NotContains(t, got[id], site.URL+"/charset/latin1", id)
	}
	assert.NotContains(t, got["ROBOTS_CHANGED_BY_JS"], site.URL+"/js/noindex-injected")
	assert.NotContains(t, got["TITLE_MISSING"], site.URL+"/about")
}

// TestRenderedStrictPolicy crawls the private-subresource page under the
// strict policy through a public-looking name and proves the browser
// never reached the fixture's loopback address.
func TestRenderedStrictPolicy(t *testing.T) {
	site := fastSite(t, 0)
	host := strings.TrimPrefix(site.URL, "http://")
	_, port, _ := net.SplitHostPort(host)
	fn := fakeNet{target: host, names: map[string]string{"public.test": "93.184.215.14", "internal.test": "127.0.0.1"}}
	c := fixtureConfig(site)
	c.Network = config.PolicyStrict
	c.Robots = config.RobotsIgnoreReport
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", []string{"http://public.test:" + port + "/js/private-subresource"}
	c.Render.Mode = config.RenderAll
	h := chromeHarness(t, c, netpolicy.Options{Resolver: fn, Dialer: fn})
	require.Equal(t, Completed, h.run(t, t.Context()))
	page := h.url(t, c.URLs[0])
	require.Equal(t, store.RenderRendered, page.RenderState)
	diag, err := h.st.RenderDiagOf(context.Background(), page.ID)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, diag.BlockedRequests, 4, s(diag.Requests))
	assert.Contains(t, s(diag.Requests), "network_policy")
	assert.Zero(t, site.Hits("/static/private-probe.js"), "the rendered page made the browser reach an internal address")
}
