// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// ConsoleEntry is one console message or uncaught exception of a
// rendered page.
type ConsoleEntry = render.ConsoleEntry

// RequestEntry is one subresource request of a rendered page that failed,
// was blocked or was skipped.
type RequestEntry = render.RequestEntry

// RenderInfo is what rendering one page recorded: timing, console
// messages, failed and blocked requests, the browser and viewport, and
// the screenshot when one was kept (handoff section 8).
type RenderInfo struct {
	URL      string `json:"url"`
	Rendered bool   `json:"rendered"`
	// Status is ok, failed or timeout; Error says why a render failed.
	Status          string         `json:"status,omitempty"`
	Error           string         `json:"error,omitempty"`
	FinalURL        string         `json:"final_url,omitempty"`
	LoadMs          *int64         `json:"load_ms,omitempty"`
	TotalMs         *int64         `json:"total_ms,omitempty"`
	ConsoleErrors   int            `json:"console_errors"`
	FailedRequests  int            `json:"failed_requests"`
	BlockedRequests int            `json:"blocked_requests"`
	Console         []ConsoleEntry `json:"console,omitempty"`
	Requests        []RequestEntry `json:"requests,omitempty"`
	Viewport        string         `json:"viewport,omitempty"`
	BrowserVersion  string         `json:"browser_version,omitempty"`
	// Screenshot is the PNG of the viewport, when screenshots were on.
	Screenshot []byte `json:"screenshot,omitempty"`
	// Unavailable explains why there is nothing, for example rendering
	// was off.
	Unavailable string `json:"unavailable,omitempty"`
}

// RenderInfo implements Queries.
func (l *Local) RenderInfo(ctx context.Context, id CrawlID, url string) (RenderInfo, error) {
	h, err := l.get(id)
	if err != nil {
		return RenderInfo{}, err
	}
	row, err := l.lookup(ctx, h, url)
	if err != nil {
		return RenderInfo{}, err
	}
	out := RenderInfo{URL: row.URL}
	d, err := h.st.RenderDiagOf(ctx, row.ID)
	if errors.Is(err, store.ErrNotFound) {
		out.Unavailable = notRendered(h)
		return out, nil
	}
	if err != nil {
		return RenderInfo{}, err
	}
	out.Rendered = d.Status == render.StatusOK
	out.Status, out.LoadMs, out.TotalMs = d.Status, d.LoadMS, d.TotalMS
	out.ConsoleErrors, out.FailedRequests, out.BlockedRequests = d.ConsoleErrors, d.FailedRequests, d.BlockedRequests
	out.Error, out.FinalURL, out.Viewport, out.BrowserVersion = deref(d.Error), deref(d.FinalURL), deref(d.Viewport), deref(d.BrowserVersion)
	if d.Console != nil && *d.Console != "" {
		if err := json.Unmarshal([]byte(*d.Console), &out.Console); err != nil {
			return RenderInfo{}, fmt.Errorf("render info: console: %w", err)
		}
	}
	if d.Requests != nil && *d.Requests != "" {
		if err := json.Unmarshal([]byte(*d.Requests), &out.Requests); err != nil {
			return RenderInfo{}, fmt.Errorf("render info: requests: %w", err)
		}
	}
	out.Screenshot = d.Screenshot
	return out, nil
}

// StructureRequest asks for one level of the site-structure tree.
type StructureRequest struct {
	// Prefix is the node to list the children of: empty for the crawled
	// origins, else an origin or folder ending with "/".
	Prefix string `json:"prefix,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// FolderNode is one node of the site-structure tree: the internal URLs
// under a path. Leaf marks the URLs directly in the parent.
type FolderNode struct {
	Path         string `json:"path"`
	Leaf         bool   `json:"leaf,omitempty"`
	URLs         int64  `json:"urls"`
	HTML         int64  `json:"html"`
	Errors       int64  `json:"errors"`
	NotIndexable int64  `json:"not_indexable"`
	MinDepth     int64  `json:"min_depth"`
	MaxDepth     int64  `json:"max_depth"`
}

// Structure implements Queries.
func (l *Local) Structure(ctx context.Context, id CrawlID, req StructureRequest) (query.Window[FolderNode], error) {
	h, err := l.get(id)
	if err != nil {
		return query.Window[FolderNode]{}, err
	}
	offset, limit, err := query.Page(req.Offset, req.Limit)
	if err != nil {
		return query.Window[FolderNode]{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if req.Prefix != "" && (!strings.Contains(req.Prefix, "://") || !strings.HasSuffix(req.Prefix, "/")) {
		return query.Window[FolderNode]{}, fmt.Errorf("%w: prefix %q must be an origin or folder ending with /", ErrInvalid, req.Prefix)
	}
	fs, total, err := h.st.Folders(ctx, req.Prefix, offset, limit)
	if err != nil {
		return query.Window[FolderNode]{}, wrapQuery(err)
	}
	w := query.Window[FolderNode]{Items: make([]FolderNode, 0, len(fs)), Offset: offset, Limit: limit, Total: total}
	for _, f := range fs {
		w.Items = append(w.Items, FolderNode{Path: f.Path, Leaf: f.Leaf, URLs: f.URLs, HTML: f.HTML, Errors: f.Errors,
			NotIndexable: f.NotIndexable, MinDepth: f.MinDepth, MaxDepth: f.MaxDepth})
	}
	w.HasMore = total >= 0 && int64(offset+len(fs)) < total
	return w, nil
}
