// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/cnu/sitewise/internal/query"
)

// viewDef maps a view's public field names to SQL. Only these strings
// reach the database as SQL text; every value is a bound parameter.
type viewDef struct {
	from string
	// where is a fixed condition every query of the view adds.
	where string
	ids   []string // unique row key, appended to every ORDER BY
	cols  map[string]string
}

// isBool reports whether a field type is stored as a 0/1 integer.
func isBool(t query.Type) bool { return t == query.TypeBool }

func viewDefs(v query.View) (viewDef, bool) {
	switch v {
	case query.ViewURLs:
		return viewDef{
			from: `urls u
				LEFT JOIN page_fields r ON r.url_id = u.id AND r.source = 'rendered'`,
			ids: []string{"u.id"},
			cols: map[string]string{
				"id": "u.id", "url": "u.url", "host": "u.host", "is_internal": "u.is_internal", "state": "u.state",
				"skip_reason": "u.skip_reason", "discovered_via": "u.discovered_via", "depth": "u.depth",
				"status_code": "u.status_code", "content_type": "u.content_type", "content_length": "u.content_length",
				"response_ms": "u.response_ms", "fetched_at": "u.fetched_at", "final_url": "u.final_url",
				"redirect_count": "u.redirect_count", "robots_allowed": "u.robots_allowed", "indexable": "u.indexable",
				"indexability_reason": "u.indexability_reason", "error": "u.error", "in_sitemap": "u.in_sitemap",
				"inlinks": "u.inlinks", "unique_inlinks": "u.unique_inlinks", "outlinks": "u.outlinks",
				"title": "u.title", "title_length": "u.title_length", "meta_description": "u.meta_description",
				"description_length": "u.description_length", "h1": "u.h1", "h1_count": "u.h1_count",
				"canonical": "u.canonical", "canonical_header": "u.canonical_header", "meta_robots": "u.meta_robots",
				"x_robots_tag": "u.x_robots_tag", "word_count": "u.word_count", "content_hash": "u.content_hash",
				"lang": "u.lang", "render_state": "u.render_state", "rendered_title": "r.title",
				"rendered_canonical": "r.canonical", "rendered_meta_robots": "r.meta_robots", "rendered_h1": "r.h1",
				"rendered_word_count": "r.word_count", "rendered_inlinks": "u.rendered_inlinks",
				"linked_only_after_js": "u.linked_only_after_js", "orphan": "u.orphan",
			},
		}, true
	case query.ViewLinks:
		return viewDef{
			from: `links l JOIN urls s ON s.id = l.source_id LEFT JOIN urls t ON t.id = l.target_id`,
			ids:  []string{"l.id"},
			cols: map[string]string{
				"id": "l.id", "source_url": "s.url", "target_url": "l.target_url", "target_status": "t.status_code",
				"anchor": "l.anchor", "alt": "l.alt", "rel": "l.rel", "nofollow": "l.nofollow", "position": "l.position",
				"is_internal": "l.is_internal", "element": "l.element", "source": "l.source",
			},
		}, true
	case query.ViewImages:
		return viewDef{
			from: `images i JOIN urls p ON p.id = i.url_id LEFT JOIN urls f ON f.id = i.src_id`,
			ids:  []string{"i.id"},
			cols: map[string]string{
				"id": "i.id", "page_url": "p.url", "src": "i.src", "alt": "i.alt", "has_alt": "i.has_alt",
				"alt_length": "i.alt_length", "width": "i.width", "height": "i.height", "file_size": "f.content_length",
				"status_code": "f.status_code", "in_link": "i.in_link", "source": "i.source",
			},
		}, true
	case query.ViewRedirects:
		return viewDef{
			from: `redirect_hops h JOIN urls u ON u.id = h.url_id`,
			ids:  []string{"h.url_id", "h.hop"},
			cols: map[string]string{
				"url": "u.url", "hop": "h.hop", "from_url": "h.from_url", "to_url": "h.to_url",
				"status_code": "h.status_code", "redirect_count": "u.redirect_count", "final_url": "u.final_url",
			},
		}, true
	case query.ViewHeadings:
		return viewDef{
			from: `headings h JOIN urls u ON u.id = h.url_id`,
			ids:  []string{"h.id"},
			cols: map[string]string{"url": "u.url", "source": "h.source", "level": "h.level", "ordinal": "h.ordinal", "text": "h.text"},
		}, true
	case query.ViewHreflang:
		return viewDef{
			from: `hreflang h JOIN urls u ON u.id = h.url_id LEFT JOIN urls t ON t.id = h.target_id`,
			ids:  []string{"h.id"},
			cols: map[string]string{
				"url": "u.url", "source": "h.source", "lang": "h.lang", "href": "h.href", "lang_valid": "h.lang_valid",
				"has_return": "h.has_return", "target_status": "t.status_code",
			},
		}, true
	case query.ViewStructuredData:
		return viewDef{
			from: `structured_data d JOIN urls u ON u.id = d.url_id`,
			ids:  []string{"d.id"},
			cols: map[string]string{
				"url": "u.url", "source": "d.source", "format": "d.format", "types": "d.types",
				"parse_ok": "d.parse_ok", "parse_error": "d.parse_error",
			},
		}, true
	case query.ViewSitemap:
		return viewDef{
			from: `sitemap_entries e JOIN sitemaps m ON m.id = e.sitemap_id LEFT JOIN urls u ON u.id = e.url_id`,
			ids:  []string{"e.id"},
			cols: map[string]string{
				"sitemap_url": "m.url", "loc": "e.loc", "lastmod": "e.lastmod", "changefreq": "e.changefreq",
				"priority": "e.priority", "status_code": "u.status_code", "indexable": "u.indexable", "url_state": "u.state",
			},
		}, true
	case query.ViewDuplicates:
		return viewDef{
			from: `duplicate_members m JOIN duplicate_groups g ON g.id = m.group_id JOIN urls u ON u.id = m.url_id`,
			ids:  []string{"m.group_id", "m.url_id"},
			cols: map[string]string{
				"group_id": "m.group_id", "kind": "g.kind", "value": "g.value", "size": "g.size", "url": "u.url",
			},
		}, true
	case query.ViewFindings:
		return viewDef{
			from: `findings f`,
			// A finding emptied by a re-run or an analysis pass in
			// progress names no URLs and is not shown.
			where: "f.url_count > 0",
			ids:   []string{"f.id"},
			cols: map[string]string{
				"id": "f.id", "rule_id": "f.rule_id", "category": "f.category", "severity": "f.severity",
				"kind": "f.kind", "observed": "f.observed", "url_count": "f.url_count", "confidence": "f.confidence",
				"title": "f.title", "severity_rank": "f.severity_rank", "threshold": "f.rule_threshold",
			},
		}, true
	case query.ViewFindingURLs:
		return viewDef{
			from: `finding_urls fu JOIN findings f ON f.id = fu.finding_id JOIN urls u ON u.id = fu.url_id`,
			ids:  []string{"fu.finding_id", "fu.url_id"},
			cols: map[string]string{
				"finding_id": "fu.finding_id", "rule_id": "f.rule_id", "severity": "f.severity", "url": "u.url", "source": "fu.source",
				"observed": "json_extract(fu.evidence, '$.observed')", "evidence": "json_extract(fu.evidence, '$.evidence')",
				"kind": "f.kind",
			},
		}, true
	case query.ViewRender:
		return viewDef{
			from: `render_diag d JOIN urls u ON u.id = d.url_id`,
			ids:  []string{"d.url_id"},
			cols: map[string]string{
				"url": "u.url", "status": "d.status", "error": "d.error", "load_ms": "d.load_ms", "total_ms": "d.total_ms",
				"console_errors": "d.console_errors", "failed_requests": "d.failed_requests", "blocked_requests": "d.blocked_requests",
				"final_url": "d.final_url",
			},
		}, true
	case query.ViewRenderDiff:
		return viewDef{
			from: `render_diff d JOIN urls u ON u.id = d.url_id`,
			ids:  []string{"d.url_id", "d.field"},
			cols: map[string]string{
				"url": "u.url", "field": "d.field", "raw": "d.raw", "rendered": "d.rendered", "changed": "d.changed",
				"only_rendered": "d.only_rendered", "detail": "d.detail",
			},
		}, true
	case query.ViewChains:
		return viewDef{
			from: `chains c JOIN urls u ON u.id = c.url_id`,
			ids:  []string{"c.id"},
			cols: map[string]string{
				"url": "u.url", "kind": "c.kind", "length": "c.length", "final_url": "c.final_url",
				"final_status": "c.final_status", "is_loop": "c.is_loop", "path": "c.path",
			},
		}, true
	case query.ViewAgent:
		return viewDef{
			from: `agent_pages a JOIN urls u ON u.id = a.url_id LEFT JOIN markdown_probes m ON m.url_id = a.url_id`,
			ids:  []string{"a.url_id"},
			cols: map[string]string{
				"url": "u.url", "tokens_raw_html": "a.tokens_raw_html", "tokens_raw_text": "a.tokens_raw_text",
				"tokens_rendered_text": "a.tokens_rendered_text", "tokens_markdown": "a.tokens_markdown",
				"main_start_bytes": "a.main_start_bytes", "main_start_tokens": "a.main_start_tokens",
				"main_start_ratio": "a.main_start_ratio", "content_usage": "a.content_usage", "content_signal": "a.content_signal",
				"vary": "a.vary", "link_markdown": "a.link_markdown", "ax_checked": "a.ax_checked",
				"ax_unnamed_controls": "a.ax_unnamed", "ax_unlabelled_fields": "a.ax_unlabelled", "ax_click_non_interactive": "a.ax_click",
				"md_status_code": "m.status_code", "md_content_type": "m.content_type", "negotiates_markdown": "m.is_markdown",
				"vary_accept": "m.vary_accept", "token_header": "m.token_header", "alternate_url": "m.alternate_url",
				"alternate_status": "m.alternate_status", "twin_url": "m.twin_url", "twin_status": "m.twin_status",
				"served_from": "m.served_from", "parity_coverage": "m.parity_coverage", "parity_note": "m.parity_note",
			},
		}, true
	case query.ViewLLMsLinks:
		return viewDef{
			from: `llms_links k JOIN llms_txt t ON t.id = k.llms_id LEFT JOIN urls u ON u.url_hash = k.url_hash`,
			ids:  []string{"k.id"},
			cols: map[string]string{
				"id": "k.id", "llms_url": "t.url", "ordinal": "k.ordinal", "section": "k.section", "title": "k.title",
				"url": "k.url", "optional": "k.optional", "status_code": "u.status_code", "indexable": "u.indexable",
				"url_state": "u.state",
			},
		}, true
	}
	return viewDef{}, false
}

// built is a validated request turned into SQL.
type built struct {
	req     query.Request
	columns []query.Column
	from    string // SELECT ... FROM ... WHERE ... ORDER BY ...
	count   string // SELECT COUNT(*) FROM ... WHERE ...
	args    []any
}

// Query returns one window of a view (ADR 0007). The request is validated
// against the view's field catalogue in internal/query before any SQL is
// built, so unknown views, fields and operators never reach the database.
func (s *Store) Query(ctx context.Context, req query.Request) (query.Result, error) {
	b, err := buildQuery(req)
	if err != nil {
		return query.Result{}, err
	}
	req = b.req
	res := query.Result{View: req.View, Offset: req.Offset, Limit: req.Limit, Total: -1, Columns: b.columns}
	rows, err := s.rdb.QueryContext(ctx, b.from+" LIMIT ? OFFSET ?", append(append([]any{}, b.args...), req.Limit+1, req.Offset)...)
	if err != nil {
		return query.Result{}, fmt.Errorf("query %s: %w", req.View, err)
	}
	defer rows.Close()
	for rows.Next() {
		vals, err := scanRow(rows, b.columns)
		if err != nil {
			return query.Result{}, fmt.Errorf("query %s: %w", req.View, err)
		}
		res.Rows = append(res.Rows, vals)
	}
	if err := rows.Err(); err != nil {
		return query.Result{}, fmt.Errorf("query %s: %w", req.View, err)
	}
	if len(res.Rows) > req.Limit {
		res.Rows = res.Rows[:req.Limit]
		res.HasMore = true
	}
	if res.Rows == nil {
		res.Rows = [][]any{}
	}
	if req.CountTotal {
		if err := s.rdb.QueryRowContext(ctx, b.count, b.args...).Scan(&res.Total); err != nil {
			return query.Result{}, fmt.Errorf("count %s: %w", req.View, err)
		}
	}
	return res, nil
}

// QueryEach streams every row matching req (offset and limit ignored) to
// fn in the request's order, in one read transaction, so an export never
// holds the result in memory. It returns the columns first through
// header, which may be nil.
func (s *Store) QueryEach(ctx context.Context, req query.Request, header func([]query.Column) error, fn func(row []any) error) error {
	req.Offset, req.Limit = 0, 0
	b, err := buildQuery(req)
	if err != nil {
		return err
	}
	if header != nil {
		if err := header(b.columns); err != nil {
			return err
		}
	}
	rows, err := s.rdb.QueryContext(ctx, b.from, b.args...)
	if err != nil {
		return fmt.Errorf("query %s: %w", b.req.View, err)
	}
	defer rows.Close()
	for rows.Next() {
		vals, err := scanRow(rows, b.columns)
		if err != nil {
			return fmt.Errorf("query %s: %w", b.req.View, err)
		}
		if err := fn(vals); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("query %s: %w", b.req.View, err)
	}
	return nil
}

func scanRow(rows *sql.Rows, cols []query.Column) ([]any, error) {
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	for i, v := range vals {
		vals[i] = normalise(v, cols[i].Type)
	}
	return vals, nil
}

func buildQuery(req query.Request) (built, error) {
	req, err := req.Validate()
	if err != nil {
		return built{}, err
	}
	def, ok := viewDefs(req.View)
	if !ok {
		return built{}, fmt.Errorf("%w: view %q has no table mapping", query.ErrInvalid, req.View)
	}
	cat, err := query.Fields(req.View)
	if err != nil {
		return built{}, err
	}
	types := map[string]query.Type{}
	for _, f := range cat {
		types[f.Name] = f.Type
	}
	col := func(name string) (string, error) {
		c, ok := def.cols[name]
		if !ok {
			return "", fmt.Errorf("%w: field %q has no column", query.ErrInvalid, name)
		}
		return c, nil
	}

	var where []string
	if def.where != "" {
		where = append(where, def.where)
	}
	var args []any
	for _, c := range req.Filter.Conds {
		expr, err := col(c.Field)
		if err != nil {
			return built{}, err
		}
		clause, cargs := condSQL(expr, c, isBool(types[c.Field]))
		where = append(where, clause)
		args = append(args, cargs...)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var columns []query.Column
	selects := make([]string, 0, len(req.Fields))
	for _, f := range req.Fields {
		expr, err := col(f)
		if err != nil {
			return built{}, err
		}
		selects = append(selects, expr)
		columns = append(columns, query.Column{Name: f, Type: types[f]})
	}
	order := make([]string, 0, len(req.Sort)+len(def.ids))
	dir := " ASC"
	var sorted []string
	for _, srt := range req.Sort {
		expr, err := col(srt.Field)
		if err != nil {
			return built{}, err
		}
		sorted = append(sorted, expr)
		dir = " ASC"
		if srt.Desc {
			dir = " DESC"
		}
		order = append(order, expr+dir)
	}
	// The row-key tiebreak follows the last sort key's direction, so one
	// index scan (forward or backward) serves the whole ORDER BY. Key
	// columns already sorted on are not repeated.
	for _, id := range def.ids {
		if !slices.Contains(sorted, id) {
			order = append(order, id+dir)
		}
	}

	return built{
		req:     req,
		columns: columns,
		from:    "SELECT " + strings.Join(selects, ", ") + " FROM " + def.from + whereSQL + " ORDER BY " + strings.Join(order, ", "),
		count:   "SELECT COUNT(*) FROM " + def.from + whereSQL,
		args:    args,
	}, nil
}

// likeEscape escapes LIKE wildcards so user text matches literally.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

func condSQL(expr string, c query.Cond, boolean bool) (string, []any) {
	arg := func(v any) any {
		if b, ok := v.(bool); ok && boolean {
			if b {
				return 1
			}
			return 0
		}
		return v
	}
	switch c.Op {
	case query.OpEq:
		return expr + " = ?", []any{arg(c.Value)}
	case query.OpNe:
		// "is distinct from" keeps NULL rows, which is what a user means
		// by "status is not 200".
		return expr + " IS NOT ?", []any{arg(c.Value)}
	case query.OpLt:
		return expr + " < ?", []any{c.Value}
	case query.OpLe:
		return expr + " <= ?", []any{c.Value}
	case query.OpGt:
		return expr + " > ?", []any{c.Value}
	case query.OpGe:
		return expr + " >= ?", []any{c.Value}
	case query.OpContains:
		return expr + ` LIKE ? ESCAPE '\'`, []any{"%" + likeEscape(str(c.Value)) + "%"}
	case query.OpNotContains:
		return "(" + expr + ` IS NULL OR ` + expr + ` NOT LIKE ? ESCAPE '\')`, []any{"%" + likeEscape(str(c.Value)) + "%"}
	case query.OpPrefix:
		return expr + ` LIKE ? ESCAPE '\'`, []any{likeEscape(str(c.Value)) + "%"}
	case query.OpIn:
		ph := strings.TrimSuffix(strings.Repeat("?, ", len(c.Values)), ", ")
		args := make([]any, len(c.Values))
		for i, v := range c.Values {
			args[i] = arg(v)
		}
		return expr + " IN (" + ph + ")", args
	case query.OpIsNull:
		return expr + " IS NULL", nil
	case query.OpNotNull:
		return expr + " IS NOT NULL", nil
	}
	// Validate rejects unknown operators; this is unreachable.
	return "0", nil
}

// str returns a validated string operand.
func str(v any) string {
	s, _ := v.(string)
	return s
}

// normalise converts driver values to the documented Result types.
func normalise(v any, t query.Type) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case int64:
		switch t {
		case query.TypeBool:
			return x != 0
		case query.TypeFloat:
			return float64(x)
		}
		return x
	}
	return v
}
