// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// DataAPI reads windows of crawl data for the grid and the inspector.
// Sorting, filtering and paging happen in the service; the interface
// holds only the rows it shows (ADR 0007).
type DataAPI struct{ app *App }

// NewDataAPI returns the data service of a.
func NewDataAPI(a *App) *DataAPI { return &DataAPI{app: a} }

// GridCond is one extra filter condition from the interface. Values are
// text; the query layer converts them to the field's type and rejects
// what does not fit.
type GridCond struct {
	Field  string   `json:"field"`
	Op     query.Op `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// GridRequest asks for one window of a section.
type GridRequest struct {
	CrawlID service.CrawlID `json:"crawl_id"`
	// Section is a Sections id; empty means "all".
	Section string `json:"section"`
	// TypeFilter is a TypeFilters id; empty means all.
	TypeFilter string `json:"type_filter,omitempty"`
	// Search keeps rows whose inspect field (the page URL) contains it.
	Search string       `json:"search,omitempty"`
	Conds  []GridCond   `json:"conds,omitempty"`
	Sort   []query.Sort `json:"sort,omitempty"`
	// Fields are the visible columns; empty means the section's default.
	Fields     []string `json:"fields,omitempty"`
	Offset     int      `json:"offset"`
	Limit      int      `json:"limit"`
	CountTotal bool     `json:"count_total,omitempty"`
}

// GridRow is one row as display text: one cell per column, null when
// the value is absent. Numbers keep their full precision as text; times
// are RFC 3339 in UTC; booleans are "true" or "false".
type GridRow struct {
	Cells []*string `json:"cells"`
}

// GridWindow is one window of rows.
type GridWindow struct {
	Columns []query.Column `json:"columns"`
	Rows    []GridRow      `json:"rows"`
	Offset  int            `json:"offset"`
	Limit   int            `json:"limit"`
	// Total is the number of matching rows, or -1 when not counted.
	Total   int64 `json:"total"`
	HasMore bool  `json:"has_more"`
	// InspectColumn is the index of the page-URL column, or -1.
	InspectColumn int `json:"inspect_column"`
}

// Sections returns the navigation entries.
func (d *DataAPI) Sections() []Section { return Sections() }

// TypeFilters returns the content-type chips.
func (d *DataAPI) TypeFilters() []TypeFilter { return TypeFilters() }

// Fields returns the field catalogue of a view, for the column chooser.
func (d *DataAPI) Fields(view query.View) ([]query.Field, error) {
	f, err := query.Fields(view)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", service.ErrInvalid, err)
	}
	return f, nil
}

// request builds the service query of a grid request.
func (r GridRequest) request() (query.Request, Section, error) { return r.build(true) }

// build builds the service query. withInspect adds the section's page-URL
// field when the visible columns lack it (the inspector needs it); an
// export leaves it out, so the file has exactly the chosen columns.
func (r GridRequest) build(withInspect bool) (query.Request, Section, error) {
	if r.Section == "" {
		r.Section = "all"
	}
	sec, ok := sectionByID(r.Section)
	if !ok {
		return query.Request{}, Section{}, fmt.Errorf("unknown section %q: %w", r.Section, service.ErrInvalid)
	}
	if sec.View == "" {
		return query.Request{}, Section{}, fmt.Errorf("section %q has no rows: %w", r.Section, service.ErrInvalid)
	}
	q := query.Request{View: sec.View, Offset: r.Offset, Limit: r.Limit, CountTotal: r.CountTotal}
	q.Filter.Conds = append(q.Filter.Conds, sec.conds...)
	if sec.TypeFilters {
		tf, ok := typeFilterByID(r.TypeFilter)
		if !ok {
			return query.Request{}, Section{}, fmt.Errorf("unknown type filter %q: %w", r.TypeFilter, service.ErrInvalid)
		}
		q.Filter.Conds = append(q.Filter.Conds, tf.conds...)
	}
	if s := strings.TrimSpace(r.Search); s != "" && sec.InspectField != "" {
		q.Filter.Conds = append(q.Filter.Conds, cond(sec.InspectField, query.OpContains, s))
	}
	for _, c := range r.Conds {
		qc := query.Cond{Field: c.Field, Op: c.Op}
		switch {
		case c.Op == query.OpIn:
			for _, v := range c.Values {
				qc.Values = append(qc.Values, v)
			}
		case c.Op != query.OpIsNull && c.Op != query.OpNotNull:
			qc.Value = c.Value
		}
		q.Filter.Conds = append(q.Filter.Conds, qc)
	}
	q.Sort = r.Sort
	if len(q.Sort) == 0 {
		q.Sort = sec.sort
	}
	q.Fields = r.Fields
	if len(q.Fields) == 0 {
		q.Fields = sec.Columns
	}
	// The inspector needs the page URL of a row even when its column is
	// hidden: it is always fetched, and the interface hides it.
	if withInspect && sec.InspectField != "" && !contains(q.Fields, sec.InspectField) {
		q.Fields = append([]string{sec.InspectField}, q.Fields...)
	}
	return q, sec, nil
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// Rows returns one window of a section.
func (d *DataAPI) Rows(ctx context.Context, r GridRequest) (GridWindow, error) {
	q, sec, err := r.request()
	if err != nil {
		return GridWindow{}, err
	}
	res, err := d.app.svc.Rows(ctx, r.CrawlID, q)
	if err != nil {
		return GridWindow{}, fmt.Errorf("rows: %w", err)
	}
	w := GridWindow{Columns: res.Columns, Offset: res.Offset, Limit: res.Limit, Total: res.Total, HasMore: res.HasMore, InspectColumn: -1}
	for i, c := range res.Columns {
		if c.Name == sec.InspectField {
			w.InspectColumn = i
		}
	}
	w.Rows = make([]GridRow, len(res.Rows))
	for i, row := range res.Rows {
		cells := make([]*string, len(row))
		for j, v := range row {
			cells[j] = cellText(v, res.Columns[j].Type)
		}
		w.Rows[i] = GridRow{Cells: cells}
	}
	return w, nil
}

// cellText formats one value for display.
func cellText(v any, t query.Type) *string {
	var s string
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		s = x
	case bool:
		s = strconv.FormatBool(x)
	case int64:
		if t == query.TypeTime {
			s = time.UnixMilli(x).UTC().Format(time.RFC3339)
		} else {
			s = strconv.FormatInt(x, 10)
		}
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	default:
		s = fmt.Sprint(x)
	}
	return &s
}

// SectionCount is the number of rows of one section, or -1 when it could
// not be counted (for example a view this crawl file does not fill).
type SectionCount struct {
	ID    string `json:"id"`
	Count int64  `json:"count"`
}

// Counts returns the row count of every section that shows one. The
// sections of one view are counted together in one pass over it
// (service Counts); the interface asks again on throttled change
// events, not per scroll.
func (d *DataAPI) Counts(ctx context.Context, id service.CrawlID) ([]SectionCount, error) {
	type group struct {
		ids     []string
		filters []query.Filter
	}
	var order []query.View
	groups := map[query.View]*group{}
	for _, s := range Sections() {
		if s.View == "" {
			continue
		}
		q, _, err := GridRequest{CrawlID: id, Section: s.ID, Limit: 1}.request()
		if err != nil {
			return nil, err
		}
		g := groups[q.View]
		if g == nil {
			g = &group{}
			groups[q.View] = g
			order = append(order, q.View)
		}
		g.ids = append(g.ids, s.ID)
		g.filters = append(g.filters, q.Filter)
	}
	byID := map[string]int64{}
	for _, v := range order {
		g := groups[v]
		n, err := d.app.svc.Counts(ctx, id, v, g.filters)
		switch {
		case err == nil:
			for i, sid := range g.ids {
				byID[sid] = n[i]
			}
		case errors.Is(err, service.ErrNotFound) || ctx.Err() != nil:
			return nil, fmt.Errorf("counts: %w", err)
		default:
			// A view this crawl file does not fill (an older schema):
			// its sections show no count.
			for _, sid := range g.ids {
				byID[sid] = -1
			}
		}
	}
	out := make([]SectionCount, 0, len(byID))
	for _, s := range Sections() {
		if n, ok := byID[s.ID]; ok {
			out = append(out, SectionCount{ID: s.ID, Count: n})
		}
	}
	return out, nil
}
