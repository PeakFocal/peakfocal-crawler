// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// seedPlan writes n URL rows with NULLs and ties in the sorted columns
// and a mix of internal and external, HTML and other rows.
func seedPlan(t *testing.T, w *Writer, n int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, rawExec{sql: `WITH RECURSIVE k(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM k WHERE i < ?)
		INSERT INTO urls(url, url_hash, host, is_internal, state, depth, status_code, content_type, title, word_count, indexable)
		SELECT 'https://p.test/' || (i * 7 % 101) || '/' || i, i, 'p.test', CASE WHEN i % 9 = 0 THEN 0 ELSE 1 END, 'done', i % 4,
			CASE WHEN i % 10 = 0 THEN 404 WHEN i % 13 = 0 THEN NULL ELSE 200 END,
			CASE WHEN i % 5 = 0 THEN 'image/png' WHEN i % 17 = 0 THEN NULL ELSE 'text/html; charset=utf-8' END,
			CASE WHEN i % 6 = 0 THEN NULL ELSE 'T' || (i % 23) END,
			CASE WHEN i % 8 = 0 THEN NULL ELSE i % 50 END, i % 3 = 0
		FROM k`, args: []any{n}}))
	require.NoError(t, w.Exec(ctx, rawExec{sql: `INSERT INTO links(source_id, target_id, target_url, source, element, anchor, is_internal, ordinal)
		SELECT id, 1 + id % 7, 'https://p.test/x', 'raw', 'a', 'a' || (id % 5), id % 2, 0 FROM urls`}))
}

func rowsOf(t *testing.T, s *Store, b built, req query.Request) [][]any {
	t.Helper()
	rows, err := s.rdb.QueryContext(context.Background(), b.from+" LIMIT ? OFFSET ?", append(append([]any{}, b.args...), req.Limit, req.Offset)...)
	require.NoError(t, err)
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		v, err := scanRow(rows, b.columns)
		require.NoError(t, err)
		out = append(out, v)
	}
	require.NoError(t, rows.Err())
	return out
}

// TestWalkSortSameRows checks that the two plans of a sorted, filtered
// window return the same rows, with NULLs and ties in the sort keys, in
// both directions and at every offset.
func TestWalkSortSameRows(t *testing.T) {
	s, w, _ := newStore(t)
	seedPlan(t, w, 400)
	html := query.Cond{Field: "content_type", Op: query.OpPrefix, Value: "text/html"}
	internal := query.Cond{Field: "is_internal", Op: query.OpEq, Value: true}
	filters := [][]query.Cond{
		{internal, html},
		{{Field: "status_code", Op: query.OpEq, Value: int64(404)}},
		{{Field: "depth", Op: query.OpGe, Value: int64(2)}, internal},
		{{Field: "title", Op: query.OpIsNull}},
		{{Field: "status_code", Op: query.OpIn, Values: []any{int64(200), int64(404)}}, {Field: "indexable", Op: query.OpEq, Value: false}},
		{{Field: "url", Op: query.OpContains, Value: "/7"}},
	}
	for _, sortField := range []string{"title", "word_count", "status_code", "url", "id"} {
		for _, desc := range []bool{false, true} {
			for fi, conds := range filters {
				for _, off := range []int{0, 7, 60, 150, 390} {
					req := query.Request{View: query.ViewURLs, Fields: []string{"id", "url", "title", "word_count", "status_code"},
						Filter: query.Filter{Conds: conds}, Sort: []query.Sort{{Field: sortField, Desc: desc}}, Offset: off, Limit: 25}
					plain, err := buildQuery(req, false)
					require.NoError(t, err)
					walk, err := buildQuery(req, true)
					require.NoError(t, err)
					name := fmt.Sprintf("sort %s desc=%v filter %d offset %d", sortField, desc, fi, off)
					assert.Equal(t, rowsOf(t, s, plain, plain.req), rowsOf(t, s, walk, walk.req), name)
				}
			}
		}
	}
}

// TestChooseWalk checks the decision: a broad filter walks the sort
// index (no temporary sort) for early windows, a narrow one sorts its
// matches, and Query returns the same rows either way.
func TestChooseWalk(t *testing.T) {
	s, w, _ := newStore(t)
	seedPlan(t, w, 400)
	ctx := context.Background()
	broad := query.Request{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "is_internal", Op: query.OpEq, Value: true}}},
		Sort: []query.Sort{{Field: "title"}}, Fields: []string{"id"}, Limit: 10}
	b, err := buildQuery(broad, false)
	require.NoError(t, err)
	require.True(t, b.walk)
	walk, err := s.chooseWalk(ctx, b, "broad", "g", 10)
	require.NoError(t, err)
	assert.True(t, walk, "356 of 400 rows match: the first window reads about 11 rows walking")
	wb, err := buildQuery(broad, true)
	require.NoError(t, err)
	assert.NotContains(t, plan(t, s, wb), "TEMP B-TREE", "walking the title index needs no sort")

	narrow := broad
	narrow.Filter.Conds = []query.Cond{{Field: "status_code", Op: query.OpEq, Value: int64(404)}}
	b, err = buildQuery(narrow, false)
	require.NoError(t, err)
	walk, err = s.chooseWalk(ctx, b, "narrow", "g", 40)
	require.NoError(t, err)
	assert.False(t, walk, "40 matches: walking to the 40th reads 400 rows, sorting 80")
	walk, err = s.chooseWalk(ctx, b, "narrow", "g", 5)
	require.NoError(t, err)
	assert.True(t, walk, "the first 5 matches are 50 rows into the index")

	// Not candidates: no sort, a sort on the filtered field, an
	// unindexed sort key.
	for _, r := range []query.Request{
		{View: query.ViewURLs, Filter: broad.Filter},
		{View: query.ViewURLs, Filter: query.Filter{Conds: []query.Cond{{Field: "title", Op: query.OpNotNull}}}, Sort: []query.Sort{{Field: "title"}}},
		{View: query.ViewURLs, Filter: broad.Filter, Sort: []query.Sort{{Field: "rendered_title"}}},
	} {
		b, err := buildQuery(r, false)
		require.NoError(t, err)
		assert.False(t, b.walk, "%+v", r)
	}
}

// TestAnchorsSameRows reads windows of many queries through Query, which
// seeks from remembered rows, in sequence forwards, backwards and in
// jumps, and compares each with the same window read by offset alone.
func TestAnchorsSameRows(t *testing.T) {
	s, w, _ := newStore(t)
	seedPlan(t, w, 400)
	ctx := context.Background()
	html := query.Cond{Field: "content_type", Op: query.OpPrefix, Value: "text/html"}
	filters := [][]query.Cond{nil, {html}, {{Field: "status_code", Op: query.OpNotNull}}, {{Field: "depth", Op: query.OpEq, Value: int64(1)}}}
	sorts := [][]query.Sort{nil, {{Field: "title"}}, {{Field: "title", Desc: true}}, {{Field: "word_count"}, {Field: "status_code", Desc: true}},
		{{Field: "status_code", Desc: true}, {Field: "title"}}, {{Field: "rendered_title"}}}
	for fi, conds := range filters {
		for si, srt := range sorts {
			req := query.Request{View: query.ViewURLs, Fields: []string{"id", "title", "word_count", "status_code"},
				Filter: query.Filter{Conds: conds}, Sort: srt, Limit: 30}
			want := func(off int) [][]any {
				r := req
				r.Offset = off
				b, err := buildQuery(r, false)
				require.NoError(t, err)
				got := rowsOf(t, s, b, b.req)
				if got == nil {
					got = [][]any{}
				}
				return got
			}
			// Counting first makes the number of matches exact, so
			// windows past the middle with no anchor near are read
			// from the end.
			r0 := req
			r0.CountTotal = true
			_, err := s.Query(ctx, r0)
			require.NoError(t, err)
			offsets := []int{390, 371, 0, 30, 60, 90, 120, 150, 120, 90, 60, 30, 0, 270, 240, 300, 330, 7, 37, 380, 350, 210, 211, 209, 399, 400, 420}
			for _, off := range offsets {
				r := req
				r.Offset = off
				res, err := s.Query(ctx, r)
				require.NoError(t, err)
				exp := want(off)
				require.Equal(t, exp, res.Rows, "filter %d sort %d offset %d", fi, si, off)
				more := want(off + len(exp))
				assert.Equal(t, len(more) > 0, res.HasMore, "filter %d sort %d offset %d has more", fi, si, off)
			}
			b, err := buildQuery(req, false)
			require.NoError(t, err)
			a, _, skip := s.plans.anchor(b.from+"\x00"+fmt.Sprintf("%#v", b.args), s.generation(), 60, 30)
			if want(0) != nil && len(want(60)) > 0 {
				assert.NotNil(t, a, "filter %d sort %d: windows were remembered", fi, si)
				assert.Zero(t, skip)
			}
		}
	}
}

// TestAnchorsKeyedByEveryArgument checks that two filters whose
// arguments would read the same when joined ("ab", "c" and "a", "bc")
// never share remembered rows.
func TestAnchorsKeyedByEveryArgument(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, rawExec{sql: `WITH RECURSIVE k(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM k WHERE i < 300)
		INSERT INTO urls(url, url_hash, host, state, title, h1)
		SELECT 'https://k.test/' || i, i, 'k.test', 'done',
			CASE WHEN i % 2 = 0 THEN 'ab' ELSE 'a' END, CASE WHEN i % 3 = 0 THEN 'c' ELSE 'bc' END FROM k`}))
	mk := func(title, h1 string, off int) query.Request {
		return query.Request{View: query.ViewURLs, Fields: []string{"id"}, Sort: []query.Sort{{Field: "url"}}, Offset: off, Limit: 10,
			Filter: query.Filter{Conds: []query.Cond{{Field: "title", Op: query.OpEq, Value: title}, {Field: "h1", Op: query.OpEq, Value: h1}}}}
	}
	for _, off := range []int{0, 10, 20} {
		_, err := s.Query(ctx, mk("ab", "c", off))
		require.NoError(t, err)
	}
	for _, off := range []int{20, 30, 10} {
		req := mk("a", "bc", off)
		res, err := s.Query(ctx, req)
		require.NoError(t, err)
		b, err := buildQuery(req, false)
		require.NoError(t, err)
		assert.Equal(t, rowsOf(t, s, b, b.req), res.Rows, "offset %d", off)
	}
}

// TestAnchorsDroppedOnWrite checks that a commit makes remembered rows
// unusable, so windows read after rows were added are right.
func TestAnchorsDroppedOnWrite(t *testing.T) {
	s, w, _ := newStore(t)
	seedPlan(t, w, 100)
	ctx := context.Background()
	req := query.Request{View: query.ViewURLs, Fields: []string{"id", "title"}, Sort: []query.Sort{{Field: "title"}}, Limit: 10}
	for _, off := range []int{0, 10, 20} {
		req.Offset = off
		_, err := s.Query(ctx, req)
		require.NoError(t, err)
	}
	// New rows sort before everything ("A" < "T"): every later window
	// shifts.
	require.NoError(t, w.Exec(ctx, rawExec{sql: `INSERT INTO urls(url, url_hash, host, state, title)
		VALUES ('https://p.test/new1', 9001, 'p.test', 'done', 'A1'), ('https://p.test/new2', 9002, 'p.test', 'done', 'A2')`}))
	req.Offset = 30
	res, err := s.Query(ctx, req)
	require.NoError(t, err)
	b, err := buildQuery(req, false)
	require.NoError(t, err)
	assert.Equal(t, rowsOf(t, s, b, b.req), res.Rows)
}

func TestSeekSQL(t *testing.T) {
	keys := []sortKey{{expr: "u.title"}, {expr: "u.id", notNull: true}}
	cond, args := seekSQL(keys, []any{"T1", int64(5)}, true)
	assert.Equal(t, "(u.title > ? OR (u.title = ? AND u.id > ?))", cond)
	assert.Equal(t, []any{"T1", "T1", int64(5)}, args)
	cond, args = seekSQL(keys, []any{nil, int64(5)}, true)
	assert.Equal(t, "(u.title IS NOT NULL OR (u.title IS NULL AND u.id > ?))", cond)
	assert.Equal(t, []any{int64(5)}, args)
	cond, _ = seekSQL(keys, []any{nil, int64(5)}, false)
	assert.Equal(t, "(0 OR (u.title IS NULL AND u.id < ?))", cond)
	cond, _ = seekSQL(keys, []any{"T1", int64(5)}, false)
	assert.Equal(t, "((u.title < ? OR u.title IS NULL) OR (u.title = ? AND u.id < ?))", cond)
	cond, _ = seekSQL([]sortKey{{expr: "u.id", desc: true, notNull: true}}, []any{int64(9)}, true)
	assert.Equal(t, "u.id < ?", cond)
}

func plan(t *testing.T, s *Store, b built) string {
	t.Helper()
	rows, err := s.rdb.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+b.from+" LIMIT 10", b.args...)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &notused, &detail))
		out = append(out, detail)
	}
	return strings.Join(out, "; ")
}

func TestPlanCacheIsBounded(t *testing.T) {
	var p planCache
	for i := range planCacheSize + 10 {
		p.setMatches(fmt.Sprint(i), "g", int64(i))
		p.setTotal(fmt.Sprint(i), int64(i))
	}
	assert.LessOrEqual(t, len(p.m), planCacheSize)
	assert.LessOrEqual(t, len(p.totals), planCacheSize)
	assert.Equal(t, int64(planCacheSize+9), p.getMatches(fmt.Sprint(planCacheSize+9)))
	for i := range anchorsPerKey + 10 {
		p.remember("q", "g1", anchor{pos: i})
	}
	assert.Len(t, p.m["q"].anchors, anchorsPerKey)
	a, rev, skip := p.anchor("q", "g1", 50, 10)
	require.NotNil(t, a)
	assert.Equal(t, 49, a.pos)
	assert.False(t, rev)
	assert.Equal(t, 0, skip)
	a, _, skip = p.anchor("q", "g2", 50, 10)
	assert.Nil(t, a, "another generation has no anchors")
	assert.Equal(t, 50, skip)
}

func TestCountMany(t *testing.T) {
	s, w, _ := newStore(t)
	seedPlan(t, w, 400)
	ctx := context.Background()
	filters := []query.Filter{
		{},
		{Conds: []query.Cond{{Field: "is_internal", Op: query.OpEq, Value: true}, {Field: "content_type", Op: query.OpPrefix, Value: "text/html"}}},
		{Conds: []query.Cond{{Field: "status_code", Op: query.OpGe, Value: "400"}}},
		{Conds: []query.Cond{{Field: "title", Op: query.OpIsNull}}},
		{Conds: []query.Cond{{Field: "rendered_title", Op: query.OpNotNull}}},
	}
	got, err := s.CountMany(ctx, query.ViewURLs, filters)
	require.NoError(t, err)
	require.Len(t, got, len(filters))
	for i, f := range filters {
		res, err := s.Query(ctx, query.Request{View: query.ViewURLs, Filter: f, Limit: 1, CountTotal: true})
		require.NoError(t, err)
		assert.Equal(t, res.Total, got[i], "filter %d", i)
	}
	assert.Equal(t, int64(400), got[0])

	// Links count without their join to the source page when the filter
	// uses link columns only, with it otherwise: the same numbers.
	lf := []query.Filter{{}, {Conds: []query.Cond{{Field: "is_internal", Op: query.OpEq, Value: true}}}, {Conds: []query.Cond{{Field: "source_url", Op: query.OpPrefix, Value: "https://p.test/1"}}}}
	got, err = s.CountMany(ctx, query.ViewLinks, lf)
	require.NoError(t, err)
	for i, f := range lf {
		res, err := s.Query(ctx, query.Request{View: query.ViewLinks, Filter: f, Limit: 1, CountTotal: true})
		require.NoError(t, err)
		assert.Equal(t, res.Total, got[i], "links filter %d", i)
	}
	assert.Equal(t, int64(400), got[0])

	_, err = s.CountMany(ctx, query.ViewURLs, []query.Filter{{Conds: []query.Cond{{Field: "nope", Op: query.OpEq, Value: "1"}}}})
	assert.ErrorIs(t, err, query.ErrInvalid)
	_, err = s.CountMany(ctx, query.ViewURLs, make([]query.Filter, query.MaxCountFilters+1))
	assert.ErrorIs(t, err, query.ErrInvalid)
	_, err = s.CountMany(ctx, "nope", []query.Filter{{}})
	assert.Error(t, err)
	got, err = s.CountMany(ctx, query.ViewURLs, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestUsesOnly(t *testing.T) {
	for expr, want := range map[string]bool{
		"":                                   true,
		"l.anchor":                           true,
		"s.url":                              false,
		"l.a = s.b":                          false,
		"json_extract(l.evidence, '$.x')":    false,
		"lx.anchor":                          false,
		"f.url_count > 0":                    false,
		"l.is_internal = 1 AND l.source = ?": true,
	} {
		assert.Equal(t, want, usesOnly(expr, "l"), expr)
	}
}

// TestIndexedFieldsHaveIndexes keeps viewDef.indexed honest: each field
// listed must have an index whose first column is its column (or be the
// row id).
func TestIndexedFieldsHaveIndexes(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	first := map[string]map[string]bool{}
	lead := func(tbl string) map[string]bool {
		if m, ok := first[tbl]; ok {
			return m
		}
		m := map[string]bool{"id": true}
		rows, err := s.rdb.QueryContext(ctx, "SELECT name FROM pragma_index_list(?)", tbl)
		require.NoError(t, err)
		var names []string
		for rows.Next() {
			var n string
			require.NoError(t, rows.Scan(&n))
			names = append(names, n)
		}
		require.NoError(t, rows.Close())
		for _, n := range names {
			var c string
			require.NoError(t, s.rdb.QueryRowContext(ctx, "SELECT name FROM pragma_index_info(?) WHERE seqno = 0", n).Scan(&c))
			m[c] = true
		}
		first[tbl] = m
		return m
	}
	tables := map[string]string{"u": "urls", "l": "links", "g": "duplicate_groups"}
	for _, v := range query.Views() {
		def, _ := viewDefs(v)
		for _, f := range def.indexed {
			a, col, ok := strings.Cut(def.cols[f], ".")
			require.True(t, ok, "%s.%s", v, f)
			tbl, ok := tables[a]
			require.True(t, ok, "%s.%s: alias %s", v, f, a)
			assert.True(t, lead(tbl)[col], "view %s field %s: no index starts with %s.%s", v, f, tbl, col)
		}
	}
}
