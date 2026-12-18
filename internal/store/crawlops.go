// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Crawl operations (Phase 1). Each validates its input before it reaches
// SQL, because a failed operation stops the writer for good (ADR 0021).

// NewURL is a frontier entry. Inserting it is the dedupe: a URL whose
// hash is already present is left as it is (INSERT ... ON CONFLICT DO
// NOTHING, handoff section 5).
type NewURL struct {
	URL            string
	Hash           int64
	Host           string
	IsInternal     bool
	Depth          int
	DiscoveredVia  string
	DiscoveredFrom *int64
	// State is StateQueued, or StateSkipped with a SkipReason.
	State      URLState
	SkipReason *string
	// RobotsAllowed and RobotsLine record a robots.txt verdict known at
	// discovery (skipped URLs).
	RobotsAllowed *bool
	RobotsLine    *string
}

func (n NewURL) validate() error {
	switch {
	case n.URL == "":
		return errors.New("new URL: empty URL")
	case n.DiscoveredVia == "":
		return fmt.Errorf("new URL %s: empty discovered_via", n.URL)
	case n.Depth < 0:
		return fmt.Errorf("new URL %s: negative depth", n.URL)
	case n.State != StateQueued && n.State != StateSkipped:
		return fmt.Errorf("new URL %s: state %q must be queued or skipped", n.URL, n.State)
	}
	return nil
}

const insertURLSQL = `INSERT INTO urls(url, url_hash, host, is_internal, depth, discovered_via, discovered_from, state, skip_reason, robots_allowed, robots_line)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(url_hash) DO NOTHING`

func insertURLs(ctx context.Context, tx *sql.Tx, urls []NewURL) error {
	if len(urls) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, insertURLSQL)
	if err != nil {
		return fmt.Errorf("prepare insert url: %w", err)
	}
	defer stmt.Close()
	for _, n := range urls {
		if _, err := stmt.ExecContext(ctx, n.URL, n.Hash, n.Host, b2i(n.IsInternal), n.Depth, n.DiscoveredVia,
			n.DiscoveredFrom, string(n.State), n.SkipReason, boolPtr(n.RobotsAllowed), n.RobotsLine); err != nil {
			return fmt.Errorf("insert url %s: %w", n.URL, err)
		}
	}
	return nil
}

// EnqueueURLs inserts frontier entries, ignoring URLs already present.
type EnqueueURLs struct {
	URLs []NewURL
}

func (e EnqueueURLs) apply(ctx context.Context, tx *sql.Tx) error {
	for _, n := range e.URLs {
		if err := n.validate(); err != nil {
			return err
		}
	}
	return insertURLs(ctx, tx, e.URLs)
}

// Claimed is a URL handed to a worker.
type Claimed struct {
	ID         int64
	URL        string
	Depth      int
	IsInternal bool
	Attempts   int
	// DiscoveredVia says how the URL was found; "image" marks an image
	// whose size is checked (D6), not a page.
	DiscoveredVia string
}

// ClaimResult is what ClaimURLs found.
type ClaimResult struct {
	URLs []Claimed
	// MinDepth is the lowest depth with claimable URLs, or -1 when none
	// are queued.
	MinDepth int
	// NextAt is the earliest not_before (Unix ms) among queued URLs at
	// MinDepth when none could be claimed yet; 0 otherwise.
	NextAt int64
	// MaxID is the highest URL id, the number of URLs discovered.
	MaxID int64
	// Queued counts queued URLs when ClaimURLs.Count is set, else -1.
	Queued int64
}

// ClaimURLs moves up to Limit queued URLs to "fetching" and returns them
// in breadth-first order (depth, then id). Only the lowest queued depth is
// claimed, and nothing deeper than MaxDepth (the shallowest depth still in
// flight; -1 for no bound), so depth d+1 starts only after depth d has
// drained: every URL then gets its shortest click depth whatever order
// workers finish in. URLs whose not_before is later than Now wait.
type ClaimURLs struct {
	Limit    int
	MaxDepth int
	Now      int64
	// ExternalOnly claims only status checks (external URLs and image
	// checks), once max_urls is reached.
	ExternalOnly bool
	Count        bool
	// Result receives the outcome; it must not be nil.
	Result *ClaimResult
}

func (c ClaimURLs) apply(ctx context.Context, tx *sql.Tx) error {
	if c.Result == nil || c.Limit < 0 {
		return errors.New("claim: nil result or negative limit")
	}
	res := ClaimResult{MinDepth: -1, Queued: -1}
	pred := "state = 'queued'"
	if c.ExternalOnly {
		// Status checks only: external URLs and image checks, which do
		// not count toward max_urls.
		pred += " AND (is_internal = 0 OR discovered_via = 'image')"
	}
	var minDepth sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT MIN(depth) FROM urls WHERE "+pred).Scan(&minDepth); err != nil {
		return fmt.Errorf("claim: min depth: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM urls").Scan(&res.MaxID); err != nil {
		return fmt.Errorf("claim: max id: %w", err)
	}
	if c.Count {
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM urls WHERE state = 'queued'").Scan(&res.Queued); err != nil {
			return fmt.Errorf("claim: count: %w", err)
		}
	}
	if minDepth.Valid {
		res.MinDepth = int(minDepth.Int64)
	}
	if !minDepth.Valid || c.Limit == 0 || (c.MaxDepth >= 0 && res.MinDepth > c.MaxDepth) {
		*c.Result = res
		return nil
	}
	rows, err := tx.QueryContext(ctx, `UPDATE urls SET state = 'fetching'
		WHERE id IN (SELECT id FROM urls WHERE `+pred+` AND depth = ? AND (not_before IS NULL OR not_before <= ?)
			ORDER BY depth, id LIMIT ?)
		RETURNING id, url, depth, is_internal, attempts, discovered_via`, res.MinDepth, c.Now, c.Limit)
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	for rows.Next() {
		var cl Claimed
		var internal int
		if err := rows.Scan(&cl.ID, &cl.URL, &cl.Depth, &internal, &cl.Attempts, &cl.DiscoveredVia); err != nil {
			_ = rows.Close()
			return fmt.Errorf("claim: scan: %w", err)
		}
		cl.IsInternal = internal != 0
		res.URLs = append(res.URLs, cl)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	slices.SortFunc(res.URLs, func(a, b Claimed) int { return int(a.ID - b.ID) })
	if len(res.URLs) == 0 {
		var next sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT MIN(not_before) FROM urls WHERE "+pred+" AND depth = ?", res.MinDepth).Scan(&next); err != nil {
			return fmt.Errorf("claim: next: %w", err)
		}
		res.NextAt = next.Int64
	}
	*c.Result = res
	return nil
}

// Requeue returns URLs a stopped worker did not finish to the queue.
type Requeue struct {
	IDs []int64
}

func (r Requeue) apply(ctx context.Context, tx *sql.Tx) error {
	for _, id := range r.IDs {
		if _, err := tx.ExecContext(ctx, "UPDATE urls SET state = 'queued' WHERE id = ? AND state = 'fetching'", id); err != nil {
			return fmt.Errorf("requeue %d: %w", id, err)
		}
	}
	return nil
}

// Retry puts a URL back in the queue after a 429 or 503, not to be
// fetched before NotBefore (Unix ms).
type Retry struct {
	URLID      int64
	NotBefore  int64
	Attempts   int
	StatusCode int
	Error      string
}

func (r Retry) apply(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE urls SET state = 'queued', not_before = ?, attempts = ?, status_code = ?, error = ?
		WHERE id = ?`, r.NotBefore, r.Attempts, r.StatusCode, nullStr(r.Error), r.URLID)
	if err != nil {
		return fmt.Errorf("retry %d: %w", r.URLID, err)
	}
	return nil
}

// LinkInput is a link to store. TargetHash, when set, resolves target_id
// to the frontier row with that hash.
type LinkInput struct {
	LinkRow
	TargetHash *int64
}

// ImageInput is an image reference to store. SrcHash, when set, resolves
// src_id to the frontier row with that hash.
type ImageInput struct {
	ImageRow
	SrcHash *int64
}

// HreflangInput is an hreflang annotation to store, resolved like
// LinkInput.
type HreflangInput struct {
	HreflangRow
	TargetHash *int64
}

// Render states stored in urls.render_state.
const (
	RenderNone     = "none"
	RenderRendered = "rendered"
	RenderFailed   = "failed"
)

// Render diagnostic statuses stored in render_diag.status.
const (
	RenderStatusOK      = "ok"
	RenderStatusFailed  = "failed"
	RenderStatusTimeout = "timeout"
)

// Result is the outcome of one URL: the urls row, its parsed raw page,
// its rendered page when rendering ran, its redirect hops and the URLs
// it discovered, written together so a killed crawl never keeps a page
// without its links.
type Result struct {
	URLID              int64
	State              URLState
	SkipReason         *string
	Attempts           int
	StatusCode         *int
	ContentType        *string
	ContentLength      *int64
	TransferSize       *int64
	ResponseMS         *int64
	FetchedAt          *int64
	FinalURL           *string
	RedirectCount      int
	RobotsAllowed      *bool
	RobotsLine         *string
	Indexable          *bool
	IndexabilityReason *string
	Error              *string

	// Raw is the parsed raw HTML (nil for non-HTML and failures). Its
	// grid columns are copied into urls.
	Raw *PageFieldsRow
	// Headings, Links, Images, Hreflang and Structured hold raw and
	// rendered rows alike; each row carries its source.
	Headings   []HeadingRow
	Links      []LinkInput
	Images     []ImageInput
	Hreflang   []HreflangInput
	Structured []StructuredDataRow
	Hops       []RedirectHop
	Body       *BodyRow
	Discovered []NewURL

	// RenderState is empty when rendering did not run for this URL, else
	// RenderRendered or RenderFailed. A non-empty state replaces every
	// rendered observation stored for the URL.
	RenderState  string
	Rendered     *PageFieldsRow
	RenderDiag   *RenderDiagRow
	Diffs        []RenderDiffRow
	RenderedBody *BodyRow

	// Agent-native facts (schema 4, handoff section 9): token estimates,
	// headers and accessibility checks; the Markdown extraction and its
	// body; the Markdown negotiation probe and the served Markdown.
	Agent          *AgentPageRow
	Extraction     *ExtractionRow
	Markdown       *BodyRow
	Probe          *MarkdownProbeRow
	ServedMarkdown *BodyRow

	// Findings is what the page rules found on this URL, written in the
	// same transaction (handoff section 5, inline checks); nil leaves
	// stored findings alone.
	Findings *PageFindings
}

func validSource(s Source) bool { return s == SourceRaw || s == SourceRendered }

func (r Result) validate() error {
	switch r.State {
	case StateDone, StateFailed, StateSkipped:
	default:
		return fmt.Errorf("result %d: state %q must be done, failed or skipped", r.URLID, r.State)
	}
	if r.Raw != nil && r.Raw.Source != SourceRaw {
		return fmt.Errorf("result %d: page fields source must be raw", r.URLID)
	}
	if err := r.validateRender(); err != nil {
		return err
	}
	for _, h := range r.Headings {
		if h.Level < 1 || h.Level > 6 || !validSource(h.Source) {
			return fmt.Errorf("result %d: bad heading %+v", r.URLID, h)
		}
	}
	for _, l := range r.Links {
		if l.TargetURL == "" || !validSource(l.Source) {
			return fmt.Errorf("result %d: bad link %+v", r.URLID, l.LinkRow)
		}
	}
	for _, im := range r.Images {
		if !validSource(im.Source) {
			return fmt.Errorf("result %d: bad image source", r.URLID)
		}
	}
	for _, h := range r.Hreflang {
		switch h.Source {
		case SourceRaw, SourceRendered, SourceHeader, SourceSitemap:
		default:
			return fmt.Errorf("result %d: bad hreflang source %q", r.URLID, h.Source)
		}
	}
	for _, d := range r.Structured {
		switch d.Format {
		case "json-ld", "microdata", "rdfa":
		default:
			return fmt.Errorf("result %d: bad structured data format %q", r.URLID, d.Format)
		}
		if !validSource(d.Source) {
			return fmt.Errorf("result %d: bad structured data source", r.URLID)
		}
	}
	for _, b := range []*BodyRow{r.Body, r.RenderedBody} {
		if b == nil {
			continue
		}
		switch b.Kind {
		case BodyRawHTML, BodyRenderedHTML, BodyMarkdown, BodyServedMarkdown:
		default:
			return fmt.Errorf("result %d: bad body kind %q", r.URLID, b.Kind)
		}
		if b.Encoding != "zstd" && b.Encoding != "identity" {
			return fmt.Errorf("result %d: bad body encoding %q", r.URLID, b.Encoding)
		}
	}
	for _, n := range r.Discovered {
		if err := n.validate(); err != nil {
			return err
		}
	}
	if err := r.validateAgent(); err != nil {
		return err
	}
	return r.Findings.validate(r.URLID)
}

// validateRender checks the rendering part of a result, so a bad value
// never reaches a CHECK constraint (a failed write stops the writer).
func (r Result) validateRender() error {
	switch r.RenderState {
	case "":
		if r.Rendered != nil || r.RenderDiag != nil || len(r.Diffs) > 0 || r.RenderedBody != nil {
			return fmt.Errorf("result %d: rendered data without a render state", r.URLID)
		}
		return nil
	case RenderRendered, RenderFailed:
	default:
		return fmt.Errorf("result %d: render state %q must be rendered or failed", r.URLID, r.RenderState)
	}
	if r.Rendered != nil && r.Rendered.Source != SourceRendered {
		return fmt.Errorf("result %d: rendered page fields need source rendered", r.URLID)
	}
	if d := r.RenderDiag; d != nil {
		switch d.Status {
		case RenderStatusOK, RenderStatusFailed, RenderStatusTimeout:
		default:
			return fmt.Errorf("result %d: render status %q", r.URLID, d.Status)
		}
	}
	for _, d := range r.Diffs {
		if !slices.Contains(DiffFields(), d.Field) {
			return fmt.Errorf("result %d: render diff field %q", r.URLID, d.Field)
		}
	}
	if b := r.RenderedBody; b != nil && b.Kind != BodyRenderedHTML {
		return fmt.Errorf("result %d: rendered body kind %q", r.URLID, b.Kind)
	}
	return nil
}

func (r Result) apply(ctx context.Context, tx *sql.Tx) error {
	if err := r.validate(); err != nil {
		return err
	}
	if err := insertURLs(ctx, tx, r.Discovered); err != nil {
		return err
	}
	f := r.Raw
	if f == nil {
		f = &PageFieldsRow{}
	}
	var h1Count *int
	if r.Raw != nil {
		h1Count = &r.Raw.H1Count
	}
	if _, err := tx.ExecContext(ctx, `UPDATE urls SET state = ?, skip_reason = ?, attempts = ?, not_before = NULL,
		status_code = ?, content_type = ?, content_length = ?, transfer_size = ?, response_ms = ?, fetched_at = ?,
		final_url = ?, redirect_count = ?, robots_allowed = ?, robots_line = ?, indexable = ?, indexability_reason = ?, error = ?,
		title = ?, title_length = ?, meta_description = ?, description_length = ?, h1 = ?, h1_count = ?,
		canonical = ?, canonical_header = ?, meta_robots = ?, x_robots_tag = ?, word_count = ?, content_hash = ?, lang = ?
		WHERE id = ?`,
		string(r.State), r.SkipReason, r.Attempts, r.StatusCode, r.ContentType, r.ContentLength, r.TransferSize, r.ResponseMS, r.FetchedAt,
		r.FinalURL, r.RedirectCount, boolPtr(r.RobotsAllowed), r.RobotsLine, boolPtr(r.Indexable), r.IndexabilityReason, r.Error,
		f.Title, f.TitleLength, f.MetaDescription, f.DescriptionLength, f.H1, h1Count,
		f.Canonical, f.CanonicalHeader, f.MetaRobots, f.XRobotsTag, f.WordCount, f.ContentHash, f.Lang, r.URLID); err != nil {
		return fmt.Errorf("save url %d: %w", r.URLID, err)
	}
	// Remove what an earlier attempt may have written, so saving is
	// idempotent.
	for _, q := range append(clearRawSQL(), clearAgentSQL()...) {
		if _, err := tx.ExecContext(ctx, q, r.URLID); err != nil {
			return fmt.Errorf("clear raw data of %d: %w", r.URLID, err)
		}
	}
	if r.RenderState != "" {
		for _, q := range clearRenderedSQL() {
			if _, err := tx.ExecContext(ctx, q, r.URLID); err != nil {
				return fmt.Errorf("clear rendered data of %d: %w", r.URLID, err)
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE urls SET render_state = ? WHERE id = ?", r.RenderState, r.URLID); err != nil {
			return fmt.Errorf("save render state of %d: %w", r.URLID, err)
		}
	}
	if r.Raw != nil {
		if err := insertPageFields(ctx, tx, r.URLID, r.Raw); err != nil {
			return err
		}
	}
	if r.Rendered != nil {
		if err := insertPageFields(ctx, tx, r.URLID, r.Rendered); err != nil {
			return err
		}
	}
	if err := r.insertRender(ctx, tx); err != nil {
		return err
	}
	if err := r.insertChildren(ctx, tx); err != nil {
		return err
	}
	if err := r.insertAgent(ctx, tx); err != nil {
		return err
	}
	return savePageFindings(ctx, tx, r.URLID, r.Findings)
}

// clearRawSQL deletes a URL's raw observations before they are written
// again. Rendered data (Phase 2) survives a re-fetch.
func clearRawSQL() []string {
	var out []string
	for _, t := range []string{"page_fields", "headings", "images", "hreflang", "structured_data", "redirect_hops"} {
		out = append(out, "DELETE FROM "+t+" WHERE url_id = ? AND "+rawOnly(t))
	}
	return append(out, "DELETE FROM links WHERE source_id = ? AND +source = 'raw'")
}

// clearRenderedSQL deletes a URL's rendered observations before a new
// render result is written.
func clearRenderedSQL() []string {
	var out []string
	for _, t := range []string{"page_fields", "headings", "images", "hreflang", "structured_data"} {
		out = append(out, "DELETE FROM "+t+" WHERE url_id = ? AND +source = 'rendered'")
	}
	return append(out,
		"DELETE FROM links WHERE source_id = ? AND +source = 'rendered'",
		"DELETE FROM render_diag WHERE url_id = ?",
		"DELETE FROM render_diff WHERE url_id = ?",
		"DELETE FROM bodies WHERE url_id = ? AND kind = 'rendered_html'")
}

// insertRender writes the render diagnostics, the field diff and the
// rendered body.
func (r Result) insertRender(ctx context.Context, tx *sql.Tx) error {
	id := r.URLID
	if d := r.RenderDiag; d != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO render_diag(url_id, status, error, final_url, started_at, load_ms, total_ms,
			console_errors, failed_requests, blocked_requests, console, requests, ax_tree, viewport, browser_version, screenshot)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, d.Status, d.Error, d.FinalURL, d.StartedAt, d.LoadMS, d.TotalMS,
			d.ConsoleErrors, d.FailedRequests, d.BlockedRequests, d.Console, d.Requests, d.AXTree, d.Viewport, d.BrowserVersion,
			d.Screenshot); err != nil {
			return fmt.Errorf("insert render diagnostics of %d: %w", id, err)
		}
	}
	for _, d := range r.Diffs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO render_diff(url_id, field, raw, rendered, changed, only_rendered, detail)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, d.Field, d.Raw, d.Rendered, b2i(d.Changed), b2i(d.OnlyRendered), d.Detail); err != nil {
			return fmt.Errorf("insert render diff of %d: %w", id, err)
		}
	}
	if b := r.RenderedBody; b != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bodies(url_id, kind, encoding, size, data) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(url_id, kind) DO UPDATE SET encoding = excluded.encoding, size = excluded.size, data = excluded.data`,
			id, string(b.Kind), b.Encoding, b.Size, b.Data); err != nil {
			return fmt.Errorf("insert rendered body of %d: %w", id, err)
		}
	}
	return nil
}

// rawOnly limits a delete to raw observations where the table has a
// source column.
func rawOnly(table string) string {
	switch table {
	case "page_fields", "headings", "images", "structured_data":
		return "+source = 'raw'"
	case "hreflang":
		return "+source IN ('raw', 'header')"
	}
	return "1"
}

// A unary + on a column keeps SQLite from choosing that column's index.
// Without statistics the planner would otherwise pick the low-selectivity
// index on links.source and scan every raw link for each page.

func insertPageFields(ctx context.Context, tx *sql.Tx, urlID int64, f *PageFieldsRow) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO page_fields(url_id, source, title, title_length, title_count,
		meta_description, description_length, description_count, h1, h1_count, h2_count, canonical, canonical_header,
		canonical_count, meta_robots, x_robots_tag, noindex, nofollow, lang, charset, word_count, content_hash,
		rel_next, rel_prev, meta_refresh, internal_links, external_links, image_count, structured_blocks, simhash, canonicals,
		insecure_subresources, body_canonicals)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		urlID, string(f.Source), f.Title, f.TitleLength, f.TitleCount, f.MetaDescription, f.DescriptionLength, f.DescriptionCount,
		f.H1, f.H1Count, f.H2Count, f.Canonical, f.CanonicalHeader, f.CanonicalCount, f.MetaRobots, f.XRobotsTag,
		b2i(f.Noindex), b2i(f.Nofollow), f.Lang, f.Charset, f.WordCount, f.ContentHash, f.RelNext, f.RelPrev, f.MetaRefresh,
		f.InternalLinks, f.ExternalLinks, f.ImageCount, f.StructuredBlocks, f.SimHash, f.Canonicals, f.InsecureSubresources, f.BodyCanonicals)
	if err != nil {
		return fmt.Errorf("insert page fields of %d: %w", urlID, err)
	}
	return nil
}

func (r Result) insertChildren(ctx context.Context, tx *sql.Tx) error {
	id := r.URLID
	if len(r.Headings) > 0 {
		stmt, err := tx.PrepareContext(ctx, "INSERT INTO headings(url_id, source, level, ordinal, text) VALUES (?, ?, ?, ?, ?)")
		if err != nil {
			return fmt.Errorf("prepare headings: %w", err)
		}
		defer stmt.Close()
		for _, h := range r.Headings {
			if _, err := stmt.ExecContext(ctx, id, string(h.Source), h.Level, h.Ordinal, h.Text); err != nil {
				return fmt.Errorf("insert heading of %d: %w", id, err)
			}
		}
	}
	if len(r.Links) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO links(source_id, target_id, target_url, source, element, anchor, alt, rel, nofollow, position, is_internal, ordinal)
			VALUES (?, CASE WHEN ? IS NULL THEN NULL ELSE (SELECT id FROM urls WHERE url_hash = ?) END, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare links: %w", err)
		}
		defer stmt.Close()
		for _, l := range r.Links {
			if _, err := stmt.ExecContext(ctx, id, l.TargetHash, l.TargetHash, l.TargetURL, string(l.Source), l.Element, l.Anchor, l.Alt, l.Rel,
				b2i(l.Nofollow), l.Position, b2i(l.IsInternal), l.Ordinal); err != nil {
				return fmt.Errorf("insert link of %d: %w", id, err)
			}
		}
	}
	if len(r.Images) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO images(url_id, src_id, src, source, alt, has_alt, alt_length, width, height, in_link, loading, ordinal)
			VALUES (?, CASE WHEN ? IS NULL THEN NULL ELSE (SELECT id FROM urls WHERE url_hash = ?) END, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare images: %w", err)
		}
		defer stmt.Close()
		for _, im := range r.Images {
			if _, err := stmt.ExecContext(ctx, id, im.SrcHash, im.SrcHash, im.Src, string(im.Source), im.Alt, b2i(im.HasAlt), im.AltLength, im.Width, im.Height,
				b2i(im.InLink), im.Loading, im.Ordinal); err != nil {
				return fmt.Errorf("insert image of %d: %w", id, err)
			}
		}
	}
	for _, h := range r.Hreflang {
		if _, err := tx.ExecContext(ctx, `INSERT INTO hreflang(url_id, source, lang, href, target_id, lang_valid, has_return)
			VALUES (?, ?, ?, ?, CASE WHEN ? IS NULL THEN NULL ELSE (SELECT id FROM urls WHERE url_hash = ?) END, ?, ?)`,
			id, string(h.Source), h.Lang, h.Href, h.TargetHash, h.TargetHash, b2i(h.LangValid), boolPtr(h.HasReturn)); err != nil {
			return fmt.Errorf("insert hreflang of %d: %w", id, err)
		}
	}
	for _, d := range r.Structured {
		if _, err := tx.ExecContext(ctx, `INSERT INTO structured_data(url_id, source, format, types, parse_ok, parse_error, raw, ordinal)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, string(d.Source), d.Format, d.Types, b2i(d.ParseOK), d.ParseError, d.Raw, d.Ordinal); err != nil {
			return fmt.Errorf("insert structured data of %d: %w", id, err)
		}
	}
	for _, h := range r.Hops {
		if _, err := tx.ExecContext(ctx, "INSERT INTO redirect_hops(url_id, hop, from_url, to_url, status_code) VALUES (?, ?, ?, ?, ?)",
			id, h.Hop, h.FromURL, h.ToURL, h.StatusCode); err != nil {
			return fmt.Errorf("insert redirect hop of %d: %w", id, err)
		}
	}
	if b := r.Body; b != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bodies(url_id, kind, encoding, size, data) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(url_id, kind) DO UPDATE SET encoding = excluded.encoding, size = excluded.size, data = excluded.data`,
			id, string(b.Kind), b.Encoding, b.Size, b.Data); err != nil {
			return fmt.Errorf("insert body of %d: %w", id, err)
		}
	}
	return nil
}

// SitemapEntryInput is one url entry of a sitemap. Hash is the normalised
// loc's hash, or nil when the loc is not a crawlable URL.
type SitemapEntryInput struct {
	Loc        string
	Hash       *int64
	Lastmod    *string
	Changefreq *string
	Priority   *float64
	// Alternates are the entry's xhtml:link hreflang annotations (D5).
	Alternates []SitemapAlternateInput
}

// SitemapAlternateInput is one hreflang alternate of a sitemap entry.
type SitemapAlternateInput struct {
	Lang string
	Href string
}

// SaveSitemap records one sitemap file and its entries, and marks known
// URLs as listed in a sitemap.
type SaveSitemap struct {
	URL        string
	Kind       string
	ParentURL  *string
	StatusCode *int
	Error      *string
	FetchedAt  *int64
	// Truncated is the limit that cut the file short ("entries" or
	// "bytes"), or "" for a file read whole.
	Truncated string
	Entries   []SitemapEntryInput
}

func (s SaveSitemap) apply(ctx context.Context, tx *sql.Tx) error {
	switch s.Kind {
	case "index", "urlset", "unknown":
	default:
		return fmt.Errorf("sitemap %s: kind %q", s.URL, s.Kind)
	}
	if s.URL == "" {
		return errors.New("sitemap: empty URL")
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO sitemaps(url, kind, parent_id, status_code, error, entries, fetched_at, truncated)
		VALUES (?, ?, (SELECT id FROM sitemaps WHERE url = ?), ?, ?, ?, ?, ?)
		ON CONFLICT(url) DO UPDATE SET kind = excluded.kind, status_code = excluded.status_code, error = excluded.error,
			entries = excluded.entries, fetched_at = excluded.fetched_at, truncated = excluded.truncated
		RETURNING id`, s.URL, s.Kind, s.ParentURL, s.StatusCode, s.Error, len(s.Entries), s.FetchedAt, s.Truncated).Scan(&id)
	if err != nil {
		return fmt.Errorf("save sitemap %s: %w", s.URL, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sitemap_alternates WHERE entry_id IN (SELECT id FROM sitemap_entries WHERE sitemap_id = ?)", id); err != nil {
		return fmt.Errorf("clear sitemap alternates %s: %w", s.URL, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sitemap_entries WHERE sitemap_id = ?", id); err != nil {
		return fmt.Errorf("clear sitemap %s: %w", s.URL, err)
	}
	if len(s.Entries) == 0 {
		return nil
	}
	ins, err := tx.PrepareContext(ctx, `INSERT INTO sitemap_entries(sitemap_id, loc, url_id, lastmod, changefreq, priority)
		VALUES (?, ?, CASE WHEN ? IS NULL THEN NULL ELSE (SELECT id FROM urls WHERE url_hash = ?) END, ?, ?, ?) RETURNING id`)
	if err != nil {
		return fmt.Errorf("prepare sitemap entries: %w", err)
	}
	defer ins.Close()
	mark, err := tx.PrepareContext(ctx, "UPDATE urls SET in_sitemap = 1 WHERE url_hash = ? AND in_sitemap = 0")
	if err != nil {
		return fmt.Errorf("prepare sitemap mark: %w", err)
	}
	defer mark.Close()
	for _, e := range s.Entries {
		var entryID int64
		if err := ins.QueryRowContext(ctx, id, e.Loc, e.Hash, e.Hash, e.Lastmod, e.Changefreq, e.Priority).Scan(&entryID); err != nil {
			return fmt.Errorf("insert sitemap entry %s: %w", e.Loc, err)
		}
		for _, a := range e.Alternates {
			if a.Lang == "" || a.Href == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO sitemap_alternates(entry_id, lang, href) VALUES (?, ?, ?)", entryID, a.Lang, a.Href); err != nil {
				return fmt.Errorf("insert sitemap alternate of %s: %w", e.Loc, err)
			}
		}
		if e.Hash != nil {
			if _, err := mark.ExecContext(ctx, *e.Hash); err != nil {
				return fmt.Errorf("mark sitemap url %s: %w", e.Loc, err)
			}
		}
	}
	return nil
}

// Finalize runs the cross-URL updates of the analysis stage that Phase 1
// needs: sitemap entries linked to URLs found later, in_sitemap flags,
// redirect targets, and inlink and outlink counts from raw links.
type Finalize struct{}

func (Finalize) apply(ctx context.Context, tx *sql.Tx) error {
	steps := []string{
		`UPDATE sitemap_entries SET url_id = (SELECT id FROM urls WHERE urls.url = sitemap_entries.loc) WHERE url_id IS NULL`,
		`UPDATE urls SET in_sitemap = 1 WHERE in_sitemap = 0 AND id IN (SELECT url_id FROM sitemap_entries WHERE url_id IS NOT NULL)`,
		`UPDATE links SET target_id = (SELECT id FROM urls WHERE urls.url = links.target_url) WHERE target_id IS NULL`,
		`UPDATE images SET src_id = (SELECT id FROM urls WHERE urls.url = images.src) WHERE src_id IS NULL`,
		`UPDATE urls SET redirect_target_id = (SELECT t.id FROM urls t WHERE t.url = urls.final_url)
			WHERE redirect_count > 0 AND final_url IS NOT NULL`,
		`UPDATE urls SET
			inlinks = (SELECT COUNT(*) FROM links WHERE links.target_id = urls.id AND +links.source = 'raw'),
			unique_inlinks = (SELECT COUNT(DISTINCT source_id) FROM links WHERE links.target_id = urls.id AND +links.source = 'raw'),
			outlinks = (SELECT COUNT(*) FROM links WHERE links.source_id = urls.id AND +links.source = 'raw')`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("finalize: %s: %w", strings.Fields(q)[1], err)
		}
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func boolPtr(b *bool) any {
	if b == nil {
		return nil
	}
	return b2i(*b)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
