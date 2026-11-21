// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/cnu/sitewise/internal/query"
)

// viewDef maps a view's public field names to SQL. Only these strings
// reach the database as SQL text; every value is a bound parameter.
type viewDef struct {
	from  string
	idCol string // unique row key, appended to every ORDER BY
	cols  map[string]string
}

// isBool reports whether a field type is stored as a 0/1 integer.
func isBool(t query.Type) bool { return t == query.TypeBool }

func viewDefs(v query.View) (viewDef, bool) {
	switch v {
	case query.ViewURLs:
		return viewDef{
			from: `urls u
				LEFT JOIN page_fields p ON p.url_id = u.id AND p.source = 'raw'
				LEFT JOIN page_fields r ON r.url_id = u.id AND r.source = 'rendered'`,
			idCol: "u.id",
			cols: map[string]string{
				"id": "u.id", "url": "u.url", "host": "u.host", "is_internal": "u.is_internal", "state": "u.state",
				"skip_reason": "u.skip_reason", "discovered_via": "u.discovered_via", "depth": "u.depth",
				"status_code": "u.status_code", "content_type": "u.content_type", "content_length": "u.content_length",
				"response_ms": "u.response_ms", "fetched_at": "u.fetched_at", "final_url": "u.final_url",
				"redirect_count": "u.redirect_count", "robots_allowed": "u.robots_allowed", "indexable": "u.indexable",
				"indexability_reason": "u.indexability_reason", "error": "u.error", "in_sitemap": "u.in_sitemap",
				"inlinks": "u.inlinks", "unique_inlinks": "u.unique_inlinks", "outlinks": "u.outlinks",
				"title": "p.title", "title_length": "p.title_length", "meta_description": "p.meta_description",
				"description_length": "p.description_length", "h1": "p.h1", "h1_count": "p.h1_count",
				"canonical": "p.canonical", "canonical_header": "p.canonical_header", "meta_robots": "p.meta_robots",
				"x_robots_tag": "p.x_robots_tag", "word_count": "p.word_count", "content_hash": "p.content_hash",
				"lang": "p.lang", "render_state": "u.render_state", "rendered_title": "r.title",
				"rendered_canonical": "r.canonical", "rendered_meta_robots": "r.meta_robots", "rendered_h1": "r.h1",
				"rendered_word_count": "r.word_count",
			},
		}, true
	case query.ViewLinks:
		return viewDef{
			from:  `links l JOIN urls s ON s.id = l.source_id LEFT JOIN urls t ON t.id = l.target_id`,
			idCol: "l.id",
			cols: map[string]string{
				"id": "l.id", "source_url": "s.url", "target_url": "l.target_url", "target_status": "t.status_code",
				"anchor": "l.anchor", "alt": "l.alt", "rel": "l.rel", "nofollow": "l.nofollow", "position": "l.position",
				"is_internal": "l.is_internal", "element": "l.element", "source": "l.source",
			},
		}, true
	case query.ViewImages:
		return viewDef{
			from:  `images i JOIN urls p ON p.id = i.url_id LEFT JOIN urls f ON f.id = i.src_id`,
			idCol: "i.id",
			cols: map[string]string{
				"id": "i.id", "page_url": "p.url", "src": "i.src", "alt": "i.alt", "has_alt": "i.has_alt",
				"alt_length": "i.alt_length", "width": "i.width", "height": "i.height", "file_size": "f.content_length",
				"status_code": "f.status_code", "in_link": "i.in_link", "source": "i.source",
			},
		}, true
	case query.ViewRedirects:
		return viewDef{
			from:  `redirect_hops h JOIN urls u ON u.id = h.url_id`,
			idCol: "h.url_id, h.hop",
			cols: map[string]string{
				"url": "u.url", "hop": "h.hop", "from_url": "h.from_url", "to_url": "h.to_url",
				"status_code": "h.status_code", "redirect_count": "u.redirect_count", "final_url": "u.final_url",
			},
		}, true
	case query.ViewHeadings:
		return viewDef{
			from:  `headings h JOIN urls u ON u.id = h.url_id`,
			idCol: "h.id",
			cols:  map[string]string{"url": "u.url", "source": "h.source", "level": "h.level", "ordinal": "h.ordinal", "text": "h.text"},
		}, true
	case query.ViewHreflang:
		return viewDef{
			from:  `hreflang h JOIN urls u ON u.id = h.url_id LEFT JOIN urls t ON t.id = h.target_id`,
			idCol: "h.id",
			cols: map[string]string{
				"url": "u.url", "source": "h.source", "lang": "h.lang", "href": "h.href", "lang_valid": "h.lang_valid",
				"has_return": "h.has_return", "target_status": "t.status_code",
			},
		}, true
	case query.ViewStructuredData:
		return viewDef{
			from:  `structured_data d JOIN urls u ON u.id = d.url_id`,
			idCol: "d.id",
			cols: map[string]string{
				"url": "u.url", "source": "d.source", "format": "d.format", "types": "d.types",
				"parse_ok": "d.parse_ok", "parse_error": "d.parse_error",
			},
		}, true
	case query.ViewSitemap:
		return viewDef{
			from:  `sitemap_entries e JOIN sitemaps m ON m.id = e.sitemap_id LEFT JOIN urls u ON u.id = e.url_id`,
			idCol: "e.id",
			cols: map[string]string{
				"sitemap_url": "m.url", "loc": "e.loc", "lastmod": "e.lastmod", "changefreq": "e.changefreq",
				"priority": "e.priority", "status_code": "u.status_code", "indexable": "u.indexable",
			},
		}, true
	case query.ViewDuplicates:
		return viewDef{
			from:  `duplicate_members m JOIN duplicate_groups g ON g.id = m.group_id JOIN urls u ON u.id = m.url_id`,
			idCol: "m.group_id, m.url_id",
			cols: map[string]string{
				"group_id": "g.id", "kind": "g.kind", "value": "g.value", "size": "g.size", "url": "u.url",
			},
		}, true
	case query.ViewFindings:
		return viewDef{
			from:  `findings f`,
			idCol: "f.id",
			cols: map[string]string{
				"id": "f.id", "rule_id": "f.rule_id", "category": "f.category", "severity": "f.severity",
				"kind": "f.kind", "observed": "f.observed", "url_count": "f.url_count", "confidence": "f.confidence",
			},
		}, true
	case query.ViewFindingURLs:
		return viewDef{
			from:  `finding_urls fu JOIN findings f ON f.id = fu.finding_id JOIN urls u ON u.id = fu.url_id`,
			idCol: "fu.finding_id, fu.url_id",
			cols: map[string]string{
				"finding_id": "fu.finding_id", "rule_id": "f.rule_id", "severity": "f.severity", "url": "u.url", "source": "fu.source",
			},
		}, true
	case query.ViewRender:
		return viewDef{
			from:  `render_diag d JOIN urls u ON u.id = d.url_id`,
			idCol: "d.url_id",
			cols: map[string]string{
				"url": "u.url", "status": "d.status", "error": "d.error", "load_ms": "d.load_ms", "total_ms": "d.total_ms",
				"console_errors": "d.console_errors", "failed_requests": "d.failed_requests", "blocked_requests": "d.blocked_requests",
			},
		}, true
	}
	return viewDef{}, false
}

// Query returns one window of a view (ADR 0007). The request is validated
// against the view's field catalogue in internal/query before any SQL is
// built, so unknown views, fields and operators never reach the database.
func (s *Store) Query(ctx context.Context, req query.Request) (query.Result, error) {
	req, err := req.Validate()
	if err != nil {
		return query.Result{}, err
	}
	def, ok := viewDefs(req.View)
	if !ok {
		return query.Result{}, fmt.Errorf("%w: view %q has no table mapping", query.ErrInvalid, req.View)
	}
	cat, err := query.Fields(req.View)
	if err != nil {
		return query.Result{}, err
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
	var args []any
	for _, c := range req.Filter.Conds {
		expr, err := col(c.Field)
		if err != nil {
			return query.Result{}, err
		}
		clause, cargs := condSQL(expr, c, isBool(types[c.Field]))
		where = append(where, clause)
		args = append(args, cargs...)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	res := query.Result{View: req.View, Offset: req.Offset, Limit: req.Limit, Total: -1}
	selects := make([]string, 0, len(req.Fields))
	for _, f := range req.Fields {
		expr, err := col(f)
		if err != nil {
			return query.Result{}, err
		}
		selects = append(selects, expr)
		res.Columns = append(res.Columns, query.Column{Name: f, Type: types[f]})
	}
	order := make([]string, 0, len(req.Sort)+1)
	for _, srt := range req.Sort {
		expr, err := col(srt.Field)
		if err != nil {
			return query.Result{}, err
		}
		dir := " ASC"
		if srt.Desc {
			dir = " DESC"
		}
		order = append(order, expr+dir)
	}
	order = append(order, def.idCol)

	q := "SELECT " + strings.Join(selects, ", ") + " FROM " + def.from + whereSQL +
		" ORDER BY " + strings.Join(order, ", ") + " LIMIT ? OFFSET ?"
	rows, err := s.rdb.QueryContext(ctx, q, append(append([]any{}, args...), req.Limit+1, req.Offset)...)
	if err != nil {
		return query.Result{}, fmt.Errorf("query %s: %w", req.View, err)
	}
	defer rows.Close()
	for rows.Next() {
		vals := make([]any, len(selects))
		ptrs := make([]any, len(selects))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return query.Result{}, fmt.Errorf("query %s: %w", req.View, err)
		}
		for i, v := range vals {
			vals[i] = normalise(v, res.Columns[i].Type)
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
		if err := s.rdb.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+def.from+whereSQL, args...).Scan(&res.Total); err != nil {
			return query.Result{}, fmt.Errorf("count %s: %w", req.View, err)
		}
	}
	return res, nil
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
