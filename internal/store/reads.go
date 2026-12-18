// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotFound is returned by typed reads for a missing row.
var ErrNotFound = errors.New("not found")

// Counts summarises the frontier.
type Counts struct {
	Total    int64 `json:"total"`
	Queued   int64 `json:"queued"`
	Fetching int64 `json:"fetching"`
	Done     int64 `json:"done"`
	Failed   int64 `json:"failed"`
	Skipped  int64 `json:"skipped"`
	// FetchedInternal counts internal URLs done or failed, the number
	// max_urls limits.
	FetchedInternal int64 `json:"fetched_internal"`
}

// Counts reads the frontier counters.
func (s *Store) Counts(ctx context.Context) (Counts, error) {
	rows, err := s.rdb.QueryContext(ctx, "SELECT state, is_internal, discovered_via = 'image', COUNT(*) FROM urls GROUP BY 1, 2, 3")
	if err != nil {
		return Counts{}, fmt.Errorf("counts: %w", err)
	}
	defer rows.Close()
	var c Counts
	for rows.Next() {
		var state string
		var internal, image int
		var n int64
		if err := rows.Scan(&state, &internal, &image, &n); err != nil {
			return Counts{}, fmt.Errorf("counts: %w", err)
		}
		c.Total += n
		switch URLState(state) {
		case StateQueued:
			c.Queued += n
		case StateFetching:
			c.Fetching += n
		case StateDone:
			c.Done += n
		case StateFailed:
			c.Failed += n
		case StateSkipped:
			c.Skipped += n
		}
		// Image checks (D6) are not pages and do not count toward max_urls.
		if internal != 0 && image == 0 && (URLState(state) == StateDone || URLState(state) == StateFailed) {
			c.FetchedInternal += n
		}
	}
	if err := rows.Err(); err != nil {
		return Counts{}, fmt.Errorf("counts: %w", err)
	}
	return c, nil
}

const urlColumns = `id, url, url_hash, host, is_internal, state, skip_reason, discovered_via, discovered_from, depth, attempts,
	not_before, status_code, content_type, content_length, transfer_size, response_ms, fetched_at, final_url, redirect_count,
	redirect_target_id, robots_allowed, robots_line, indexable, indexability_reason, error, in_sitemap, inlinks, unique_inlinks,
	outlinks, render_state, title, title_length, meta_description, description_length, h1, h1_count, canonical,
	canonical_header, meta_robots, x_robots_tag, word_count, content_hash, lang, rendered_inlinks, linked_only_after_js, orphan`

func scanURL(sc interface{ Scan(...any) error }) (URLRow, error) {
	var u URLRow
	var internal, inSitemap, jsOnly, orphan int
	var state string
	var robots, indexable sql.NullInt64
	err := sc.Scan(&u.ID, &u.URL, &u.URLHash, &u.Host, &internal, &state, &u.SkipReason, &u.DiscoveredVia, &u.DiscoveredFrom,
		&u.Depth, &u.Attempts, &u.NotBefore, &u.StatusCode, &u.ContentType, &u.ContentLength, &u.TransferSize, &u.ResponseMS,
		&u.FetchedAt, &u.FinalURL, &u.RedirectCount, &u.RedirectTargetID, &robots, &u.RobotsLine, &indexable,
		&u.IndexabilityReason, &u.Error, &inSitemap, &u.Inlinks, &u.UniqueInlinks, &u.Outlinks, &u.RenderState, &u.Title,
		&u.TitleLength, &u.MetaDescription, &u.DescriptionLength, &u.H1, &u.H1Count, &u.Canonical, &u.CanonicalHeader,
		&u.MetaRobots, &u.XRobotsTag, &u.WordCount, &u.ContentHash, &u.Lang, &u.RenderedInlinks, &jsOnly, &orphan)
	if err != nil {
		return URLRow{}, err
	}
	u.LinkedOnlyAfterJS, u.Orphan = jsOnly != 0, orphan != 0
	u.IsInternal, u.InSitemap, u.State = internal != 0, inSitemap != 0, URLState(state)
	u.RobotsAllowed, u.Indexable = nullBool(robots), nullBool(indexable)
	return u, nil
}

func nullBool(n sql.NullInt64) *bool {
	if !n.Valid {
		return nil
	}
	b := n.Int64 != 0
	return &b
}

// URLByAddress returns the urls row of a normalised URL.
func (s *Store) URLByAddress(ctx context.Context, address string) (URLRow, error) {
	u, err := scanURL(s.rdb.QueryRowContext(ctx, "SELECT "+urlColumns+" FROM urls WHERE url = ?", address))
	if errors.Is(err, sql.ErrNoRows) {
		return URLRow{}, fmt.Errorf("url %s: %w", address, ErrNotFound)
	}
	if err != nil {
		return URLRow{}, fmt.Errorf("url %s: %w", address, err)
	}
	return u, nil
}

// PageFieldsOf returns the page fields of a URL from one source.
func (s *Store) PageFieldsOf(ctx context.Context, urlID int64, src Source) (*PageFieldsRow, error) {
	f := &PageFieldsRow{}
	var source string
	var noindex, nofollow int
	err := s.rdb.QueryRowContext(ctx, `SELECT url_id, source, title, title_length, title_count, meta_description,
		description_length, description_count, h1, h1_count, h2_count, canonical, canonical_header, canonical_count, meta_robots,
		x_robots_tag, noindex, nofollow, lang, charset, word_count, content_hash, rel_next, rel_prev, meta_refresh,
		internal_links, external_links, image_count, structured_blocks, simhash, canonicals, insecure_subresources, body_canonicals FROM page_fields WHERE url_id = ? AND source = ?`,
		urlID, string(src)).Scan(&f.URLID, &source, &f.Title, &f.TitleLength, &f.TitleCount, &f.MetaDescription,
		&f.DescriptionLength, &f.DescriptionCount, &f.H1, &f.H1Count, &f.H2Count, &f.Canonical, &f.CanonicalHeader,
		&f.CanonicalCount, &f.MetaRobots, &f.XRobotsTag, &noindex, &nofollow, &f.Lang, &f.Charset, &f.WordCount,
		&f.ContentHash, &f.RelNext, &f.RelPrev, &f.MetaRefresh, &f.InternalLinks, &f.ExternalLinks, &f.ImageCount,
		&f.StructuredBlocks, &f.SimHash, &f.Canonicals, &f.InsecureSubresources, &f.BodyCanonicals)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("page fields %d/%s: %w", urlID, src, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("page fields %d/%s: %w", urlID, src, err)
	}
	f.Source, f.Noindex, f.Nofollow = Source(source), noindex != 0, nofollow != 0
	return f, nil
}

// HeadingsOf returns a URL's headings from one source in document order.
func (s *Store) HeadingsOf(ctx context.Context, urlID int64, src Source) ([]HeadingRow, error) {
	rows, err := s.rdb.QueryContext(ctx, "SELECT id, url_id, source, level, ordinal, text FROM headings WHERE url_id = ? AND source = ? ORDER BY ordinal", urlID, string(src))
	if err != nil {
		return nil, fmt.Errorf("headings of %d: %w", urlID, err)
	}
	defer rows.Close()
	var out []HeadingRow
	for rows.Next() {
		var h HeadingRow
		var source string
		if err := rows.Scan(&h.ID, &h.URLID, &source, &h.Level, &h.Ordinal, &h.Text); err != nil {
			return nil, fmt.Errorf("headings of %d: %w", urlID, err)
		}
		h.Source = Source(source)
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("headings of %d: %w", urlID, err)
	}
	return out, nil
}

// RedirectHopsOf returns a URL's redirect chain.
func (s *Store) RedirectHopsOf(ctx context.Context, urlID int64) ([]RedirectHop, error) {
	rows, err := s.rdb.QueryContext(ctx, "SELECT url_id, hop, from_url, to_url, status_code FROM redirect_hops WHERE url_id = ? ORDER BY hop", urlID)
	if err != nil {
		return nil, fmt.Errorf("hops of %d: %w", urlID, err)
	}
	defer rows.Close()
	var out []RedirectHop
	for rows.Next() {
		var h RedirectHop
		if err := rows.Scan(&h.URLID, &h.Hop, &h.FromURL, &h.ToURL, &h.StatusCode); err != nil {
			return nil, fmt.Errorf("hops of %d: %w", urlID, err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hops of %d: %w", urlID, err)
	}
	return out, nil
}

// LinkView is a link with the URLs at both ends.
type LinkView struct {
	SourceURL    string
	TargetURL    string
	TargetStatus *int
	Anchor       *string
	Alt          *string
	Rel          *string
	Nofollow     bool
	Position     *string
	IsInternal   bool
	Element      string
	Source       Source
}

// LinksOf returns a window of a URL's outgoing (incoming false) or
// incoming links in a stable order, and whether more follow.
func (s *Store) LinksOf(ctx context.Context, urlID int64, incoming bool, offset, limit int) ([]LinkView, bool, error) {
	where := "l.source_id = ?"
	if incoming {
		where = "l.target_id = ?"
	}
	return s.links(ctx, where, []any{urlID}, offset, limit)
}

// LinksOfSource returns a window of a URL's outgoing links from one
// source (raw HTML or rendered DOM).
func (s *Store) LinksOfSource(ctx context.Context, urlID int64, src Source, offset, limit int) ([]LinkView, bool, error) {
	return s.links(ctx, "l.source_id = ? AND +l.source = ?", []any{urlID, string(src)}, offset, limit)
}

func (s *Store) links(ctx context.Context, where string, args []any, offset, limit int) ([]LinkView, bool, error) {
	urlID := args[0]
	rows, err := s.rdb.QueryContext(ctx, `SELECT s.url, l.target_url, t.status_code, l.anchor, l.alt, l.rel, l.nofollow, l.position,
		l.is_internal, l.element, l.source
		FROM links l JOIN urls s ON s.id = l.source_id LEFT JOIN urls t ON t.id = l.target_id
		WHERE `+where+` ORDER BY l.id LIMIT ? OFFSET ?`, append(args, limit+1, offset)...)
	if err != nil {
		return nil, false, fmt.Errorf("links of %d: %w", urlID, err)
	}
	defer rows.Close()
	var out []LinkView
	for rows.Next() {
		var l LinkView
		var nofollow, internal int
		var source string
		if err := rows.Scan(&l.SourceURL, &l.TargetURL, &l.TargetStatus, &l.Anchor, &l.Alt, &l.Rel, &nofollow, &l.Position,
			&internal, &l.Element, &source); err != nil {
			return nil, false, fmt.Errorf("links of %d: %w", urlID, err)
		}
		l.Nofollow, l.IsInternal, l.Source = nofollow != 0, internal != 0, Source(source)
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("links of %d: %w", urlID, err)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, nil
}

// BodyOf returns a stored body, or ErrNotFound.
func (s *Store) BodyOf(ctx context.Context, urlID int64, kind BodyKind) (*BodyRow, error) {
	b := &BodyRow{}
	var k string
	err := s.rdb.QueryRowContext(ctx, "SELECT id, url_id, kind, encoding, size, data FROM bodies WHERE url_id = ? AND kind = ?", urlID, string(kind)).
		Scan(&b.ID, &b.URLID, &k, &b.Encoding, &b.Size, &b.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("body %d/%s: %w", urlID, kind, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("body %d/%s: %w", urlID, kind, err)
	}
	b.Kind = BodyKind(k)
	return b, nil
}

// RenderDiagOf returns a URL's render diagnostics, or ErrNotFound.
func (s *Store) RenderDiagOf(ctx context.Context, urlID int64) (*RenderDiagRow, error) {
	d := &RenderDiagRow{}
	err := s.rdb.QueryRowContext(ctx, `SELECT url_id, status, error, final_url, started_at, load_ms, total_ms, console_errors,
		failed_requests, blocked_requests, console, requests, ax_tree, viewport, browser_version, screenshot
		FROM render_diag WHERE url_id = ?`, urlID).Scan(&d.URLID, &d.Status, &d.Error, &d.FinalURL, &d.StartedAt, &d.LoadMS,
		&d.TotalMS, &d.ConsoleErrors, &d.FailedRequests, &d.BlockedRequests, &d.Console, &d.Requests, &d.AXTree, &d.Viewport,
		&d.BrowserVersion, &d.Screenshot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("render diagnostics %d: %w", urlID, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("render diagnostics %d: %w", urlID, err)
	}
	return d, nil
}

// RenderDiffOf returns a URL's raw-versus-rendered diff in DiffFields
// order; it is empty when the page was not rendered.
func (s *Store) RenderDiffOf(ctx context.Context, urlID int64) ([]RenderDiffRow, error) {
	rows, err := s.rdb.QueryContext(ctx, `SELECT url_id, field, raw, rendered, changed, only_rendered, detail
		FROM render_diff WHERE url_id = ?`, urlID)
	if err != nil {
		return nil, fmt.Errorf("render diff of %d: %w", urlID, err)
	}
	defer rows.Close()
	byField := map[string]RenderDiffRow{}
	for rows.Next() {
		var d RenderDiffRow
		var changed, only int
		if err := rows.Scan(&d.URLID, &d.Field, &d.Raw, &d.Rendered, &changed, &only, &d.Detail); err != nil {
			return nil, fmt.Errorf("render diff of %d: %w", urlID, err)
		}
		d.Changed, d.OnlyRendered = changed != 0, only != 0
		byField[d.Field] = d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("render diff of %d: %w", urlID, err)
	}
	var out []RenderDiffRow
	for _, f := range DiffFields() {
		if d, ok := byField[f]; ok {
			out = append(out, d)
		}
	}
	return out, nil
}
