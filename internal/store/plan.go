// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// Windows of a large crawl file (docs/BENCHMARKS.md has the numbers).
//
// An OFFSET makes SQLite step over every row before the window, so a
// window half-way down a million rows reads half a million rows. Query
// remembers the sort keys of the first and last rows of the windows it
// returned (anchors) and starts the next window of the same query from
// the nearest one with a seek condition on the keys, so scrolling on from
// any window reads only the rows it shows. Anchors are dropped whenever
// the crawl file changes (generation).
//
// A filtered window sorted by another field has two plans: use the
// filter's index and sort every match, or walk the sort key's index and
// test the filter on each row. SQLite, with or without ANALYZE, picks the
// filter's index even when the filter keeps almost every row (is_internal
// = 1 on a site crawl), which sorts a million rows for every window: 1.2
// to 4 seconds. chooseWalk estimates both from the number of matches.

// sortCostPerRow is the cost of sorting one match relative to walking one
// index entry and reading its row, measured on a 1,000,000-row file
// (about 1.7 µs against 0.75 µs).
const sortCostPerRow = 2

// Plan cache bounds, per open store.
const (
	planCacheSize = 256
	anchorsPerKey = 64
)

// anchor is the sort key of the row at position pos of one query.
type anchor struct {
	pos int
	key []any
}

// planEntry is what the store remembers about one query (its view,
// filter and order, without the window).
type planEntry struct {
	// matches is the number of rows the filter keeps, or -1 when not
	// known. It only steers a plan choice, so it survives changes to the
	// file; anchors do not.
	matches int64
	// matchesGen is the generation matches was counted at: only then is
	// it exact, which reading a window from the end needs.
	matchesGen string
	gen        string
	anchors    []anchor
}

// planCache holds planEntry values and the row count of each view.
type planCache struct {
	mu     sync.Mutex
	m      map[string]*planEntry
	totals map[string]int64
}

func (p *planCache) entry(key string) *planEntry {
	if p.m == nil || len(p.m) >= planCacheSize {
		p.m = map[string]*planEntry{}
	}
	e := p.m[key]
	if e == nil {
		e = &planEntry{matches: -1}
		p.m[key] = e
	}
	return e
}

func (p *planCache) setMatches(key, gen string, n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.entry(key)
	e.matches, e.matchesGen = n, gen
}

// exactMatches returns the number of matches counted at generation gen.
func (p *planCache) exactMatches(key, gen string) (int64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.m[key]; ok && e.matches >= 0 && gen != "" && e.matchesGen == gen {
		return e.matches, true
	}
	return 0, false
}

func (p *planCache) getMatches(key string) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.m[key]; ok {
		return e.matches
	}
	return -1
}

func (p *planCache) total(sql string) (int64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, ok := p.totals[sql]
	return n, ok
}

func (p *planCache) setTotal(sql string, n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.totals == nil || len(p.totals) >= planCacheSize {
		p.totals = map[string]int64{}
	}
	p.totals[sql] = n
}

// anchor returns the remembered row nearest to the window [offset,
// offset+limit) of a query, whether to read backwards from it, and how
// many rows to skip after it. Without a useful anchor it returns nil and
// offset: the window is read from the start.
func (p *planCache) anchor(key, gen string, offset, limit int) (*anchor, bool, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.m[key]
	if !ok || e.gen != gen {
		return nil, false, offset
	}
	var best *anchor
	reverse, skip := false, offset
	for i := range e.anchors {
		a := &e.anchors[i]
		switch {
		case a.pos < offset && offset-a.pos-1 < skip:
			best, reverse, skip = a, false, offset-a.pos-1
		case a.pos >= offset+limit && a.pos-offset-limit < skip:
			best, reverse, skip = a, true, a.pos-offset-limit
		}
	}
	if best == nil {
		return nil, false, offset
	}
	cp := *best
	return &cp, reverse, skip
}

// remember records anchors of a query read at generation gen. Anchors
// of another generation are dropped first.
func (p *planCache) remember(key, gen string, as ...anchor) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.entry(key)
	if e.gen != gen {
		e.gen, e.anchors = gen, nil
	}
	for _, a := range as {
		dup := false
		for _, b := range e.anchors {
			if b.pos == a.pos {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		if len(e.anchors) >= anchorsPerKey {
			e.anchors = e.anchors[1:]
		}
		e.anchors = append(e.anchors, a)
	}
}

// generation identifies the state of the crawl file: this store's own
// commits, and the size and modification time of the file and its
// write-ahead log, which change when another process commits or
// checkpoints. An anchor read at one generation is used only at the same.
func (s *Store) generation() string {
	g := fmt.Sprint(s.gen.Load())
	for _, p := range []string{s.path, s.path + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			g += fmt.Sprintf("|%d.%d", fi.Size(), fi.ModTime().UnixNano())
		} else {
			g += "|-"
		}
	}
	return g
}

// chooseWalk decides whether a sorted, filtered window walks the sort
// key's index. Walking reads about rows * total / matches rows (rows
// being the window plus the rows skipped before it); sorting reads and
// sorts every match.
func (s *Store) chooseWalk(ctx context.Context, b built, key, gen string, rows int) (bool, error) {
	m := s.plans.getMatches(key)
	if m < 0 {
		if err := s.rdb.QueryRowContext(ctx, b.count, b.args...).Scan(&m); err != nil {
			return false, fmt.Errorf("plan: %w", err)
		}
		s.plans.setMatches(key, gen, m)
	}
	n, ok := s.plans.total(b.total)
	if !ok {
		if err := s.rdb.QueryRowContext(ctx, b.total).Scan(&n); err != nil {
			return false, fmt.Errorf("plan: %w", err)
		}
		s.plans.setTotal(b.total, n)
	}
	if m == 0 {
		return false, nil
	}
	walk := float64(rows) * float64(n) / float64(m)
	return walk < float64(sortCostPerRow*m), nil
}

// CountMany counts the rows of one view that match each filter, in one
// pass over the view: the desktop's navigation counts a dozen sections
// of the URL list at once, which as separate COUNT queries read the
// table a dozen times. An empty filter counts every row.
func (s *Store) CountMany(ctx context.Context, view query.View, filters []query.Filter) ([]int64, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	if len(filters) > query.MaxCountFilters {
		return nil, fmt.Errorf("%w: at most %d filters", query.ErrInvalid, query.MaxCountFilters)
	}
	def, ok := viewDefs(view)
	if !ok {
		return nil, fmt.Errorf("%w: view %q has no table mapping", query.ErrInvalid, view)
	}
	cat, err := query.Fields(view)
	if err != nil {
		return nil, err
	}
	types := map[string]query.Type{}
	for _, f := range cat {
		types[f.Name] = f.Type
	}
	light := def.countFrom != "" && usesOnly(def.where, def.countAlias)
	sums := make([]string, 0, len(filters))
	var args []any
	for _, f := range filters {
		v, err := query.Request{View: view, Filter: f, Limit: 1}.Validate()
		if err != nil {
			return nil, err
		}
		if len(v.Filter.Conds) == 0 {
			sums = append(sums, "COUNT(*)")
			continue
		}
		parts := make([]string, 0, len(v.Filter.Conds))
		for _, c := range v.Filter.Conds {
			expr, ok := def.cols[c.Field]
			if !ok {
				return nil, fmt.Errorf("%w: field %q has no column", query.ErrInvalid, c.Field)
			}
			light = light && usesOnly(expr, def.countAlias)
			clause, cargs := condSQL(expr, c, isBool(types[c.Field]))
			parts = append(parts, "("+clause+")")
			args = append(args, cargs...)
		}
		sums = append(sums, "COALESCE(SUM(CASE WHEN "+strings.Join(parts, " AND ")+" THEN 1 ELSE 0 END), 0)")
	}
	from := def.from
	if light {
		from = def.countFrom
	}
	q := "SELECT " + strings.Join(sums, ", ") + " FROM " + from
	if def.where != "" {
		q += " WHERE " + def.where
	}
	out := make([]int64, len(filters))
	ptrs := make([]any, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if err := s.rdb.QueryRowContext(ctx, q, args...).Scan(ptrs...); err != nil {
		return nil, fmt.Errorf("count %s: %w", view, err)
	}
	return out, nil
}
