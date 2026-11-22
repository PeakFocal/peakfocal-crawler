// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
)

// PageCounts are the page populations the AI Readiness score measures
// share checks against (internal/score). Each counts internal pages
// only, never external link checks or image checks.
type PageCounts struct {
	// Pages: internal URLs fetched, done or failed, whatever the status.
	Pages int64
	// HTML: done, 2xx, with a raw page_fields row.
	HTML int64
	// Indexable: HTML pages answering 200 that are indexable.
	Indexable int64
	// Rendered: render_state rendered.
	Rendered int64
	// Accessibility: pages whose accessibility tree was checked.
	Accessibility int64
	// Markdown: pages whose Markdown probe found a served or declared
	// Markdown version.
	Markdown int64
	// HTTPS: HTML pages checked for mixed content (schema 5).
	HTTPS int64
}

const pageScope = "u.is_internal = 1 AND u.discovered_via <> 'image'"

const htmlPage = pageScope + ` AND u.state = 'done' AND u.status_code BETWEEN 200 AND 299
	AND EXISTS (SELECT 1 FROM page_fields pf WHERE pf.url_id = u.id AND pf.source = 'raw')`

// PageCounts counts the score's page populations.
func (s *Store) PageCounts(ctx context.Context) (PageCounts, error) {
	var c PageCounts
	for _, q := range []struct {
		dst *int64
		sql string
	}{
		{&c.Pages, "SELECT COUNT(*) FROM urls u WHERE " + pageScope + " AND u.state IN ('done', 'failed')"},
		{&c.HTML, "SELECT COUNT(*) FROM urls u WHERE " + htmlPage},
		{&c.Indexable, "SELECT COUNT(*) FROM urls u WHERE " + htmlPage + " AND u.status_code = 200 AND u.indexable = 1"},
		{&c.Rendered, "SELECT COUNT(*) FROM urls u WHERE " + pageScope + " AND u.render_state = 'rendered'"},
		{&c.Accessibility, "SELECT COUNT(*) FROM agent_pages a JOIN urls u ON u.id = a.url_id WHERE " + pageScope + " AND a.ax_checked = 1"},
		{&c.Markdown, "SELECT COUNT(*) FROM markdown_probes m JOIN urls u ON u.id = m.url_id WHERE " + pageScope +
			" AND (m.served_from IS NOT NULL OR m.alternate_url IS NOT NULL)"},
		{&c.HTTPS, "SELECT COUNT(*) FROM urls u JOIN page_fields pf ON pf.url_id = u.id AND pf.source = 'raw' WHERE " + htmlPage +
			" AND pf.insecure_subresources IS NOT NULL"},
	} {
		if err := s.rdb.QueryRowContext(ctx, q.sql).Scan(q.dst); err != nil {
			return PageCounts{}, fmt.Errorf("page counts: %w", err)
		}
	}
	return c, nil
}
