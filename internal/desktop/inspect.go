// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// detailFields are the URL-list fields the inspector's Details and
// Headers tabs show.
func detailFields() []string {
	return []string{"url", "final_url", "is_internal", "state", "skip_reason", "discovered_via", "status_code", "content_type",
		"content_length", "response_ms", "fetched_at", "redirect_count", "redirect_target_status", "redirect_target_title",
		"robots_allowed", "error", "depth", "indexable",
		"indexability_reason", "title", "title_length", "meta_description", "description_length", "h1", "h1_count",
		"canonical", "canonical_header", "meta_robots", "x_robots_tag", "word_count", "lang", "in_sitemap", "inlinks",
		"unique_inlinks", "outlinks", "render_state", "rendered_title", "rendered_h1", "rendered_canonical",
		"rendered_meta_robots", "rendered_word_count", "linked_only_after_js", "orphan"}
}

// URLFinding is one deterministic finding that names a URL.
type URLFinding struct {
	FindingID int64            `json:"finding_id"`
	RuleID    string           `json:"rule_id"`
	Title     string           `json:"title"`
	Severity  service.Severity `json:"severity"`
	Category  service.Category `json:"category"`
}

// PageDetails is what the inspector shows for one URL.
type PageDetails struct {
	URL string `json:"url"`
	// Values holds the URL-list fields as display text (see GridRow).
	Values map[string]*string `json:"values"`
	// Redirects is the redirect chain, Provenance the main fields with
	// where each comes from (raw HTML or rendered DOM).
	Redirects  []service.RedirectHop `json:"redirects,omitempty"`
	Provenance []service.RecordField `json:"provenance,omitempty"`
	Warnings   []string              `json:"warnings,omitempty"`
	Findings   []URLFinding          `json:"findings,omitempty"`
	// FindingsMore is set when the URL has more findings than listed.
	FindingsMore bool `json:"findings_more,omitempty"`
}

// MaxURLFindings caps the findings listed for one URL.
const MaxURLFindings = 50

// Details returns the inspector's facts about one URL.
func (d *DataAPI) Details(ctx context.Context, id service.CrawlID, url string) (PageDetails, error) {
	q := query.Request{View: query.ViewURLs, Fields: detailFields(), Limit: 1,
		Filter: query.Filter{Conds: []query.Cond{cond("url", query.OpEq, url)}}}
	res, err := d.app.svc.Rows(ctx, id, q)
	if err != nil {
		return PageDetails{}, fmt.Errorf("details: %w", err)
	}
	if len(res.Rows) == 0 {
		return PageDetails{}, fmt.Errorf("details: URL %s: %w", url, service.ErrNotFound)
	}
	out := PageDetails{URL: url, Values: map[string]*string{}}
	for i, c := range res.Columns {
		out.Values[c.Name] = cellText(res.Rows[0][i], c.Type)
	}
	pv, err := d.app.svc.Page(ctx, id, service.PageRequest{URL: url, Representation: service.RepMetadata})
	switch {
	case err == nil && pv.Record != nil:
		out.Redirects = pv.Record.Redirects
		out.Provenance = pv.Record.Fields
		out.Warnings = pv.Record.Warnings
	case err != nil && !errors.Is(err, service.ErrNotFound) && !errors.Is(err, service.ErrInvalid):
		return PageDetails{}, fmt.Errorf("details: %w", err)
	}
	fs, err := d.app.svc.Findings(ctx, id, service.FindingFilter{URL: url, Limit: MaxURLFindings})
	if err != nil {
		return PageDetails{}, fmt.Errorf("details: findings: %w", err)
	}
	for _, f := range fs.Items {
		out.Findings = append(out.Findings, URLFinding{FindingID: f.FindingID, RuleID: f.ID, Title: f.Title, Severity: f.Severity, Category: f.Category})
	}
	out.FindingsMore = fs.HasMore
	return out, nil
}

// Links returns a window of a page's outgoing or incoming links.
func (d *DataAPI) Links(ctx context.Context, id service.CrawlID, url string, dir service.LinkDirection, offset, limit int) (query.Window[service.Link], error) {
	w, err := d.app.svc.Links(ctx, id, service.LinksRequest{URL: url, Direction: dir, Offset: offset, Limit: limit})
	if err != nil {
		return query.Window[service.Link]{}, fmt.Errorf("links: %w", err)
	}
	return w, nil
}

// SourceView is one slice of a page's stored document. Content is data:
// the interface shows it as text and never renders it.
type SourceView struct {
	URL            string                 `json:"url"`
	Representation service.Representation `json:"representation"`
	Content        string                 `json:"content"`
	Offset         int                    `json:"offset"`
	TotalBytes     int                    `json:"total_bytes"`
	Truncated      bool                   `json:"truncated"`
	// NextOffset is where the next slice starts (Offset plus the bytes
	// of Content as stored, which may differ from its length once
	// encoded for the interface).
	NextOffset  int    `json:"next_offset"`
	Unavailable string `json:"unavailable,omitempty"`
}

// SourceBytes is how much of a document one Source call returns.
const SourceBytes = 128 << 10

// Source returns a slice of the raw HTML, the rendered HTML, the
// Markdown or the accessibility tree of a page, from offset.
func (d *DataAPI) Source(ctx context.Context, id service.CrawlID, url string, rep service.Representation, offset int) (SourceView, error) {
	switch rep {
	case service.RepRaw, service.RepRendered, service.RepMarkdown, service.RepAccessibilityTree:
	default:
		return SourceView{}, fmt.Errorf("source: representation %q: %w", rep, service.ErrInvalid)
	}
	pv, err := d.app.svc.Page(ctx, id, service.PageRequest{URL: url, Representation: rep, MaxBytes: SourceBytes, Offset: offset})
	if err != nil {
		return SourceView{}, fmt.Errorf("source: %w", err)
	}
	return SourceView{URL: url, Representation: rep, Content: pv.Content, Offset: pv.Offset, TotalBytes: pv.TotalBytes,
		Truncated: pv.Truncated, NextOffset: pv.Offset + len(pv.Content), Unavailable: pv.Unavailable}, nil
}
