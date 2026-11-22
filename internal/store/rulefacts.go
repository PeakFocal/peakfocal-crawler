// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Reads for the rules (Phase 2). Site rules see the crawl through these
// streams; each yields facts, and the rules decide what is a finding.
// Pages means internal URLs that are not image checks.

// eachRow runs q and calls scan for every row.
func (s *Store) eachRow(ctx context.Context, what, q string, args []any, scan func(*sql.Rows) error) error {
	rows, err := s.rdb.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// LinkToError is a link from a page to a URL that answered 400 or more or
// could not be fetched.
type LinkToError struct {
	SourceID       int64
	SourceURL      string
	TargetURL      string
	TargetInternal bool
	Source         Source
	TargetState    URLState
	TargetStatus   *int
	TargetError    *string
}

// EachLinkToError streams links from pages to URLs that answered 400 or
// more or failed, ordered by source page, raw links before rendered ones.
func (s *Store) EachLinkToError(ctx context.Context, fn func(LinkToError) error) error {
	return s.eachRow(ctx, "links to errors", `SELECT s.id, s.url, l.target_url, t.is_internal, l.source, t.state, t.status_code, t.error
		FROM links l JOIN urls t ON t.id = l.target_id JOIN urls s ON s.id = l.source_id
		WHERE (t.state = 'failed' OR (t.state = 'done' AND t.status_code >= 400))
			AND s.is_internal = 1 AND s.discovered_via <> 'image'
		ORDER BY s.id, l.source, l.ordinal`, nil, func(r *sql.Rows) error {
		var f LinkToError
		var internal int
		var state, src string
		if err := r.Scan(&f.SourceID, &f.SourceURL, &f.TargetURL, &internal, &src, &state, &f.TargetStatus, &f.TargetError); err != nil {
			return fmt.Errorf("links to errors: %w", err)
		}
		f.TargetInternal, f.Source, f.TargetState = internal != 0, Source(src), URLState(state)
		return fn(f)
	})
}

// ChainFact is a stored redirect or canonical chain of a page.
type ChainFact struct {
	URLID       int64
	URL         string
	Length      int
	FinalURL    *string
	FinalStatus *int
	IsLoop      bool
	Path        string // JSON array
}

// EachChain streams the chains of one kind ("redirect" or "canonical")
// starting at internal URLs.
func (s *Store) EachChain(ctx context.Context, kind string, fn func(ChainFact) error) error {
	return s.eachRow(ctx, "chains", `SELECT u.id, u.url, c.length, c.final_url, c.final_status, c.is_loop, c.path
		FROM chains c JOIN urls u ON u.id = c.url_id WHERE c.kind = ? AND u.is_internal = 1 ORDER BY u.id`,
		[]any{kind}, func(r *sql.Rows) error {
			var f ChainFact
			var loop int
			if err := r.Scan(&f.URLID, &f.URL, &f.Length, &f.FinalURL, &f.FinalStatus, &loop, &f.Path); err != nil {
				return fmt.Errorf("chains: %w", err)
			}
			f.IsLoop = loop != 0
			return fn(f)
		})
}

// RedirectFact is an internal URL that redirects, with where it ended.
type RedirectFact struct {
	URLID      int64
	URL        string
	Status     int
	Hops       int
	FinalURL   *string
	Error      *string
	FinalState *URLState
	// FinalStatus is the status of the final URL's own row, when the
	// crawl fetched it.
	FinalStatus *int
}

// EachRedirect streams internal URLs that redirected or answered a 3xx
// status without a usable redirect.
func (s *Store) EachRedirect(ctx context.Context, fn func(RedirectFact) error) error {
	return s.eachRow(ctx, "redirects", `SELECT u.id, u.url, u.status_code, u.redirect_count, u.final_url, u.error, t.state, t.status_code
		FROM urls u LEFT JOIN urls t ON t.id = u.redirect_target_id
		WHERE u.is_internal = 1 AND u.discovered_via <> 'image' AND u.state = 'done'
			AND (u.redirect_count >= 1 OR u.status_code BETWEEN 300 AND 399) ORDER BY u.id`, nil,
		func(r *sql.Rows) error {
			var f RedirectFact
			var state *string
			var status *int
			if err := r.Scan(&f.URLID, &f.URL, &status, &f.Hops, &f.FinalURL, &f.Error, &state, &f.FinalStatus); err != nil {
				return fmt.Errorf("redirects: %w", err)
			}
			if status != nil {
				f.Status = *status
			}
			if state != nil {
				st := URLState(*state)
				f.FinalState = &st
			}
			return fn(f)
		})
}

// DuplicateMember is one page of a duplicate group.
type DuplicateMember struct {
	GroupID int64
	Value   *string
	Size    int
	URLID   int64
	URL     string
}

// EachDuplicateMember streams the members of the duplicate groups of one
// kind (title, description, h1, content, near_content), group by group.
func (s *Store) EachDuplicateMember(ctx context.Context, kind string, fn func(DuplicateMember) error) error {
	return s.eachRow(ctx, "duplicates", `SELECT g.id, g.value, g.size, u.id, u.url FROM duplicate_groups g
		JOIN duplicate_members m ON m.group_id = g.id JOIN urls u ON u.id = m.url_id
		WHERE g.kind = ? ORDER BY g.id, u.url`, []any{kind}, func(r *sql.Rows) error {
		var f DuplicateMember
		if err := r.Scan(&f.GroupID, &f.Value, &f.Size, &f.URLID, &f.URL); err != nil {
			return fmt.Errorf("duplicates: %w", err)
		}
		return fn(f)
	})
}

// HreflangFact is one hreflang annotation of a page.
type HreflangFact struct {
	URLID     int64
	URL       string
	Source    Source
	Lang      string
	Href      string
	TargetID  *int64
	LangValid bool
	HasReturn *bool
}

// EachHreflang streams the hreflang annotations of pages, page by page.
func (s *Store) EachHreflang(ctx context.Context, fn func(HreflangFact) error) error {
	return s.eachRow(ctx, "hreflang", `SELECT u.id, u.url, h.source, h.lang, h.href, h.target_id, h.lang_valid, h.has_return
		FROM hreflang h JOIN urls u ON u.id = h.url_id
		WHERE u.is_internal = 1 AND u.discovered_via <> 'image' ORDER BY u.id, h.id`, nil, func(r *sql.Rows) error {
		var f HreflangFact
		var src string
		var valid int
		var ret sql.NullInt64
		if err := r.Scan(&f.URLID, &f.URL, &src, &f.Lang, &f.Href, &f.TargetID, &valid, &ret); err != nil {
			return fmt.Errorf("hreflang: %w", err)
		}
		f.Source, f.LangValid, f.HasReturn = Source(src), valid != 0, nullBool(ret)
		return fn(f)
	})
}

// PageFact is the crawl outcome of one page.
type PageFact struct {
	URLID              int64
	URL                string
	State              URLState
	Status             *int
	Indexable          *bool
	IndexabilityReason *string
	Error              *string
	InSitemap          bool
	Orphan             bool
}

const pageFactColumns = `u.id, u.url, u.state, u.status_code, u.indexable, u.indexability_reason, u.error, u.in_sitemap, u.orphan`

func scanPageFact(r *sql.Rows) (PageFact, error) {
	var f PageFact
	var state string
	var idx sql.NullInt64
	var inSitemap, orphan int
	if err := r.Scan(&f.URLID, &f.URL, &state, &f.Status, &idx, &f.IndexabilityReason, &f.Error, &inSitemap, &orphan); err != nil {
		return PageFact{}, err
	}
	f.State, f.Indexable, f.InSitemap, f.Orphan = URLState(state), nullBool(idx), inSitemap != 0, orphan != 0
	return f, nil
}

// EachPage streams pages the crawl fetched or tried to fetch (done or
// failed).
func (s *Store) EachPage(ctx context.Context, fn func(PageFact) error) error {
	return s.eachRow(ctx, "pages", "SELECT "+pageFactColumns+` FROM urls u
		WHERE u.is_internal = 1 AND u.discovered_via <> 'image' AND u.state IN ('done', 'failed') ORDER BY u.id`, nil,
		func(r *sql.Rows) error {
			f, err := scanPageFact(r)
			if err != nil {
				return fmt.Errorf("pages: %w", err)
			}
			return fn(f)
		})
}

// EachSitemapPage streams the crawled internal URLs that a sitemap lists,
// once each.
func (s *Store) EachSitemapPage(ctx context.Context, fn func(PageFact) error) error {
	return s.eachRow(ctx, "sitemap pages", "SELECT "+pageFactColumns+` FROM urls u
		WHERE u.is_internal = 1 AND u.discovered_via <> 'image' AND u.state IN ('done', 'failed')
			AND EXISTS (SELECT 1 FROM sitemap_entries e WHERE e.url_id = u.id) ORDER BY u.id`, nil,
		func(r *sql.Rows) error {
			f, err := scanPageFact(r)
			if err != nil {
				return fmt.Errorf("sitemap pages: %w", err)
			}
			return fn(f)
		})
}

// SitemapURLCount counts the url entries of every sitemap read.
func (s *Store) SitemapURLCount(ctx context.Context) (int64, error) {
	var n int64
	if err := s.rdb.QueryRowContext(ctx, "SELECT count(*) FROM sitemap_entries").Scan(&n); err != nil {
		return 0, fmt.Errorf("sitemap entries: %w", err)
	}
	return n, nil
}

// ImageFact is an image of a page whose file the crawl checked (D6).
type ImageFact struct {
	PageID    int64
	PageURL   string
	Src       string
	Source    Source
	SrcState  URLState
	SrcStatus *int
	// SrcBytes is the file size from Content-Length, when sent.
	SrcBytes *int64
	SrcError *string
}

// EachCheckedImage streams the images of pages whose file was checked,
// page by page, raw images before rendered ones.
func (s *Store) EachCheckedImage(ctx context.Context, fn func(ImageFact) error) error {
	return s.eachRow(ctx, "images", `SELECT p.id, p.url, i.src, i.source, s.state, s.status_code, s.content_length, s.error
		FROM images i JOIN urls p ON p.id = i.url_id JOIN urls s ON s.id = i.src_id
		WHERE p.is_internal = 1 AND p.discovered_via <> 'image' AND s.state IN ('done', 'failed')
		ORDER BY p.id, i.source, i.ordinal`, nil, func(r *sql.Rows) error {
		var f ImageFact
		var src, state string
		if err := r.Scan(&f.PageID, &f.PageURL, &f.Src, &src, &state, &f.SrcStatus, &f.SrcBytes, &f.SrcError); err != nil {
			return fmt.Errorf("images: %w", err)
		}
		f.Source, f.SrcState = Source(src), URLState(state)
		return fn(f)
	})
}

// StoredPage is a URL's stored outcome rebuilt as a Result, for running
// the page rules again on a crawl file. Links, hreflang, hops, bodies and
// discovered URLs are left out (the page rules do not read them), and the
// render diagnostics carry no accessibility tree or screenshot.
type StoredPage struct {
	URL           string
	IsInternal    bool
	DiscoveredVia string
	Result        Result
}

// EachStoredPage streams every URL with an outcome (done, failed or
// skipped) as a StoredPage, in id order.
func (s *Store) EachStoredPage(ctx context.Context, fn func(StoredPage) error) error {
	var last int64
	for {
		var batch []URLRow
		err := s.eachRow(ctx, "stored pages", "SELECT "+urlColumns+` FROM urls
			WHERE id > ? AND state IN ('done', 'failed', 'skipped') ORDER BY id LIMIT 500`, []any{last}, func(r *sql.Rows) error {
			u, err := scanURL(r)
			if err != nil {
				return fmt.Errorf("stored pages: %w", err)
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
			p, err := s.storedPage(ctx, u)
			if err != nil {
				return err
			}
			if err := fn(p); err != nil {
				return err
			}
		}
		last = batch[len(batch)-1].ID
	}
}

func (s *Store) storedPage(ctx context.Context, u URLRow) (StoredPage, error) {
	res := Result{URLID: u.ID, State: u.State, SkipReason: u.SkipReason, Attempts: u.Attempts, StatusCode: u.StatusCode,
		ContentType: u.ContentType, ContentLength: u.ContentLength, TransferSize: u.TransferSize, ResponseMS: u.ResponseMS,
		FetchedAt: u.FetchedAt, FinalURL: u.FinalURL, RedirectCount: u.RedirectCount, RobotsAllowed: u.RobotsAllowed,
		RobotsLine: u.RobotsLine, Indexable: u.Indexable, IndexabilityReason: u.IndexabilityReason, Error: u.Error}
	p := StoredPage{URL: u.URL, IsInternal: u.IsInternal, DiscoveredVia: u.DiscoveredVia}
	var err error
	if res.Raw, err = s.optionalFields(ctx, u.ID, SourceRaw); err != nil {
		return p, err
	}
	if u.RenderState != RenderNone {
		res.RenderState = u.RenderState
		if res.Rendered, err = s.optionalFields(ctx, u.ID, SourceRendered); err != nil {
			return p, err
		}
	}
	for _, src := range []Source{SourceRaw, SourceRendered} {
		hs, err := s.HeadingsOf(ctx, u.ID, src)
		if err != nil {
			return p, err
		}
		res.Headings = append(res.Headings, hs...)
	}
	if err := s.eachRow(ctx, "stored images", `SELECT src, source, alt, has_alt, ordinal FROM images WHERE url_id = ? ORDER BY ordinal`,
		[]any{u.ID}, func(r *sql.Rows) error {
			var im ImageInput
			var src string
			var has int
			if err := r.Scan(&im.Src, &src, &im.Alt, &has, &im.Ordinal); err != nil {
				return fmt.Errorf("stored images: %w", err)
			}
			im.URLID, im.Source, im.HasAlt = u.ID, Source(src), has != 0
			res.Images = append(res.Images, im)
			return nil
		}); err != nil {
		return p, err
	}
	if err := s.eachRow(ctx, "stored structured data", `SELECT source, format, types, parse_ok, parse_error, ordinal
		FROM structured_data WHERE url_id = ? ORDER BY ordinal`, []any{u.ID}, func(r *sql.Rows) error {
		var d StructuredDataRow
		var src string
		var ok int
		if err := r.Scan(&src, &d.Format, &d.Types, &ok, &d.ParseError, &d.Ordinal); err != nil {
			return fmt.Errorf("stored structured data: %w", err)
		}
		d.URLID, d.Source, d.ParseOK = u.ID, Source(src), ok != 0
		res.Structured = append(res.Structured, d)
		return nil
	}); err != nil {
		return p, err
	}
	if res.RenderState != "" {
		if err := s.eachRow(ctx, "stored render diagnostics", `SELECT status, error, final_url, console_errors, failed_requests,
			blocked_requests, console, requests FROM render_diag WHERE url_id = ?`, []any{u.ID}, func(r *sql.Rows) error {
			d := &RenderDiagRow{URLID: u.ID}
			if err := r.Scan(&d.Status, &d.Error, &d.FinalURL, &d.ConsoleErrors, &d.FailedRequests, &d.BlockedRequests,
				&d.Console, &d.Requests); err != nil {
				return fmt.Errorf("stored render diagnostics: %w", err)
			}
			res.RenderDiag = d
			return nil
		}); err != nil {
			return p, err
		}
		if res.Diffs, err = s.RenderDiffOf(ctx, u.ID); err != nil {
			return p, err
		}
	}
	if err := s.storedAgent(ctx, &res); err != nil {
		return p, err
	}
	p.Result = res
	return p, nil
}

func (s *Store) optionalFields(ctx context.Context, urlID int64, src Source) (*PageFieldsRow, error) {
	f, err := s.PageFieldsOf(ctx, urlID, src)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return f, nil
}
