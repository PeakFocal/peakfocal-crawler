// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// Folder is one node of the site-structure tree: the internal URLs whose
// address starts with Path, grouped one path segment below a parent.
type Folder struct {
	// Path is an origin with "/" ("https://example.com/") or a folder
	// under one ("https://example.com/blog/").
	Path string
	// Leaf marks the group of URLs directly in the parent (the parent
	// itself and its files, with or without a query string): Path is
	// then the parent's.
	Leaf bool
	URLs int64
	// HTML counts URLs with an HTML content type, Errors those that
	// answered 4xx or 5xx or failed without an answer, NotIndexable those
	// not indexable.
	HTML, Errors, NotIndexable int64
	// MinDepth and MaxDepth are the click depths of the group.
	MinDepth, MaxDepth int64
}

// Folders groups the internal URLs below prefix by their next path
// segment, largest group first, in a window. An empty prefix groups by
// origin. total is the number of groups. One query reads every internal
// URL under the prefix (an index range on the URL; the whole list for
// the origins), so on a very large crawl a deep folder answers faster
// than the root.
func (s *Store) Folders(ctx context.Context, prefix string, offset, limit int) (out []Folder, total int64, err error) {
	if offset < 0 || limit <= 0 {
		return nil, 0, fmt.Errorf("folders: window %d+%d: %w", offset, limit, query.ErrInvalid)
	}
	var node, where string
	var args []any
	if prefix == "" {
		// The origin with its "/": scheme://host[:port]/.
		node = "substr(u.url, 1, 8 + instr(substr(u.url, 9), '/'))"
		where = "u.is_internal = 1"
	} else {
		if !strings.HasSuffix(prefix, "/") {
			return nil, 0, fmt.Errorf("folders: prefix %q must end with /: %w", prefix, query.ErrInvalid)
		}
		// rest is the address after the prefix; the next segment ends at
		// its first "/" unless a "?" comes first (a query string, not a
		// folder).
		rest := "substr(u.url, length(?1) + 1)"
		node = "CASE WHEN instr(" + rest + ", '/') > 0 AND (instr(" + rest + ", '?') = 0 OR instr(" + rest + ", '/') < instr(" + rest + ", '?'))" +
			" THEN ?1 || substr(" + rest + ", 1, instr(" + rest + ", '/')) ELSE ?1 END"
		where = "u.is_internal = 1 AND u.url >= ?1 AND u.url < ?2"
		args = append(args, prefix, prefix[:len(prefix)-1]+"0") // "/" + 1 is "0"
	}
	q := "SELECT node, n, html, errors, noindex, mind, maxd, COUNT(*) OVER () FROM (SELECT " + node + " AS node, COUNT(*) AS n, " +
		"SUM(COALESCE(u.content_type LIKE 'text/html%', 0)) AS html, " +
		"SUM(COALESCE(u.status_code >= 400, 0) OR (u.status_code IS NULL AND u.error IS NOT NULL)) AS errors, SUM(COALESCE(u.indexable = 0, 0)) AS noindex, MIN(u.depth) AS mind, MAX(u.depth) AS maxd FROM urls u WHERE " + where +
		" GROUP BY node) ORDER BY n DESC, node LIMIT ? OFFSET ?"
	if prefix == "" {
		args = append(args, limit, offset)
	} else {
		q = strings.Replace(q, "LIMIT ? OFFSET ?", "LIMIT ?3 OFFSET ?4", 1)
		args = append(args, limit, offset)
	}
	rows, err := s.rdb.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("folders: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f Folder
		var mind, maxd sql.NullInt64
		if err := rows.Scan(&f.Path, &f.URLs, &f.HTML, &f.Errors, &f.NotIndexable, &mind, &maxd, &total); err != nil {
			return nil, 0, fmt.Errorf("folders: %w", err)
		}
		f.MinDepth, f.MaxDepth = mind.Int64, maxd.Int64
		f.Leaf = f.Path == prefix
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("folders: %w", err)
	}
	if len(out) == 0 && offset > 0 {
		// The window is past the end: count the groups.
		total = -1
	}
	return out, total, nil
}
