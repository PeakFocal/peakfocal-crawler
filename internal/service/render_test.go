// SPDX-License-Identifier: Apache-2.0

package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
)

// stubRenderer "renders" by returning the raw page with its title changed.
type stubRenderer struct{}

func (stubRenderer) Render(_ context.Context, req render.Request) (render.Result, error) {
	html := strings.Replace(string(req.Body), "<title>", "<title>JS ", 1)
	u, _ := url.Parse(req.URL)
	if u.Path == "/status/broken-render" || u.Path == "/contact" {
		return render.Result{Status: render.StatusFailed, Error: "navigation failed: net::ERR_FAILED"}, nil
	}
	return render.Result{Status: render.StatusOK, HTML: html, FinalURL: req.URL, LoadMS: 3, TotalMS: 5,
		AXTree:        []byte(`{"nodes":[{"id":"1","role":"RootWebArea"}]}`),
		Console:       []render.ConsoleEntry{{Type: "error", Text: "<script>boom</script>", URL: req.URL, Line: 3}},
		Requests:      []render.RequestEntry{{URL: "https://cdn.test/x.js", Type: "script", Outcome: "blocked", Reason: "robots.txt"}},
		ConsoleErrors: 1, BlockedRequests: 1, Screenshot: []byte("\x89PNG fake"), Viewport: "412x732", BrowserVersion: "Stub/1"}, nil
}

func (stubRenderer) Close() error { return nil }

func TestRenderedRepresentations(t *testing.T) {
	site := fixtureSite(t)
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir(),
		NewRenderer: func(context.Context, render.Options) (render.Renderer, error) { return stubRenderer{}, nil }})
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about", site.URL + "/contact", site.URL + "/status/404"}
	c.Render.Mode = config.RenderAll
	c.Render.BrowserPath = os.Args[0] // any existing file: the stub never starts it
	c.Store.RenderedHTML = true
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	assert.Equal(t, int64(1), st.Counters.Rendered)
	assert.Equal(t, int64(1), st.Counters.RenderFailed)

	v, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepRendered})
	require.NoError(t, err)
	assert.Empty(t, v.Unavailable)
	assert.Contains(t, v.Content, "<title>JS About Acme Widgets</title>")
	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepRendered, MaxBytes: 10})
	require.NoError(t, err)
	assert.True(t, v.Truncated)
	assert.Len(t, v.Content, 10)

	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepDiff})
	require.NoError(t, err)
	require.Len(t, v.Diff, 7)
	assert.Equal(t, "title", v.Diff[0].Field)
	assert.True(t, v.Diff[0].Changed)
	assert.Equal(t, "JS About Acme Widgets", v.Diff[0].Rendered)
	assert.False(t, v.Diff[6].Changed, "word count is the same")

	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepAccessibilityTree})
	require.NoError(t, err)
	assert.JSONEq(t, `{"nodes":[{"id":"1","role":"RootWebArea"}]}`, v.Content)

	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepMetadata})
	require.NoError(t, err)
	require.NotNil(t, v.Record.Rendered)
	assert.Equal(t, "JS About Acme Widgets", v.Record.Rendered.Title)
	assert.Equal(t, "About Acme Widgets", v.Record.Raw.Title)

	// What rendering recorded, for the comparison screen.
	ri, err := l.RenderInfo(ctx, id, site.URL+"/about")
	require.NoError(t, err)
	assert.True(t, ri.Rendered)
	assert.Equal(t, int64(3), *ri.LoadMs)
	assert.Equal(t, 1, ri.ConsoleErrors)
	require.Len(t, ri.Console, 1)
	assert.Equal(t, "<script>boom</script>", ri.Console[0].Text, "console text is data, kept as written")
	require.Len(t, ri.Requests, 1)
	assert.Equal(t, "blocked", ri.Requests[0].Outcome)
	assert.Equal(t, []byte("\x89PNG fake"), ri.Screenshot)
	assert.Equal(t, "412x732", ri.Viewport)
	ri, err = l.RenderInfo(ctx, id, site.URL+"/contact")
	require.NoError(t, err)
	assert.False(t, ri.Rendered)
	assert.Equal(t, render.StatusFailed, ri.Status)
	assert.Contains(t, ri.Error, "navigation failed")
	_, err = l.RenderInfo(ctx, id, site.URL+"/nowhere")
	assert.ErrorIs(t, err, ErrNotFound)

	// A failed render: no rendered page, the reason in the render view.
	for _, rep := range []Representation{RepRendered, RepDiff} {
		v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/contact", Representation: rep})
		require.NoError(t, err)
		assert.Contains(t, v.Unavailable, "rendering failed", rep)
	}
	// A 404 is not rendered.
	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/status/404", Representation: RepDiff})
	require.NoError(t, err)
	assert.Contains(t, v.Unavailable, "not rendered")
	require.NoError(t, l.Close(ctx, id))
}

func TestRenderOffRepresentations(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about"}
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	waitDone(t, l, id)
	for _, rep := range []Representation{RepRendered, RepDiff, RepAccessibilityTree} {
		v, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: rep})
		require.NoError(t, err)
		assert.Equal(t, "rendering was off for this crawl", v.Unavailable, rep)
	}
	ri, err := l.RenderInfo(ctx, id, site.URL+"/about")
	require.NoError(t, err)
	assert.False(t, ri.Rendered)
	assert.Equal(t, "rendering was off for this crawl", ri.Unavailable)
	require.NoError(t, l.Close(ctx, id))
}

func fakeBrowserZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "chrome-headless-shell-x/" + render.HeadlessShell, Method: zip.Store}
	h.SetMode(0o755)
	w, err := zw.CreateHeader(h)
	require.NoError(t, err)
	_, _ = w.Write([]byte("#!/bin/sh\n"))
	h = &zip.FileHeader{Name: "chrome-headless-shell-x/" + render.HeadlessShell + ".exe", Method: zip.Store}
	w, err = zw.CreateHeader(h)
	require.NoError(t, err)
	_, _ = w.Write([]byte("MZ"))
	w, err = zw.CreateHeader(&zip.FileHeader{Name: "chrome-headless-shell-x/pad", Method: zip.Store})
	require.NoError(t, err)
	pad := make([]byte, 1100<<10)
	r := rand.New(rand.NewPCG(3, 4))
	for i := range pad {
		pad[i] = byte(r.UintN(256))
	}
	_, _ = w.Write(pad)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestBrowsers(t *testing.T) {
	platform, ok := render.CfTPlatform(runtime.GOOS, runtime.GOARCH)
	if !ok {
		t.Skip("no Chrome for Testing build for this platform")
	}
	archive := fakeBrowserZip(t)
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl.zip" {
			_, _ = w.Write(archive)
			return
		}
		dl := []map[string]string{{"platform": platform, "url": srv.URL + "/dl.zip"}}
		_ = json.NewEncoder(w).Encode(map[string]any{"channels": map[string]any{"Stable": map[string]any{
			"version": "158.0.8127.36", "downloads": map[string]any{render.HeadlessShell: dl}}}})
	}))
	t.Cleanup(srv.Close)
	l := New(Options{BrowserCacheDir: t.TempDir() + "/browser", BrowserEndpoint: srv.URL + "/json", BrowserClient: srv.Client()})
	ctx := t.Context()

	_, err := l.InstallBrowser(ctx, InstallRequest{})
	require.ErrorIs(t, err, ErrConsent)
	var reports []Progress
	info, err := l.InstallBrowser(ctx, InstallRequest{Consent: true, Progress: func(p Progress) { reports = append(reports, p) }})
	require.NoError(t, err)
	assert.Equal(t, BrowserManaged, info.Source)
	assert.Equal(t, "158.0.8127.36", info.Version)
	assert.FileExists(t, info.Path)
	require.NotEmpty(t, reports)
	assert.Equal(t, "download", reports[0].Stage)

	got, err := l.DetectBrowser(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, BrowserNone, got.Source, "an installed or the managed browser is found")
	require.NoError(t, l.RemoveBrowser(ctx))
	assert.NoFileExists(t, info.Path)
}

func TestBrowserPathIsNotStored(t *testing.T) {
	site := fixtureSite(t)
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir(),
		NewRenderer: func(context.Context, render.Options) (render.Renderer, error) { return stubRenderer{}, nil }})
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about"}
	c.Render.Mode = config.RenderAll
	c.Render.BrowserPath = os.Args[0]
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	h, err := l.get(id)
	require.NoError(t, err)
	meta, err := h.st.Meta(ctx)
	require.NoError(t, err)
	assert.NotContains(t, meta["config"], "browser_path", "a local browser path never enters the crawl file")
	assert.Contains(t, meta["config"], `"mode":"all"`)
	require.NoError(t, l.Close(ctx, id))
}

// TestStopFailureRestoresTheState: a Stop whose analysis cannot finish
// leaves the crawl as it was, so it can be stopped or resumed again.
func TestStopFailureRestoresTheState(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about", site.URL + "/contact"}
	c.Speed.MaxURLsPerSecond = 2
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	require.NoError(t, l.Pause(ctx, id))
	st := waitDone(t, l, id)
	require.Equal(t, StatePaused, st.State)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.Error(t, l.Stop(cancelled, id))
	st, err = l.Status(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, StatePaused, st.State, "a failed stop does not leave the crawl analysing")
	require.NoError(t, l.Stop(ctx, id))
	st, err = l.Status(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, StateComplete, st.State)
	require.NoError(t, l.Close(ctx, id))
}
