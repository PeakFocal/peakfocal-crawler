// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// AgentPageRow holds the agent-native facts of one page (handoff section
// 9, schema 4): token estimates, where the main content starts in the raw
// HTML, the usage-preference response headers and the results of the
// accessibility-tree checks. Token counts are estimates (see
// internal/markdown.EstimateTokens).
type AgentPageRow struct {
	URLID              int64
	TokensRawHTML      *int64
	TokensRawText      *int64
	TokensRenderedText *int64
	TokensMarkdown     *int64
	// MainStartBytes is the byte offset in the raw HTML where the main
	// content's text begins; MainStartTokens estimates the tokens before
	// it and MainStartRatio is the offset over the HTML size.
	MainStartBytes  *int64
	MainStartTokens *int64
	MainStartRatio  *float64
	// ContentUsage and ContentSignal are the response headers as sent;
	// Vary is the HTML response's Vary header; LinkMarkdown is a Link
	// header target with rel=alternate and type text/markdown.
	ContentUsage  *string
	ContentSignal *string
	Vary          *string
	LinkMarkdown  *string
	// AXChecked is set when an accessibility tree was checked (rendering
	// on and the browser returned a tree); the counts and the JSON list
	// of issues are then set.
	AXChecked    bool
	AXUnnamed    *int
	AXUnlabelled *int
	AXClick      *int
	AXIssues     *string
}

// MarkdownProbeRow is the Markdown negotiation probe of one page (G4) and
// the parity of the served Markdown with the page's main content (G5).
type MarkdownProbeRow struct {
	URLID int64
	// StatusCode, ContentType and IsMarkdown describe the answer to the
	// request with Accept: text/markdown; VaryAccept reports that the
	// answer lists Accept in Vary; TokenHeader is a token-count header
	// as "name: value".
	StatusCode  *int
	ContentType *string
	IsMarkdown  bool
	VaryAccept  bool
	TokenHeader *string
	// The declared alternate (link element or Link header) and the .md
	// twin, with what each answered.
	AlternateURL    *string
	AlternateStatus *int
	AlternateType   *string
	TwinURL         *string
	TwinStatus      *int
	TwinType        *string
	// ServedFrom says which response the stored served Markdown came from
	// (negotiated, alternate or twin); ServedBytes is its size.
	ServedFrom  *string
	ServedBytes *int64
	// ParityCoverage is the share of the main content's word 3-grams the
	// served Markdown contains (0 to 1); ParityMissing is a JSON array of
	// main-content headings the served Markdown lacks; ParityNote says
	// why parity was not compared.
	ParityCoverage *float64
	ParityMissing  *string
	ParityNote     *string
	Error          *string
}

// Served Markdown sources.
const (
	ServedNegotiated = "negotiated"
	ServedAlternate  = "alternate"
	ServedTwin       = "twin"
)

// RobotsFileRow is the robots.txt of one crawled origin as fetched.
type RobotsFileRow struct {
	ID           int64
	Origin       string
	URL          string
	StatusCode   *int
	Availability string
	Body         *string
	Error        *string
	FetchedAt    int64
}

// LLMsTxtRow is the /llms.txt of one crawled origin as fetched, with the
// links it lists.
type LLMsTxtRow struct {
	ID          int64
	Origin      string
	URL         string
	StatusCode  *int
	ContentType *string
	Body        *string
	Error       *string
	FetchedAt   int64
	Links       []LLMsLinkRow
}

// LLMsLinkRow is one link of an llms.txt file list. URL is absolute;
// URLHash, when set, is the hash of its normalised form, used to find the
// crawled URL.
type LLMsLinkRow struct {
	Ordinal  int
	Section  *string
	Title    *string
	URL      string
	URLHash  *int64
	Optional bool
}

// SaveRobotsFile records a robots.txt file (replacing an earlier fetch of
// the same origin).
type SaveRobotsFile struct{ Row RobotsFileRow }

func (o SaveRobotsFile) apply(ctx context.Context, tx *sql.Tx) error {
	r := o.Row
	switch r.Availability {
	case "available", "unavailable", "unreachable":
	default:
		return fmt.Errorf("robots file %s: availability %q", r.Origin, r.Availability)
	}
	if r.Origin == "" || r.URL == "" {
		return errors.New("robots file: origin and url are required")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO robots_files(origin, url, status_code, availability, body, error, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(origin) DO UPDATE SET url = excluded.url, status_code = excluded.status_code,
		availability = excluded.availability, body = excluded.body, error = excluded.error, fetched_at = excluded.fetched_at`,
		r.Origin, r.URL, r.StatusCode, r.Availability, r.Body, r.Error, r.FetchedAt); err != nil {
		return fmt.Errorf("save robots file %s: %w", r.Origin, err)
	}
	return nil
}

// SaveLLMsTxt records an llms.txt file and its links (replacing an
// earlier fetch of the same origin).
type SaveLLMsTxt struct{ Row LLMsTxtRow }

func (o SaveLLMsTxt) apply(ctx context.Context, tx *sql.Tx) error {
	r := o.Row
	if r.Origin == "" || r.URL == "" {
		return errors.New("llms.txt: origin and url are required")
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO llms_txt(origin, url, status_code, content_type, body, error, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(origin) DO UPDATE SET url = excluded.url, status_code = excluded.status_code,
		content_type = excluded.content_type, body = excluded.body, error = excluded.error, fetched_at = excluded.fetched_at
		RETURNING id`, r.Origin, r.URL, r.StatusCode, r.ContentType, r.Body, r.Error, r.FetchedAt).Scan(&id); err != nil {
		return fmt.Errorf("save llms.txt %s: %w", r.Origin, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM llms_links WHERE llms_id = ?", id); err != nil {
		return fmt.Errorf("save llms.txt links %s: %w", r.Origin, err)
	}
	for _, l := range r.Links {
		if l.URL == "" {
			return fmt.Errorf("llms.txt %s: link %d has no URL", r.Origin, l.Ordinal)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO llms_links(llms_id, ordinal, section, title, url, url_hash, optional)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, l.Ordinal, l.Section, l.Title, l.URL, l.URLHash, b2i(l.Optional)); err != nil {
			return fmt.Errorf("save llms.txt link %s: %w", l.URL, err)
		}
	}
	return nil
}

// clearAgentSQL deletes a URL's agent-native rows before a result is
// written again.
func clearAgentSQL() []string {
	return []string{
		"DELETE FROM agent_pages WHERE url_id = ?",
		"DELETE FROM extractions WHERE url_id = ?",
		"DELETE FROM markdown_probes WHERE url_id = ?",
		"DELETE FROM bodies WHERE url_id = ? AND kind IN ('markdown', 'served_markdown')",
	}
}

func (r Result) validateAgent() error {
	if b := r.Markdown; b != nil && b.Kind != BodyMarkdown {
		return fmt.Errorf("result %d: markdown body kind %q", r.URLID, b.Kind)
	}
	if b := r.ServedMarkdown; b != nil && b.Kind != BodyServedMarkdown {
		return fmt.Errorf("result %d: served markdown body kind %q", r.URLID, b.Kind)
	}
	for _, b := range []*BodyRow{r.Markdown, r.ServedMarkdown} {
		if b != nil && b.Encoding != "zstd" && b.Encoding != "identity" {
			return fmt.Errorf("result %d: bad body encoding %q", r.URLID, b.Encoding)
		}
	}
	if e := r.Extraction; e != nil && (e.Method == "" || e.Version == "") {
		return fmt.Errorf("result %d: extraction needs a method and a version", r.URLID)
	}
	if p := r.Probe; p != nil && p.ServedFrom != nil {
		switch *p.ServedFrom {
		case ServedNegotiated, ServedAlternate, ServedTwin:
		default:
			return fmt.Errorf("result %d: served markdown source %q", r.URLID, *p.ServedFrom)
		}
	}
	return nil
}

// insertAgent writes the agent-native rows of a result.
func (r Result) insertAgent(ctx context.Context, tx *sql.Tx) error {
	id := r.URLID
	if a := r.Agent; a != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_pages(url_id, tokens_raw_html, tokens_raw_text, tokens_rendered_text,
			tokens_markdown, main_start_bytes, main_start_tokens, main_start_ratio, content_usage, content_signal, vary, link_markdown,
			ax_checked, ax_unnamed, ax_unlabelled, ax_click, ax_issues) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, a.TokensRawHTML, a.TokensRawText, a.TokensRenderedText, a.TokensMarkdown, a.MainStartBytes, a.MainStartTokens,
			a.MainStartRatio, a.ContentUsage, a.ContentSignal, a.Vary, a.LinkMarkdown, b2i(a.AXChecked), a.AXUnnamed, a.AXUnlabelled,
			a.AXClick, a.AXIssues); err != nil {
			return fmt.Errorf("insert agent facts of %d: %w", id, err)
		}
	}
	if e := r.Extraction; e != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO extractions(url_id, method, version, low_confidence, warnings, source, words)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, e.Method, e.Version, b2i(e.LowConfidence), e.Warnings, e.Source, e.Words); err != nil {
			return fmt.Errorf("insert extraction of %d: %w", id, err)
		}
	}
	if p := r.Probe; p != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO markdown_probes(url_id, status_code, content_type, is_markdown, vary_accept,
			token_header, alternate_url, alternate_status, alternate_type, twin_url, twin_status, twin_type, served_from, served_bytes,
			parity_coverage, parity_missing, parity_note, error) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, p.StatusCode, p.ContentType, b2i(p.IsMarkdown), b2i(p.VaryAccept), p.TokenHeader, p.AlternateURL, p.AlternateStatus,
			p.AlternateType, p.TwinURL, p.TwinStatus, p.TwinType, p.ServedFrom, p.ServedBytes, p.ParityCoverage, p.ParityMissing,
			p.ParityNote, p.Error); err != nil {
			return fmt.Errorf("insert markdown probe of %d: %w", id, err)
		}
	}
	for _, b := range []*BodyRow{r.Markdown, r.ServedMarkdown} {
		if b == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bodies(url_id, kind, encoding, size, data) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(url_id, kind) DO UPDATE SET encoding = excluded.encoding, size = excluded.size, data = excluded.data`,
			id, string(b.Kind), b.Encoding, b.Size, b.Data); err != nil {
			return fmt.Errorf("insert %s body of %d: %w", b.Kind, id, err)
		}
	}
	return nil
}

const agentPageColumns = `url_id, tokens_raw_html, tokens_raw_text, tokens_rendered_text, tokens_markdown, main_start_bytes,
	main_start_tokens, main_start_ratio, content_usage, content_signal, vary, link_markdown, ax_checked, ax_unnamed, ax_unlabelled,
	ax_click, ax_issues`

// AgentPageOf returns a page's agent-native facts, or ErrNotFound.
func (s *Store) AgentPageOf(ctx context.Context, urlID int64) (*AgentPageRow, error) {
	a := &AgentPageRow{}
	var ax int
	err := s.rdb.QueryRowContext(ctx, "SELECT "+agentPageColumns+" FROM agent_pages WHERE url_id = ?", urlID).Scan(&a.URLID,
		&a.TokensRawHTML, &a.TokensRawText, &a.TokensRenderedText, &a.TokensMarkdown, &a.MainStartBytes, &a.MainStartTokens,
		&a.MainStartRatio, &a.ContentUsage, &a.ContentSignal, &a.Vary, &a.LinkMarkdown, &ax, &a.AXUnnamed, &a.AXUnlabelled, &a.AXClick,
		&a.AXIssues)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("agent facts %d: %w", urlID, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("agent facts %d: %w", urlID, err)
	}
	a.AXChecked = ax != 0
	return a, nil
}

// ExtractionOf returns how a page's Markdown was extracted, or
// ErrNotFound.
func (s *Store) ExtractionOf(ctx context.Context, urlID int64) (*ExtractionRow, error) {
	e := &ExtractionRow{}
	var low int
	err := s.rdb.QueryRowContext(ctx, `SELECT url_id, method, version, low_confidence, warnings, source, words
		FROM extractions WHERE url_id = ?`, urlID).Scan(&e.URLID, &e.Method, &e.Version, &low, &e.Warnings, &e.Source, &e.Words)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("extraction %d: %w", urlID, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("extraction %d: %w", urlID, err)
	}
	e.LowConfidence = low != 0
	return e, nil
}

const probeColumns = `url_id, status_code, content_type, is_markdown, vary_accept, token_header, alternate_url, alternate_status,
	alternate_type, twin_url, twin_status, twin_type, served_from, served_bytes, parity_coverage, parity_missing, parity_note, error`

// MarkdownProbeOf returns a page's Markdown probe, or ErrNotFound.
func (s *Store) MarkdownProbeOf(ctx context.Context, urlID int64) (*MarkdownProbeRow, error) {
	p := &MarkdownProbeRow{}
	var md, vary int
	err := s.rdb.QueryRowContext(ctx, "SELECT "+probeColumns+" FROM markdown_probes WHERE url_id = ?", urlID).Scan(&p.URLID,
		&p.StatusCode, &p.ContentType, &md, &vary, &p.TokenHeader, &p.AlternateURL, &p.AlternateStatus, &p.AlternateType, &p.TwinURL,
		&p.TwinStatus, &p.TwinType, &p.ServedFrom, &p.ServedBytes, &p.ParityCoverage, &p.ParityMissing, &p.ParityNote, &p.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("markdown probe %d: %w", urlID, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("markdown probe %d: %w", urlID, err)
	}
	p.IsMarkdown, p.VaryAccept = md != 0, vary != 0
	return p, nil
}

// optional turns ErrNotFound into a nil row.
func optional[T any](v *T, err error) (*T, error) {
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return v, err
}

// RobotsFiles returns every stored robots.txt file, ordered by origin.
func (s *Store) RobotsFiles(ctx context.Context) ([]RobotsFileRow, error) {
	var out []RobotsFileRow
	err := s.eachRow(ctx, "robots files", `SELECT id, origin, url, status_code, availability, body, error, fetched_at
		FROM robots_files ORDER BY origin`, nil, func(r *sql.Rows) error {
		var f RobotsFileRow
		if err := r.Scan(&f.ID, &f.Origin, &f.URL, &f.StatusCode, &f.Availability, &f.Body, &f.Error, &f.FetchedAt); err != nil {
			return fmt.Errorf("robots files: %w", err)
		}
		out = append(out, f)
		return nil
	})
	return out, err
}

// LLMsTxtFiles returns every stored llms.txt file with its links, ordered
// by origin.
func (s *Store) LLMsTxtFiles(ctx context.Context) ([]LLMsTxtRow, error) {
	var out []LLMsTxtRow
	err := s.eachRow(ctx, "llms.txt files", `SELECT id, origin, url, status_code, content_type, body, error, fetched_at
		FROM llms_txt ORDER BY origin`, nil, func(r *sql.Rows) error {
		var f LLMsTxtRow
		if err := r.Scan(&f.ID, &f.Origin, &f.URL, &f.StatusCode, &f.ContentType, &f.Body, &f.Error, &f.FetchedAt); err != nil {
			return fmt.Errorf("llms.txt files: %w", err)
		}
		out = append(out, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		err := s.eachRow(ctx, "llms.txt links", `SELECT ordinal, section, title, url, url_hash, optional FROM llms_links
			WHERE llms_id = ? ORDER BY ordinal`, []any{out[i].ID}, func(r *sql.Rows) error {
			var l LLMsLinkRow
			var opt int
			if err := r.Scan(&l.Ordinal, &l.Section, &l.Title, &l.URL, &l.URLHash, &opt); err != nil {
				return fmt.Errorf("llms.txt links: %w", err)
			}
			l.Optional = opt != 0
			out[i].Links = append(out[i].Links, l)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LLMsLinkFact is one llms.txt link with what the crawl found at its URL.
// URLID is nil when the URL was never crawled.
type LLMsLinkFact struct {
	LLMsURL            string
	Ordinal            int
	Section            *string
	Title              *string
	URL                string
	Optional           bool
	URLID              *int64
	IsInternal         bool
	State              *string
	SkipReason         *string
	Status             *int
	Indexable          *bool
	IndexabilityReason *string
	Error              *string
	FinalURL           *string
}

// EachLLMsLink streams the links of every stored llms.txt file, joined to
// the crawled URL they name, in file and link order.
func (s *Store) EachLLMsLink(ctx context.Context, fn func(LLMsLinkFact) error) error {
	return s.eachRow(ctx, "llms.txt link facts", `SELECT t.url, l.ordinal, l.section, l.title, l.url, l.optional,
		u.id, u.is_internal, u.state, u.skip_reason, u.status_code, u.indexable, u.indexability_reason, u.error, u.final_url
		FROM llms_links l JOIN llms_txt t ON t.id = l.llms_id LEFT JOIN urls u ON u.url_hash = l.url_hash
		ORDER BY t.origin, l.ordinal`, nil, func(r *sql.Rows) error {
		var f LLMsLinkFact
		var opt int
		var internal, indexable sql.NullInt64
		if err := r.Scan(&f.LLMsURL, &f.Ordinal, &f.Section, &f.Title, &f.URL, &opt, &f.URLID, &internal, &f.State, &f.SkipReason,
			&f.Status, &indexable, &f.IndexabilityReason, &f.Error, &f.FinalURL); err != nil {
			return fmt.Errorf("llms.txt link facts: %w", err)
		}
		f.Optional, f.IsInternal, f.Indexable = opt != 0, internal.Valid && internal.Int64 != 0, nullBool(indexable)
		return fn(f)
	})
}

// RootPage returns the crawled URL a site-level finding about an origin
// names: the origin's root URL when it was crawled, else its shallowest
// fetched internal page. ok is false when the crawl has neither.
func (s *Store) RootPage(ctx context.Context, origin, host string) (id int64, address string, ok bool, err error) {
	row, err := s.URLByAddress(ctx, origin+"/")
	if err == nil && row.IsInternal {
		return row.ID, row.URL, true, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return 0, "", false, err
	}
	err = s.rdb.QueryRowContext(ctx, `SELECT id, url FROM urls WHERE host = ? AND is_internal = 1 AND state = 'done'
		AND discovered_via != 'image' ORDER BY depth, id LIMIT 1`, host).Scan(&id, &address)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, fmt.Errorf("root page of %s: %w", origin, err)
	}
	return id, address, true, nil
}

// MarkdownPage is one page's extracted Markdown for the corpus export.
type MarkdownPage struct {
	URLID      int64
	URL        string
	Title      *string
	FetchedAt  *int64
	Extraction ExtractionRow
	Body       BodyRow
}

// EachMarkdownPage streams every page with stored Markdown, ordered by
// URL, so a corpus written from it is deterministic.
func (s *Store) EachMarkdownPage(ctx context.Context, fn func(MarkdownPage) error) error {
	last := ""
	for {
		var batch []MarkdownPage
		err := s.eachRow(ctx, "markdown pages", `SELECT u.id, u.url, u.title, u.fetched_at, e.method, e.version, e.low_confidence,
			e.warnings, e.source, e.words, b.encoding, b.size, b.data
			FROM bodies b JOIN urls u ON u.id = b.url_id JOIN extractions e ON e.url_id = b.url_id
			WHERE b.kind = 'markdown' AND u.url > ? ORDER BY u.url LIMIT 200`, []any{last}, func(r *sql.Rows) error {
			var p MarkdownPage
			var low int
			if err := r.Scan(&p.URLID, &p.URL, &p.Title, &p.FetchedAt, &p.Extraction.Method, &p.Extraction.Version, &low,
				&p.Extraction.Warnings, &p.Extraction.Source, &p.Extraction.Words, &p.Body.Encoding, &p.Body.Size, &p.Body.Data); err != nil {
				return fmt.Errorf("markdown pages: %w", err)
			}
			p.Extraction.URLID, p.Extraction.LowConfidence = p.URLID, low != 0
			p.Body.URLID, p.Body.Kind = p.URLID, BodyMarkdown
			batch = append(batch, p)
			return nil
		})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, p := range batch {
			if err := fn(p); err != nil {
				return err
			}
		}
		last = batch[len(batch)-1].URL
	}
}

// EachInternalPage streams the internal pages the crawl fetched (state
// done, not image checks), in id order.
func (s *Store) EachInternalPage(ctx context.Context, fn func(URLRow) error) error {
	var last int64
	for {
		var batch []URLRow
		err := s.eachRow(ctx, "internal pages", "SELECT "+urlColumns+` FROM urls
			WHERE id > ? AND state = 'done' AND is_internal = 1 AND discovered_via != 'image' ORDER BY id LIMIT 500`, []any{last},
			func(r *sql.Rows) error {
				u, err := scanURL(r)
				if err != nil {
					return fmt.Errorf("internal pages: %w", err)
				}
				batch = append(batch, u)
				return nil
			})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, u := range batch {
			if err := fn(u); err != nil {
				return err
			}
		}
		last = batch[len(batch)-1].ID
	}
}

// storedAgent adds the agent-native rows to a result rebuilt for a re-run.
func (s *Store) storedAgent(ctx context.Context, res *Result) error {
	var err error
	if res.Agent, err = optional(s.AgentPageOf(ctx, res.URLID)); err != nil {
		return err
	}
	if res.Extraction, err = optional(s.ExtractionOf(ctx, res.URLID)); err != nil {
		return err
	}
	res.Probe, err = optional(s.MarkdownProbeOf(ctx, res.URLID))
	return err
}

// ImagesOf returns up to limit images of a page (raw first, then
// rendered, in document order) and whether there are more.
func (s *Store) ImagesOf(ctx context.Context, urlID int64, limit int) ([]ImageRow, bool, error) {
	var out []ImageRow
	err := s.eachRow(ctx, "images of page", `SELECT id, url_id, src_id, src, source, alt, has_alt, alt_length, width, height,
		in_link, loading, ordinal FROM images WHERE url_id = ? ORDER BY source = 'rendered', ordinal LIMIT ?`, []any{urlID, limit + 1},
		func(r *sql.Rows) error {
			var im ImageRow
			var src string
			var has, inLink int
			if err := r.Scan(&im.ID, &im.URLID, &im.SrcID, &im.Src, &src, &im.Alt, &has, &im.AltLength, &im.Width, &im.Height,
				&inLink, &im.Loading, &im.Ordinal); err != nil {
				return fmt.Errorf("images of page: %w", err)
			}
			im.Source, im.HasAlt, im.InLink = Source(src), has != 0, inLink != 0
			out = append(out, im)
			return nil
		})
	if err != nil {
		return nil, false, err
	}
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, false, nil
}

// StructuredDataOf returns up to limit structured data blocks of a page
// (raw first, then rendered) and whether there are more.
func (s *Store) StructuredDataOf(ctx context.Context, urlID int64, limit int) ([]StructuredDataRow, bool, error) {
	var out []StructuredDataRow
	err := s.eachRow(ctx, "structured data of page", `SELECT id, url_id, source, format, types, parse_ok, parse_error, raw, ordinal
		FROM structured_data WHERE url_id = ? ORDER BY source = 'rendered', ordinal LIMIT ?`, []any{urlID, limit + 1},
		func(r *sql.Rows) error {
			var d StructuredDataRow
			var src string
			var ok int
			if err := r.Scan(&d.ID, &d.URLID, &src, &d.Format, &d.Types, &ok, &d.ParseError, &d.Raw, &d.Ordinal); err != nil {
				return fmt.Errorf("structured data of page: %w", err)
			}
			d.Source, d.ParseOK = Source(src), ok != 0
			out = append(out, d)
			return nil
		})
	if err != nil {
		return nil, false, err
	}
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, false, nil
}
