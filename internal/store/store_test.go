// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// rawExec is a test-only operation that runs arbitrary SQL through the
// writer.
type rawExec struct {
	sql  string
	args []any
}

func (r rawExec) apply(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, r.sql, r.args...)
	return err
}

func newStore(t *testing.T) (*Store, *Writer, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crawl.test")
	s, err := Create(context.Background(), path, Options{})
	require.NoError(t, err)
	w, err := s.NewWriter(WriterOptions{BatchSize: 10, FlushInterval: 20 * time.Millisecond})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = w.Close() // tests that break the writer on purpose check Err themselves
		require.NoError(t, s.Close())
	})
	return s, w, path
}

func TestCreateWritesSchema(t *testing.T) {
	s, _, path := newStore(t)
	v, err := userVersion(context.Background(), s.rdb)
	require.NoError(t, err)
	require.Equal(t, SchemaVersion(), v)

	var mode string
	require.NoError(t, s.wdb.QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&mode))
	require.Equal(t, "wal", mode)

	_, err = Create(context.Background(), path, Options{})
	require.ErrorIs(t, err, ErrExists)
}

func TestPathWithSpecialCharacters(t *testing.T) {
	name := "100% ?crawl.test"
	if runtime.GOOS == "windows" {
		name = "100% crawl.test" // '?' is not allowed in Windows file names
	}
	path := filepath.Join(t.TempDir(), "a dir #1", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	s, err := Create(context.Background(), path, Options{})
	require.NoError(t, err)
	require.NoError(t, s.Close())
	_, err = os.Stat(path)
	require.NoError(t, err, "the file must be created at the literal path")
	ro, err := OpenReadOnly(context.Background(), path, Options{})
	require.NoError(t, err)
	require.NoError(t, ro.Close())
}

func TestOpenRejectsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.test")
	require.NoError(t, os.WriteFile(junk, []byte("this is not a database, just some text that is long enough"), 0o600))
	_, err := Open(context.Background(), junk, Options{})
	require.ErrorIs(t, err, ErrNotCrawlFile)

	// A valid SQLite database that is not a crawl file.
	other := filepath.Join(dir, "other.test")
	db, err := sql.Open("sqlite", other)
	require.NoError(t, err)
	_, err = db.ExecContext(context.Background(), "CREATE TABLE t(x)")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = Open(context.Background(), other, Options{})
	require.ErrorIs(t, err, ErrNotCrawlFile)

	_, err = Open(context.Background(), filepath.Join(dir, "missing.test"), Options{})
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestOpenResetsFetchingAndKeepsData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "crawl.test")
	s, err := Create(ctx, path, Options{})
	require.NoError(t, err)
	w, err := s.NewWriter(WriterOptions{})
	require.NoError(t, err)
	for i, st := range []URLState{StateQueued, StateFetching, StateDone, StateFetching} {
		require.NoError(t, w.Submit(ctx, rawExec{`INSERT INTO urls(url, url_hash, host, state) VALUES (?, ?, 'h', ?)`, []any{fmt.Sprintf("http://h/%d", i), i, st}}))
	}
	require.NoError(t, w.Exec(ctx, SetMeta{Key: MetaState, Value: "running"}))
	require.NoError(t, w.Close())
	require.NoError(t, s.Close())

	s, err = Open(ctx, path, Options{})
	require.NoError(t, err)
	defer s.Close()
	res, err := s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"state"}, Filter: query.Filter{Conds: []query.Cond{{Field: "state", Op: query.OpEq, Value: "fetching"}}}, CountTotal: true})
	require.NoError(t, err)
	require.Equal(t, int64(0), res.Total, "fetching rows reset to queued on open")
	res, err = s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"state"}, Filter: query.Filter{Conds: []query.Cond{{Field: "state", Op: query.OpEq, Value: "queued"}}}, CountTotal: true})
	require.NoError(t, err)
	require.Equal(t, int64(3), res.Total)
	meta, err := s.Meta(ctx)
	require.NoError(t, err)
	require.Equal(t, "running", meta[MetaState])
}

func TestMigrationRunner(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "m.test"))
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	steps := []migration{
		{version: 1, name: "one", sql: "CREATE TABLE a(x)"},
		{version: 2, name: "two", sql: "CREATE TABLE b(x)"},
	}
	require.NoError(t, migrateWith(ctx, db, steps[:1]))
	v, err := userVersion(ctx, db)
	require.NoError(t, err)
	require.Equal(t, 1, v)
	require.NoError(t, migrateWith(ctx, db, steps), "applies only the new step")
	require.NoError(t, migrateWith(ctx, db, steps), "idempotent")
	v, _ = userVersion(ctx, db)
	require.Equal(t, 2, v)

	// A failing step rolls back and leaves the version unchanged.
	bad := append(slices.Clone(steps), migration{version: 3, name: "bad", sql: "CREATE TABLE c(x); SELECT * FROM missing_table"})
	require.Error(t, migrateWith(ctx, db, bad))
	v, _ = userVersion(ctx, db)
	require.Equal(t, 2, v)
	var n int
	require.NoError(t, db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM sqlite_master WHERE name = 'c'").Scan(&n))
	require.Zero(t, n, "partial migration rolled back")

	// A file from a newer build is refused.
	require.ErrorIs(t, migrateWith(ctx, db, steps[:1]), ErrNewerSchema)
}

func TestReadOnlyRefusesNewerAndOlderSchemas(t *testing.T) {
	ctx := context.Background()
	s, w, path := newStore(t)
	_ = s
	require.NoError(t, w.Exec(ctx, rawExec{sql: fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion()+1)}))
	_, err := OpenReadOnly(ctx, path, Options{})
	require.ErrorIs(t, err, ErrNewerSchema)
	require.NoError(t, w.Exec(ctx, rawExec{sql: "PRAGMA user_version = 0"}))
	_, err = OpenReadOnly(ctx, path, Options{})
	require.ErrorIs(t, err, ErrNeedsUpgrade)
	require.NoError(t, w.Exec(ctx, rawExec{sql: fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion())}))

	ro, err := OpenReadOnly(ctx, path, Options{})
	require.NoError(t, err)
	defer ro.Close()
	_, err = ro.NewWriter(WriterOptions{})
	require.ErrorIs(t, err, ErrReadOnly)
	_, err = ro.rdb.ExecContext(context.Background(), "INSERT INTO crawl_meta(key, value) VALUES ('x', 'y')")
	require.Error(t, err, "read pool must not write")
}

func TestWriterBatchesAndFlushes(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	for i := range 25 {
		require.NoError(t, w.Submit(ctx, SetMeta{Key: fmt.Sprintf("k%02d", i), Value: "v"}))
	}
	require.NoError(t, w.Flush(ctx))
	meta, err := s.Meta(ctx)
	require.NoError(t, err)
	require.Len(t, meta, 25)

	// The timer flushes a partial batch without an explicit Flush.
	require.NoError(t, w.Submit(ctx, SetMeta{Key: "late", Value: "v"}))
	require.Eventually(t, func() bool {
		m, err := s.Meta(ctx)
		return err == nil && m["late"] == "v"
	}, 2*time.Second, 10*time.Millisecond)
}

func TestWriterStopsOnStoreFailure(t *testing.T) {
	ctx := context.Background()
	_, w, _ := newStore(t)
	err := w.Exec(ctx, rawExec{sql: "INSERT INTO no_such_table VALUES (1)"})
	require.Error(t, err)
	require.Error(t, w.Err())
	require.Error(t, w.Submit(ctx, SetMeta{Key: "a", Value: "b"}), "a failed writer refuses work")
	require.Error(t, w.Exec(ctx, SetMeta{Key: "", Value: "b"}))
}

func TestWriterClose(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	require.NoError(t, w.Submit(ctx, SetMeta{Key: "pending", Value: "v"}))
	require.NoError(t, w.Close())
	require.NoError(t, w.Close(), "Close is idempotent")
	meta, err := s.Meta(ctx)
	require.NoError(t, err)
	require.Equal(t, "v", meta["pending"], "Close commits queued work")
	require.ErrorIs(t, w.Submit(ctx, SetMeta{Key: "x", Value: "y"}), ErrWriterClosed)
	require.True(t, errors.Is(w.Flush(ctx), ErrWriterClosed))
}

func seed(t *testing.T, w *Writer) {
	t.Helper()
	ctx := context.Background()
	stmts := []rawExec{
		{`INSERT INTO urls(id, url, url_hash, host, state, depth, status_code, content_type, indexable, indexability_reason, title) VALUES
			(1, 'http://h/', 1, 'h', 'done', 0, 200, 'text/html', 1, NULL, 'Home page'),
			(2, 'http://h/a', 2, 'h', 'done', 1, 404, 'text/html', 0, 'client_error', 'Missing 100%'),
			(3, 'http://h/b_x', 3, 'h', 'done', 1, 301, NULL, 0, 'redirected', NULL),
			(4, 'http://h/c%d', 4, 'h', 'queued', 2, NULL, NULL, NULL, NULL, NULL),
			(5, 'http://x/', 5, 'x', 'done', 1, 500, 'text/html', 0, 'server_error', NULL)`, nil},
		{`INSERT INTO page_fields(url_id, source, title, h1_count) VALUES
			(1, 'raw', 'Home page', 1), (1, 'rendered', 'Rendered home', 1), (2, 'raw', 'Missing 100%', 0)`, nil},
		{`INSERT INTO links(id, source_id, target_id, target_url, source, anchor, nofollow, position, is_internal, ordinal) VALUES
			(1, 1, 2, 'http://h/a', 'raw', 'A', 0, 'nav', 1, 0), (2, 1, 5, 'http://x/', 'raw', 'X', 1, 'footer', 0, 1)`, nil},
		{`INSERT INTO redirect_hops(url_id, hop, from_url, to_url, status_code) VALUES (3, 1, 'http://h/b_x', 'http://h/', 301)`, nil},
		{`INSERT INTO findings(id, rule_id, category, severity, kind, observed, why, fix, validate, url_count, created_at) VALUES
			(1, 'TITLE_MISSING', 'on_page', 'warning', 'deterministic', 'x', 'w', 'f', 'v', 1, 0)`, nil},
		{`INSERT INTO finding_urls(finding_id, url_id, source) VALUES (1, 2, 'raw')`, nil},
	}
	for _, st := range stmts {
		require.NoError(t, w.Submit(ctx, st))
	}
	require.NoError(t, w.Flush(ctx))
}

func TestQueryWindows(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	seed(t, w)

	res, err := s.Query(ctx, query.Request{
		View: query.ViewURLs, Fields: []string{"url", "status_code", "indexable", "title", "rendered_title"},
		Filter: query.Filter{Conds: []query.Cond{{Field: "host", Op: query.OpEq, Value: "h"}}},
		Sort:   []query.Sort{{Field: "status_code", Desc: true}}, Limit: 2, CountTotal: true,
	})
	require.NoError(t, err)
	require.Equal(t, int64(4), res.Total)
	require.True(t, res.HasMore)
	require.Len(t, res.Rows, 2)
	require.Equal(t, "http://h/a", res.Rows[0][0])
	require.Equal(t, int64(404), res.Rows[0][1])
	require.Equal(t, false, res.Rows[0][2])

	// Second window continues where the first stopped.
	res2, err := s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"url"},
		Filter: query.Filter{Conds: []query.Cond{{Field: "host", Op: query.OpEq, Value: "h"}}},
		Sort:   []query.Sort{{Field: "status_code", Desc: true}}, Offset: 2, Limit: 2})
	require.NoError(t, err)
	require.False(t, res2.HasMore)
	require.Len(t, res2.Rows, 2)

	home, err := s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"title", "rendered_title"},
		Filter: query.Filter{Conds: []query.Cond{{Field: "id", Op: query.OpEq, Value: 1}}}})
	require.NoError(t, err)
	require.Equal(t, []any{"Home page", "Rendered home"}, home.Rows[0])
}

func TestQueryOperators(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	seed(t, w)
	count := func(c ...query.Cond) int64 {
		t.Helper()
		res, err := s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"id"}, Filter: query.Filter{Conds: c}, CountTotal: true})
		require.NoError(t, err)
		return res.Total
	}
	require.Equal(t, int64(2), count(query.Cond{Field: "status_code", Op: query.OpGe, Value: "404"}))
	require.Equal(t, int64(4), count(query.Cond{Field: "status_code", Op: query.OpNe, Value: 200}), "ne keeps NULL rows")
	require.Equal(t, int64(1), count(query.Cond{Field: "indexable", Op: query.OpEq, Value: true}))
	require.Equal(t, int64(3), count(query.Cond{Field: "indexable", Op: query.OpEq, Value: "false"}))
	require.Equal(t, int64(2), count(query.Cond{Field: "content_type", Op: query.OpIsNull}))
	require.Equal(t, int64(2), count(query.Cond{Field: "depth", Op: query.OpIn, Values: []any{0, 2}}))
	require.Equal(t, int64(4), count(query.Cond{Field: "url", Op: query.OpPrefix, Value: "http://h/"}))
	// LIKE wildcards in user input match literally.
	require.Equal(t, int64(1), count(query.Cond{Field: "url", Op: query.OpContains, Value: "b_"}))
	require.Equal(t, int64(0), count(query.Cond{Field: "url", Op: query.OpContains, Value: "a_"}))
	require.Equal(t, int64(1), count(query.Cond{Field: "url", Op: query.OpContains, Value: "%d"}))
	require.Equal(t, int64(1), count(query.Cond{Field: "title", Op: query.OpContains, Value: "100%"}))
	require.Equal(t, int64(4), count(query.Cond{Field: "title", Op: query.OpNotContains, Value: "Home"}), "not_contains keeps NULL titles")
}

func TestQueryRejectsInjection(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	seed(t, w)
	for name, req := range map[string]query.Request{
		"view":     {View: "urls; DROP TABLE urls"},
		"field":    {View: query.ViewURLs, Fields: []string{"url FROM urls; DROP TABLE urls; --"}},
		"sort":     {View: query.ViewURLs, Sort: []query.Sort{{Field: "(SELECT 1)"}}},
		"filter":   {View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "1=1 OR url", Op: query.OpEq, Value: "x"}}}},
		"operator": {View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "url", Op: "= '' OR 1=1 --", Value: "x"}}}},
	} {
		_, err := s.Query(ctx, req)
		require.ErrorIs(t, err, query.ErrInvalid, name)
	}
	// A hostile value is only ever a bound parameter.
	res, err := s.Query(ctx, query.Request{View: query.ViewURLs, Fields: []string{"url"}, CountTotal: true,
		Filter: query.Filter{Conds: []query.Cond{{Field: "url", Op: query.OpEq, Value: "' OR 1=1; DROP TABLE urls; --"}}}})
	require.NoError(t, err)
	require.Equal(t, int64(0), res.Total)
	res, err = s.Query(ctx, query.Request{View: query.ViewURLs, CountTotal: true})
	require.NoError(t, err)
	require.Equal(t, int64(5), res.Total, "table intact")
}

// TestEveryViewField checks that every catalogue field maps to SQL that
// runs, filters and sorts, for every view.
func TestEveryViewField(t *testing.T) {
	ctx := context.Background()
	s, w, _ := newStore(t)
	seed(t, w)
	for _, v := range query.Views() {
		def, ok := viewDefs(v)
		require.True(t, ok, "view %s has no table mapping", v)
		cat, err := query.Fields(v)
		require.NoError(t, err)
		var names []string
		for _, f := range cat {
			_, ok := def.cols[f.Name]
			require.True(t, ok, "%s.%s has no column", v, f.Name)
			names = append(names, f.Name)
		}
		require.Len(t, def.cols, len(cat), "view %s maps fields the catalogue does not list", v)
		_, err = s.Query(ctx, query.Request{View: v, Fields: names, CountTotal: true})
		require.NoError(t, err, v)
		for _, f := range cat {
			if !f.Sortable {
				continue
			}
			_, err := s.Query(ctx, query.Request{View: v, Fields: []string{f.Name}, Sort: []query.Sort{{Field: f.Name, Desc: true}},
				Filter: query.Filter{Conds: []query.Cond{{Field: f.Name, Op: query.OpNotNull}}}})
			require.NoError(t, err, "%s.%s", v, f.Name)
		}
	}
}

// TestSortableColumnsAreIndexed checks the handoff rule "index every column
// the grid can sort or filter on": each sortable field's base column is a
// primary key, or the leading column of an index (after "source" for the
// per-source tables).
func TestSortableColumnsAreIndexed(t *testing.T) {
	s, _, _ := newStore(t)
	indexed := map[string]map[string]bool{} // table -> column -> indexed
	rows, err := s.rdb.QueryContext(context.Background(), `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	require.NoError(t, err)
	var tables []string
	for rows.Next() {
		var n string
		require.NoError(t, rows.Scan(&n))
		tables = append(tables, n)
	}
	require.NoError(t, rows.Close())
	for _, tbl := range tables {
		indexed[tbl] = map[string]bool{"rowid": true}
		cols, err := s.rdb.QueryContext(context.Background(), "SELECT name, pk FROM pragma_table_info(?)", tbl)
		require.NoError(t, err)
		for cols.Next() {
			var n string
			var pk int
			require.NoError(t, cols.Scan(&n, &pk))
			if pk == 1 {
				indexed[tbl][n] = true
			}
		}
		require.NoError(t, cols.Close())
		idx, err := s.rdb.QueryContext(context.Background(), "SELECT name FROM pragma_index_list(?)", tbl)
		require.NoError(t, err)
		var names []string
		for idx.Next() {
			var n string
			require.NoError(t, idx.Scan(&n))
			names = append(names, n)
		}
		require.NoError(t, idx.Close())
		for _, in := range names {
			info, err := s.rdb.QueryContext(context.Background(), "SELECT name FROM pragma_index_info(?) ORDER BY seqno", in)
			require.NoError(t, err)
			var icols []string
			for info.Next() {
				var n string
				require.NoError(t, info.Scan(&n))
				icols = append(icols, n)
			}
			require.NoError(t, info.Close())
			if len(icols) > 0 {
				indexed[tbl][icols[0]] = true
				if icols[0] == "source" && len(icols) > 1 {
					indexed[tbl][icols[1]] = true
				}
			}
		}
	}
	aliasRe := regexp.MustCompile(`(\w+) (\w+)(?: ON|$| LEFT| JOIN)`)
	for _, v := range query.Views() {
		def, _ := viewDefs(v)
		alias := map[string]string{}
		for _, m := range aliasRe.FindAllStringSubmatch(strings.Join(strings.Fields(def.from), " "), -1) {
			alias[m[2]] = m[1]
		}
		cat, _ := query.Fields(v)
		for _, f := range cat {
			if !f.Sortable {
				continue
			}
			a, col, ok := strings.Cut(def.cols[f.Name], ".")
			require.True(t, ok, "%s.%s", v, f.Name)
			tbl := alias[a]
			require.NotEmpty(t, tbl, "alias %s in view %s", a, v)
			require.True(t, indexed[tbl][col], "view %s field %s: %s.%s has no index", v, f.Name, tbl, col)
		}
	}
}

func TestFindingConfidenceConstraint(t *testing.T) {
	ctx := context.Background()
	_, w, _ := newStore(t)
	err := w.Exec(ctx, rawExec{`INSERT INTO findings(rule_id, category, severity, kind, observed, why, fix, validate, confidence, created_at)
		VALUES ('X', 'c', 'error', 'deterministic', 'o', 'w', 'f', 'v', 0.5, 0)`, nil})
	require.Error(t, err, "deterministic findings carry no confidence")
}

// TestSortUsesIndex checks with EXPLAIN QUERY PLAN that sorting a view by
// a column of its base table needs no temporary sort over the whole view
// (the 300 ms windowed-query bar at 1,000,000 rows, handoff section 14).
// Sorting by a joined column (for example links by source_url) may use a
// temporary B-tree; those views are usually filtered to one page first,
// and the Phase 1 scale benchmark decides whether they need copies.
func TestSortUsesIndex(t *testing.T) {
	s, _, _ := newStore(t)
	aliasRe := regexp.MustCompile(`^\s*\w+ (\w+)`)
	var temp []string
	for _, v := range query.Views() {
		def, _ := viewDefs(v)
		base := aliasRe.FindStringSubmatch(def.from)[1]
		cat, _ := query.Fields(v)
		for _, f := range cat {
			if !f.Sortable || !strings.HasPrefix(def.cols[f.Name], base+".") {
				continue
			}
			for _, desc := range []bool{false, true} {
				dir := " ASC"
				if desc {
					dir = " DESC"
				}
				order := def.cols[f.Name] + dir
				for _, id := range def.ids {
					if id != def.cols[f.Name] {
						order += ", " + id + dir
					}
				}
				rows, err := s.rdb.QueryContext(context.Background(), "EXPLAIN QUERY PLAN SELECT "+def.cols[f.Name]+" FROM "+def.from+" ORDER BY "+order+" LIMIT 100")
				require.NoError(t, err)
				var plan []string
				for rows.Next() {
					var id, parent, notused int
					var detail string
					require.NoError(t, rows.Scan(&id, &parent, &notused, &detail))
					plan = append(plan, detail)
				}
				require.NoError(t, rows.Close())
				key := string(v) + "." + f.Name
				if strings.Contains(strings.Join(plan, "; "), "TEMP B-TREE") {
					temp = append(temp, key+dir+": "+strings.Join(plan, "; "))
				}
			}
		}
	}
	require.Empty(t, temp, "sorts that need a temporary B-tree")
}

func TestOpenLocksTheFile(t *testing.T) {
	ctx := context.Background()
	_, _, path := newStore(t)
	_, err := Open(ctx, path, Options{})
	require.ErrorIs(t, err, ErrLocked, "a second read-write open must fail")
	ro, err := OpenReadOnly(ctx, path, Options{})
	require.NoError(t, err, "read-only opens do not need the lock")
	require.NoError(t, ro.Close())
}

func TestLockReleasedOnClose(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "crawl.test")
	s, err := Create(ctx, path, Options{})
	require.NoError(t, err)
	require.NoError(t, s.Close())
	s, err = Open(ctx, path, Options{})
	require.NoError(t, err)
	require.NoError(t, s.Close())
}

func TestSingleWriter(t *testing.T) {
	s, _, _ := newStore(t)
	_, err := s.NewWriter(WriterOptions{})
	require.ErrorIs(t, err, ErrWriterExists)
}
