// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
)

// OverviewCounts are the figures of a crawl's Overview. They use the same
// definitions as the desktop's navigation counts, so the Overview, the list
// behind each figure and the exported report agree.
type OverviewCounts struct {
	// URLs is every row of the crawl; External those of other hosts.
	URLs, External int64
	// Fetched is the internal URLs that were fetched (the denominator of an
	// issue's share).
	Fetched int64
	// HTML is the internal URLs whose content type is text/html.
	HTML int64
	// Indexable and NotIndexable split HTML by the indexable flag; an HTML
	// URL not judged yet is in neither.
	Indexable, NotIndexable int64
	// Redirects, ClientErrors and ServerErrors count URLs by status class
	// (internal and external); FetchErrors those that failed with an error.
	Redirects, ClientErrors, ServerErrors, FetchErrors int64
}

// DepthCount is the internal HTML pages at one click depth; Depth is -1 for
// everything deeper than the deepest level counted on its own.
type DepthCount struct {
	Depth int
	Pages int64
}

// MaxDepthCounted is the deepest click depth counted on its own.
const MaxDepthCounted = 20

const htmlURL = "is_internal = 1 AND content_type LIKE 'text/html%'"

// OverviewCounts reads the Overview's figures in one pass over the URLs.
func (s *Store) OverviewCounts(ctx context.Context) (OverviewCounts, error) {
	var c OverviewCounts
	err := s.rdb.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(is_internal = 0), 0),
		COALESCE(SUM(is_internal = 1 AND fetched_at IS NOT NULL), 0),
		COALESCE(SUM(`+htmlURL+`), 0),
		COALESCE(SUM((`+htmlURL+`) AND indexable = 1), 0),
		COALESCE(SUM((`+htmlURL+`) AND indexable = 0), 0),
		COALESCE(SUM(status_code >= 300 AND status_code < 400), 0),
		COALESCE(SUM(status_code >= 400 AND status_code < 500), 0),
		COALESCE(SUM(status_code >= 500), 0),
		COALESCE(SUM(error IS NOT NULL), 0)
		FROM urls`).Scan(&c.URLs, &c.External, &c.Fetched, &c.HTML, &c.Indexable, &c.NotIndexable,
		&c.Redirects, &c.ClientErrors, &c.ServerErrors, &c.FetchErrors)
	if err != nil {
		return OverviewCounts{}, fmt.Errorf("overview counts: %w", err)
	}
	return c, nil
}

// Depths counts the internal HTML pages per click depth, shallowest first,
// leaving out depths with no page.
func (s *Store) Depths(ctx context.Context) ([]DepthCount, error) {
	rows, err := s.rdb.QueryContext(ctx, `SELECT CASE WHEN depth > ? THEN -1 ELSE depth END AS d, COUNT(*)
		FROM urls WHERE `+htmlURL+` GROUP BY d ORDER BY (d = -1), d`, MaxDepthCounted)
	if err != nil {
		return nil, fmt.Errorf("depths: %w", err)
	}
	defer rows.Close()
	var out []DepthCount
	for rows.Next() {
		var d DepthCount
		if err := rows.Scan(&d.Depth, &d.Pages); err != nil {
			return nil, fmt.Errorf("depths: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
