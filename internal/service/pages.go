// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/cnu/sitewise/internal/parse"
	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/store"
	"github.com/cnu/sitewise/internal/urlx"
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
		data := b.Data
		if b.Encoding == "zstd" {
			dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
			if err != nil {
				return PageView{}, fmt.Errorf("page: %w", err)
			}
			data, err = dec.DecodeAll(b.Data, nil)
			dec.Close()
			if err != nil {
				return PageView{}, fmt.Errorf("page: %w", err)
			}
		}
		v.ContentType = "text/html; charset=utf-8"
		if len(data) > maxBytes {
			data, v.Truncated = data[:maxBytes], true
		}
		v.Content = string(data)
	case RepRendered, RepDiff, RepAccessibilityTree:
		v.Unavailable = "rendering was off for this crawl"
	case RepMarkdown:
		v.Unavailable = "Markdown extraction is not available in this version"
	default:
		return PageView{}, fmt.Errorf("%w: representation %q", ErrInvalid, req.Representation)
	}
	return v, nil
}

// record builds the structured page record from the stored raw fields.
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
	f, err := h.st.PageFieldsOf(ctx, row.ID, store.SourceRaw)
	if errors.Is(err, store.ErrNotFound) {
		return rec, nil
	}
	if err != nil {
		return nil, err
	}
	p := &parse.PageData{Source: parse.SourceRaw, URL: row.URL, Lang: deref(f.Lang), Charset: deref(f.Charset),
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
	heads, err := h.st.HeadingsOf(ctx, row.ID, store.SourceRaw)
	if err != nil {
		return nil, err
	}
	for _, hd := range heads {
		p.Headings = append(p.Headings, parse.Heading{Level: hd.Level, Text: hd.Text})
	}
	links, more, err := h.st.LinksOf(ctx, row.ID, false, 0, query.MaxLimit)
	if err != nil {
		return nil, err
	}
	for _, lk := range links {
		p.Links = append(p.Links, parse.Link{URL: lk.TargetURL, Anchor: deref(lk.Anchor), ImageAlt: deref(lk.Alt), Rel: deref(lk.Rel),
			Nofollow: lk.Nofollow, Position: parse.Position(deref(lk.Position)), Element: lk.Element})
	}
	if more {
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("only the first %d links are listed; use the links representation to page through all", query.MaxLimit))
	}
	rec.Warnings = append(rec.Warnings, "images, hreflang and structured data are listed in the images, hreflang and structured_data views")
	rec.Raw = p
	return rec, nil
}
