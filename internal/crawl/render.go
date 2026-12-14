// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fetch"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// renderJob is a fetched HTML page waiting for the browser. Its result is
// written once rendering ends, so raw and rendered observations of a page
// are committed together.
type renderJob struct {
	res   *store.Result
	page  *parse.PageData
	resp  *fetch.Response
	u     *url.URL
	disc  *discovery
	heads []string
}

// NewRendererFunc starts a renderer; tests replace it with a fake that
// needs no browser.
type NewRendererFunc func(ctx context.Context, opts render.Options) (render.Renderer, error)

func defaultNewRenderer(ctx context.Context, opts render.Options) (render.Renderer, error) {
	return render.Start(ctx, opts)
}

// startRenderer resolves the browser and starts the render pool for one
// run. The browser lives as long as ctx or until stopRenderer.
func (e *Engine) startRenderer(ctx context.Context) error {
	r := e.cfg.Render
	if r.Mode == config.RenderOff {
		return nil
	}
	path := e.browserPath
	if path == "" {
		cache, _ := render.DefaultCacheDir()
		if e.browserCache != "" {
			cache = e.browserCache
		}
		sys := render.HostSystem(e.goos)
		sys.Version = nil // the pool reports the version of the running browser
		b, err := render.Provisioner{System: sys, GOOS: e.goos, GOARCH: e.goarch, CacheDir: cache}.Detect(ctx, r.BrowserPath)
		if err != nil {
			return fmt.Errorf("rendering: %s: %w", b.Note, err)
		}
		path = b.Path
	}
	vp := render.MobileViewport()
	if r.Viewport == config.ViewportDesktop {
		vp = render.DesktopViewport()
	}
	opts := render.Options{BrowserPath: path, Tabs: r.Tabs, Viewport: vp, BlockMedia: r.BlockMedia,
		IdleWait: r.IdleWait.D(), WaitCap: r.WaitCap.D(), Timeout: r.Timeout.D(), NoSandbox: r.NoSandbox,
		UserAgent: e.cfg.UserAgent(), Policy: e.policy, Screenshot: r.Screenshot, Logger: e.log}
	if e.cfg.Robots == config.RobotsRespect {
		opts.Allow = e.allowSubresource
	}
	rr, err := e.newRenderer(ctx, opts)
	if err != nil {
		return fmt.Errorf("rendering: %w", err)
	}
	e.renderer = rr
	return nil
}

func (e *Engine) stopRenderer() {
	if e.renderer != nil {
		if err := e.renderer.Close(); err != nil {
			e.log.Warn("close browser", "err", err)
		}
		e.renderer = nil
	}
}

// allowSubresource applies robots.txt to a request the rendered page
// makes, with the crawl's own token. A robots.txt that cannot be fetched
// allows the request: the page itself already passed.
func (e *Engine) allowSubresource(ctx context.Context, u *url.URL) (bool, string) {
	rf, err := e.robots.Get(ctx, u)
	if err != nil {
		return true, ""
	}
	v := rf.Match(e.token, u)
	return v.Allowed, v.String()
}

// shouldRender decides whether a fetched 2xx HTML page goes to the
// browser: every page in mode all; in mode auto (R10) only pages whose
// raw HTML looks built by JavaScript.
func (e *Engine) shouldRender(p *parse.PageData, resp *fetch.Response) bool {
	switch e.cfg.Render.Mode {
	case config.RenderAll:
		return true
	case config.RenderAuto:
		return looksScriptBuilt(p, len(resp.Body))
	}
	return false
}

// Auto-mode thresholds (handoff section 8: little visible text, a
// framework root element, a high script-to-text ratio). They are this
// tool's defaults, not published values.
const (
	autoMinWords        = 50
	autoScriptTextRatio = 3.0
	autoMaxWordsRatio   = 300
)

// looksScriptBuilt reports whether raw HTML looks built on the client.
func looksScriptBuilt(p *parse.PageData, _ int) bool {
	if p.AppRoot != "" {
		return true
	}
	if p.WordCount < autoMinWords && p.ScriptCount > 0 {
		return true
	}
	// Roughly six bytes per word of visible text.
	text := float64(p.WordCount * 6)
	return p.WordCount < autoMaxWordsRatio && p.ScriptBytes > 0 && float64(p.ScriptBytes) > autoScriptTextRatio*text
}

// renderPage renders a job's page and adds the rendered observations, the
// diagnostics and the diff to its result. It returns false when ctx ended
// and the URL must go back to the queue.
func (e *Engine) renderPage(ctx context.Context, job *renderJob) bool {
	res := job.res
	rr, err := e.renderer.Render(ctx, render.Request{URL: job.u.String(), Status: job.resp.StatusCode,
		Header: job.resp.Header, Body: job.resp.Body})
	if err != nil {
		return false
	}
	diag := &store.RenderDiagRow{Status: rr.Status, Error: strPtr(rr.Error), FinalURL: strPtr(rr.FinalURL),
		StartedAt: ptr(rr.StartedAt.UnixMilli()), TotalMS: ptr(rr.TotalMS), ConsoleErrors: rr.ConsoleErrors,
		FailedRequests: rr.FailedRequests, BlockedRequests: rr.BlockedRequests, Viewport: strPtr(rr.Viewport),
		BrowserVersion: strPtr(rr.BrowserVersion), Screenshot: rr.Screenshot}
	if rr.StartedAt.IsZero() {
		diag.StartedAt = ptr(time.Now().UnixMilli())
	}
	if rr.LoadMS > 0 {
		diag.LoadMS = ptr(rr.LoadMS)
	}
	if len(rr.Console) > 0 {
		b, _ := json.Marshal(rr.Console)
		diag.Console = ptr(string(b))
	}
	if len(rr.Requests) > 0 {
		b, _ := json.Marshal(rr.Requests)
		diag.Requests = ptr(string(b))
	}
	if len(rr.AXTree) > 0 && e.zrender != nil {
		diag.AXTree = e.zrender.EncodeAll(rr.AXTree, nil)
	}
	res.RenderDiag = diag
	if !rr.OK() {
		res.RenderState = store.RenderFailed
		e.c.renderFailed.Add(1)
		return true
	}
	base := job.u
	if fu, err := url.Parse(rr.FinalURL); err == nil && fu.IsAbs() {
		base = fu
	}
	page, err := parse.Parse(ctx, strings.NewReader(rr.HTML), base, parse.SourceRendered)
	if err != nil {
		if ctx.Err() != nil {
			return false
		}
		res.RenderState = store.RenderFailed
		diag.Status, diag.Error = store.RenderStatusFailed, ptr("parse the rendered DOM: "+err.Error())
		e.c.renderFailed.Add(1)
		return true
	}
	parse.ApplyHeaders(page, job.resp.Header, job.u)
	dirs := page.Directives(IndexAgents()...)
	heads := e.normalizeAll(page.Canonicals)
	hdrs := e.normalizeAll(page.HeaderCanonicals)
	res.RenderState = store.RenderRendered
	res.Rendered = e.fields(store.SourceRendered, page, job.resp, dirs, heads, hdrs)
	renderedAgentFacts(res, rr)
	e.children(res, store.SourceRendered, page, job.disc, true)
	for _, c := range heads {
		job.disc.add(c, ViaCanonical)
	}
	res.Discovered = job.disc.urls
	res.Diffs = e.diff(job.res.URLID, job.page, page, job.heads, heads, res.Raw, res.Rendered)
	if e.cfg.Store.RenderedHTML && e.zrender != nil {
		res.RenderedBody = &store.BodyRow{Kind: store.BodyRenderedHTML, Encoding: "zstd", Size: int64(len(rr.HTML)),
			Data: e.zrender.EncodeAll([]byte(rr.HTML), nil)}
	}
	e.c.rendered.Add(1)
	return true
}

func (e *Engine) normalizeAll(list []string) []string {
	var out []string
	for _, s := range list {
		if n, err := urlx.Normalize(s, nil, e.norm); err == nil {
			out = append(out, n)
		} else {
			out = append(out, s)
		}
	}
	return out
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// diffRow compares one text field. OnlyRendered marks a value that
// appears only after JavaScript (G3 data).
func diffRow(field, raw, rendered string) store.RenderDiffRow {
	return store.RenderDiffRow{Field: field, Raw: strPtr(raw), Rendered: strPtr(rendered), Changed: raw != rendered,
		OnlyRendered: raw == "" && rendered != ""}
}

// maxDiffLinks caps the link URLs listed in a links diff's detail.
const maxDiffLinks = 50

// linkDiffDetail is the detail JSON of the links diff.
type linkDiffDetail struct {
	Added        []string `json:"added,omitempty"`
	Removed      []string `json:"removed,omitempty"`
	AddedCount   int      `json:"added_count"`
	RemovedCount int      `json:"removed_count"`
}

// diff compares the fields handoff section 8 names between the raw and
// the rendered page: title, description, canonical, meta robots, H1,
// links and word count.
func (e *Engine) diff(_ int64, raw, rend *parse.PageData, rawHeads, rendHeads []string, rawF, rendF *store.PageFieldsRow) []store.RenderDiffRow {
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	out := []store.RenderDiffRow{
		diffRow(store.DiffTitle, first(raw.Titles), first(rend.Titles)),
		diffRow(store.DiffDescription, first(raw.Descriptions), first(rend.Descriptions)),
		diffRow(store.DiffCanonical, first(rawHeads), first(rendHeads)),
		diffRow(store.DiffMetaRobots, deref(rawF.MetaRobots), deref(rendF.MetaRobots)),
		diffRow(store.DiffH1, first(raw.H1s()), first(rend.H1s())),
	}
	rawLinks, rendLinks := e.linkSet(raw), e.linkSet(rend)
	inRaw, inRend := map[string]bool{}, map[string]bool{}
	for _, l := range rawLinks {
		inRaw[l] = true
	}
	for _, l := range rendLinks {
		inRend[l] = true
	}
	var d linkDiffDetail
	for _, l := range rendLinks {
		if !inRaw[l] {
			d.AddedCount++
			if len(d.Added) < maxDiffLinks {
				d.Added = append(d.Added, l)
			}
		}
	}
	for _, l := range rawLinks {
		if !inRend[l] {
			d.RemovedCount++
			if len(d.Removed) < maxDiffLinks {
				d.Removed = append(d.Removed, l)
			}
		}
	}
	links := store.RenderDiffRow{Field: store.DiffLinks, Raw: ptr(strconv.Itoa(len(rawLinks))), Rendered: ptr(strconv.Itoa(len(rendLinks))),
		Changed: d.AddedCount > 0 || d.RemovedCount > 0, OnlyRendered: d.AddedCount > 0}
	if links.Changed {
		b, _ := json.Marshal(d)
		links.Detail = ptr(string(b))
	}
	words := store.RenderDiffRow{Field: store.DiffWordCount, Raw: ptr(strconv.Itoa(raw.WordCount)), Rendered: ptr(strconv.Itoa(rend.WordCount)),
		Changed: raw.WordCount != rend.WordCount, OnlyRendered: raw.WordCount == 0 && rend.WordCount > 0}
	return append(out, links, words)
}

// linkSet returns the distinct normalised http(s) link targets of a page,
// in document order.
func (e *Engine) linkSet(p *parse.PageData) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range p.Links {
		if l.URL == "" || (l.Scheme != "http" && l.Scheme != "https") {
			continue
		}
		s := l.URL
		if n, err := urlx.Normalize(s, nil, e.norm); err == nil {
			s = n
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
