// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

type harness struct {
	st  *store.Store
	w   *store.Writer
	eng *Engine
}

func newHarnessNet(t testing.TB, cfg config.CrawlConfig, n netpolicy.Options) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crawl.peakfocal")
	st, err := store.Create(context.Background(), path, store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := New(Options{Store: st, Writer: w, Config: cfg, Net: n})
	require.NoError(t, err)
	t.Cleanup(func() {
		eng.Close()
		_ = w.Close()
		_ = st.Close()
	})
	return &harness{st: st, w: w, eng: eng}
}

func newHarness(t testing.TB, cfg config.CrawlConfig) *harness {
	return newHarnessNet(t, cfg, netpolicy.Options{})
}

func (h *harness) run(t testing.TB, ctx context.Context) Outcome {
	t.Helper()
	require.NoError(t, h.eng.Seed(ctx))
	out, err := h.eng.Run(ctx)
	require.NoError(t, err)
	return out
}

func (h *harness) url(t testing.TB, u string) store.URLRow {
	t.Helper()
	row, err := h.st.URLByAddress(context.Background(), u)
	require.NoError(t, err, u)
	return row
}

func (h *harness) has(u string) bool {
	_, err := h.st.URLByAddress(context.Background(), u)
	return err == nil
}

func (h *harness) count(t testing.TB, req query.Request) int64 {
	t.Helper()
	req.CountTotal, req.Limit = true, 1
	r, err := h.st.Query(context.Background(), req)
	require.NoError(t, err)
	return r.Total
}

func where(conds ...string) query.Filter {
	var f query.Filter
	for _, c := range conds {
		cond, err := query.ParseCond(c)
		if err != nil {
			panic(err)
		}
		f.Conds = append(f.Conds, cond)
	}
	return f
}

func fastSite(t testing.TB, gen int) *fixturesite.Site {
	return fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: gen})
}

func fixtureConfig(site *fixturesite.Site) config.CrawlConfig {
	c := config.Default()
	c.StartURL = site.URL + "/"
	c.Speed.Workers = 8
	c.Speed.PerHost = 8
	c.Speed.MaxBackoff = config.Duration(200 * time.Millisecond)
	c.Limits.MaxResponseBytes = 256 << 10
	c.Limits.RequestTimeout = config.Duration(5 * time.Second)
	return c
}

func s(v *string) string {
	if v == nil {
		return "<nil>"
	}
	return *v
}

func TestFixtureCrawl(t *testing.T) {
	site := fastSite(t, 20)
	h := newHarness(t, fixtureConfig(site))
	require.Equal(t, Completed, h.run(t, t.Context()))
	b, x := site.URL, site.ExternalURL
	c, err := h.st.Counts(t.Context())
	require.NoError(t, err)
	assert.Zero(t, c.Queued+c.Fetching, "frontier exhausted")
	assert.Zero(t, c.Failed)

	// Robots.txt: the crawler's own group applies, with wildcard and $ rules.
	for path, line := range map[string]string{
		"/private/secret": "Disallow: /private/", "/search?sessionid=abc123": "Disallow: /*?sessionid=",
		"/files/report.pdf": "Disallow: /*.pdf$", "/blog/drafts/secret": "Disallow: /blog/drafts/",
		"/blocked-for-us/page": "Disallow: /blocked-for-us/",
	} {
		r := h.url(t, b+path)
		assert.Equal(t, store.StateSkipped, r.State, path)
		assert.Equal(t, SkipBlockedByRobots, s(r.SkipReason), path)
		assert.Contains(t, s(r.RobotsLine), line, path)
		assert.False(t, *r.Indexable, path)
		assert.Equal(t, ReasonBlockedByRobots, s(r.IndexabilityReason), path)
		assert.Nil(t, r.StatusCode, "blocked URLs are never fetched: %s", path)
	}
	for _, path := range []string{"/private/allowed-page", "/files/report.pdf?download=1", "/blog/drafts/public", "/search?q=widgets"} {
		r := h.url(t, b+path)
		assert.Equal(t, store.StateDone, r.State, path)
		assert.True(t, *r.RobotsAllowed, path)
	}
	assert.Contains(t, s(h.url(t, b+"/private/allowed-page").RobotsLine), "Allow: /private/allowed-page")

	// Redirects: hops recorded, loops and the hop limit detected.
	chain := h.url(t, b+"/redirect/chain-1")
	assert.Equal(t, 301, *chain.StatusCode)
	assert.Equal(t, 3, chain.RedirectCount)
	assert.Equal(t, b+"/redirect/final", s(chain.FinalURL))
	require.NotNil(t, chain.RedirectTargetID)
	assert.Equal(t, int64(3), h.count(t, query.Request{View: query.ViewRedirects, Filter: where("url=" + b + "/redirect/chain-1")}))
	assert.Equal(t, ReasonRedirected, s(chain.IndexabilityReason))
	assert.Equal(t, "redirect loop", s(h.url(t, b+"/redirect/loop-a").Error))
	assert.Equal(t, "redirect loop", s(h.url(t, b+"/redirect/self").Error))
	assert.Equal(t, "too many redirects", s(h.url(t, b+"/redirect/too-many").Error))
	assert.Equal(t, "redirect without a Location header", s(h.url(t, b+"/redirect/no-location").Error))
	assert.Equal(t, b+"/about", s(h.url(t, b+"/redirect/relative").FinalURL))
	assert.Equal(t, "redirect", h.url(t, b+"/redirect/chain-2").DiscoveredVia, "each hop target is crawled too")

	// Status codes and back-off.
	assert.Equal(t, 404, *h.url(t, b+"/status/404").StatusCode)
	assert.Equal(t, ReasonServerError, s(h.url(t, b+"/status/500").IndexabilityReason))
	once := h.url(t, b+"/ratelimit/once")
	assert.Equal(t, 200, *once.StatusCode, "retried after Retry-After")
	assert.Equal(t, 2, once.Attempts)
	always := h.url(t, b+"/ratelimit/always")
	assert.Equal(t, 429, *always.StatusCode)
	assert.Equal(t, 4, always.Attempts, "one try and three retries")

	// Indexability.
	for path, reason := range map[string]string{
		"/noindex/meta": ReasonNoindex, "/noindex/none": ReasonNoindex, "/noindex/googlebot": ReasonNoindex,
		"/noindex/header": ReasonNoindex, "/noindex/header-and-meta": ReasonNoindex,
		"/canonical/to-target": ReasonCanonicalised, "/canonical/header": ReasonCanonicalised, "/canonical/relative": ReasonCanonicalised,
	} {
		r := h.url(t, b+path)
		assert.False(t, *r.Indexable, path)
		assert.Equal(t, reason, s(r.IndexabilityReason), path)
	}
	for _, path := range []string{"/", "/noindex/index-follow", "/noindex/header-other-bot", "/canonical/self", "/canonical/in-body", "/canonical/multiple", "/canonical/conflict-header"} {
		assert.True(t, *h.url(t, b+path).Indexable, path)
	}
	hc := h.url(t, b+"/canonical/conflict-header")
	assert.Equal(t, b+"/canonical/self", s(hc.Canonical))
	assert.Equal(t, b+"/canonical/target", s(hc.CanonicalHeader))
	assert.Equal(t, b+"/canonical/target", s(h.url(t, b+"/canonical/relative").Canonical), "relative canonicals are resolved")

	// Page fields.
	assert.Equal(t, "Café crème brûlée", s(h.url(t, b+"/charset/latin1").Title))
	assert.Equal(t, "日本語", s(h.url(t, b+"/charset/shift-jis").Title))
	nt := h.url(t, b+"/onpage/no-title")
	assert.Nil(t, nt.Title)
	assert.Equal(t, "", s(h.url(t, b+"/onpage/empty-title").Title))
	assert.Equal(t, 3, *h.url(t, b+"/onpage/multiple-h1").H1Count)
	assert.Equal(t, "otherbot: noindex", s(h.url(t, b+"/noindex/header-other-bot").XRobotsTag))
	assert.Equal(t, "googlebot: noindex", s(h.url(t, b+"/noindex/googlebot").MetaRobots))
	big := h.url(t, b+"/large/oversized")
	assert.Contains(t, s(big.Error), "size limit")
	assert.Equal(t, int64(256<<10), *big.ContentLength)
	assert.Equal(t, int64(9), h.count(t, query.Request{View: query.ViewHeadings, Filter: where("url=" + b + "/onpage/headings")}))

	// Links: anchors, rel, positions, and the external host status-only.
	assert.Equal(t, int64(1), h.count(t, query.Request{View: query.ViewLinks, Filter: where("source_url="+b+"/links/external", "rel=ugc nofollow", "nofollow=true")}))
	assert.Positive(t, h.count(t, query.Request{View: query.ViewLinks, Filter: where("source_url="+b+"/", "position=nav")}))
	ext := h.url(t, x+"/ok")
	assert.False(t, ext.IsInternal)
	assert.Equal(t, 200, *ext.StatusCode)
	assert.Nil(t, ext.Title, "external pages are not parsed")
	assert.Nil(t, ext.Indexable)
	assert.Equal(t, 404, *h.url(t, x+"/404").StatusCode)
	assert.False(t, h.has(x+"/deeper"), "links on external pages are never followed")
	assert.Positive(t, h.url(t, b+"/about").Inlinks)

	// Sitemaps from robots.txt are read and compared, not crawled.
	assert.Equal(t, int64(12), h.count(t, query.Request{View: query.ViewSitemap, Filter: where("sitemap_url=" + b + "/sitemaps/pages.xml")}))
	assert.True(t, h.url(t, b+"/about").InSitemap)
	assert.False(t, h.url(t, b+"/contact").InSitemap)
	assert.False(t, h.has(b+"/orphan/in-sitemap-only"), "sitemap-only pages are not crawled in spider mode")
	assert.Equal(t, int64(20), h.count(t, query.Request{View: query.ViewSitemap, Filter: where("sitemap_url=" + b + "/sitemaps/gen.xml.gz")}))
}

func TestCancelStopsWithinTwoSeconds(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{HangDelay: time.Minute, GeneratedPages: 10})
	c := fixtureConfig(site)
	c.Mode, c.StartURL = config.ModeList, ""
	c.URLs = []string{site.URL + "/slow/hang", site.URL + "/gen/0", site.URL + "/status/404"}
	c.Limits.RequestTimeout = config.Duration(time.Minute)
	h := newHarness(t, c)
	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, h.eng.Seed(ctx))
	type result struct {
		out Outcome
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := h.eng.Run(ctx)
		done <- result{out, err}
	}()
	require.Eventually(t, func() bool { return h.eng.Stats().Done >= 2 && h.eng.Stats().InFlight == 1 }, 5*time.Second, 10*time.Millisecond)
	start := time.Now()
	cancel()
	r := <-done
	elapsed := time.Since(start)
	require.NoError(t, r.err)
	assert.Equal(t, Cancelled, r.out)
	assert.Less(t, elapsed, 2*time.Second, "cancellation stops everything within 2 s")
	t.Logf("cancelled with a request in flight in %s", elapsed)
	row := h.url(t, site.URL+"/slow/hang")
	assert.Equal(t, store.StateQueued, row.State, "the interrupted URL goes back to the queue")

	// Inline checks: page findings were written with the results while
	// the crawl ran; site rules wait for the analysis pass, which a
	// cancelled run never reaches.
	got := ruleURLs(t, h)
	assert.Contains(t, got["CLIENT_ERROR_4XX"], site.URL+"/status/404")
	cat, err := rules.Default()
	require.NoError(t, err)
	for id := range got {
		r, ok := cat.Get(id)
		require.True(t, ok, id)
		assert.Equal(t, rules.ScopePage, r.Meta().Scope, "%s: no site rule has run", id)
	}
}

func TestPauseResumeAndStop(t *testing.T) {
	site := fastSite(t, 300)
	c := genConfig(site, 4)
	c.Speed.MaxURLsPerSecond = 200
	h := newHarness(t, c)
	ctx := t.Context()
	require.NoError(t, h.eng.Seed(ctx))
	go func() {
		require.Eventually(t, func() bool { return h.eng.Stats().Done >= 40 }, time.Minute, 5*time.Millisecond)
		h.eng.Pause()
	}()
	out, err := h.eng.Run(ctx)
	require.NoError(t, err)
	require.Equal(t, Paused, out)
	cnt, err := h.st.Counts(ctx)
	require.NoError(t, err)
	assert.Zero(t, cnt.Fetching, "a paused crawl has nothing in flight")
	assert.Positive(t, cnt.Queued)
	assert.Less(t, cnt.Done, int64(300))

	go func() {
		require.Eventually(t, func() bool { return h.eng.Stats().Done >= 150 }, time.Minute, 5*time.Millisecond)
		h.eng.Stop()
	}()
	out, err = h.eng.Run(ctx)
	require.NoError(t, err)
	require.Equal(t, Stopped, out)
	meta, err := h.st.Meta(ctx)
	require.NoError(t, err)
	assert.Equal(t, "complete", meta[store.MetaState], "a stopped crawl runs the analysis stage")
	cnt, _ = h.st.Counts(ctx)
	assert.Zero(t, cnt.Fetching)

	out, err = h.eng.Run(ctx)
	require.NoError(t, err)
	require.Equal(t, Completed, out, "a stopped crawl can be resumed")
	cnt, _ = h.st.Counts(ctx)
	assert.Equal(t, int64(300), cnt.Done)
	assert.Equal(t, int64(300), h.count(t, query.Request{View: query.ViewURLs, Filter: where("url^=" + site.URL + "/gen/")}), "every page once: no duplicate URLs")
}

func TestLimitsAndFilters(t *testing.T) {
	site := fastSite(t, 100)
	c := genConfig(site, 4)
	c.Limits.MaxDepth = 2
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Zero(t, h.count(t, query.Request{View: query.ViewURLs, Filter: where("state=done", "depth>2")}))
	assert.Positive(t, h.count(t, query.Request{View: query.ViewURLs, Filter: where("skip_reason=max_depth", "depth=3")}))
	assert.Positive(t, h.count(t, query.Request{View: query.ViewURLs, Filter: where("skip_reason=not_included_by_filter")}), "the home link is outside /gen/")

	c = genConfig(site, 4)
	c.Limits.MaxURLs = 10
	c.Filters.Exclude = []string{"/gen/1$"}
	h = newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Equal(t, int64(10), h.count(t, query.Request{View: query.ViewURLs, Filter: where("state=done", "is_internal=true")}), "max_urls is exact")
	assert.Equal(t, store.StateSkipped, h.url(t, site.URL+"/gen/1").State)
	assert.Equal(t, SkipExcluded, s(h.url(t, site.URL+"/gen/1").SkipReason))
}

func TestModes(t *testing.T) {
	site := fastSite(t, 10)
	c := fixtureConfig(site)
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", []string{site.URL + "/about", site.URL + "/products/", site.URL + "/about#dup"}
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Equal(t, int64(2), h.count(t, query.Request{View: query.ViewURLs}), "list mode crawls the list only, once each")
	assert.Equal(t, "list", h.url(t, site.URL+"/about").DiscoveredVia)
	assert.Positive(t, h.count(t, query.Request{View: query.ViewLinks}), "links are still recorded")

	c = fixtureConfig(site)
	c.Mode, c.StartURL, c.SitemapURL = config.ModeSitemap, "", site.URL+"/sitemaps/pages.xml"
	h = newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Equal(t, int64(12), h.count(t, query.Request{View: query.ViewURLs}))
	orphan := h.url(t, site.URL+"/orphan/in-sitemap-only")
	assert.Equal(t, 200, *orphan.StatusCode)
	assert.True(t, orphan.InSitemap)
	assert.Equal(t, 0, orphan.Depth)
	assert.Equal(t, store.StateSkipped, h.url(t, site.URL+"/private/secret").State)
	assert.False(t, h.url(t, site.ExternalURL+"/ok").IsInternal)

	c.SitemapURL = site.URL + "/sitemap_index.xml"
	h = newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	assert.Equal(t, int64(10), h.count(t, query.Request{View: query.ViewURLs, Filter: where("url^=" + site.URL + "/gen/")}), "the gzip child sitemap is read through the index")
}

func TestRobotsIgnoreReport(t *testing.T) {
	site := fastSite(t, 5)
	c := fixtureConfig(site)
	c.Robots = config.RobotsIgnoreReport
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", []string{site.URL + "/private/secret"}
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	r := h.url(t, site.URL+"/private/secret")
	assert.Equal(t, store.StateDone, r.State)
	assert.Equal(t, 200, *r.StatusCode)
	assert.False(t, *r.RobotsAllowed, "the block is still reported")
	assert.Contains(t, s(r.RobotsLine), "Disallow: /private/")
	assert.False(t, *r.Indexable, "a page robots.txt disallows is not indexable, fetched or not")
	assert.Equal(t, ReasonBlockedByRobots, s(r.IndexabilityReason))
}

type fakeNet struct {
	names  map[string]string
	target string
}

func (f fakeNet) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	if a, ok := f.names[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (f fakeNet) DialContext(ctx context.Context, network, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, f.target)
}

func TestStrictPolicy(t *testing.T) {
	site := fastSite(t, 5)
	c := fixtureConfig(site)
	c.Network = config.PolicyStrict
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	r := h.url(t, site.URL+"/")
	assert.Equal(t, store.StateFailed, r.State, "strict refuses the loopback fixture")
	assert.Contains(t, s(r.Error), "blocked by network policy")
	assert.Equal(t, ReasonFetchError, s(r.IndexabilityReason))

	// With a resolver that makes the fixture look public, strict crawls
	// it but refuses every link and redirect to the loopback address.
	host := strings.TrimPrefix(site.URL, "http://")
	_, port, _ := net.SplitHostPort(host)
	fn := fakeNet{target: host, names: map[string]string{"public.test": "93.184.215.14"}}
	c = fixtureConfig(site)
	c.Network = config.PolicyStrict
	c.Mode, c.StartURL, c.URLs = config.ModeList, "", []string{"http://public.test:" + port + "/links/broken", "http://public.test:" + port + "/redirect/external"}
	c.Robots = config.RobotsIgnoreReport
	h = newHarnessNet(t, c, netpolicy.Options{Resolver: fn, Dialer: fn})
	require.Equal(t, Completed, h.run(t, t.Context()))
	page := h.url(t, "http://public.test:"+port+"/links/broken")
	assert.Equal(t, 200, *page.StatusCode)
	red := h.url(t, "http://public.test:"+port+"/redirect/external")
	assert.Equal(t, 301, *red.StatusCode)
	assert.Contains(t, s(red.Error), "blocked by network policy", "the redirect hop to 127.0.0.1 is revalidated and refused")
}

func TestIndexability(t *testing.T) {
	u := "http://h/p"
	cases := []struct {
		name   string
		in     indexInput
		ok     bool
		reason string
	}{
		{"plain 200", indexInput{URL: u, Status: 200}, true, ""},
		{"self canonical", indexInput{URL: u, Status: 200, HeadCanonicals: []string{u}}, true, ""},
		{"canonicalised", indexInput{URL: u, Status: 200, HeadCanonicals: []string{"http://h/q"}}, false, ReasonCanonicalised},
		{"header canonical", indexInput{URL: u, Status: 200, HTTPCanonicals: []string{"http://h/q"}}, false, ReasonCanonicalised},
		{"agreeing canonicals", indexInput{URL: u, Status: 200, HeadCanonicals: []string{"http://h/q"}, HTTPCanonicals: []string{"http://h/q"}}, false, ReasonCanonicalised},
		{"conflicting canonicals", indexInput{URL: u, Status: 200, HeadCanonicals: []string{"http://h/q"}, HTTPCanonicals: []string{"http://h/r"}}, true, ""},
		{"noindex", indexInput{URL: u, Status: 200, Noindex: true}, false, ReasonNoindex},
		{"noindex beats canonical", indexInput{URL: u, Status: 200, Noindex: true, HeadCanonicals: []string{"http://h/q"}}, false, ReasonNoindex},
		{"redirect", indexInput{URL: u, Status: 301}, false, ReasonRedirected},
		{"404", indexInput{URL: u, Status: 404}, false, ReasonClientError},
		{"503", indexInput{URL: u, Status: 503}, false, ReasonServerError},
		{"204", indexInput{URL: u, Status: 204}, false, ReasonOtherStatus},
		{"robots", indexInput{URL: u, RobotsBlocked: true}, false, ReasonBlockedByRobots},
		{"fetch error", indexInput{URL: u, FetchFailed: true}, false, ReasonFetchError},
	}
	for _, c := range cases {
		ok, reason := indexability(c.in)
		assert.Equal(t, c.ok, ok, c.name)
		assert.Equal(t, c.reason, reason, c.name)
	}
}

// TestPerURLErrors checks that failures are recorded on their URLs and
// never stop the crawl: an unreachable host, a timeout and a robots.txt
// that answers 503.
func TestPerURLErrors(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{HangDelay: time.Minute, GeneratedPages: 3})
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := "http://" + l.Addr().String() + "/gone"
	require.NoError(t, l.Close())
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("<title>never fetched</title>"))
	}))
	t.Cleanup(down.Close)

	c := fixtureConfig(site)
	c.Mode, c.StartURL = config.ModeList, ""
	c.URLs = []string{closed, site.URL + "/slow/hang", site.URL + "/about", down.URL + "/page"}
	c.Limits.RequestTimeout = config.Duration(300 * time.Millisecond)
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))

	gone := h.url(t, closed)
	assert.Equal(t, store.StateFailed, gone.State)
	assert.Contains(t, s(gone.Error), "robots.txt could not be fetched")
	hang := h.url(t, site.URL+"/slow/hang")
	assert.Equal(t, store.StateFailed, hang.State)
	assert.Regexp(t, `timeout|deadline exceeded`, s(hang.Error))
	assert.Equal(t, ReasonFetchError, s(hang.IndexabilityReason))
	assert.Equal(t, store.StateDone, h.url(t, site.URL+"/about").State, "other URLs are unaffected")
	r5 := h.url(t, down.URL+"/page")
	assert.Equal(t, store.StateSkipped, r5.State)
	assert.Equal(t, SkipRobotsUnreachable, s(r5.SkipReason))
	assert.Contains(t, s(r5.RobotsLine), "unreachable")
}

// TestMaxURLsCountsFetchesOnly runs a capped crawl of the full fixture,
// where robots.txt blocks and 429 retries occur, then resumes it.
func TestMaxURLsCountsFetchesOnly(t *testing.T) {
	site := fastSite(t, 20)
	c := fixtureConfig(site)
	c.Limits.MaxURLs = 60
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	fetched := func() int64 {
		cnt, err := h.st.Counts(t.Context())
		require.NoError(t, err)
		return cnt.FetchedInternal
	}
	assert.Equal(t, int64(60), fetched(), "skipped URLs and retries do not use up the cap")
	assert.Positive(t, h.count(t, query.Request{View: query.ViewURLs, Filter: where("skip_reason=blocked_by_robots")}))
	out, err := h.eng.Run(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Completed, out)
	assert.Equal(t, int64(60), fetched(), "resuming a capped crawl fetches nothing more")
}

// TestSingleWorker guards the scheduler's hand-off: with one worker every
// completion races the next dispatch.
func TestSingleWorker(t *testing.T) {
	site := fastSite(t, 60)
	for range 3 {
		h := newHarness(t, genConfig(site, 1))
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		out := h.run(t, ctx)
		cancel()
		require.Equal(t, Completed, out)
		assert.Equal(t, int64(60), h.count(t, query.Request{View: query.ViewURLs, Filter: where("state=done", "is_internal=true")}))
	}
}

// TestRedirectHopsRespectRobots follows a redirect into a path robots.txt
// disallows: the hop is recorded but never requested.
func TestRedirectHopsRespectRobots(t *testing.T) {
	var secretHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /secret\n"))
	})
	mux.HandleFunc("/r", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/secret", http.StatusFound) })
	mux.HandleFunc("/secret", func(w http.ResponseWriter, _ *http.Request) {
		secretHits.Add(1)
		_, _ = w.Write([]byte("<title>secret</title>"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{srv.URL + "/r"}
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	r := h.url(t, srv.URL+"/r")
	assert.Equal(t, 302, *r.StatusCode)
	assert.Contains(t, s(r.Error), "blocked by robots.txt")
	assert.Zero(t, secretHits.Load(), "the disallowed hop is never requested")
}

func TestPauseBeforeRunAndReseed(t *testing.T) {
	site := fastSite(t, 30)
	h := newHarness(t, genConfig(site, 2))
	ctx := t.Context()
	h.eng.Pause()
	require.NoError(t, h.eng.Seed(ctx))
	meta, err := h.st.Meta(ctx)
	require.NoError(t, err)
	assert.Empty(t, meta[store.MetaSeeded], "seeding ended by a pause is not marked complete")
	out, err := h.eng.Run(ctx)
	require.NoError(t, err)
	assert.Equal(t, Paused, out, "a pause asked for during seeding applies to the run")
	h.eng.Stop() // a stop that arrives after the run ended
	h.eng.Prepare()
	require.NoError(t, h.eng.Seed(ctx))
	meta, _ = h.st.Meta(ctx)
	assert.Equal(t, "1", meta[store.MetaSeeded], "Prepare cleared the stale stop")
	out, err = h.eng.Run(ctx)
	require.NoError(t, err)
	assert.Equal(t, Completed, out)
	assert.Equal(t, int64(30), h.count(t, query.Request{View: query.ViewURLs, Filter: where("state=done", "is_internal=true")}))
}

func TestCredentialsStayOffCleartext(t *testing.T) {
	cfg := config.Default()
	cfg.StartURL = "https://a.test/"
	h := newHarness(t, cfg)
	for u, want := range map[string]bool{"https://a.test/x": true, "http://a.test/x": false, "https://b.test/": false} {
		pu, err := url.Parse(u)
		require.NoError(t, err)
		assert.Equal(t, want, h.eng.private(pu), u)
	}
	cfg.StartURL = "http://a.test/"
	h = newHarness(t, cfg)
	pu, _ := url.Parse("http://a.test/x")
	assert.True(t, h.eng.private(pu), "an http crawl was chosen by the user")
}
