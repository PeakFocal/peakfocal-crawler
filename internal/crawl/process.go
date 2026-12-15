// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fetch"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// Skip reasons stored in urls.skip_reason.
const (
	SkipBlockedByRobots = "blocked_by_robots"
	// SkipRobotsUnreachable: robots.txt answered 5xx or 429, which RFC
	// 9309 section 2.3.1.4 treats as a full disallow.
	SkipRobotsUnreachable  = "robots_txt_unreachable"
	SkipMaxDepth           = "max_depth"
	SkipExcluded           = "excluded_by_filter"
	SkipNotIncluded        = "not_included_by_filter"
	SkipExternalNotChecked = "external_not_checked"
)

// Discovery sources stored in urls.discovered_via.
const (
	ViaStart      = "start"
	ViaList       = "list"
	ViaSitemap    = "sitemap"
	ViaLink       = "link"
	ViaRedirect   = "redirect"
	ViaCanonical  = "canonical"
	ViaHreflang   = "hreflang"
	ViaPagination = "pagination"
	// ViaRenderedLink: found only in the rendered DOM's links, so the URL
	// is reachable only after JavaScript runs (G3).
	ViaRenderedLink = "rendered_link"
	// ViaImage: an image checked for status and size (D6), not a page.
	ViaImage = "image"
)

func ptr[T any](v T) *T { return &v }

// headRefused reports whether a status answer to a HEAD status check says
// the server does not take HEAD, not that the URL is unavailable: 405 and
// 501 name the method, and many servers and bot filters answer HEAD with
// 403 or 404 while serving the same URL to GET (support.google.com does
// this with 404). Such a check is repeated with GET (body not read) so the
// reported status is the one a browser sees.
func headRefused(status int) bool {
	switch status {
	case http.StatusMethodNotAllowed, http.StatusNotImplemented, http.StatusForbidden, http.StatusNotFound:
		return true
	}
	return false
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// process fetches one claimed URL and returns the operation recording
// the outcome, with the URL's resulting state, and the rendering job when
// the page is to be rendered. A nil operation means the crawl is being
// cancelled and the URL goes back to the queue.
func (e *Engine) process(ctx context.Context, cl store.Claimed) (store.Op, store.URLState, *renderJob) {
	u, err := url.Parse(cl.URL)
	if err != nil {
		return e.failed(cl, nil, err), store.StateFailed, nil
	}
	res := &store.Result{URLID: cl.ID, Attempts: cl.Attempts + 1}

	// robots.txt (RFC 9309) for internal and external URLs alike.
	rf, err := e.robots.Get(ctx, u)
	if err != nil {
		return nil, "", nil
	}
	verdict := rf.Match(e.token, u)
	res.RobotsAllowed = ptr(verdict.Allowed)
	if !verdict.Allowed || verdict.Line > 0 {
		res.RobotsLine = ptr(verdict.String())
	}
	if !verdict.Allowed && e.cfg.Robots == config.RobotsRespect {
		if rf.Availability == robots.Unreachable && rf.StatusCode == 0 {
			// robots.txt could not be fetched at all (DNS, connection,
			// timeout or network policy): the host is unreachable, which
			// is a failure of this URL, not a robots.txt rule.
			res.RobotsAllowed = nil
			return e.failed(cl, res, errors.New("robots.txt could not be fetched: "+rf.Err)), store.StateFailed, nil
		}
		reason := SkipBlockedByRobots
		if rf.Availability == robots.Unreachable {
			reason = SkipRobotsUnreachable
		}
		res.State, res.SkipReason = store.StateSkipped, ptr(reason)
		if cl.IsInternal {
			res.Indexable, res.IndexabilityReason = ptr(false), ptr(ReasonBlockedByRobots)
		}
		return res, store.StateSkipped, nil
	}

	release, err := e.hosts.acquire(ctx, u.Host)
	if err != nil {
		return nil, "", nil
	}
	defer release()
	if e.limiter != nil {
		if err := e.limiter.Wait(ctx); err != nil {
			return nil, "", nil
		}
	}
	statusOnly := !cl.IsInternal || cl.DiscoveredVia == ViaImage
	req := fetch.Request{URL: cl.URL, BeforeHop: e.beforeHop}
	if statusOnly {
		req.Method, req.NoBody = http.MethodHead, true
	}
	resp, err := e.client.Do(ctx, req)
	if err == nil && statusOnly && headRefused(resp.StatusCode) {
		if e.limiter != nil {
			if err := e.limiter.Wait(ctx); err != nil {
				return nil, "", nil
			}
		}
		resp, err = e.client.Do(ctx, fetch.Request{URL: cl.URL, NoBody: true, BeforeHop: e.beforeHop})
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", nil
		}
		return e.failed(cl, res, err), store.StateFailed, nil
	}
	e.c.fetched.Add(1)
	e.c.bytes.Add(resp.TransferSize)

	// Back off on 429 and 503 (handoff section 7), honouring Retry-After.
	if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) &&
		cl.Attempts < e.cfg.Speed.MaxRetries {
		delay := time.Duration(math.Pow(2, float64(cl.Attempts))) * time.Second
		if resp.HasRetryAfter {
			delay = resp.RetryAfter
		}
		maxB := e.cfg.Speed.MaxBackoff.D()
		if maxB <= 0 {
			maxB = defaultMaxBackoff
		}
		delay = min(delay, maxB)
		until := time.Now().Add(delay)
		e.hosts.backoff(u.Host, until)
		return store.Retry{URLID: cl.ID, NotBefore: until.UnixMilli(), Attempts: cl.Attempts + 1, StatusCode: resp.StatusCode,
			Error: http.StatusText(resp.StatusCode) + ": retry scheduled"}, store.StateQueued, nil
	}

	res.State = store.StateDone
	res.StatusCode = ptr(resp.StatusCode)
	res.ContentType = strPtr(resp.ContentType)
	res.ResponseMS = ptr(resp.Duration.Milliseconds())
	res.FetchedAt = ptr(resp.FetchedAt.UnixMilli())
	if resp.Body != nil || cl.IsInternal && !fetch.IsRedirect(resp.StatusCode) {
		res.ContentLength, res.TransferSize = ptr(resp.ContentLength), ptr(resp.TransferSize)
	}
	if resp.FinalURL != "" {
		res.FinalURL = ptr(resp.FinalURL)
	}
	res.RedirectCount = len(resp.Hops)
	for i, h := range resp.Hops {
		res.Hops = append(res.Hops, store.RedirectHop{Hop: i + 1, FromURL: h.From, ToURL: h.To, StatusCode: h.Status})
	}
	var errs []string
	if resp.RedirectError != "" {
		errs = append(errs, resp.RedirectError)
	}
	if resp.Truncated {
		errs = append(errs, "response exceeded the size limit; the first "+formatBytes(e.cfg.Limits.MaxResponseBytes)+" were parsed")
	}
	res.Error = strPtr(strings.Join(errs, "; "))
	if statusOnly {
		if cl.DiscoveredVia == ViaImage && resp.Body == nil {
			// The file size of an image comes from its Content-Length.
			if n, err := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64); err == nil && n >= 0 {
				res.ContentLength = ptr(n)
			}
		}
		// A redirect from an external URL is followed one hop at a time like
		// an internal one: its target becomes a URL of its own, checked for
		// status, so the redirect row can show where it leads. An image's
		// target is not queued: the image is a resource, not a page.
		if cl.DiscoveredVia != ViaImage && len(resp.Hops) > 0 {
			disc := newDiscovery(e, cl)
			disc.addRedirect(resp.Hops[0].To)
			res.Discovered = disc.urls
		}
		return res, store.StateDone, nil
	}

	disc := newDiscovery(e, cl)
	if len(resp.Hops) > 0 {
		disc.addRedirect(resp.Hops[0].To)
	}
	page := &parse.PageData{Source: parse.SourceRaw, URL: cl.URL}
	// endTurn gives back the large-document turn taken for parsing; the
	// extraction in agentFacts keeps it and gives it back before the
	// probe's requests.
	endTurn := func() {}
	if resp.IsHTML() && resp.Body != nil {
		r, err := e.largeTurn(ctx, len(resp.Body))
		if err != nil {
			return nil, "", nil
		}
		endTurn = r
		defer endTurn()
		p, err := parse.Parse(ctx, bytes.NewReader(resp.Body), u, parse.SourceRaw)
		if err != nil {
			if ctx.Err() != nil {
				return nil, "", nil
			}
			res.Error = strPtr(strings.Join(append(errs, err.Error()), "; "))
		} else {
			page = p
		}
	}
	parse.ApplyHeaders(page, resp.Header, u)
	dirs := page.Directives(IndexAgents()...)
	norm := func(list []string) []string {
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
	heads, hdrs := norm(page.Canonicals), norm(page.HeaderCanonicals)
	ok, reason := indexability(indexInput{URL: cl.URL, RobotsBlocked: !verdict.Allowed, Status: resp.StatusCode, Noindex: dirs.Noindex,
		HeadCanonicals: heads, HTTPCanonicals: hdrs})
	res.Indexable, res.IndexabilityReason = ptr(ok), strPtr(reason)

	var job *renderJob
	if resp.IsHTML() && resp.Body != nil {
		res.Raw = e.fields(store.SourceRaw, page, resp, dirs, heads, hdrs)
		ok2xx := resp.StatusCode >= 200 && resp.StatusCode < 300
		e.children(res, store.SourceRaw, page, disc, ok2xx)
		if ok2xx {
			e.agentFacts(ctx, res, cl, u, resp, page, endTurn)
			if ctx.Err() != nil {
				return nil, "", nil
			}
		}
		if ok2xx && e.shouldRender(page, resp) {
			job = &renderJob{res: res, page: page, resp: resp, u: u, disc: disc, heads: heads}
		}
		if ok2xx {
			for _, c := range heads {
				disc.add(c, ViaCanonical)
			}
			if page.Pagination.Next != "" {
				disc.add(page.Pagination.Next, ViaPagination)
			}
			if page.Pagination.Prev != "" {
				disc.add(page.Pagination.Prev, ViaPagination)
			}
		}
		if e.zenc != nil {
			res.Body = &store.BodyRow{Kind: store.BodyRawHTML, Encoding: "zstd", Size: int64(len(resp.Body)), Data: e.zenc.EncodeAll(resp.Body, nil)}
		}
	}
	for _, c := range hdrs {
		disc.add(c, ViaCanonical)
	}
	for i, h := range page.HeaderHreflang {
		res.Hreflang = append(res.Hreflang, e.hreflang(h, store.SourceHeader, disc, i))
	}
	res.Discovered = disc.urls
	return res, store.StateDone, job
}

func formatBytes(n int64) string {
	if n%(1<<20) == 0 {
		return strconv.FormatInt(n>>20, 10) + " MB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

func (e *Engine) failed(cl store.Claimed, res *store.Result, err error) *store.Result {
	if res == nil {
		res = &store.Result{URLID: cl.ID, Attempts: cl.Attempts + 1}
	}
	res.State = store.StateFailed
	res.Error = ptr(err.Error())
	if cl.IsInternal {
		res.Indexable, res.IndexabilityReason = ptr(false), ptr(ReasonFetchError)
	}
	return res
}

// fields builds a page_fields row for the raw or rendered page.
func (e *Engine) fields(src store.Source, p *parse.PageData, resp *fetch.Response, d parse.Directives, heads, hdrs []string) *store.PageFieldsRow {
	f := &store.PageFieldsRow{Source: src, TitleCount: len(p.Titles), DescriptionCount: len(p.Descriptions),
		CanonicalCount: len(p.Canonicals), Noindex: d.Noindex, Nofollow: d.Nofollow, ImageCount: len(p.Images),
		StructuredBlocks: len(p.StructuredData), SimHash: ptr(int64(p.SimHash))}
	if len(p.Titles) > 0 {
		f.Title, f.TitleLength = ptr(p.Title), ptr(utf8.RuneCountInString(p.Title))
	}
	if len(p.Descriptions) > 0 {
		f.MetaDescription, f.DescriptionLength = ptr(p.MetaDescription), ptr(utf8.RuneCountInString(p.MetaDescription))
	}
	for _, h := range p.Headings {
		switch h.Level {
		case 1:
			if f.H1Count == 0 {
				f.H1 = ptr(h.Text)
			}
			f.H1Count++
		case 2:
			f.H2Count++
		}
	}
	if len(heads) > 0 {
		f.Canonical = ptr(heads[0])
	}
	if len(hdrs) > 0 {
		f.CanonicalHeader = ptr(hdrs[0])
	}
	// Every distinct canonical target, so the rules can see conflicts
	// beyond the first head and header values.
	var all []string
	for _, c := range append(slices.Clone(heads), hdrs...) {
		if !slices.Contains(all, c) {
			all = append(all, c)
		}
	}
	if len(all) > 0 {
		b, _ := json.Marshal(all) // strings always marshal
		f.Canonicals = ptr(string(b))
	}
	var metas []string
	for _, m := range p.Robots {
		if m.Name == "robots" {
			metas = append(metas, m.Content)
		} else {
			metas = append(metas, m.Name+": "+m.Content)
		}
	}
	f.MetaRobots = strPtr(strings.Join(metas, " | "))
	f.XRobotsTag = strPtr(strings.Join(p.XRobotsTags, " | "))
	if src == store.SourceRaw {
		f.InsecureSubresources = insecureSubresources(p)
		f.BodyCanonicals = e.bodyCanonicals(p)
	}
	f.Lang = strPtr(p.Lang)
	f.Charset = strPtr(resp.Charset)
	f.WordCount = ptr(p.WordCount)
	f.ContentHash = strPtr(p.ContentHash)
	f.RelNext, f.RelPrev = strPtr(p.Pagination.Next), strPtr(p.Pagination.Prev)
	f.MetaRefresh = strPtr(p.MetaRefresh)
	for _, l := range p.Links {
		if l.URL == "" || (l.Scheme != "http" && l.Scheme != "https") {
			continue
		}
		if lu, err := url.Parse(l.URL); err == nil && e.internal(lu) {
			f.InternalLinks++
		} else {
			f.ExternalLinks++
		}
	}
	return f
}

// children adds headings, links, images, hreflang and structured data of
// one source to res and records link targets for discovery: links of the
// rendered DOM that the raw HTML lacks are discovered as rendered links.
func (e *Engine) children(res *store.Result, src store.Source, p *parse.PageData, disc *discovery, follow bool) {
	via := ViaLink
	if src == store.SourceRendered {
		via = ViaRenderedLink
	}
	for i, h := range p.Headings {
		res.Headings = append(res.Headings, store.HeadingRow{Source: src, Level: h.Level, Ordinal: i, Text: h.Text})
	}
	for i, l := range p.Links {
		row := store.LinkRow{Source: src, Element: l.Element, Anchor: ptr(l.Anchor), Alt: strPtr(l.ImageAlt),
			Rel: strPtr(l.Rel), Nofollow: l.Nofollow, Position: ptr(string(l.Position)), Ordinal: i}
		in := store.LinkInput{LinkRow: row}
		target := l.URL
		if target == "" {
			target = l.Href
		}
		if (l.Scheme == "http" || l.Scheme == "https") && l.URL != "" {
			if nu, err := urlx.Parse(l.URL, nil, e.norm); err == nil {
				target = nu.String()
				in.IsInternal = e.internal(nu)
				in.TargetHash = ptr(urlx.Hash(target))
				if follow {
					disc.addParsed(nu, via)
				}
			}
		}
		if target == "" {
			target = "(empty href)"
		}
		in.TargetURL = target
		res.Links = append(res.Links, in)
	}
	for i, im := range p.Images {
		imgSrc := im.Src
		var srcHash *int64
		if nu, err := urlx.Parse(im.Src, nil, e.norm); err == nil {
			imgSrc = nu.String()
			srcHash = ptr(urlx.Hash(imgSrc))
			if follow && src == store.SourceRaw && e.cfg.Filters.CheckImages {
				disc.addImage(nu)
			}
		}
		row := store.ImageRow{Source: src, Src: imgSrc, HasAlt: im.HasAlt, InLink: im.InLink, Loading: strPtr(im.Loading), Ordinal: i}
		if im.HasAlt {
			row.Alt, row.AltLength = ptr(im.Alt), ptr(utf8.RuneCountInString(im.Alt))
		}
		if im.Width > 0 {
			row.Width = ptr(im.Width)
		}
		if im.Height > 0 {
			row.Height = ptr(im.Height)
		}
		res.Images = append(res.Images, store.ImageInput{ImageRow: row, SrcHash: srcHash})
	}
	for i, h := range p.Hreflang {
		res.Hreflang = append(res.Hreflang, e.hreflang(h, src, disc, i))
	}
	for i, d := range p.StructuredData {
		res.Structured = append(res.Structured, store.StructuredDataRow{Source: src, Format: d.Format,
			Types: strPtr(strings.Join(d.Types, " ")), ParseOK: d.ParseOK, ParseError: strPtr(d.ParseError), Raw: strPtr(d.Raw), Ordinal: i})
	}
}

// hreflang builds one hreflang row. The language value is valid when it is
// x-default or a well-formed BCP 47 tag; Phase 2 rules judge it further.
func (e *Engine) hreflang(h parse.Hreflang, src store.Source, disc *discovery, _ int) store.HreflangInput {
	in := store.HreflangInput{HreflangRow: store.HreflangRow{Source: src, Lang: h.Lang, Href: h.Href, LangValid: parse.ValidHreflang(h.Lang)}}
	if nu, err := urlx.Parse(h.Href, nil, e.norm); err == nil {
		in.Href = nu.String()
		in.TargetHash = ptr(urlx.Hash(in.Href))
		disc.addParsed(nu, ViaHreflang)
	}
	return in
}

// discovery collects the new frontier entries one page yields, once each.
type discovery struct {
	e     *Engine
	from  store.Claimed
	seen  map[int64]bool
	urls  []store.NewURL
	depth int
}

func newDiscovery(e *Engine, from store.Claimed) *discovery {
	return &discovery{e: e, from: from, seen: map[int64]bool{}, depth: from.Depth + 1}
}

func (d *discovery) add(raw, via string) {
	if nu, err := urlx.Parse(raw, nil, d.e.norm); err == nil {
		d.addParsed(nu, via)
	}
}

// addRedirect queues the target of a redirect. A redirect is not a link to
// follow, so the target of a URL that was found by a link, a sitemap or
// another source has the depth of that URL: a redirect to the same URL
// with a trailing slash does not use up the depth limit and leave the real
// page unfetched. A URL that was itself found by a redirect passes on the
// depth plus one, so the depth limit still stops a server that redirects
// to a new URL each time.
func (d *discovery) addRedirect(raw string) {
	depth := d.depth
	if d.from.DiscoveredVia != ViaRedirect {
		d.depth = d.from.Depth
	}
	d.add(raw, ViaRedirect)
	d.depth = depth
}

// addParsed decides how a discovered URL enters the frontier: queued,
// or skipped with a reason so it is still listed and never re-checked.
// Only spider crawls discover URLs.
func (d *discovery) addParsed(nu *url.URL, via string) {
	e := d.e
	if !e.follow {
		return
	}
	s := nu.String()
	h := urlx.Hash(s)
	if d.seen[h] {
		return
	}
	d.seen[h] = true
	n := store.NewURL{URL: s, Hash: h, Host: strings.ToLower(nu.Host), Depth: d.depth, DiscoveredVia: via,
		DiscoveredFrom: ptr(d.from.ID), State: store.StateQueued}
	n.IsInternal = e.internal(nu)
	switch {
	case !n.IsInternal:
		if !e.cfg.Filters.CheckExternal {
			n.State, n.SkipReason = store.StateSkipped, ptr(SkipExternalNotChecked)
		}
	case e.cfg.Limits.MaxDepth > 0 && d.depth > e.cfg.Limits.MaxDepth:
		n.State, n.SkipReason = store.StateSkipped, ptr(SkipMaxDepth)
	default:
		if reason := e.filter(s); reason != "" {
			n.State, n.SkipReason = store.StateSkipped, ptr(reason)
		}
	}
	d.urls = append(d.urls, n)
}

// addImage queues an image for a status and size check (D6). Images are
// resources, not pages: depth and URL filters do not apply to them.
func (d *discovery) addImage(nu *url.URL) {
	e := d.e
	if !e.follow {
		return
	}
	s := nu.String()
	h := urlx.Hash(s)
	if d.seen[h] {
		return
	}
	d.seen[h] = true
	n := store.NewURL{URL: s, Hash: h, Host: strings.ToLower(nu.Host), Depth: d.depth, DiscoveredVia: ViaImage,
		DiscoveredFrom: ptr(d.from.ID), State: store.StateQueued, IsInternal: e.internal(nu)}
	if !n.IsInternal && !e.cfg.Filters.CheckExternal {
		n.State, n.SkipReason = store.StateSkipped, ptr(SkipExternalNotChecked)
	}
	d.urls = append(d.urls, n)
}

// filter applies the include and exclude expressions to an internal URL.
func (e *Engine) filter(s string) string {
	for _, re := range e.exclude {
		if re.MatchString(s) {
			return SkipExcluded
		}
	}
	if len(e.include) == 0 {
		return ""
	}
	for _, re := range e.include {
		if re.MatchString(s) {
			return ""
		}
	}
	return SkipNotIncluded
}

// defaultMaxBackoff caps a back-off when the configuration sets no cap.
const defaultMaxBackoff = 60 * time.Second

// beforeHop applies robots.txt (when respected) and the rate cap to each
// redirect hop the fetcher is about to request, so following a redirect
// never requests a URL robots.txt disallows.
func (e *Engine) beforeHop(ctx context.Context, next *url.URL) error {
	if e.cfg.Robots == config.RobotsRespect {
		rf, err := e.robots.Get(ctx, next)
		if err != nil {
			return err
		}
		if v := rf.Match(e.token, next); !v.Allowed {
			return errors.New("blocked by robots.txt (" + v.String() + ")")
		}
	}
	if e.limiter != nil {
		if err := e.limiter.Wait(ctx); err != nil {
			return fmt.Errorf("rate limit: %w", err)
		}
	}
	return nil
}

// fetchRobots fetches robots.txt. A redirect chain of more than five
// hops, or one that fails, makes the file unavailable (RFC 9309 section
// 2.3.1.2); otherwise the chain's end is fetched.
func (e *Engine) fetchRobots(ctx context.Context, robotsURL string) (int, []byte, error) {
	// A network error, 5xx or 429 is retried twice (after 0.5 s and 1 s)
	// before the file counts as unreachable for this run.
	var status int
	var body []byte
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			t := time.NewTimer(time.Duration(attempt) * 500 * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return 0, nil, fmt.Errorf("robots.txt: %w", ctx.Err())
			case <-t.C:
			}
		}
		status, body, err = e.fetchRobotsOnce(ctx, robotsURL)
		if ctx.Err() != nil {
			return 0, nil, fmt.Errorf("robots.txt: %w", ctx.Err())
		}
		if err == nil && status != http.StatusTooManyRequests && status < 500 {
			break
		}
		if err != nil && !retryable(err) {
			break
		}
	}
	e.saveRobots(ctx, robotsURL, status, body, err)
	return status, body, err
}

// retryable reports whether a robots.txt fetch error may pass: not a
// network-policy refusal and not a name that does not exist.
func retryable(err error) bool {
	var dns *net.DNSError
	if errors.Is(err, netpolicy.ErrBlocked) || (errors.As(err, &dns) && dns.IsNotFound) {
		return false
	}
	return true
}

func (e *Engine) fetchRobotsOnce(ctx context.Context, robotsURL string) (int, []byte, error) {
	req := fetch.Request{URL: robotsURL, Accept: "text/plain,*/*;q=0.5"}
	resp, err := e.client.Do(ctx, req)
	if err != nil {
		return 0, nil, err
	}
	if !fetch.IsRedirect(resp.StatusCode) {
		return resp.StatusCode, resp.Body, nil
	}
	if resp.RedirectError != "" || len(resp.Hops) > 5 || resp.FinalURL == "" {
		return http.StatusNotFound, nil, nil
	}
	req.URL = resp.FinalURL
	resp, err = e.client.Do(ctx, req)
	if err != nil {
		return 0, nil, err
	}
	if fetch.IsRedirect(resp.StatusCode) {
		return http.StatusNotFound, nil, nil
	}
	return resp.StatusCode, resp.Body, nil
}

// insecureSubresource is one element of page_fields.insecure_subresources.
type insecureSubresource struct {
	URL       string `json:"url"`
	Element   string `json:"element"`
	Blockable bool   `json:"blockable"`
}

// insecureSubresources lists the subresources an https document loads
// over plain http (mixed content), as stored JSON; "[]" when there are
// none and nil for a document that is not https, where mixed content
// does not apply.
func insecureSubresources(p *parse.PageData) *string {
	if !strings.HasPrefix(strings.ToLower(p.URL), "https://") {
		return nil
	}
	// Blockable content first, so the cap never hides it behind images.
	out := []insecureSubresource{}
	for _, blockable := range []bool{true, false} {
		for _, s := range p.Subresources {
			if len(out) == store.MaxInsecureSubresources {
				break
			}
			if s.Blockable == blockable && strings.HasPrefix(strings.ToLower(s.URL), "http://") {
				out = append(out, insecureSubresource{URL: s.URL, Element: s.Element, Blockable: s.Blockable})
			}
		}
	}
	b, _ := json.Marshal(out) // plain strings and booleans always marshal
	return ptr(string(b))
}

// bodyCanonicals returns the rel=canonical links found in <body> as
// stored JSON (normalised, "[]" when there are none). Search engines
// ignore them there, so CANONICAL_OUTSIDE_HEAD reports them.
func (e *Engine) bodyCanonicals(p *parse.PageData) *string {
	list := e.normalizeAll(p.BodyCanonicals)
	if list == nil {
		list = []string{}
	}
	b, _ := json.Marshal(list) // strings always marshal
	return ptr(string(b))
}
