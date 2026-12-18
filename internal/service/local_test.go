// SPDX-License-Identifier: Apache-2.0

package service

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

var update = flag.Bool("update", false, "rewrite golden files")

func newLocal(t *testing.T) *Local {
	t.Helper()
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir()})
	closeAtEnd(t, l)
	return l
}

// closeAtEnd closes every crawl a test leaves open before its temporary
// directory is removed: Windows cannot delete a file that is still open.
// It is registered after the directories, so it runs before they go.
func closeAtEnd(t *testing.T, l *Local) {
	t.Helper()
	t.Cleanup(func() {
		l.mu.Lock()
		ids := make([]CrawlID, 0, len(l.crawls))
		for id := range l.crawls {
			ids = append(ids, id)
		}
		l.mu.Unlock()
		for _, id := range ids {
			_ = l.Close(context.Background(), id)
		}
	})
}

func waitDone(t *testing.T, l *Local, id CrawlID) Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	require.NoError(t, l.Wait(ctx, id))
	st, err := l.Status(ctx, id)
	require.NoError(t, err)
	return st
}

func fixtureSite(t *testing.T) *fixturesite.Site {
	return fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20})
}

// goldenSite is fixtureSite with the 50,001-entry sitemap listed, which the
// golden files cover. Other tests skip it: it is slow to parse and store.
func goldenSite(t *testing.T) *fixturesite.Site {
	return fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20, HugeSitemap: true})
}

// goldenConfig is a bounded crawl of the fixture site.
func goldenConfig(site *fixturesite.Site) config.CrawlConfig {
	c := config.Default()
	c.StartURL = site.URL + "/"
	c.Limits.MaxDepth = 3
	c.Limits.MaxResponseBytes = 256 << 10
	c.Speed.Workers, c.Speed.PerHost = 8, 8
	c.Speed.MaxBackoff = config.Duration(200 * time.Millisecond)
	return c
}

// goldenViews are the exports compared: every URL with its status, page
// fields and indexability, every heading and every link. Row ids,
// timings, discovery order and discovered_via (which page found a URL
// first) depend on scheduling and are left out.
func goldenViews() []query.Request {
	return []query.Request{
		{View: query.ViewURLs, Sort: []query.Sort{{Field: "url"}}, Fields: []string{"url", "state", "skip_reason", "is_internal", "depth",
			"status_code", "content_type", "content_length", "final_url", "redirect_count", "robots_allowed", "indexable",
			"indexability_reason", "error", "title", "title_length", "meta_description", "h1", "h1_count", "canonical",
			"canonical_header", "meta_robots", "x_robots_tag", "word_count", "content_hash", "lang", "in_sitemap", "inlinks",
			"unique_inlinks", "outlinks"}},
		{View: query.ViewHeadings, Sort: []query.Sort{{Field: "url"}}, Fields: []string{"url", "level", "text"}},
		{View: query.ViewLinks, Sort: []query.Sort{{Field: "source_url"}}, Fields: []string{"source_url", "target_url", "target_status",
			"anchor", "rel", "nofollow", "position", "is_internal", "element"}},
		{View: query.ViewRedirects, Sort: []query.Sort{{Field: "url"}}, Fields: []string{"url", "hop", "from_url", "to_url", "status_code"}},
	}
}

// crawlFixture runs a fresh fixture crawl and returns its exports with the
// fixture's addresses replaced by placeholders.
func crawlFixture(t *testing.T) []byte {
	site := goldenSite(t)
	l := newLocal(t)
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: goldenConfig(site)})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	var out bytes.Buffer
	dir := t.TempDir()
	tokens := strings.NewReplacer(site.URL, "{{BASE}}", site.ExternalURL, "{{EXT}}",
		strings.TrimPrefix(site.URL, "http://"), "{{HOST}}", strings.TrimPrefix(site.ExternalURL, "http://"), "{{EXTHOST}}")
	for _, q := range goldenViews() {
		path := filepath.Join(dir, string(q.View)+".ndjson")
		res, err := l.Export(ctx, id, ExportRequest{Format: ExportNDJSON, Query: q, Path: path})
		require.NoError(t, err)
		require.Positive(t, res.Items)
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSuffix(tokens.Replace(string(b)), "\n"), "\n")
		if q.View == query.ViewURLs || q.View == query.ViewRedirects {
			// These views mix both fixture hosts, whose port order
			// changes between runs; order by the tokenised text.
			slices.Sort(lines)
		}
		out.WriteString("# " + string(q.View) + "\n" + strings.Join(lines, "\n") + "\n")
	}
	require.NoError(t, l.Close(ctx, id))
	return out.Bytes()
}

// TestGoldenCrawl is the Phase 1 exit criterion: a bounded crawl of the
// fixture site gives deterministic output (URLs, status codes, titles,
// descriptions, headings, canonicals, indexability and links), equal
// between two crawls apart from timestamps, and equal to the golden file.
// Run with -update to rewrite testdata/golden_crawl.ndjson.
func TestGoldenCrawl(t *testing.T) {
	first := crawlFixture(t)
	second := crawlFixture(t)
	require.Equal(t, string(first), string(second), "two crawls of the fixture site differ")
	golden := filepath.Join("testdata", "golden_crawl.ndjson")
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, first, 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err, "run go test ./internal/service -run TestGoldenCrawl -update to create the golden file")
	assert.Equal(t, string(want), string(first))
	for _, s := range []string{`"url":"{{BASE}}/redirect/chain-1","state":"done"`, `"indexability_reason":"canonicalised"`,
		`"skip_reason":"blocked_by_robots"`, `"skip_reason":"max_depth"`} {
		assert.Contains(t, string(first), s)
	}
}

func TestLifecycle(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 400})
	l := newLocal(t)
	ctx := t.Context()
	c := config.Default()
	c.StartURL = site.URL + "/gen/0"
	c.Filters.Include = []string{"/gen/"}
	c.Speed.MaxURLsPerSecond = 300
	path := filepath.Join(t.TempDir(), "life.peakfocal")
	id, err := l.Start(ctx, StartRequest{Config: c, Path: path})
	require.NoError(t, err)
	assert.Equal(t, CrawlID("life"), id)
	_, err = l.Start(ctx, StartRequest{Config: c, Path: path})
	assert.ErrorIs(t, err, ErrState, "an open crawl cannot be started again")

	w, err := l.Watch(ctx, id)
	require.NoError(t, err)
	var seen []Status
	if st, err := l.Status(ctx, id); assert.NoError(t, err) {
		assert.Equal(t, 5, st.Workers, "the status names the configured workers")
		assert.Zero(t, st.RenderTabs, "no browser tabs while rendering is off")
	}
	deadline := time.After(10 * time.Second)
watch:
	for {
		select {
		case st := <-w:
			seen = append(seen, st)
			if st.Counters.Done >= 30 {
				break watch
			}
		case <-deadline:
			t.Fatal("no progress")
		}
	}
	require.NoError(t, l.Pause(ctx, id))
	st := waitDone(t, l, id)
	assert.Equal(t, StatePaused, st.State)
	assert.Error(t, l.Pause(ctx, id), "pausing a paused crawl")
	// Updates come from a 250 ms ticker. A loaded runner (the race detector)
	// delays one tick and the next arrives on time, so the gap between two
	// updates can be well under 250 ms; the check is that the watcher is
	// throttled, not that every gap is exact.
	for i := 1; i < len(seen); i++ {
		assert.GreaterOrEqual(t, seen[i].UpdatedAt.Sub(seen[i-1].UpdatedAt), 100*time.Millisecond, "updates are throttled (about four per second)")
	}
	list, err := l.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NoError(t, l.Close(ctx, id))
	_, err = l.Status(ctx, id)
	assert.ErrorIs(t, err, ErrNotFound)

	// Reopen and resume from the file, then finish.
	id, err = l.Open(ctx, path, OpenReadWrite)
	require.NoError(t, err)
	st, err = l.Status(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, StatePaused, st.State)
	assert.Positive(t, st.Counters.Queued)
	require.NoError(t, l.Resume(ctx, id))
	st = waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State)
	assert.Equal(t, int64(401), st.Counters.Done, "400 pages and the footer's external link")
	require.NoError(t, l.Resume(ctx, id), "a complete crawl may resume with raised limits")
	waitDone(t, l, id)
	require.NoError(t, l.Close(ctx, id))

	// Read-only.
	id, err = l.Open(ctx, path, OpenReadOnly)
	require.NoError(t, err)
	assert.ErrorIs(t, l.Resume(ctx, id), ErrState)
	res, err := l.Rows(ctx, id, query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{
		{Field: "status_code", Op: query.OpEq, Value: "200"}, {Field: "is_internal", Op: query.OpEq, Value: true}}}, CountTotal: true})
	require.NoError(t, err)
	assert.Equal(t, int64(400), res.Total)
	_, err = l.Rows(ctx, id, query.Request{View: "nope"})
	assert.ErrorIs(t, err, ErrInvalid)
	require.NoError(t, l.Close(ctx, id))
	_, err = l.Open(ctx, filepath.Join(t.TempDir(), "missing.peakfocal"), OpenReadOnly)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStopFinishesPausedCrawl(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 200})
	l := newLocal(t)
	ctx := t.Context()
	c := config.Default()
	c.StartURL = site.URL + "/gen/0"
	c.Speed.MaxURLsPerSecond = 200
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	require.Eventually(t, func() bool { s, _ := l.Status(ctx, id); return s.Counters.Done > 10 }, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, l.Stop(ctx, id))
	st := waitDone(t, l, id)
	assert.Equal(t, StateComplete, st.State)
	assert.Positive(t, st.Counters.Queued, "stop leaves the rest queued")
	assert.Error(t, l.Stop(ctx, id), "stopping a complete crawl")
	require.NoError(t, l.Close(ctx, id))
}

func TestPagesAndLinks(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	ctx := t.Context()
	c := goldenConfig(site)
	c.Store.RawHTML = true
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	require.Equal(t, StateComplete, waitDone(t, l, id).State)

	v, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/canonical/conflict-header", Representation: RepMetadata})
	require.NoError(t, err)
	rec := v.Record
	require.NotNil(t, rec)
	assert.Equal(t, 200, rec.StatusCode)
	require.NotNil(t, rec.Raw)
	assert.Equal(t, "Conflicting canonicals", rec.Raw.Title)
	assert.Equal(t, []string{site.URL + "/canonical/self"}, rec.Raw.Canonicals)
	assert.Equal(t, []string{site.URL + "/canonical/target"}, rec.Raw.HeaderCanonicals)
	assert.NotEmpty(t, rec.Raw.Headings)
	assert.NotEmpty(t, rec.Raw.Links)

	v, err = l.Page(ctx, id, PageRequest{URL: "HTTP://" + strings.TrimPrefix(site.URL, "http://") + "/redirect/chain-1#x"})
	require.NoError(t, err, "URLs are normalised before lookup")
	assert.Len(t, v.Record.Redirects, 3)
	assert.Nil(t, v.Record.Raw)

	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepRaw, MaxBytes: 100})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(v.Content, "<!DOCTYPE html>"))
	assert.True(t, v.Truncated)
	assert.Len(t, v.Content, 100)
	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepRendered})
	require.NoError(t, err)
	assert.NotEmpty(t, v.Unavailable)
	v, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: RepLinks})
	require.NoError(t, err)
	assert.NotEmpty(t, v.Links.Items)
	_, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/never-seen"})
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/about", Representation: "pdf"})
	assert.ErrorIs(t, err, ErrInvalid)

	in, err := l.Links(ctx, id, LinksRequest{URL: site.URL + "/about", Direction: LinksIn, Limit: 5})
	require.NoError(t, err)
	assert.Len(t, in.Items, 5)
	assert.True(t, in.HasMore)
	out, err := l.Links(ctx, id, LinksRequest{URL: site.URL + "/links/broken", Direction: LinksOut})
	require.NoError(t, err)
	var statuses []int
	for _, it := range out.Items {
		if it.TargetStatus != nil && *it.TargetStatus >= 400 {
			statuses = append(statuses, *it.TargetStatus)
		}
	}
	assert.Len(t, statuses, 5, "broken internal and external targets carry their status")
	_, err = l.Links(ctx, id, LinksRequest{URL: site.URL + "/about", Direction: "sideways"})
	assert.ErrorIs(t, err, ErrInvalid)

	csvPath := filepath.Join(t.TempDir(), "urls.csv")
	res, err := l.Export(ctx, id, ExportRequest{Format: ExportCSV, Path: csvPath})
	require.NoError(t, err)
	assert.Positive(t, res.Items)
	_, err = l.Export(ctx, id, ExportRequest{Format: ExportCSV, Path: csvPath})
	assert.ErrorIs(t, err, ErrInvalid, "no overwrite without asking")
	_, err = l.Export(ctx, id, ExportRequest{Format: ExportMarkdownCorpus, Path: csvPath})
	assert.ErrorIs(t, err, ErrInvalid, "the corpus needs a directory")
	res, err = l.Export(ctx, id, ExportRequest{Format: ExportReportMarkdown, Path: filepath.Join(t.TempDir(), "r.md")})
	require.NoError(t, err, "Phase 4 serves the report formats")
	require.NotNil(t, res.Score)
	_, err = l.Export(ctx, id, ExportRequest{Format: "pdf", Path: filepath.Join(t.TempDir(), "r.pdf")})
	assert.ErrorIs(t, err, ErrNotImplemented)
	res, err = l.Export(ctx, id, ExportRequest{Format: ExportXLSX, Path: filepath.Join(t.TempDir(), "urls.xlsx")})
	require.NoError(t, err)
	assert.Positive(t, res.Items)
	require.NoError(t, l.Close(ctx, id))
}

func TestStartValidatesAndNamesFiles(t *testing.T) {
	l := newLocal(t)
	_, err := l.Start(t.Context(), StartRequest{Config: config.Default()})
	assert.ErrorIs(t, err, ErrInvalid)
	c := config.Default()
	c.StartURL = "https://Example.COM:8443/a"
	at := time.Date(2026, 11, 22, 9, 5, 7, 0, time.UTC)
	assert.Equal(t, "example.com-8443-20261122-090507.peakfocal", DefaultFileName(c, at))
	c.Mode, c.URLs = config.ModeList, []string{"http://[::1]:80/"}
	assert.Equal(t, "1-80-20261122-090507.peakfocal", DefaultFileName(c, at))
}

func TestProfiles(t *testing.T) {
	l := newLocal(t)
	ctx := t.Context()
	c := l.DefaultConfig(ctx)
	c.Limits.MaxURLs = 42
	require.NoError(t, l.SaveProfile(ctx, "small", c))
	names, err := l.ListProfiles(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"small"}, names)
	got, err := l.LoadProfile(ctx, "small")
	require.NoError(t, err)
	assert.Equal(t, 42, got.Limits.MaxURLs)
	_, err = l.LoadProfile(ctx, "absent")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, l.SaveProfile(ctx, "Bad Name", c), ErrInvalid)
	require.NoError(t, l.DeleteProfile(ctx, "small"))
	assert.ErrorIs(t, l.DeleteProfile(ctx, "small"), ErrNotFound)
	mcp := New(Options{Defaults: config.MCPDefaults})
	assert.Equal(t, config.PolicyStrict, mcp.DefaultConfig(ctx).Network)
}
