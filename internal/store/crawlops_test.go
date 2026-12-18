// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func p[T any](v T) *T { return &v }

func nu(url string, hash int64, depth int, internal bool) NewURL {
	return NewURL{URL: url, Hash: hash, Host: "h", IsInternal: internal, Depth: depth, DiscoveredVia: "link", State: StateQueued}
}

func claim(t *testing.T, w *Writer, op ClaimURLs) ClaimResult {
	t.Helper()
	var res ClaimResult
	op.Result = &res
	if op.Now == 0 {
		op.Now = 1 << 50
	}
	require.NoError(t, w.Exec(context.Background(), op))
	return res
}

func ids(cl []Claimed) []int64 {
	var out []int64
	for _, c := range cl {
		out = append(out, c.ID)
	}
	return out
}

func TestEnqueueDedupes(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/", 1, 0, true), nu("http://h/a", 2, 1, true)}}))
	again := nu("http://h/a", 2, 5, false)
	again.DiscoveredVia = "redirect"
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{again, nu("http://h/b", 3, 1, true)}}))
	c, err := s.Counts(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), c.Total, "a known hash is not inserted twice")
	row, err := s.URLByAddress(ctx, "http://h/a")
	require.NoError(t, err)
	assert.Equal(t, 1, row.Depth, "the first discovery wins")
	assert.Equal(t, "link", row.DiscoveredVia)

	bad := nu("http://h/x", 9, 0, true)
	bad.State = StateDone
	require.Error(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{bad}}), "only queued or skipped entries")
}

func TestClaimBreadthFirstWithLevelBarrier(t *testing.T) {
	_, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{
		nu("http://h/d1a", 10, 1, true), nu("http://h/d0", 11, 0, true), nu("http://h/d2", 12, 2, true),
		nu("http://h/d1b", 13, 1, true), nu("http://x/ext", 14, 1, false),
	}}))
	r := claim(t, w, ClaimURLs{Limit: 10, MaxDepth: -1, Count: true})
	assert.Equal(t, []int64{2}, ids(r.URLs), "only the lowest depth is claimed")
	assert.Equal(t, 0, r.MinDepth)
	assert.Equal(t, int64(5), r.MaxID)
	assert.Equal(t, int64(5), r.Queued)

	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: 0})
	assert.Empty(t, r.URLs, "depth 1 waits while depth 0 is in flight")
	assert.Equal(t, 1, r.MinDepth)

	r = claim(t, w, ClaimURLs{Limit: 2, MaxDepth: -1})
	assert.Equal(t, []int64{1, 4}, ids(r.URLs), "depth, then id")
	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: 1, ExternalOnly: true})
	assert.Equal(t, []int64{5}, ids(r.URLs))
	assert.False(t, r.URLs[0].IsInternal)
	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: -1})
	assert.Equal(t, []int64{3}, ids(r.URLs))
	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: -1})
	assert.Empty(t, r.URLs)
	assert.Equal(t, -1, r.MinDepth, "nothing queued")

	require.NoError(t, w.Exec(ctx, Requeue{IDs: []int64{3}}))
	require.NoError(t, w.Exec(ctx, Retry{URLID: 3, NotBefore: 5000, Attempts: 1, StatusCode: 429}))
	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: -1, Now: 4000})
	assert.Empty(t, r.URLs, "not before its back-off time")
	assert.Equal(t, int64(5000), r.NextAt)
	r = claim(t, w, ClaimURLs{Limit: 10, MaxDepth: -1, Now: 5000})
	require.Equal(t, []int64{3}, ids(r.URLs))
	assert.Equal(t, 1, r.URLs[0].Attempts)
	require.Error(t, w.Exec(ctx, ClaimURLs{Limit: 1}), "a nil result is refused")
}

func TestResultWritesPageAndIsIdempotent(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/", 1, 0, true)}}))
	claim(t, w, ClaimURLs{Limit: 1, MaxDepth: -1})
	res := Result{
		URLID: 1, State: StateDone, Attempts: 1, StatusCode: p(200), ContentType: p("text/html"), FinalURL: p("http://h/"),
		Indexable: p(true), RobotsAllowed: p(true),
		Raw: &PageFieldsRow{Source: SourceRaw, Title: p("Home"), TitleLength: p(4), TitleCount: 1, H1: p("Welcome"), H1Count: 1,
			Canonical: p("http://h/"), WordCount: p(42), ContentHash: p("abc"), Lang: p("en"),
			InsecureSubresources: p(`[{"url":"http://c/a.js","element":"script","blockable":true}]`),
			BodyCanonicals:       p(`["http://h/body-canonical"]`)},
		Headings: []HeadingRow{{Source: SourceRaw, Level: 1, Ordinal: 0, Text: "Welcome"}, {Source: SourceRaw, Level: 2, Ordinal: 1, Text: "More"}},
		Links: []LinkInput{
			{LinkRow: LinkRow{TargetURL: "http://h/a", Source: SourceRaw, Element: "a", Anchor: p("A"), IsInternal: true, Ordinal: 0}, TargetHash: p(int64(2))},
			{LinkRow: LinkRow{TargetURL: "mailto:x@h", Source: SourceRaw, Element: "a", Ordinal: 1}},
		},
		Images:     []ImageInput{{ImageRow: ImageRow{Source: SourceRaw, Src: "http://h/i.png", HasAlt: true, Alt: p("logo"), Ordinal: 0}}},
		Hreflang:   []HreflangInput{{HreflangRow: HreflangRow{Source: SourceHeader, Lang: "en", Href: "http://h/", LangValid: true}, TargetHash: p(int64(1))}},
		Structured: []StructuredDataRow{{Source: SourceRaw, Format: "json-ld", Types: p("Article"), ParseOK: true, Ordinal: 0}},
		Discovered: []NewURL{nu("http://h/a", 2, 1, true)},
	}
	for range 2 {
		require.NoError(t, w.Exec(ctx, res))
	}
	row, err := s.URLByAddress(ctx, "http://h/")
	require.NoError(t, err)
	assert.Equal(t, StateDone, row.State)
	assert.Equal(t, "Home", *row.Title, "grid columns are copied into urls")
	assert.Equal(t, 1, *row.H1Count)
	assert.True(t, *row.Indexable)
	f, err := s.PageFieldsOf(ctx, 1, SourceRaw)
	require.NoError(t, err)
	assert.Equal(t, 42, *f.WordCount)
	require.NotNil(t, f.InsecureSubresources, "schema 5 column round-trips")
	assert.Contains(t, *f.InsecureSubresources, "http://c/a.js")
	require.NotNil(t, f.BodyCanonicals, "schema 7 column round-trips")
	assert.Equal(t, `["http://h/body-canonical"]`, *f.BodyCanonicals)
	_, err = s.PageFieldsOf(ctx, 1, SourceRendered)
	assert.ErrorIs(t, err, ErrNotFound)
	hs, err := s.HeadingsOf(ctx, 1, SourceRaw)
	require.NoError(t, err)
	assert.Len(t, hs, 2, "saving twice does not duplicate children")
	out, more, err := s.LinksOf(ctx, 1, false, 0, 10)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, out, 2)
	assert.Equal(t, "http://h/a", out[0].TargetURL)
	in, _, err := s.LinksOf(ctx, 2, true, 0, 10)
	require.NoError(t, err)
	require.Len(t, in, 1, "the link resolved to the discovered URL")
	assert.Equal(t, "http://h/", in[0].SourceURL)
	page, more, err := s.LinksOf(ctx, 1, false, 1, 1)
	require.NoError(t, err)
	assert.False(t, more)
	assert.Equal(t, "mailto:x@h", page[0].TargetURL)

	for _, v := range []query.View{query.ViewImages, query.ViewHreflang, query.ViewStructuredData, query.ViewHeadings} {
		r, err := s.Query(ctx, query.Request{View: v, CountTotal: true})
		require.NoError(t, err)
		assert.Positive(t, r.Total, v)
	}
	_, err = s.URLByAddress(ctx, "http://h/none")
	assert.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, w.Exec(ctx, Result{URLID: 2, State: StateDone, StatusCode: p(301), FinalURL: p("http://h/"), RedirectCount: 1,
		Hops: []RedirectHop{{Hop: 1, FromURL: "http://h/a", ToURL: "http://h/", StatusCode: 301}},
		Body: &BodyRow{Kind: BodyRawHTML, Encoding: "identity", Size: 3, Data: []byte("abc")}}))
	hops, err := s.RedirectHopsOf(ctx, 2)
	require.NoError(t, err)
	assert.Len(t, hops, 1)
	b, err := s.BodyOf(ctx, 2, BodyRawHTML)
	require.NoError(t, err)
	assert.Equal(t, []byte("abc"), b.Data)
	_, err = s.BodyOf(ctx, 1, BodyRawHTML)
	assert.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, w.Exec(ctx, Finalize{}))
	row, _ = s.URLByAddress(ctx, "http://h/a")
	assert.Equal(t, 1, row.Inlinks)
	assert.Equal(t, 1, row.UniqueInlinks)
	require.NotNil(t, row.RedirectTargetID)
	assert.Equal(t, int64(1), *row.RedirectTargetID)
	home, _ := s.URLByAddress(ctx, "http://h/")
	assert.Equal(t, 2, home.Outlinks)
}

func TestResultValidation(t *testing.T) {
	for name, r := range map[string]Result{
		"state":                  {URLID: 1, State: StateQueued},
		"heading":                {URLID: 1, State: StateDone, Headings: []HeadingRow{{Source: SourceRaw, Level: 7}}},
		"link":                   {URLID: 1, State: StateDone, Links: []LinkInput{{LinkRow: LinkRow{Source: SourceRaw}}}},
		"raw":                    {URLID: 1, State: StateDone, Raw: &PageFieldsRow{Source: SourceRendered}},
		"format":                 {URLID: 1, State: StateDone, Structured: []StructuredDataRow{{Source: SourceRaw, Format: "xml"}}},
		"body":                   {URLID: 1, State: StateDone, Body: &BodyRow{Kind: "pdf", Encoding: "zstd"}},
		"hreflang":               {URLID: 1, State: StateDone, Hreflang: []HreflangInput{{HreflangRow: HreflangRow{Source: "dns"}}}},
		"discovery":              {URLID: 1, State: StateDone, Discovered: []NewURL{{URL: "x"}}},
		"rendered without state": {URLID: 1, State: StateDone, Rendered: &PageFieldsRow{Source: SourceRendered}},
		"render state":           {URLID: 1, State: StateDone, RenderState: "partly"},
		"rendered source":        {URLID: 1, State: StateDone, RenderState: RenderRendered, Rendered: &PageFieldsRow{Source: SourceRaw}},
		"render status":          {URLID: 1, State: StateDone, RenderState: RenderFailed, RenderDiag: &RenderDiagRow{Status: "crashed"}},
		"diff field":             {URLID: 1, State: StateDone, RenderState: RenderRendered, Diffs: []RenderDiffRow{{Field: "body"}}},
		"rendered body kind":     {URLID: 1, State: StateDone, RenderState: RenderRendered, RenderedBody: &BodyRow{Kind: BodyRawHTML, Encoding: "zstd"}},
	} {
		assert.Error(t, r.validate(), name)
	}
	assert.NoError(t, Result{URLID: 1, State: StateFailed}.validate())
	assert.NoError(t, Result{URLID: 1, State: StateDone, RenderState: RenderFailed,
		RenderDiag: &RenderDiagRow{Status: RenderStatusTimeout}}.validate())
}

// TestRenderedResult checks that rendered observations are stored beside
// the raw ones, replaced by a new render, and kept by a raw-only refetch.
func TestRenderedResult(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/", 1, 0, true)}}))
	rendered := Result{URLID: 1, State: StateDone, StatusCode: p(200),
		Raw:         &PageFieldsRow{Source: SourceRaw, Title: p("Raw"), WordCount: p(3), SimHash: p(int64(-5))},
		Headings:    []HeadingRow{{Source: SourceRaw, Level: 1, Text: "Raw"}, {Source: SourceRendered, Level: 1, Text: "Rendered"}},
		Links:       []LinkInput{{LinkRow: LinkRow{TargetURL: "http://h/js", Source: SourceRendered, Element: "a"}}},
		RenderState: RenderRendered,
		Rendered:    &PageFieldsRow{Source: SourceRendered, Title: p("Rendered"), WordCount: p(30)},
		RenderDiag: &RenderDiagRow{Status: RenderStatusOK, FinalURL: p("http://h/"), LoadMS: p(int64(12)), ConsoleErrors: 2,
			BlockedRequests: 1, Viewport: p("mobile"), BrowserVersion: p("HeadlessChrome/158"), AXTree: []byte("{}"), Screenshot: []byte{1}},
		Diffs: []RenderDiffRow{{Field: DiffWordCount, Raw: p("3"), Rendered: p("30"), Changed: true},
			{Field: DiffTitle, Raw: p("Raw"), Rendered: p("Rendered"), Changed: true}},
		RenderedBody: &BodyRow{Kind: BodyRenderedHTML, Encoding: "identity", Size: 1, Data: []byte("x")},
	}
	for range 2 {
		require.NoError(t, w.Exec(ctx, rendered))
	}
	row, err := s.URLByAddress(ctx, "http://h/")
	require.NoError(t, err)
	assert.Equal(t, RenderRendered, row.RenderState)
	assert.Equal(t, "Raw", *row.Title, "the grid copy stays raw")
	f, err := s.PageFieldsOf(ctx, 1, SourceRendered)
	require.NoError(t, err)
	assert.Equal(t, "Rendered", *f.Title)
	raw, err := s.PageFieldsOf(ctx, 1, SourceRaw)
	require.NoError(t, err)
	assert.Equal(t, int64(-5), *raw.SimHash)
	d, err := s.RenderDiagOf(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, d.ConsoleErrors)
	assert.Equal(t, "HeadlessChrome/158", *d.BrowserVersion)
	diffs, err := s.RenderDiffOf(ctx, 1)
	require.NoError(t, err)
	require.Len(t, diffs, 2)
	assert.Equal(t, DiffTitle, diffs[0].Field, "diffs come back in DiffFields order")
	hs, err := s.HeadingsOf(ctx, 1, SourceRendered)
	require.NoError(t, err)
	assert.Len(t, hs, 1, "saving twice does not duplicate rendered rows")

	// A raw-only refetch keeps the rendered observations.
	require.NoError(t, w.Exec(ctx, Result{URLID: 1, State: StateDone, StatusCode: p(200), Raw: &PageFieldsRow{Source: SourceRaw, Title: p("Raw 2")}}))
	_, err = s.PageFieldsOf(ctx, 1, SourceRendered)
	require.NoError(t, err)
	// A failed render replaces them.
	require.NoError(t, w.Exec(ctx, Result{URLID: 1, State: StateDone, StatusCode: p(200), RenderState: RenderFailed,
		RenderDiag: &RenderDiagRow{Status: RenderStatusTimeout, Error: p("timeout")}}))
	_, err = s.PageFieldsOf(ctx, 1, SourceRendered)
	require.ErrorIs(t, err, ErrNotFound)
	diffs, err = s.RenderDiffOf(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, diffs)
	_, err = s.BodyOf(ctx, 1, BodyRenderedHTML)
	require.ErrorIs(t, err, ErrNotFound)
	d, err = s.RenderDiagOf(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, RenderStatusTimeout, d.Status)
	row, _ = s.URLByAddress(ctx, "http://h/")
	assert.Equal(t, RenderFailed, row.RenderState)
	_, err = s.RenderDiagOf(ctx, 99)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestSaveSitemapAndFinalize(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/a", 2, 0, true)}}))
	require.NoError(t, w.Exec(ctx, SaveSitemap{URL: "http://h/index.xml", Kind: "index", StatusCode: p(200)}))
	require.NoError(t, w.Exec(ctx, SaveSitemap{URL: "http://h/s.xml", Kind: "urlset", ParentURL: p("http://h/index.xml"), StatusCode: p(200),
		Entries: []SitemapEntryInput{{Loc: "http://h/a", Hash: p(int64(2)), Lastmod: p("2026-01-01"),
			Alternates: []SitemapAlternateInput{{Lang: "en", Href: "http://h/a"}, {Lang: "fr", Href: "http://h/fr/a"}, {Lang: "", Href: "x"}}},
			{Loc: "http://h/later", Hash: p(int64(3))}, {Loc: "not a url"}}}))
	var alts int
	require.NoError(t, s.rdb.QueryRowContext(ctx, "SELECT COUNT(*) FROM sitemap_alternates").Scan(&alts))
	assert.Equal(t, 2, alts, "alternates are stored per entry; empty ones are dropped")
	a, _ := s.URLByAddress(ctx, "http://h/a")
	assert.True(t, a.InSitemap, "a known URL is marked at once")
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/later", 3, 1, true)}}))
	later, _ := s.URLByAddress(ctx, "http://h/later")
	assert.False(t, later.InSitemap)
	require.NoError(t, w.Exec(ctx, Finalize{}))
	later, _ = s.URLByAddress(ctx, "http://h/later")
	assert.True(t, later.InSitemap, "URLs found after the sitemap are marked by the analysis stage")
	r, err := s.Query(ctx, query.Request{View: query.ViewSitemap, Fields: []string{"sitemap_url", "loc", "status_code"}, CountTotal: true})
	require.NoError(t, err)
	assert.Equal(t, int64(3), r.Total)
	var trunc *string
	require.NoError(t, s.rdb.QueryRowContext(ctx, "SELECT truncated FROM sitemaps WHERE url = 'http://h/s.xml'").Scan(&trunc))
	require.NotNil(t, trunc, "a file read by this build records no truncation as the empty string, not NULL")
	assert.Empty(t, *trunc)
	require.NoError(t, w.Exec(ctx, SaveSitemap{URL: "http://h/big.xml", Kind: "urlset", StatusCode: p(200), Truncated: "entries"}))
	require.NoError(t, s.rdb.QueryRowContext(ctx, "SELECT truncated FROM sitemaps WHERE url = 'http://h/big.xml'").Scan(&trunc))
	require.NotNil(t, trunc)
	assert.Equal(t, "entries", *trunc)
	// Saving the sitemap again replaces its entries and alternates.
	require.NoError(t, w.Exec(ctx, SaveSitemap{URL: "http://h/s.xml", Kind: "urlset", StatusCode: p(200)}))
	require.NoError(t, s.rdb.QueryRowContext(ctx, "SELECT COUNT(*) FROM sitemap_alternates").Scan(&alts))
	assert.Zero(t, alts)
	require.Error(t, w.Exec(ctx, SaveSitemap{URL: "http://h/x", Kind: "rss"}))
}

func TestQueryEachStreams(t *testing.T) {
	s, w, _ := newStore(t)
	seed(t, w)
	var cols []string
	var urls []any
	err := s.QueryEach(context.Background(), query.Request{View: query.ViewURLs, Fields: []string{"url", "status_code"},
		Sort: []query.Sort{{Field: "url", Desc: true}}, Limit: 1, Offset: 3},
		func(c []query.Column) error {
			for _, x := range c {
				cols = append(cols, x.Name)
			}
			return nil
		}, func(row []any) error {
			urls = append(urls, row[0])
			return nil
		})
	require.NoError(t, err)
	assert.Equal(t, []string{"url", "status_code"}, cols)
	assert.Len(t, urls, 5, "offset and limit are ignored")
	assert.Equal(t, "http://x/", urls[0])
	err = s.QueryEach(context.Background(), query.Request{View: "nope"}, nil, func([]any) error { return nil })
	assert.ErrorIs(t, err, query.ErrInvalid)
	c, err := s.Counts(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Counts{Total: 5, Queued: 1, Done: 4, FetchedInternal: 4}, c)
}

// TestCrawlStatementsUseIndexes guards the per-page statements against
// plans that scan a whole table: without statistics SQLite once chose the
// low-selectivity links.source index, which made each page's save scan
// every link.
func TestCrawlStatementsUseIndexes(t *testing.T) {
	s, _, _ := newStore(t)
	stmts := append(clearRawSQL(), insertURLSQL,
		"SELECT MIN(depth) FROM urls WHERE state = 'queued'",
		"SELECT id FROM urls WHERE state = 'queued' AND depth = 1 AND (not_before IS NULL OR not_before <= 1) ORDER BY depth, id LIMIT 10",
		"SELECT COUNT(*) FROM links WHERE links.target_id = 1 AND +links.source = 'raw'",
		"SELECT COUNT(*) FROM links WHERE links.source_id = 1 AND +links.source = 'raw'")
	want := map[string]string{"links": "links_source", "headings": "headings_url", "images": "images_url",
		"hreflang": "hreflang_url", "structured_data": "structured_data_url"}
	for _, q := range stmts {
		rows, err := s.rdb.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q, 1)
		if err != nil {
			rows, err = s.rdb.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q)
		}
		if err != nil {
			args := make([]any, strings.Count(q, "?"))
			rows, err = s.rdb.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q, args...)
		}
		require.NoError(t, err, q)
		var plan []string
		for rows.Next() {
			var id, parent, notused int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &notused, &detail))
			plan = append(plan, detail)
		}
		require.NoError(t, rows.Close())
		joined := strings.Join(plan, "; ")
		assert.NotContains(t, joined, "SCAN ", "%s: %s", q, joined)
		assert.NotContains(t, joined, "links_source_flag", "%s: %s", q, joined)
		for table, idx := range want {
			if strings.Contains(q, "DELETE FROM "+table+" ") {
				assert.Contains(t, joined, idx, "%s: %s", q, joined)
			}
		}
	}
}
