// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Analysis-pass operations (Phase 2, handoff section 7 "Analysis"). Each
// one deletes what an earlier pass wrote and rebuilds it, because a
// complete crawl can be resumed and analysed again.

// eligiblePage is the condition for pages compared across the site: an
// internal page fetched with a 2xx status that is indexable. Duplicates
// among pages that are canonicalised or noindex are expected.
const eligiblePage = "u.is_internal = 1 AND u.state = 'done' AND u.status_code BETWEEN 200 AND 299 AND u.indexable = 1"

// Duplicate kinds stored in duplicate_groups.kind.
const (
	DupTitle       = "title"
	DupDescription = "description"
	DupH1          = "h1"
	DupContent     = "content"
	DupNearContent = "near_content"
)

// AnalyzeDuplicates builds the exact-duplicate groups (A1): pages sharing
// a non-empty title, meta description, first H1 or content hash. Near
// duplicates are written by SaveNearDuplicates.
type AnalyzeDuplicates struct{}

func (AnalyzeDuplicates) apply(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM duplicate_groups WHERE kind <> 'near_content'"); err != nil {
		return fmt.Errorf("duplicates: clear: %w", err)
	}
	for _, k := range []struct{ kind, col string }{
		{DupTitle, "title"}, {DupDescription, "meta_description"}, {DupH1, "h1"}, {DupContent, "content_hash"},
	} {
		value := "u." + k.col
		if k.kind == DupContent {
			value = "NULL"
		}
		cond := eligiblePage + " AND u." + k.col + " IS NOT NULL AND trim(u." + k.col + ") <> ''"
		if _, err := tx.ExecContext(ctx, `INSERT INTO duplicate_groups(kind, value_hash, value, size)
			SELECT ?, u.`+k.col+`, MIN(`+value+`), COUNT(*) FROM urls u WHERE `+cond+`
			GROUP BY u.`+k.col+` HAVING COUNT(*) > 1`, k.kind); err != nil {
			return fmt.Errorf("duplicates %s: %w", k.kind, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO duplicate_members(group_id, url_id)
			SELECT g.id, u.id FROM urls u JOIN duplicate_groups g ON g.kind = ? AND g.value_hash = u.`+k.col+`
			WHERE `+cond, k.kind); err != nil {
			return fmt.Errorf("duplicate members %s: %w", k.kind, err)
		}
	}
	return nil
}

// SimHashPage is a page's SimHash for near-duplicate detection.
type SimHashPage struct {
	URLID       int64
	SimHash     uint64
	ContentHash string
}

// EachSimHash streams the SimHash of every page eligible for duplicate
// detection that has text.
func (s *Store) EachSimHash(ctx context.Context, fn func(SimHashPage) error) error {
	rows, err := s.rdb.QueryContext(ctx, `SELECT u.id, f.simhash, COALESCE(u.content_hash, '')
		FROM urls u JOIN page_fields f ON f.url_id = u.id AND f.source = 'raw'
		WHERE `+eligiblePage+` AND f.simhash IS NOT NULL AND f.simhash <> 0 AND COALESCE(u.word_count, 0) > 0 ORDER BY u.id`)
	if err != nil {
		return fmt.Errorf("simhashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p SimHashPage
		var sh int64
		if err := rows.Scan(&p.URLID, &sh, &p.ContentHash); err != nil {
			return fmt.Errorf("simhashes: %w", err)
		}
		p.SimHash = uint64(sh) //nolint:gosec // the column stores the bits of a uint64
		if err := fn(p); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("simhashes: %w", err)
	}
	return nil
}

// SaveNearDuplicates replaces the near-duplicate groups (A6). Each group
// lists URL ids; groups of fewer than two are ignored.
type SaveNearDuplicates struct {
	Groups [][]int64
}

func (o SaveNearDuplicates) apply(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM duplicate_groups WHERE kind = 'near_content'"); err != nil {
		return fmt.Errorf("near duplicates: clear: %w", err)
	}
	for _, g := range o.Groups {
		if len(g) < 2 {
			continue
		}
		key := "near:" + strconv.FormatInt(g[0], 10)
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO duplicate_groups(kind, value_hash, value, size) VALUES ('near_content', ?, NULL, ?)
			RETURNING id`, key, len(g)).Scan(&id); err != nil {
			return fmt.Errorf("near duplicates: %w", err)
		}
		for _, u := range g {
			if _, err := tx.ExecContext(ctx, "INSERT INTO duplicate_members(group_id, url_id) VALUES (?, ?)", id, u); err != nil {
				return fmt.Errorf("near duplicates: %w", err)
			}
		}
	}
	return nil
}

// AnalyzeRedirectChains records redirect chains (A2): every URL whose
// redirects took two hops or more, or looped, with the whole path.
type AnalyzeRedirectChains struct{}

func (AnalyzeRedirectChains) apply(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM chains WHERE kind = 'redirect'"); err != nil {
		return fmt.Errorf("redirect chains: clear: %w", err)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO chains(kind, url_id, length, final_url, final_url_id, final_status, is_loop, path)
		SELECT 'redirect', u.id, u.redirect_count, u.final_url, u.redirect_target_id, t.status_code,
			COALESCE(u.error LIKE '%redirect loop%', 0),
			(SELECT json_group_array(x ORDER BY o) FROM (SELECT u.url AS x, 0 AS o UNION ALL
				SELECT h.to_url, h.hop FROM redirect_hops h WHERE h.url_id = u.id))
		FROM urls u LEFT JOIN urls t ON t.id = u.redirect_target_id
		WHERE u.redirect_count >= 2 OR (u.redirect_count >= 1 AND u.error LIKE '%redirect loop%')`)
	if err != nil {
		return fmt.Errorf("redirect chains: %w", err)
	}
	return nil
}

// CanonicalEdge is a page whose canonical names another URL.
type CanonicalEdge struct {
	URLID       int64
	URL         string
	Target      string
	TargetID    *int64
	TargetState *string
	TargetCode  *int
	// TargetIndexable and TargetReason are the target page's own
	// indexability (nil when the target was not crawled).
	TargetIndexable *bool
	TargetReason    *string
	// FromHeader is set when the canonical comes from an HTTP Link
	// header (the page has no HTML canonical).
	FromHeader bool
}

// EachCanonicalEdge streams internal pages whose HTML (or, without one,
// header) canonical names a URL other than the page itself.
func (s *Store) EachCanonicalEdge(ctx context.Context, fn func(CanonicalEdge) error) error {
	rows, err := s.rdb.QueryContext(ctx, `SELECT u.id, u.url, COALESCE(u.canonical, u.canonical_header), t.id, t.state, t.status_code, t.indexable, t.indexability_reason,
		u.canonical IS NULL
		FROM urls u LEFT JOIN urls t ON t.url = COALESCE(u.canonical, u.canonical_header)
		WHERE u.is_internal = 1 AND u.state = 'done' AND COALESCE(u.canonical, u.canonical_header) IS NOT NULL
			AND COALESCE(u.canonical, u.canonical_header) <> u.url ORDER BY u.id`)
	if err != nil {
		return fmt.Errorf("canonical edges: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e CanonicalEdge
		var idx sql.NullInt64
		if err := rows.Scan(&e.URLID, &e.URL, &e.Target, &e.TargetID, &e.TargetState, &e.TargetCode, &idx, &e.TargetReason, &e.FromHeader); err != nil {
			return fmt.Errorf("canonical edges: %w", err)
		}
		e.TargetIndexable = nullBool(idx)
		if err := fn(e); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("canonical edges: %w", err)
	}
	return nil
}

// SaveCanonicalChains replaces the canonical chains (A2).
type SaveCanonicalChains struct {
	Chains []ChainRow
}

func (o SaveCanonicalChains) apply(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM chains WHERE kind = 'canonical'"); err != nil {
		return fmt.Errorf("canonical chains: clear: %w", err)
	}
	for _, c := range o.Chains {
		if c.Path == "" || !json.Valid([]byte(c.Path)) {
			return fmt.Errorf("canonical chain of %d: path is not JSON", c.URLID)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO chains(kind, url_id, length, final_url, final_url_id, final_status, is_loop, path)
			VALUES ('canonical', ?, ?, ?, ?, ?, ?, ?)`, c.URLID, c.Length, c.FinalURL, c.FinalURLID, c.FinalStatus, b2i(c.IsLoop), c.Path); err != nil {
			return fmt.Errorf("canonical chain of %d: %w", c.URLID, err)
		}
	}
	return nil
}

// AnalyzeLinks computes rendered inlinks, the pages linked only after
// JavaScript (G3) and orphans (A3). Orphans are internal pages fetched in
// the crawl that no crawled page links to, raw or rendered, other than
// the start URL, redirect targets and image checks; they are not
// computed in list mode, where pages are chosen rather than found.
type AnalyzeLinks struct {
	Orphans bool
}

func (o AnalyzeLinks) apply(ctx context.Context, tx *sql.Tx) error {
	steps := []string{
		`UPDATE urls SET rendered_inlinks = (SELECT COUNT(DISTINCT l.source_id) FROM links l
			WHERE l.target_id = urls.id AND +l.source = 'rendered' AND l.source_id <> urls.id)
			WHERE rendered_inlinks > 0 OR id IN (SELECT target_id FROM links WHERE source = 'rendered' AND target_id IS NOT NULL)`,
		`UPDATE urls SET linked_only_after_js = (rendered_inlinks > 0 AND NOT EXISTS (SELECT 1 FROM links l
			WHERE l.target_id = urls.id AND +l.source = 'raw' AND l.source_id <> urls.id))
			WHERE rendered_inlinks > 0 OR linked_only_after_js = 1`,
		`UPDATE urls SET orphan = 0 WHERE orphan = 1`,
	}
	if o.Orphans {
		steps = append(steps, `UPDATE urls SET orphan = 1 WHERE is_internal = 1 AND state = 'done'
			AND discovered_via NOT IN ('start', 'redirect', 'image') AND rendered_inlinks = 0
			AND NOT EXISTS (SELECT 1 FROM links l WHERE l.target_id = urls.id AND l.source_id <> urls.id)`)
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("links analysis: %w", err)
		}
	}
	return nil
}

// AnalyzeHreflang stores the sitemap's hreflang annotations of crawled
// entries as hreflang rows of source sitemap (D5), resolves targets and
// computes return links (A5): has_return is 1 when the target page
// annotates the page back by any method (HTML, header, sitemap or
// rendered DOM), 0 when it does not, and NULL when the target was not
// crawled. Sitemap rows start with lang_valid 0; SetSitemapHreflangValid
// marks the valid languages, which are checked in Go.
type AnalyzeHreflang struct{}

func (AnalyzeHreflang) apply(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		"DELETE FROM hreflang WHERE +source = 'sitemap'",
		`INSERT INTO hreflang(url_id, source, lang, href, lang_valid)
			SELECT DISTINCT e.url_id, 'sitemap', trim(a.lang), a.href, 0 FROM sitemap_alternates a
			JOIN sitemap_entries e ON e.id = a.entry_id WHERE e.url_id IS NOT NULL AND trim(a.lang) <> ''`,
		`UPDATE hreflang SET target_id = (SELECT id FROM urls WHERE urls.url = hreflang.href) WHERE target_id IS NULL`,
		`UPDATE hreflang SET has_return = CASE
			WHEN target_id IS NULL OR (SELECT state FROM urls WHERE id = hreflang.target_id) <> 'done' THEN NULL
			WHEN target_id = url_id THEN 1
			ELSE EXISTS (SELECT 1 FROM hreflang r WHERE r.url_id = hreflang.target_id AND r.target_id = hreflang.url_id)
			END`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("hreflang: %w", err)
		}
	}
	return nil
}

// SitemapHreflangLangs returns the distinct language values of the
// sitemap hreflang rows.
func (s *Store) SitemapHreflangLangs(ctx context.Context) ([]string, error) {
	rows, err := s.rdb.QueryContext(ctx, "SELECT DISTINCT lang FROM hreflang WHERE +source = 'sitemap' ORDER BY lang")
	if err != nil {
		return nil, fmt.Errorf("sitemap hreflang: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return nil, fmt.Errorf("sitemap hreflang: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sitemap hreflang: %w", err)
	}
	return out, nil
}

// SetSitemapHreflangValid marks the sitemap hreflang rows whose language
// is in Valid as valid.
type SetSitemapHreflangValid struct {
	Valid []string
}

func (o SetSitemapHreflangValid) apply(ctx context.Context, tx *sql.Tx) error {
	stmt, err := tx.PrepareContext(ctx, "UPDATE hreflang SET lang_valid = 1 WHERE +source = 'sitemap' AND lang = ?")
	if err != nil {
		return fmt.Errorf("sitemap hreflang: %w", err)
	}
	defer stmt.Close()
	for _, l := range o.Valid {
		if _, err := stmt.ExecContext(ctx, l); err != nil {
			return fmt.Errorf("sitemap hreflang: %w", err)
		}
	}
	return nil
}

// AnalysisSummary counts what the analysis found and stores the counts
// as JSON under the crawl_meta key MetaAnalysis.
type AnalysisSummary struct {
	// Spider says the crawl followed links, so "crawled but not in a
	// sitemap" and orphans are meaningful.
	Spider bool
}

// MetaAnalysis is the crawl_meta key of the analysis summary.
const MetaAnalysis = "analysis"

// Summary is the analysis summary.
type Summary struct {
	DuplicateGroups     map[string]int64 `json:"duplicate_groups"`
	RedirectChains      int64            `json:"redirect_chains"`
	RedirectLoops       int64            `json:"redirect_loops"`
	CanonicalChains     int64            `json:"canonical_chains"`
	CanonicalLoops      int64            `json:"canonical_loops"`
	Orphans             int64            `json:"orphans"`
	SitemapNotCrawled   int64            `json:"sitemap_urls_not_crawled"`
	CrawledNotInSitemap int64            `json:"indexable_urls_not_in_sitemap"`
	HreflangNoReturn    int64            `json:"hreflang_without_return"`
	LinkedOnlyAfterJS   int64            `json:"urls_linked_only_after_js"`
	ChangedByJS         map[string]int64 `json:"fields_changed_by_js"`
	OnlyAfterJS         map[string]int64 `json:"fields_only_after_js"`
	RenderFailed        int64            `json:"render_failed"`
}

func (o AnalysisSummary) apply(ctx context.Context, tx *sql.Tx) error {
	sum := Summary{DuplicateGroups: map[string]int64{}, ChangedByJS: map[string]int64{}, OnlyAfterJS: map[string]int64{}}
	one := func(dst *int64, q string) error {
		if err := tx.QueryRowContext(ctx, q).Scan(dst); err != nil {
			return fmt.Errorf("analysis summary: %w", err)
		}
		return nil
	}
	groups := func(dst map[string]int64, q string) error {
		rows, err := tx.QueryContext(ctx, q)
		if err != nil {
			return fmt.Errorf("analysis summary: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var n int64
			if err := rows.Scan(&k, &n); err != nil {
				return fmt.Errorf("analysis summary: %w", err)
			}
			dst[k] = n
		}
		return rows.Err()
	}
	errs := []error{
		groups(sum.DuplicateGroups, "SELECT kind, COUNT(*) FROM duplicate_groups GROUP BY kind"),
		groups(sum.ChangedByJS, "SELECT field, COUNT(*) FROM render_diff WHERE changed = 1 GROUP BY field"),
		groups(sum.OnlyAfterJS, "SELECT field, COUNT(*) FROM render_diff WHERE only_rendered = 1 GROUP BY field"),
		one(&sum.RedirectChains, "SELECT COUNT(*) FROM chains WHERE kind = 'redirect'"),
		one(&sum.RedirectLoops, "SELECT COUNT(*) FROM chains WHERE kind = 'redirect' AND is_loop = 1"),
		one(&sum.CanonicalChains, "SELECT COUNT(*) FROM chains WHERE kind = 'canonical'"),
		one(&sum.CanonicalLoops, "SELECT COUNT(*) FROM chains WHERE kind = 'canonical' AND is_loop = 1"),
		one(&sum.Orphans, "SELECT COUNT(*) FROM urls WHERE orphan = 1"),
		one(&sum.SitemapNotCrawled, `SELECT COUNT(DISTINCT e.loc) FROM sitemap_entries e LEFT JOIN urls u ON u.id = e.url_id
			WHERE u.id IS NULL OR u.state <> 'done'`),
		one(&sum.HreflangNoReturn, "SELECT COUNT(*) FROM hreflang WHERE has_return = 0"),
		one(&sum.LinkedOnlyAfterJS, "SELECT COUNT(*) FROM urls WHERE linked_only_after_js = 1"),
		one(&sum.RenderFailed, "SELECT COUNT(*) FROM urls WHERE render_state = 'failed'"),
	}
	if o.Spider {
		errs = append(errs, one(&sum.CrawledNotInSitemap, "SELECT COUNT(*) FROM urls u WHERE "+eligiblePage+" AND u.in_sitemap = 0"))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	b, err := json.Marshal(sum)
	if err != nil {
		return fmt.Errorf("analysis summary: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO crawl_meta(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, MetaAnalysis, string(b)); err != nil {
		return fmt.Errorf("analysis summary: %w", err)
	}
	return nil
}

// ReadSummary returns the stored analysis summary, or ErrNotFound.
func (s *Store) ReadSummary(ctx context.Context) (Summary, error) {
	var raw string
	err := s.rdb.QueryRowContext(ctx, "SELECT value FROM crawl_meta WHERE key = ?", MetaAnalysis).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, fmt.Errorf("analysis summary: %w", ErrNotFound)
	}
	if err != nil {
		return Summary{}, fmt.Errorf("analysis summary: %w", err)
	}
	var sum Summary
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&sum); err != nil {
		return Summary{}, fmt.Errorf("analysis summary: %w", err)
	}
	return sum, nil
}
