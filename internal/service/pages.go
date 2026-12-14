// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// lookup finds a URL's row; the URL is normalised first so callers may
// pass it as written.
func (l *Local) lookup(ctx context.Context, h *handle, raw string) (store.URLRow, error) {
	norm, err := urlx.Normalize(raw, nil, urlx.Options{StripParams: h.cfg.Filters.StripParams})
	if err != nil {
		return store.URLRow{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	row, err := h.st.URLByAddress(ctx, norm)
	if errors.Is(err, store.ErrNotFound) {
		return store.URLRow{}, fmt.Errorf("url %s: %w", norm, ErrNotFound)
	}
	return row, err
}

// Links implements Queries.
func (l *Local) Links(ctx context.Context, id CrawlID, req LinksRequest) (query.Window[Link], error) {
	h, err := l.get(id)
	if err != nil {
		return query.Window[Link]{}, err
	}
	offset, limit, err := query.Page(req.Offset, req.Limit)
	if err != nil {
		return query.Window[Link]{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var incoming bool
	switch req.Direction {
	case LinksOut, "":
	case LinksIn:
		incoming = true
	default:
		return query.Window[Link]{}, fmt.Errorf("%w: direction %q", ErrInvalid, req.Direction)
	}
	row, err := l.lookup(ctx, h, req.URL)
	if err != nil {
		return query.Window[Link]{}, err
	}
	views, more, err := h.st.LinksOf(ctx, row.ID, incoming, offset, limit)
	if err != nil {
		return query.Window[Link]{}, err
	}
	w := query.Window[Link]{Items: make([]Link, 0, len(views)), Offset: offset, Limit: limit, Total: -1, HasMore: more}
	for _, v := range views {
		w.Items = append(w.Items, Link{SourceURL: v.SourceURL, TargetURL: v.TargetURL, TargetStatus: v.TargetStatus,
			Anchor: deref(v.Anchor), Rel: deref(v.Rel), Nofollow: v.Nofollow, Position: deref(v.Position),
			IsInternal: v.IsInternal, Source: string(v.Source)})
	}
	return w, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Page implements Queries. Phase 1 serves the metadata record, the links
// and the stored raw HTML; the other representations report why they are
// unavailable.
func (l *Local) Page(ctx context.Context, id CrawlID, req PageRequest) (PageView, error) {
	h, err := l.get(id)
	if err != nil {
		return PageView{}, err
	}
	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultPageBytes
	}
	if req.Offset < 0 {
		return PageView{}, fmt.Errorf("%w: offset %d is negative", ErrInvalid, req.Offset)
	}
	row, err := l.lookup(ctx, h, req.URL)
	if err != nil {
		return PageView{}, err
	}
	v := PageView{URL: row.URL, Representation: req.Representation}
	switch req.Representation {
	case RepMetadata, "":
		v.Representation = RepMetadata
		rec, err := l.record(ctx, h, row)
		if err != nil {
			return PageView{}, err
		}
		fitRecord(rec, maxBytes)
		v.Record = rec
	case RepLinks:
		w, err := l.Links(ctx, id, LinksRequest{URL: row.URL, Direction: LinksOut, Limit: query.MaxLimit})
		if err != nil {
			return PageView{}, err
		}
		v.Links = &w
	case RepRaw:
		b, err := h.st.BodyOf(ctx, row.ID, store.BodyRawHTML)
		if errors.Is(err, store.ErrNotFound) {
			v.Unavailable = "raw HTML was not stored for this crawl (enable store.raw_html)"
			return v, nil
		}
		if err != nil {
			return PageView{}, err
		}
		data, err := decodeBody(b.Encoding, b.Data)
		if err != nil {
			return PageView{}, err
		}
		v.ContentType = "text/html; charset=utf-8"
		v.setContent(data, req.Offset, maxBytes)
	case RepRendered:
		if row.RenderState == store.RenderNone {
			v.Unavailable = notRendered(h)
			return v, nil
		}
		b, err := h.st.BodyOf(ctx, row.ID, store.BodyRenderedHTML)
		if errors.Is(err, store.ErrNotFound) {
			v.Unavailable = "the rendered HTML was not stored for this crawl (enable store.rendered_html); the rendered fields are in the metadata and diff representations"
			if row.RenderState == store.RenderFailed {
				v.Unavailable = "rendering failed for this page; see the render view for the reason"
			}
			return v, nil
		}
		if err != nil {
			return PageView{}, err
		}
		data, err := decodeBody(b.Encoding, b.Data)
		if err != nil {
			return PageView{}, err
		}
		v.ContentType = "text/html; charset=utf-8"
		v.setContent(data, req.Offset, maxBytes)
	case RepDiff:
		if row.RenderState == store.RenderNone {
			v.Unavailable = notRendered(h)
			return v, nil
		}
		diffs, err := h.st.RenderDiffOf(ctx, row.ID)
		if err != nil {
			return PageView{}, err
		}
		if len(diffs) == 0 {
			v.Unavailable = "rendering failed for this page; see the render view for the reason"
			return v, nil
		}
		v.Diff = make([]FieldDiff, 0, len(diffs))
		for _, d := range diffs {
			v.Diff = append(v.Diff, FieldDiff{Field: d.Field, Raw: deref(d.Raw), Rendered: deref(d.Rendered), Changed: d.Changed,
				OnlyRendered: d.OnlyRendered, Detail: deref(d.Detail)})
		}
	case RepAccessibilityTree:
		if row.RenderState == store.RenderNone {
			v.Unavailable = notRendered(h)
			return v, nil
		}
		d, err := h.st.RenderDiagOf(ctx, row.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return PageView{}, err
		}
		if d == nil || len(d.AXTree) == 0 {
			v.Unavailable = "no accessibility tree was captured for this page (rendering failed or the browser did not report one)"
			return v, nil
		}
		data, err := decodeBody("zstd", d.AXTree)
		if err != nil {
			return PageView{}, err
		}
		v.ContentType = "application/json"
		v.setContent(data, req.Offset, maxBytes)
	case RepMarkdown:
		if err := l.markdownView(ctx, h, row, &v, req.Offset, maxBytes); err != nil {
			return PageView{}, err
		}
	default:
		return PageView{}, fmt.Errorf("%w: representation %q", ErrInvalid, req.Representation)
	}
	return v, nil
}

// notRendered explains why a page has no rendered representation.
func notRendered(h *handle) string {
	h.mu.Lock()
	mode := h.cfg.Render.Mode
	h.mu.Unlock()
	switch mode {
	case config.RenderAll:
		return "this page was not rendered (only HTML pages answering 2xx are)"
	case config.RenderAuto:
		return "this page was not rendered: render mode auto renders only pages that look built by JavaScript"
	}
	return "rendering was off for this crawl"
}

// decodeBody returns a stored body's bytes.
func decodeBody(encoding string, data []byte) ([]byte, error) {
	if encoding != "zstd" {
		return data, nil
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, fmt.Errorf("page: %w", err)
	}
	defer dec.Close()
	out, err := dec.DecodeAll(data, nil)
	if err != nil {
		return nil, fmt.Errorf("page: %w", err)
	}
	return out, nil
}

// setContent serves data from offset (moved back to a UTF-8 character
// start), at most maxBytes of it.
func (v *PageView) setContent(data []byte, offset, maxBytes int) {
	offset = min(offset, len(data))
	for offset > 0 && offset < len(data) && !utf8.RuneStart(data[offset]) {
		offset--
	}
	v.Offset, v.TotalBytes = offset, len(data)
	v.Content, v.Truncated = capText(data[offset:], maxBytes)
}

// capText returns at most maxBytes of data as text, cut on a UTF-8
// boundary, and whether it was cut.
func capText(data []byte, maxBytes int) (string, bool) {
	if len(data) <= maxBytes {
		return string(data), false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(data[cut]) {
		cut--
	}
	return string(data[:cut]), true
}

// record builds the structured page record from the stored raw and
// rendered fields.
func (l *Local) record(ctx context.Context, h *handle, row store.URLRow) (*PageRecord, error) {
	rec := &PageRecord{CrawlID: h.id, RequestedURL: row.URL, FinalURL: row.URL, Indexable: row.Indexable,
		Indexability: deref(row.IndexabilityReason)}
	if row.FinalURL != nil {
		rec.FinalURL = *row.FinalURL
	}
	if row.StatusCode != nil {
		rec.StatusCode = *row.StatusCode
	}
	rec.ContentType = deref(row.ContentType)
	if row.FetchedAt != nil {
		rec.FetchedAt = time.UnixMilli(*row.FetchedAt).UTC()
	}
	hops, err := h.st.RedirectHopsOf(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	rec.Redirects = []RedirectHop{}
	for _, hp := range hops {
		rec.Redirects = append(rec.Redirects, RedirectHop{From: hp.FromURL, To: hp.ToURL, Status: hp.StatusCode})
	}
	if row.Error != nil {
		rec.Warnings = append(rec.Warnings, *row.Error)
	}
	raw, more, err := l.pageData(ctx, h, row, store.SourceRaw)
	if err != nil || raw == nil {
		return rec, err
	}
	rec.Raw = raw
	if more {
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("only the first %d links are listed; use the links representation to page through all", query.MaxLimit))
	}
	rendered, _, err := l.pageData(ctx, h, row, store.SourceRendered)
	if err != nil {
		return nil, err
	}
	rec.Rendered = rendered
	if row.RenderState == store.RenderFailed {
		rec.Warnings = append(rec.Warnings, "rendering failed for this page; see the render view for the reason")
	}
	if err := l.enrichRecord(ctx, h, row, rec); err != nil {
		return nil, err
	}
	rec.Warnings = append(rec.Warnings, "hreflang annotations are listed in the hreflang view")
	return rec, nil
}

// pageData rebuilds the PageData of one source from stored fields, or nil
// when the page has none from that source; more reports that links were
// cut at query.MaxLimit.
func (l *Local) pageData(ctx context.Context, h *handle, row store.URLRow, src store.Source) (*parse.PageData, bool, error) {
	f, err := h.st.PageFieldsOf(ctx, row.ID, src)
	if errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	p := &parse.PageData{Source: parse.Source(src), URL: row.URL, Lang: deref(f.Lang), Charset: deref(f.Charset),
		Title: deref(f.Title), MetaDescription: deref(f.MetaDescription), MetaRefresh: deref(f.MetaRefresh),
		Pagination: parse.Pagination{Next: deref(f.RelNext), Prev: deref(f.RelPrev)}, ContentHash: deref(f.ContentHash)}
	if f.Title != nil {
		p.Titles = []string{*f.Title}
	}
	if f.MetaDescription != nil {
		p.Descriptions = []string{*f.MetaDescription}
	}
	if f.WordCount != nil {
		p.WordCount = *f.WordCount
	}
	if f.Canonical != nil {
		p.Canonicals = []string{*f.Canonical}
	}
	if f.CanonicalHeader != nil {
		p.HeaderCanonicals = []string{*f.CanonicalHeader}
	}
	if f.XRobotsTag != nil {
		p.XRobotsTags = strings.Split(*f.XRobotsTag, " | ")
	}
	if f.MetaRobots != nil {
		for _, m := range strings.Split(*f.MetaRobots, " | ") {
			name, content := "robots", m
			if n, c, ok := strings.Cut(m, ": "); ok && !strings.Contains(n, ",") {
				name, content = n, c
			}
			p.Robots = append(p.Robots, parse.RobotsMeta{Name: name, Content: content})
		}
	}
	if f.SimHash != nil {
		p.SimHash = uint64(*f.SimHash) //nolint:gosec // the column stores the bits of a uint64
	}
	heads, err := h.st.HeadingsOf(ctx, row.ID, src)
	if err != nil {
		return nil, false, err
	}
	for _, hd := range heads {
		p.Headings = append(p.Headings, parse.Heading{Level: hd.Level, Text: hd.Text})
	}
	links, more, err := h.st.LinksOfSource(ctx, row.ID, src, 0, query.MaxLimit)
	if err != nil {
		return nil, false, err
	}
	for _, lk := range links {
		p.Links = append(p.Links, parse.Link{URL: lk.TargetURL, Anchor: deref(lk.Anchor), ImageAlt: deref(lk.Alt), Rel: deref(lk.Rel),
			Nofollow: lk.Nofollow, Position: parse.Position(deref(lk.Position)), Element: lk.Element})
	}
	return p, more, nil
}
