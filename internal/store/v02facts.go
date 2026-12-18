// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// Facts the v0.2.0 rules read. Like the other rule facts, each method
// streams rows in a stable order so a run and a re-run agree.

// LinkToRedirect is a link from a page to an internal URL that redirects.
type LinkToRedirect struct {
	SourceID  int64
	SourceURL string
	TargetURL string
	Source    Source
	Hops      int
	FinalURL  *string
	// TargetStatus is the status of the target's own response, when known.
	TargetStatus *int
}

// EachLinkToRedirect streams links from internal pages to internal URLs
// that redirected, ordered by source page, raw links before rendered ones.
func (s *Store) EachLinkToRedirect(ctx context.Context, fn func(LinkToRedirect) error) error {
	return s.eachRow(ctx, "links to redirects", `SELECT s.id, s.url, l.target_url, l.source, t.redirect_count, t.final_url, t.status_code
		FROM links l JOIN urls t ON t.id = l.target_id JOIN urls s ON s.id = l.source_id
		WHERE t.state = 'done' AND t.is_internal = 1 AND t.redirect_count >= 1
			AND s.is_internal = 1 AND s.discovered_via <> 'image'
		ORDER BY s.id, l.source, l.ordinal`, nil, func(r *sql.Rows) error {
		var f LinkToRedirect
		var src string
		if err := r.Scan(&f.SourceID, &f.SourceURL, &f.TargetURL, &src, &f.Hops, &f.FinalURL, &f.TargetStatus); err != nil {
			return fmt.Errorf("links to redirects: %w", err)
		}
		f.Source = Source(src)
		return fn(f)
	})
}

// SitemapFileFact is one stored sitemap file.
type SitemapFileFact struct {
	ID         int64
	URL        string
	Kind       string
	ParentID   *int64
	StatusCode *int
	Error      *string
	Entries    int
	// Truncated is "entries" or "bytes" when the file was cut short, ""
	// when it was read whole and nil for files stored before schema 7.
	Truncated *string
}

// EachSitemapFile streams the sitemap files of the crawl, in the order
// they were read.
func (s *Store) EachSitemapFile(ctx context.Context, fn func(SitemapFileFact) error) error {
	return s.eachRow(ctx, "sitemap files", `SELECT id, url, kind, parent_id, status_code, error, entries, truncated
		FROM sitemaps ORDER BY id`, nil, func(r *sql.Rows) error {
		var f SitemapFileFact
		if err := r.Scan(&f.ID, &f.URL, &f.Kind, &f.ParentID, &f.StatusCode, &f.Error, &f.Entries, &f.Truncated); err != nil {
			return fmt.Errorf("sitemap files: %w", err)
		}
		return fn(f)
	})
}

// SitemapEntryFact is one url entry of a sitemap with the fields the
// sitemap rules read.
type SitemapEntryFact struct {
	SitemapID  int64
	SitemapURL string
	Loc        string
	Lastmod    *string
}

// EachSitemapEntry streams the entries of every urlset, sitemap by
// sitemap.
func (s *Store) EachSitemapEntry(ctx context.Context, fn func(SitemapEntryFact) error) error {
	return s.eachRow(ctx, "sitemap entries", `SELECT m.id, m.url, e.loc, e.lastmod
		FROM sitemap_entries e JOIN sitemaps m ON m.id = e.sitemap_id ORDER BY m.id, e.id`, nil, func(r *sql.Rows) error {
		var f SitemapEntryFact
		if err := r.Scan(&f.SitemapID, &f.SitemapURL, &f.Loc, &f.Lastmod); err != nil {
			return fmt.Errorf("sitemap entries: %w", err)
		}
		return fn(f)
	})
}
