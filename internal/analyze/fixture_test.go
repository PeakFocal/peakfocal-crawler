// SPDX-License-Identifier: Apache-2.0

package analyze_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/analyze"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/crawl"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

type crawled struct {
	st  *store.Store
	w   *store.Writer
	eng *crawl.Engine
	cfg config.CrawlConfig
	ctx context.Context
}

func crawlFixture(t *testing.T, mutate func(*config.CrawlConfig)) (*crawled, *fixturesite.Site) {
	t.Helper()
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5})
	c := config.Default()
	c.StartURL = site.URL + "/"
	c.Speed.Workers, c.Speed.PerHost = 8, 8
	c.Speed.MaxBackoff = config.Duration(200 * time.Millisecond)
	c.Limits.MaxResponseBytes = 256 << 10
	c.Limits.RequestTimeout = config.Duration(5 * time.Second)
	if mutate != nil {
		mutate(&c)
	}
	st, err := store.Create(context.Background(), filepath.Join(t.TempDir(), "c.peakfocal"), store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := crawl.New(crawl.Options{Store: st, Writer: w, Config: c})
	require.NoError(t, err)
	t.Cleanup(func() { eng.Close(); _ = w.Close(); _ = st.Close() })
	require.NoError(t, eng.Seed(t.Context()))
	out, err := eng.Run(t.Context())
	require.NoError(t, err)
	require.Equal(t, crawl.Completed, out)
	return &crawled{st: st, w: w, eng: eng, cfg: c, ctx: context.Background()}, site
}

func (c *crawled) rows(t *testing.T, v query.View, fields []string, conds ...string) [][]any {
	t.Helper()
	req := query.Request{View: v, Fields: fields, Limit: query.MaxLimit}
	for _, s := range conds {
		cond, err := query.ParseCond(s)
		require.NoError(t, err)
		req.Filter.Conds = append(req.Filter.Conds, cond)
	}
	r, err := c.st.Query(c.ctx, req)
	require.NoError(t, err)
	return r.Rows
}

func (c *crawled) url(t *testing.T, u string) store.URLRow {
	t.Helper()
	row, err := c.st.URLByAddress(c.ctx, u)
	require.NoError(t, err, u)
	return row
}

// members returns the URLs of the duplicate group of a kind that holds u.
func (c *crawled) members(t *testing.T, kind, u string) []string {
	t.Helper()
	g := c.rows(t, query.ViewDuplicates, []string{"group_id"}, "kind="+kind, "url="+u)
	if len(g) == 0 {
		return nil
	}
	var out []string
	for _, r := range c.rows(t, query.ViewDuplicates, []string{"url"}, "group_id="+jsonNum(g[0][0])) {
		s, _ := r[0].(string)
		out = append(out, s)
	}
	return out
}

func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func sumOrphans(t *testing.T, c *crawled) int64 {
	t.Helper()
	s, err := c.st.ReadSummary(c.ctx)
	require.NoError(t, err)
	return s.Orphans
}

// TestListModeHasNoOrphans: pages chosen by a list are not orphans.
func TestListModeHasNoOrphans(t *testing.T) {
	c, _ := crawlFixture(t, func(c *config.CrawlConfig) {
		c.URLs = []string{c.StartURL + "about", c.StartURL + "canonical/chain-b"}
		c.Mode, c.StartURL = config.ModeList, ""
	})
	assert.Zero(t, sumOrphans(t, c))
}

func TestFixtureAnalysis(t *testing.T) {
	c, site := crawlFixture(t, nil)
	u := func(p string) string { return site.URL + p }

	// A1: exact duplicates among indexable pages (the ?sort=asc variant
	// has no canonical, so it is an indexable duplicate too).
	dups := []string{u("/dup/page-1"), u("/dup/page-2"), u("/dup/page-1?sort=asc")}
	assert.ElementsMatch(t, append(dups, u("/dup/same-title")), c.members(t, store.DupTitle, u("/dup/page-1")))
	assert.ElementsMatch(t, append(dups, u("/dup/same-description")), c.members(t, store.DupDescription, u("/dup/page-1")))
	assert.ElementsMatch(t, append(dups, u("/dup/same-h1")), c.members(t, store.DupH1, u("/dup/page-1")))
	assert.ElementsMatch(t, dups, c.members(t, store.DupContent, u("/dup/page-1")))
	assert.Empty(t, c.members(t, store.DupTitle, u("/contact")), "a unique title is in no group")
	assert.Empty(t, c.members(t, store.DupTitle, u("/canonical/to-target")), "a canonicalised page is not compared")
	// A6: the near duplicate joins the exact ones; other pages do not.
	assert.ElementsMatch(t, append(dups, u("/dup/near")), c.members(t, store.DupNearContent, u("/dup/near")))
	assert.Empty(t, c.members(t, store.DupNearContent, u("/contact")))

	// A2: redirect chains and loops, canonical chains.
	chain := c.rows(t, query.ViewChains, []string{"length", "is_loop", "final_url", "final_status", "path"}, "kind=redirect", "url="+u("/redirect/chain-1"))
	require.Len(t, chain, 1)
	assert.Equal(t, []any{int64(3), false, u("/redirect/final"), int64(200)}, chain[0][:4])
	var path []string
	pathText, _ := chain[0][4].(string)
	require.NoError(t, json.Unmarshal([]byte(pathText), &path))
	assert.Equal(t, []string{u("/redirect/chain-1"), u("/redirect/chain-2"), u("/redirect/chain-3"), u("/redirect/final")}, path,
		"the path starts with the page and lists every hop in order")
	loop := c.rows(t, query.ViewChains, []string{"is_loop"}, "kind=redirect", "url="+u("/redirect/loop-a"))
	require.Len(t, loop, 1)
	assert.Equal(t, true, loop[0][0])
	assert.Empty(t, c.rows(t, query.ViewChains, []string{"url"}, "kind=redirect", "url="+u("/redirect/301")), "a single hop is not a chain")
	cc := c.rows(t, query.ViewChains, []string{"length", "final_url", "path"}, "kind=canonical", "url="+u("/canonical/chain-a"))
	require.Len(t, cc, 1)
	assert.Equal(t, int64(2), cc[0][0])
	assert.Equal(t, u("/canonical/target"), cc[0][1])
	assert.Empty(t, c.rows(t, query.ViewChains, []string{"url"}, "kind=canonical", "url="+u("/canonical/to-target")))

	// A3: inlinks and orphans.
	assert.Positive(t, c.url(t, u("/about")).UniqueInlinks)
	assert.False(t, c.url(t, u("/about")).Orphan)
	assert.False(t, c.url(t, u("/")).Orphan, "the start URL is never an orphan")
	assert.True(t, c.url(t, u("/canonical/chain-b")).Orphan, "reached only as a canonical target, linked from nowhere")
	assert.False(t, c.url(t, u("/redirect/final")).Orphan, "a redirect target is reached through its redirect")
	assert.True(t, c.url(t, u("/markdown/negotiated.md")).Orphan, "reached only through llms.txt, linked from no page")
	assert.Equal(t, int64(3), sumOrphans(t, c))

	// A4: the sitemap-only page is listed but was never found by crawling.
	sm := c.rows(t, query.ViewSitemap, []string{"loc", "url_state"}, "loc="+u("/orphan/in-sitemap-only"))
	require.NotEmpty(t, sm)
	assert.Nil(t, sm[0][1], "never found by the crawl")
	sm = c.rows(t, query.ViewSitemap, []string{"url_state"}, "loc="+u("/about"))
	if len(sm) > 0 {
		assert.Equal(t, "done", sm[0][0])
	}
	sum, err := c.st.ReadSummary(c.ctx)
	require.NoError(t, err)
	assert.Positive(t, sum.SitemapNotCrawled)
	assert.Positive(t, sum.CrawledNotInSitemap)
	assert.Positive(t, sum.RedirectChains)
	assert.Positive(t, sum.CanonicalChains)
	assert.Positive(t, sum.DuplicateGroups[store.DupTitle])

	// A5: hreflang return links.
	ret := c.rows(t, query.ViewHreflang, []string{"has_return"}, "url="+u("/intl/en/"), "lang=fr")
	require.Len(t, ret, 1)
	assert.Equal(t, true, ret[0][0], "fr links back to en")
	ret = c.rows(t, query.ViewHreflang, []string{"has_return"}, "url="+u("/intl/de/"), "lang=en")
	require.Len(t, ret, 1)
	assert.Equal(t, false, ret[0][0], "en does not link back to de")
	assert.Positive(t, sum.HreflangNoReturn)
	// D5: alternates declared only in the sitemap become hreflang rows.
	sm2 := c.rows(t, query.ViewHreflang, []string{"href", "has_return"}, "source=sitemap", "url="+u("/intl/sitemap-a"), "lang=nl")
	require.Len(t, sm2, 1)
	assert.Equal(t, []any{u("/intl/sitemap-b"), true}, sm2[0], "sitemap-b declares sitemap-a back in the sitemap")

	// Running the pass again changes nothing.
	before := c.rows(t, query.ViewDuplicates, []string{"kind", "url"})
	require.NoError(t, analyze.Run(c.ctx, c.st, c.w, c.cfg, nil))
	assert.Equal(t, before, c.rows(t, query.ViewDuplicates, []string{"kind", "url"}))
}
