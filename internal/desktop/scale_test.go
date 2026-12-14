// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestGridScale times the windows the desktop grid asks for, through the
// real service, on a large crawl file: PEAKFOCAL_SCALE_FILE names it (for
// example the file store.TestScale keeps with PEAKFOCAL_SCALE_KEEP=1).
// Each case runs five times; the log shows the median and the slowest.
// docs/BENCHMARKS.md records a run.
func TestGridScale(t *testing.T) {
	path := os.Getenv("PEAKFOCAL_SCALE_FILE")
	if path == "" {
		t.Skip("set PEAKFOCAL_SCALE_FILE to a large crawl file")
	}
	ctx := context.Background()
	svc := service.New(service.Options{DataDir: t.TempDir()})
	a, _ := newTestApp(t, svc)
	start := time.Now()
	st, err := NewCrawlAPI(a).Open(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = NewCrawlAPI(a).Close(context.WithoutCancel(ctx), st.ID) })
	d := NewDataAPI(a)
	first, err := d.Rows(ctx, GridRequest{CrawlID: st.ID, Section: "all", Limit: 100, CountTotal: true})
	require.NoError(t, err)
	t.Logf("open to first window with its count: %s (%d rows)", time.Since(start).Round(time.Microsecond), first.Total)
	n := int(first.Total)
	mid, deep := n/2, n-100

	type tc struct {
		name string
		req  GridRequest
	}
	srt := func(f string, desc bool) []query.Sort { return []query.Sort{{Field: f, Desc: desc}} }
	cases := []tc{
		{"all: first window", GridRequest{Section: "all"}},
		{"all: middle", GridRequest{Section: "all", Offset: mid}},
		{"all: last", GridRequest{Section: "all", Offset: deep}},
		{"internal html: first", GridRequest{Section: "internal_html"}},
		{"internal html: middle", GridRequest{Section: "internal_html", Offset: mid}},
		{"internal html: last", GridRequest{Section: "internal_html", Offset: deep}},
		{"html chip: middle", GridRequest{Section: "all", TypeFilter: "html", Offset: mid}},
		{"sort url: middle", GridRequest{Section: "all", Sort: srt("url", false), Offset: mid}},
		{"sort title: middle", GridRequest{Section: "all", Sort: srt("title", false), Offset: mid}},
		{"sort title desc: last", GridRequest{Section: "all", Sort: srt("title", true), Offset: deep}},
		{"sort response_ms desc: middle", GridRequest{Section: "all", Sort: srt("response_ms", true), Offset: mid}},
		{"sort word_count: last", GridRequest{Section: "all", Sort: srt("word_count", false), Offset: deep}},
		{"sort inlinks desc: middle", GridRequest{Section: "all", Sort: srt("inlinks", true), Offset: mid}},
		{"internal html sort title: first", GridRequest{Section: "internal_html", Sort: srt("title", false)}},
		{"internal html sort title: middle", GridRequest{Section: "internal_html", Sort: srt("title", false), Offset: mid}},
		{"titles section sort title_length: middle", GridRequest{Section: "titles", Sort: srt("title_length", false), Offset: mid}},
		{"client errors: first", GridRequest{Section: "client_errors"}},
		{"client errors sort url", GridRequest{Section: "client_errors", Sort: srt("url", false)}},
		{"client errors sort url: offset 10000", GridRequest{Section: "client_errors", Sort: srt("url", false), Offset: 10000}},
		{"server errors sort response_ms desc", GridRequest{Section: "server_errors", Sort: srt("response_ms", true)}},
		{"non indexable sort url: middle", GridRequest{Section: "non_indexable", Sort: srt("url", false), Offset: 25000}},
		{"filter status 404 sort title", GridRequest{Section: "all", Conds: []GridCond{{Field: "status_code", Op: query.OpEq, Value: "404"}}, Sort: srt("title", false)}},
		{"filter depth=3 sort url: middle", GridRequest{Section: "all", Conds: []GridCond{{Field: "depth", Op: query.OpEq, Value: "3"}}, Sort: srt("url", false), Offset: 40000}},
		{"search contains (scan)", GridRequest{Section: "all", Search: "page-77777"}},
		{"all with count", GridRequest{Section: "all", CountTotal: true}},
		{"internal html with count", GridRequest{Section: "internal_html", CountTotal: true}},
		{"client errors with count", GridRequest{Section: "client_errors", CountTotal: true}},
	}
	for _, c := range cases {
		c.req.CrawlID, c.req.Limit = st.ID, 100
		var times []time.Duration
		for range 5 {
			s := time.Now()
			w, err := d.Rows(ctx, c.req)
			require.NoError(t, err, c.name)
			require.NotEmpty(t, w.Rows, c.name)
			times = append(times, time.Since(s))
		}
		slices.Sort(times)
		t.Logf("%-45s median %8s  max %8s", c.name, times[2].Round(time.Microsecond), times[4].Round(time.Microsecond))
	}
	// Scrolling on from a jump: the blocks after and before a window
	// read from the remembered neighbouring rows.
	scrolls := []tc{
		{"scroll from middle", GridRequest{Section: "all"}},
		{"scroll internal html sorted by title", GridRequest{Section: "internal_html", Sort: srt("title", false)}},
		{"scroll titles by title_length desc", GridRequest{Section: "titles", Sort: srt("title_length", true)}},
		{"scroll depth=3 sorted by url", GridRequest{Section: "all", Conds: []GridCond{{Field: "depth", Op: query.OpEq, Value: "3"}}, Sort: srt("url", false)}},
	}
	for _, c := range scrolls {
		c.req.CrawlID, c.req.Limit = st.ID, 100
		total, err := d.Rows(ctx, GridRequest{CrawlID: st.ID, Section: c.req.Section, Conds: c.req.Conds, Limit: 1, CountTotal: true})
		require.NoError(t, err)
		base := int(total.Total) / 2
		c.req.Offset = base
		s := time.Now()
		_, err = d.Rows(ctx, c.req)
		require.NoError(t, err)
		jump := time.Since(s)
		var times []time.Duration
		for _, step := range []int{1, 2, 3, 4, 5, -1, -2, -3, -4, -5} {
			c.req.Offset = base + step*100
			s := time.Now()
			w, err := d.Rows(ctx, c.req)
			require.NoError(t, err)
			require.NotEmpty(t, w.Rows)
			times = append(times, time.Since(s))
		}
		slices.Sort(times)
		t.Logf("%-45s jump %8s, next 10 blocks median %8s max %8s", c.name, jump.Round(time.Microsecond), times[5].Round(time.Microsecond), times[9].Round(time.Microsecond))
	}

	for _, s := range Sections() {
		if s.View == "" {
			continue
		}
		q, _, err := GridRequest{CrawlID: st.ID, Section: s.ID, Limit: 1, CountTotal: true}.request()
		require.NoError(t, err)
		q.Fields = q.Fields[:1]
		start := time.Now()
		res, err := svc.Rows(ctx, st.ID, q)
		require.NoError(t, err)
		t.Logf("count of section %-30s %8s (%d rows)", s.ID, time.Since(start).Round(time.Microsecond), res.Total)
	}
	var times []time.Duration
	for range 3 {
		s := time.Now()
		_, err := d.Counts(ctx, st.ID)
		require.NoError(t, err)
		times = append(times, time.Since(s))
	}
	slices.Sort(times)
	t.Logf("%-45s median %8s  max %8s", "navigation counts (every section)", times[1].Round(time.Microsecond), times[2].Round(time.Microsecond))
}
