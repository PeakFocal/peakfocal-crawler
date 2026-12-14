// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// fakeRenderer stands in for the browser: it returns canned DOMs by path,
// the raw body for other pages, and records how it was used.
type fakeRenderer struct {
	mu       sync.Mutex
	pages    map[string]render.Result
	opts     render.Options
	requests []string
	closed   atomic.Bool
	block    bool // wait for ctx instead of answering
}

func (f *fakeRenderer) Render(ctx context.Context, req render.Request) (render.Result, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req.URL)
	f.mu.Unlock()
	if f.block {
		<-ctx.Done()
		return render.Result{}, ctx.Err()
	}
	u, _ := url.Parse(req.URL)
	if r, ok := f.pages[u.Path]; ok {
		if r.FinalURL == "" {
			r.FinalURL = req.URL
		}
		return r, nil
	}
	return render.Result{Status: render.StatusOK, HTML: string(req.Body), FinalURL: req.URL, StartedAt: time.Now(), LoadMS: 5, TotalMS: 9,
		Viewport: "mobile", BrowserVersion: "Fake/1"}, nil
}

func (f *fakeRenderer) Close() error { f.closed.Store(true); return nil }

func newRenderHarness(t testing.TB, cfg config.CrawlConfig, fr *fakeRenderer) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crawl.peakfocal")
	st, err := store.Create(context.Background(), path, store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := New(Options{Store: st, Writer: w, Config: cfg, BrowserPath: "/fake/browser",
		NewRenderer: func(_ context.Context, o render.Options) (render.Renderer, error) {
			fr.opts = o
			return fr, nil
		}})
	require.NoError(t, err)
	t.Cleanup(func() {
		eng.Close()
		_ = w.Close()
		_ = st.Close()
	})
	return &harness{st: st, w: w, eng: eng}
}

const canonicalChanged = `<!DOCTYPE html><html lang="en"><head><title>Rendered title after JavaScript</title>
<meta name="description" content="Rendered description after JavaScript.">
<link rel="canonical" href="/js/canonical-target"><meta name="robots" content="noindex"></head>
<body><h1>Rendered heading</h1><p>one two three</p><a href="/about">About</a><a href="/js/only-linked-by-js">JS only</a></body></html>`

func TestRenderedPagesStoredBesideRaw(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.StartURL = config.ModeSpider, site.URL+"/js/canonical-change"
	c.Limits.MaxDepth = 1
	c.Render.Mode = config.RenderAll
	c.Render.Screenshot = true
	c.Store.RenderedHTML = true
	fr := &fakeRenderer{pages: map[string]render.Result{
		"/js/canonical-change": {Status: render.StatusOK, HTML: canonicalChanged, LoadMS: 12, TotalMS: 40, ConsoleErrors: 1,
			Console:         []render.ConsoleEntry{{Type: "error", Text: "boom"}},
			Requests:        []render.RequestEntry{{URL: site.URL + "/private/x.js", Outcome: render.OutcomeBlocked, Reason: "robots_txt"}},
			BlockedRequests: 1, AXTree: []byte(`{"nodes":[{"id":"1","role":"heading","name":"Rendered heading"}]}`),
			Screenshot: []byte{0x89, 'P'}, Viewport: "mobile", BrowserVersion: "Fake/1"},
		"/about": {Status: render.StatusTimeout, Error: "page did not finish rendering within 30s"},
	}}
	h := newRenderHarness(t, c, fr)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.True(t, fr.closed.Load(), "the browser is closed when the run ends")
	assert.Equal(t, "/fake/browser", fr.opts.BrowserPath)
	assert.Equal(t, 4, fr.opts.Tabs)
	assert.Equal(t, "mobile", fr.opts.Viewport.Name)
	assert.True(t, fr.opts.BlockMedia)
	assert.NotNil(t, fr.opts.Allow, "robots.txt applies to subresources")
	assert.Equal(t, c.UserAgent(), fr.opts.UserAgent)

	ctx := context.Background()
	page := h.url(t, site.URL+"/js/canonical-change")
	assert.Equal(t, store.RenderRendered, page.RenderState)
	assert.Equal(t, "Raw title before rendering", s(page.Title), "the grid's raw columns stay raw")
	rf, err := h.st.PageFieldsOf(ctx, page.ID, store.SourceRendered)
	require.NoError(t, err)
	assert.Equal(t, "Rendered title after JavaScript", s(rf.Title))
	assert.Equal(t, site.URL+"/js/canonical-target", s(rf.Canonical))
	assert.True(t, rf.Noindex)
	diffs, err := h.st.RenderDiffOf(ctx, page.ID)
	require.NoError(t, err)
	byField := map[string]store.RenderDiffRow{}
	for _, d := range diffs {
		byField[d.Field] = d
	}
	require.Len(t, byField, 7)
	for _, f := range []string{store.DiffTitle, store.DiffDescription, store.DiffCanonical, store.DiffMetaRobots, store.DiffH1, store.DiffLinks, store.DiffWordCount} {
		assert.True(t, byField[f].Changed, f)
	}
	assert.Equal(t, "Raw heading", s(byField[store.DiffH1].Raw))
	assert.Equal(t, "Rendered heading", s(byField[store.DiffH1].Rendered))
	assert.True(t, byField[store.DiffMetaRobots].OnlyRendered, "noindex exists only after JavaScript")
	assert.False(t, byField[store.DiffTitle].OnlyRendered)
	var detail linkDiffDetail
	require.NoError(t, json.Unmarshal([]byte(s(byField[store.DiffLinks].Detail)), &detail))
	assert.Contains(t, detail.Added, site.URL+"/js/only-linked-by-js")

	js := h.url(t, site.URL+"/js/only-linked-by-js")
	assert.Equal(t, ViaRenderedLink, js.DiscoveredVia, "a link only in the rendered DOM is discovered as such")
	assert.True(t, js.LinkedOnlyAfterJS, "G3: linked only from a rendered DOM")
	assert.Equal(t, 1, js.RenderedInlinks)
	assert.False(t, h.url(t, site.URL+"/about").LinkedOnlyAfterJS, "about is linked from raw HTML too")
	sum, err := h.st.ReadSummary(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), sum.LinkedOnlyAfterJS)
	assert.Equal(t, int64(1), sum.OnlyAfterJS[store.DiffMetaRobots])
	assert.Equal(t, int64(1), sum.RenderFailed)
	assert.Equal(t, ViaCanonical, h.url(t, site.URL+"/js/canonical-target").DiscoveredVia, "the rendered canonical is queued")

	diag, err := h.st.RenderDiagOf(ctx, page.ID)
	require.NoError(t, err)
	assert.Equal(t, store.RenderStatusOK, diag.Status)
	assert.Equal(t, 1, diag.ConsoleErrors)
	assert.Equal(t, 1, diag.BlockedRequests)
	assert.Equal(t, []byte{0x89, 'P'}, diag.Screenshot)
	assert.Contains(t, s(diag.Requests), "robots_txt")
	dec, err := zstd.NewReader(nil)
	require.NoError(t, err)
	defer dec.Close()
	ax, err := dec.DecodeAll(diag.AXTree, nil)
	require.NoError(t, err)
	assert.Contains(t, string(ax), "Rendered heading")
	body, err := h.st.BodyOf(ctx, page.ID, store.BodyRenderedHTML)
	require.NoError(t, err)
	html, err := dec.DecodeAll(body.Data, nil)
	require.NoError(t, err)
	assert.Equal(t, canonicalChanged, string(html))
	n := h.count(t, query.Request{View: query.ViewHeadings, Filter: where("source=rendered", "url="+page.URL)})
	assert.Equal(t, int64(1), n)

	// The JavaScript rules ran inline on the rendered result.
	got := ruleURLs(t, h)
	for _, id := range []string{"TITLE_CHANGED_BY_JS", "CANONICAL_CHANGED_BY_JS", "H1_CHANGED_BY_JS", "LINKS_ONLY_AFTER_JS",
		"JS_CONSOLE_ERRORS", "BLOCKED_RESOURCES"} {
		assert.Contains(t, got[id], page.URL, id)
	}
	assert.NotContains(t, got["ROBOTS_CHANGED_BY_JS"], page.URL, "a noindex added by JavaScript is Google's documented technique")
	assert.NotContains(t, got["JS_CONSOLE_ERRORS"], site.URL+"/about", "a failed render has no console to judge")
	run, err := rules.NewRunner(c.Rules)
	require.NoError(t, err)
	require.NoError(t, run.Rerun(ctx, h.st, h.w))
	assert.Equal(t, got, ruleURLs(t, h), "a re-run on the file finds the same")

	// A render failure is recorded with its reason and no rendered page.
	about := h.url(t, site.URL+"/about")
	assert.Equal(t, store.RenderFailed, about.RenderState)
	_, err = h.st.PageFieldsOf(ctx, about.ID, store.SourceRendered)
	require.ErrorIs(t, err, store.ErrNotFound, "a failed render is never an empty page")
	diag, err = h.st.RenderDiagOf(ctx, about.ID)
	require.NoError(t, err)
	assert.Equal(t, store.RenderStatusTimeout, diag.Status)
	assert.Contains(t, s(diag.Error), "did not finish")

	st := h.eng.Stats()
	assert.Positive(t, st.Rendered)
	assert.Equal(t, int64(1), st.RenderFailed)

	// Only HTML 2xx pages are rendered.
	fr.mu.Lock()
	defer fr.mu.Unlock()
	for _, u := range fr.requests {
		row := h.url(t, u)
		require.NotNil(t, row.StatusCode, u)
		assert.Equal(t, 200, *row.StatusCode, u)
	}
}

func TestRenderOffAndAuto(t *testing.T) {
	site := fastSite(t, 0)
	pages := []string{site.URL + "/js/app", site.URL + "/js/framework-root", site.URL + "/about", site.URL + "/js/canonical-change"}

	c := fixtureConfig(site)
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", pages
	fr := &fakeRenderer{}
	h := newRenderHarness(t, c, fr)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Empty(t, fr.requests, "render mode off starts no browser")
	assert.Equal(t, store.RenderNone, h.url(t, site.URL+"/js/app").RenderState)

	c.Render.Mode = config.RenderAuto
	fr = &fakeRenderer{}
	h = newRenderHarness(t, c, fr)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.ElementsMatch(t, []string{site.URL + "/js/app", site.URL + "/js/framework-root"}, fr.requests,
		"auto renders the pages whose raw HTML looks built by JavaScript")
}

func TestLooksScriptBuilt(t *testing.T) {
	cases := []struct {
		name string
		p    parse.PageData
		want bool
	}{
		{"framework root", parse.PageData{WordCount: 500, AppRoot: "#root"}, true},
		{"little text and a script", parse.PageData{WordCount: 3, ScriptCount: 1}, true},
		{"little text, no script", parse.PageData{WordCount: 3}, false},
		{"script-heavy short page", parse.PageData{WordCount: 100, ScriptCount: 2, ScriptBytes: 5000}, true},
		{"ordinary article", parse.PageData{WordCount: 800, ScriptCount: 3, ScriptBytes: 2000}, false},
		{"long page with big scripts", parse.PageData{WordCount: 400, ScriptCount: 3, ScriptBytes: 50000}, false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, looksScriptBuilt(&c.p, 0), c.name)
	}
}

func TestStopRequeuesRenderingPages(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", []string{site.URL + "/about", site.URL + "/js/app"}
	c.Render.Mode = config.RenderAll
	fr := &fakeRenderer{block: true}
	h := newRenderHarness(t, c, fr)
	require.NoError(t, h.eng.Seed(t.Context()))
	done := make(chan Outcome, 1)
	go func() {
		out, err := h.eng.Run(t.Context())
		assert.NoError(t, err)
		done <- out
	}()
	require.Eventually(t, func() bool {
		fr.mu.Lock()
		defer fr.mu.Unlock()
		return len(fr.requests) == 2
	}, 5*time.Second, 10*time.Millisecond)
	h.eng.Stop()
	select {
	case out := <-done:
		assert.Equal(t, Stopped, out)
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not end a run waiting on the browser")
	}
	assert.True(t, fr.closed.Load())
	assert.Equal(t, store.StateQueued, h.url(t, site.URL+"/about").State, "a page whose render was cut short goes back to the queue")
}

func TestRendererStartFailureEndsTheRun(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Render.Mode = config.RenderAll
	path := filepath.Join(t.TempDir(), "crawl.peakfocal")
	st, err := store.Create(context.Background(), path, store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := New(Options{Store: st, Writer: w, Config: c, BrowserPath: "/x",
		NewRenderer: func(context.Context, render.Options) (render.Renderer, error) { return nil, render.ErrNoBrowser }})
	require.NoError(t, err)
	defer func() { eng.Close(); _ = w.Close(); _ = st.Close() }()
	require.NoError(t, eng.Seed(t.Context()))
	_, err = eng.Run(t.Context())
	require.ErrorIs(t, err, render.ErrNoBrowser)
}

// ruleURLs returns rule id -> URLs its finding names.
func ruleURLs(t *testing.T, h *harness) map[string][]string {
	t.Helper()
	ctx := context.Background()
	rows, _, err := h.st.Findings(ctx, store.FindingQuery{Limit: 1000})
	require.NoError(t, err)
	out := map[string][]string{}
	for _, f := range rows {
		us, _, err := h.st.FindingURLs(ctx, f.ID, 0, 10000)
		require.NoError(t, err)
		for _, u := range us {
			out[f.RuleID] = append(out[f.RuleID], u.URL)
		}
	}
	return out
}
