// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// TestScale is the on-demand scale benchmark of handoff section 14: it
// generates a crawl file with PEAKFOCAL_SCALE URL rows (for example
// 1000000) in PEAKFOCAL_SCALE_DIR (default a temporary directory; use a
// disk-backed directory, since the file is large) and times opening it
// and windowed queries on indexed columns, the quality bars being under
// 1 s to first results and under 300 ms per window. Results are logged;
// docs/PHASES.md records a run.
func TestScale(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("PEAKFOCAL_SCALE"))
	if n <= 0 {
		t.Skip("set PEAKFOCAL_SCALE to the number of rows to generate")
	}
	dir := os.Getenv("PEAKFOCAL_SCALE_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	path := filepath.Join(dir, "scale-"+strconv.Itoa(n)+".peakfocal")
	// PEAKFOCAL_SCALE_KEEP keeps the file for other benchmarks (the
	// desktop grid benchmark opens it) and reuses one left by an
	// earlier run instead of generating it again.
	keep := os.Getenv("PEAKFOCAL_SCALE_KEEP") != ""
	ctx := context.Background()
	if _, err := os.Stat(path); err != nil || !keep {
		generateScale(ctx, t, path, n)
	}
	if !keep {
		t.Cleanup(func() {
			_ = os.Remove(path)
			_ = os.Remove(path + "-wal")
			_ = os.Remove(path + "-shm")
			_ = os.Remove(path + LockSuffix)
		})
	}
	timeScaleQueries(ctx, t, path, n)
}

// generateScale writes a crawl file with n URL rows and 2n links and runs
// the analysis stage on it.
func generateScale(ctx context.Context, t *testing.T, path string, n int) {
	_ = os.Remove(path)
	start := time.Now()
	s, err := Create(ctx, path, Options{})
	require.NoError(t, err)
	w, err := s.NewWriter(WriterOptions{})
	require.NoError(t, err)
	gen := `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO urls(url, url_hash, host, is_internal, state, depth, status_code, content_type, content_length,
			response_ms, fetched_at, indexable, indexability_reason, inlinks, outlinks, title, title_length,
			meta_description, description_length, h1, h1_count, word_count, content_hash, lang)
		SELECT 'https://scale.test/section-' || (i % 97) || '/page-' || i, i, 'scale.test', 1, 'done', i % 12,
			CASE WHEN i % 50 = 0 THEN 404 WHEN i % 333 = 0 THEN 500 WHEN i % 20 = 0 THEN 301 ELSE 200 END,
			'text/html; charset=utf-8', 2000 + (i * 7919) % 90000, (i * 31) % 2000, 1763769600000 + i,
			CASE WHEN i % 20 = 0 THEN 0 ELSE 1 END, CASE WHEN i % 20 = 0 THEN 'redirected' END,
			(i * 13) % 400, (i * 17) % 150, 'Page ' || ((i * 7919) % 1000003) || ' about widgets', 20 + (i % 50),
			'Description of page ' || i, 30 + (i % 140), 'Heading ' || (i % 5000), 1 + (i % 3),
			(i * 104729) % 5000, printf('%016x', (i * 2654435761) % 4294967296), 'en'
		FROM n`
	require.NoError(t, w.Exec(ctx, rawExec{sql: gen, args: []any{n}}))
	// Two links per page, so the analysis stage has inlinks to count.
	links := `INSERT INTO links(source_id, target_id, target_url, source, element, anchor, is_internal, ordinal)
		SELECT id, 1 + (id * 7) % ?, 'https://scale.test/x', 'raw', 'a', 'link', 1, 0 FROM urls
		UNION ALL SELECT id, 1 + (id * 13) % ?, 'https://scale.test/y', 'raw', 'a', 'link', 1, 1 FROM urls`
	require.NoError(t, w.Exec(ctx, rawExec{sql: links, args: []any{n, n}}))
	t.Logf("generated %d rows and %d links in %s", n, 2*n, time.Since(start).Round(time.Millisecond))
	start = time.Now()
	require.NoError(t, w.Exec(ctx, Finalize{}))
	t.Logf("analysis stage (Finalize): %s", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	require.NoError(t, w.Close())
	require.NoError(t, s.Close())
	info, err := os.Stat(path)
	require.NoError(t, err)
	t.Logf("closed in %s; file %.0f MB", time.Since(start).Round(time.Millisecond), float64(info.Size())/(1<<20))
}

// timeScaleQueries opens the file read-only and times windowed queries.
func timeScaleQueries(ctx context.Context, t *testing.T, path string, n int) {
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	ro, err := OpenReadOnly(ctx, path, Options{})
	require.NoError(t, err)
	defer ro.Close()
	res, err := ro.Query(ctx, query.Request{View: query.ViewURLs})
	require.NoError(t, err)
	require.Len(t, res.Rows, query.DefaultLimit)
	t.Logf("open to first results: %s", time.Since(start).Round(time.Microsecond))

	cases := []struct {
		name string
		req  query.Request
	}{
		{"sort by url", query.Request{View: query.ViewURLs, Sort: []query.Sort{{Field: "url"}}}},
		{"sort by title", query.Request{View: query.ViewURLs, Sort: []query.Sort{{Field: "title"}}}},
		{"sort by word_count desc", query.Request{View: query.ViewURLs, Sort: []query.Sort{{Field: "word_count", Desc: true}}}},
		{"sort by response_ms desc", query.Request{View: query.ViewURLs, Sort: []query.Sort{{Field: "response_ms", Desc: true}}}},
		{"filter status_code=404", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "status_code", Op: query.OpEq, Value: "404"}}}}},
		{"filter status_code>=500 sort by url", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "status_code", Op: query.OpGe, Value: "500"}}}, Sort: []query.Sort{{Field: "url"}}}},
		{"filter indexable=false", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "indexable", Op: query.OpEq, Value: false}}}}},
		{"filter url prefix", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "url", Op: query.OpPrefix, Value: "https://scale.test/section-42/"}}}}},
		{"window at offset 500000 by url", query.Request{View: query.ViewURLs, Sort: []query.Sort{{Field: "url"}}, Offset: n / 2}},
		{"count status_code=404", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "status_code", Op: query.OpEq, Value: "404"}}}, CountTotal: true}},
		{"title contains (not indexed, scans)", query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "title", Op: query.OpContains, Value: "Page 4242"}}}}},
	}
	for _, c := range cases {
		start := time.Now()
		_, err := ro.Query(ctx, c.req)
		require.NoError(t, err, c.name)
		t.Logf("%-40s %s", c.name, time.Since(start).Round(time.Microsecond))
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	t.Logf("Go heap in use after the queries: %.1f MB", float64(after.HeapInuse)/(1<<20))
}
