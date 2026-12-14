// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fetch"
	"github.com/PeakFocal/peakfocal-crawler/internal/markdown"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// ViaLLMsTxt: a URL listed in the start host's /llms.txt (G10).
const ViaLLMsTxt = "llms_txt"

// Caps on what the agent-native checks keep.
const (
	// maxStoredText bounds stored robots.txt, llms.txt and served
	// Markdown bodies.
	maxStoredText = 1 << 20
	// twinGiveUp: after this many .md twin probes on a host found nothing
	// (and none found one), the host is not probed for twins again in this
	// run, so a site without twins does not get a 404 for every page.
	twinGiveUp = 10
)

// twinStats counts .md twin probe outcomes per host. begin reserves a
// probe, so concurrent workers never start more than twinGiveUp probes on
// a host that has shown no twin.
type twinStats struct {
	mu      sync.Mutex
	hits    map[string]int
	miss    map[string]int
	pending map[string]int
}

func newTwinStats() *twinStats {
	return &twinStats{hits: map[string]int{}, miss: map[string]int{}, pending: map[string]int{}}
}

// begin reports whether a twin probe may start on host and reserves it.
func (t *twinStats) begin(host string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hits[host] == 0 && t.miss[host]+t.pending[host] >= twinGiveUp {
		return false
	}
	t.pending[host]++
	return true
}

// end records a reserved probe's outcome; abandoned probes record
// nothing.
func (t *twinStats) end(host string, found, done bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending[host]--
	switch {
	case !done:
	case found:
		t.hits[host]++
	default:
		t.miss[host]++
	}
}

func i64(v int64) *int64 { return &v }

// headingsBelowH1 counts H2 to H6 headings.
func headingsBelowH1(p *parse.PageData) int {
	n := 0
	for _, h := range p.Headings {
		if h.Level > 1 {
			n++
		}
	}
	return n
}

// agentFacts adds the agent-native facts of an internal HTML page that
// answered 2xx: token estimates, the usage-preference and Vary headers,
// the Markdown extraction and, when on, the Markdown probe.
func (e *Engine) agentFacts(ctx context.Context, res *store.Result, cl store.Claimed, u *url.URL, resp *fetch.Response,
	page *parse.PageData, release func()) {
	// The large-document turn taken for parsing covers the extraction and
	// ends before the probe's requests.
	defer release()
	a := &store.AgentPageRow{TokensRawHTML: i64(markdown.EstimateTokensBytes(resp.Body)),
		TokensRawText: i64(markdown.EstimateTokens(markdown.VisibleText(resp.Body))),
		ContentUsage:  strPtr(strings.Join(resp.Header.Values("Content-Usage"), ", ")),
		ContentSignal: strPtr(strings.Join(resp.Header.Values("Content-Signal"), ", ")),
		Vary:          strPtr(strings.Join(resp.Header.Values("Vary"), ", "))}
	if link := linkMarkdown(resp.Header, u); link != "" {
		a.LinkMarkdown = &link
	}
	res.Agent = a
	var main *markdown.Result
	if e.cfg.Store.Markdown {
		m, err := e.extract(ctx, resp.Body, u, page)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			m = markdown.Result{Method: markdown.MethodReadability, Version: markdown.ExtractorVersion, LowConfidence: true,
				Warnings: []string{"extraction failed: " + err.Error()}}
		}
		main = &m
		ex := &store.ExtractionRow{Method: m.Method, Version: m.Version, LowConfidence: m.LowConfidence, Source: ptr(string(store.SourceRaw)),
			Words: ptr(m.Words)}
		if len(m.Warnings) > 0 {
			b, _ := json.Marshal(m.Warnings) // strings always marshal
			ex.Warnings = ptr(string(b))
		}
		res.Extraction = ex
		if m.Markdown != "" {
			a.TokensMarkdown = i64(markdown.EstimateTokens(m.Markdown))
			res.Markdown = &store.BodyRow{Kind: store.BodyMarkdown, Encoding: "zstd", Size: int64(len(m.Markdown)),
				Data: e.zmd.EncodeAll([]byte(m.Markdown), nil)}
		}
		if off, ok := markdown.MainStart(resp.Body, m.Text); ok {
			a.MainStartBytes = i64(int64(off))
			a.MainStartTokens = i64(markdown.EstimateTokensBytes(resp.Body[:off]))
			if len(resp.Body) > 0 {
				ratio := float64(off) / float64(len(resp.Body))
				a.MainStartRatio = &ratio
			}
		}
	}
	release()
	if e.cfg.Agent.MarkdownProbe {
		e.probeMarkdown(ctx, res, cl, u, page, a, main)
	}
}

// extract extracts the main content of a document as Markdown. A
// document over markdown.MaxExtractBytes is not extracted: a low
// confidence result says why. The caller holds the large-document turn
// (largeTurn) for a large document.
func (e *Engine) extract(ctx context.Context, body []byte, u *url.URL, page *parse.PageData) (markdown.Result, error) {
	if w := markdown.TooLarge(len(body)); w != "" {
		return markdown.Result{Method: markdown.MethodReadability, Version: markdown.ExtractorVersion, LowConfidence: true,
			Warnings: []string{w}}, nil
	}
	m, err := markdown.ExtractWith(ctx, bytes.NewReader(body), u,
		markdown.Hints{PageWords: page.WordCount, PageHeadings: headingsBelowH1(page)})
	if err != nil {
		return markdown.Result{}, fmt.Errorf("extract: %w", err)
	}
	return m, nil
}

// largeTurn waits for the turn of a document over
// markdown.LargeDocBytes: parsing one and extracting its Markdown builds
// trees several times its size, so a large document is parsed and
// extracted while no other is (the turn is given back before any network
// request, such as the Markdown probe) and a crawl's memory does not grow
// with the number of workers that meet large pages at once. Smaller
// documents never wait. The returned function gives the turn back; it
// may be called more than once.
func (e *Engine) largeTurn(ctx context.Context, n int) (func(), error) {
	if n <= markdown.LargeDocBytes || e.bigDoc == nil {
		return func() {}, nil
	}
	select {
	case e.bigDoc <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-e.bigDoc }) }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("large document: %w", ctx.Err())
	}
}

// linkMarkdown returns the first Link header target with rel=alternate and
// type text/markdown, resolved against u.
func linkMarkdown(h http.Header, u *url.URL) string {
	for _, l := range parse.ParseLinkHeader(h.Values("Link")) {
		if !slices.Contains(l.Rel, "alternate") || !isMarkdownType(l.Params["type"]) {
			continue
		}
		if t, err := u.Parse(l.URL); err == nil {
			t.Fragment = ""
			return t.String()
		}
	}
	return ""
}

func mediaType(ct string) string {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	}
	return mt
}

func isMarkdownType(ct string) bool {
	switch mediaType(ct) {
	case "text/markdown", "text/x-markdown":
		return true
	}
	return false
}

// twinURL is the .md twin llmstxt.org proposes: the page's URL with .md
// appended, or index.html.md for a URL ending in a slash.
func twinURL(u *url.URL) string {
	t := *u
	t.RawQuery, t.Fragment, t.RawPath = "", "", ""
	if strings.HasSuffix(t.Path, "/") || t.Path == "" {
		t.Path = strings.TrimSuffix(t.Path, "/") + "/index.html.md"
	} else {
		t.Path += ".md"
	}
	return t.String()
}

// tokenHeader finds a token-count header in a Markdown response, such as
// Cloudflare's x-markdown-tokens, as "name: value".
func tokenHeader(h http.Header) *string {
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		lk := strings.ToLower(k)
		if strings.HasSuffix(lk, "-tokens") || strings.HasSuffix(lk, "-token-count") {
			return ptr(lk + ": " + h.Get(k))
		}
	}
	return nil
}

// varyAccept reports whether a Vary header lists Accept (or "*").
func varyAccept(h http.Header) bool {
	for _, v := range h.Values("Vary") {
		for _, f := range strings.Split(v, ",") {
			f = strings.TrimSpace(f)
			if strings.EqualFold(f, "accept") || f == "*" {
				return true
			}
		}
	}
	return false
}

// errNoFollow stops the fetcher before it requests a redirect hop.
var errNoFollow = errors.New("redirect not followed")

// throttled reports a 429 or 503 answer.
func throttled(r *fetch.Response) bool {
	return r != nil && (r.StatusCode == http.StatusTooManyRequests || r.StatusCode == http.StatusServiceUnavailable)
}

// politeGet requests one extra URL for the agent checks. It must be on
// host (the host whose slot the caller holds; "" allows any crawled host,
// for the llms.txt fetch at seeding, before any worker runs), allowed by
// robots.txt when
// robots.txt is respected, and it waits for the rate cap. The fetcher
// never follows a redirect by itself; with follow set, one redirect to
// the same host is requested again under the same checks. A 429 or 503
// puts the host in back-off like any crawl request. note explains a URL
// that was not fetched or was redirected.
func (e *Engine) politeGet(ctx context.Context, raw, accept, host string, follow bool) (resp *fetch.Response, note string, err error) {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return nil, "not an absolute URL", nil
	}
	if !e.internal(u) || (host != "" && !strings.EqualFold(u.Host, host)) {
		return nil, "not fetched: another host", nil
	}
	if err := e.hosts.waitBackoff(ctx, u.Host); err != nil {
		return nil, "", err
	}
	if e.cfg.Robots == config.RobotsRespect {
		rf, err := e.robots.Get(ctx, u)
		if err != nil {
			return nil, "", err
		}
		if v := rf.Match(e.token, u); !v.Allowed {
			return nil, "not fetched: blocked by robots.txt (" + v.String() + ")", nil
		}
	}
	if e.limiter != nil {
		if err := e.limiter.Wait(ctx); err != nil {
			return nil, "", fmt.Errorf("rate limit: %w", err)
		}
	}
	resp, err = e.client.Do(ctx, fetch.Request{URL: u.String(), Accept: accept,
		BeforeHop: func(context.Context, *url.URL) error { return errNoFollow }})
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		return nil, err.Error(), nil
	}
	e.c.bytes.Add(resp.TransferSize)
	if throttled(resp) {
		delay := time.Second
		if resp.HasRetryAfter {
			delay = min(resp.RetryAfter, e.maxBackoff())
		}
		e.hosts.backoff(u.Host, time.Now().Add(delay))
		return resp, fmt.Sprintf("answered %d; the host is backed off", resp.StatusCode), nil
	}
	if !follow || !fetch.IsRedirect(resp.StatusCode) {
		return resp, "", nil
	}
	target := ""
	if len(resp.Hops) > 0 {
		target = resp.Hops[0].To
	} else if loc, err := u.Parse(resp.Header.Get("Location")); err == nil && resp.Header.Get("Location") != "" {
		target = loc.String()
	}
	if target == "" {
		return resp, "", nil
	}
	final, note, err := e.politeGet(ctx, target, accept, host, false)
	if err != nil || final == nil {
		return resp, "redirects to " + target + "; " + note, err
	}
	return final, "redirects to " + target, nil
}

// maxBackoff is the configured back-off cap.
func (e *Engine) maxBackoff() time.Duration {
	if d := e.cfg.Speed.MaxBackoff.D(); d > 0 {
		return d
	}
	return defaultMaxBackoff
}

func textBody(b []byte) string {
	if len(b) > maxStoredText {
		b = b[:maxStoredText]
		for len(b) > 0 && !utf8.RuneStart(b[len(b)-1]) {
			b = b[:len(b)-1]
		}
	}
	return strings.ToValidUTF8(string(b), "")
}

// probeMarkdown runs the Markdown negotiation probe (G4) and the parity
// check (G5) for one page. Errors are recorded on the probe; a cancelled
// crawl leaves it unset.
func (e *Engine) probeMarkdown(ctx context.Context, res *store.Result, cl store.Claimed, u *url.URL, page *parse.PageData,
	a *store.AgentPageRow, main *markdown.Result) {
	p := &store.MarkdownProbeRow{}
	var notes []string
	served, from := "", ""
	host := u.Host
	resp, note, err := e.politeGet(ctx, cl.URL, "text/markdown", host, false)
	if err != nil {
		return
	}
	stop := throttled(resp)
	if stop {
		notes = append(notes, "negotiation "+note+"; no further probes for this page")
	}
	if resp != nil {
		p.StatusCode, p.ContentType = ptr(resp.StatusCode), strPtr(resp.ContentType)
		p.VaryAccept = varyAccept(resp.Header)
		if resp.StatusCode >= 200 && resp.StatusCode < 300 && isMarkdownType(resp.ContentType) {
			p.IsMarkdown = true
			p.TokenHeader = tokenHeader(resp.Header)
			served, from = textBody(resp.Body), store.ServedNegotiated
		}
	} else if note != "" {
		notes = append(notes, "negotiation "+note)
	}
	alt := ""
	if len(page.MarkdownAlternates) > 0 {
		alt = page.MarkdownAlternates[0]
	} else if a.LinkMarkdown != nil {
		alt = *a.LinkMarkdown
	}
	if alt != "" {
		if n, err := urlx.Normalize(alt, nil, e.norm); err == nil {
			alt = n
		}
		p.AlternateURL = &alt
	}
	if alt != "" && !stop {
		r, note, err := e.politeGet(ctx, alt, "text/markdown, text/plain;q=0.9, */*;q=0.1", host, true)
		if err != nil {
			return
		}
		stop = throttled(r)
		if note != "" && r != nil {
			notes = append(notes, "alternate "+note)
		}
		switch {
		case r != nil:
			p.AlternateStatus, p.AlternateType = ptr(r.StatusCode), strPtr(r.ContentType)
			if served == "" && r.StatusCode >= 200 && r.StatusCode < 300 && markdownish(r.ContentType) {
				served, from = textBody(r.Body), store.ServedAlternate
			}
		case note != "":
			notes = append(notes, "alternate "+note)
		}
	}
	if !p.IsMarkdown && alt == "" && !stop {
		key := strings.ToLower(host)
		twin := twinURL(u)
		if !e.twins.begin(key) {
			notes = append(notes, fmt.Sprintf(".md twin not probed: the first %d probes on this host found none", twinGiveUp))
		} else {
			p.TwinURL = &twin
			r, note, err := e.politeGet(ctx, twin, "text/markdown, text/plain;q=0.9, */*;q=0.1", host, true)
			if err != nil {
				e.twins.end(key, false, false)
				return
			}
			found := false
			if note != "" {
				notes = append(notes, ".md twin "+note)
			}
			if r != nil {
				p.TwinStatus, p.TwinType = ptr(r.StatusCode), strPtr(r.ContentType)
				if r.StatusCode >= 200 && r.StatusCode < 300 && markdownish(r.ContentType) {
					found = true
					served, from = textBody(r.Body), store.ServedTwin
				}
			}
			// A request that was sent counts, whatever it answered
			// (errors and 429s included); one that was never sent
			// (robots.txt, back-off) does not.
			e.twins.end(key, found, r != nil || !strings.HasPrefix(note, "not "))
		}
	}
	if served != "" {
		p.ServedFrom, p.ServedBytes = &from, ptr(int64(len(served)))
		res.ServedMarkdown = &store.BodyRow{Kind: store.BodyServedMarkdown, Encoding: "zstd", Size: int64(len(served)),
			Data: e.zmd.EncodeAll([]byte(served), nil)}
		switch {
		case main == nil:
			p.ParityNote = ptr("not compared: Markdown extraction is off (store.markdown)")
		case main.LowConfidence:
			p.ParityNote = ptr("not compared: the main-content extraction is low confidence")
		default:
			pr := markdown.Parity(served, main.Markdown)
			if pr.Compared {
				p.ParityCoverage = &pr.Coverage
				missing := pr.Missing
				if missing == nil {
					missing = []string{}
				}
				b, _ := json.Marshal(missing) // strings always marshal
				p.ParityMissing = ptr(string(b))
			} else {
				p.ParityNote = ptr("not compared: " + pr.Note)
			}
		}
	}
	if len(notes) > 0 {
		p.Error = ptr(strings.Join(notes, "; "))
	}
	res.Probe = p
}

// markdownish accepts the types a Markdown file is commonly served as.
func markdownish(ct string) bool {
	return isMarkdownType(ct) || mediaType(ct) == "text/plain"
}

// renderedAgentFacts adds what the rendered page tells about agents: the
// rendered text's token estimate and the accessibility-tree checks (G6,
// G7).
func renderedAgentFacts(res *store.Result, rr render.Result) {
	a := res.Agent
	if a == nil {
		a = &store.AgentPageRow{}
		res.Agent = a
	}
	a.TokensRenderedText = i64(markdown.EstimateTokens(markdown.VisibleText([]byte(rr.HTML))))
	if len(rr.AXTree) == 0 {
		return
	}
	var tree render.AXTree
	if err := json.Unmarshal(rr.AXTree, &tree); err != nil {
		return
	}
	rep := aiaccess.CheckAXTree(tree)
	a.AXChecked = true
	a.AXUnnamed, a.AXUnlabelled, a.AXClick = ptr(rep.Unnamed), ptr(rep.Unlabelled), ptr(rep.Click)
	b, _ := json.Marshal(rep.Issues) // plain structs always marshal
	if rep.Issues == nil {
		b = []byte("[]")
	}
	a.AXIssues = ptr(string(b))
}

// saveRobots records the robots.txt of a crawled (internal) origin so the
// AI access audit can be computed from the crawl file.
func (e *Engine) saveRobots(ctx context.Context, robotsURL string, status int, body []byte, err error) {
	u, perr := url.Parse(robotsURL)
	if perr != nil || !e.internal(u) {
		return
	}
	f := robots.FromResponse(status, body, err)
	row := store.RobotsFileRow{Origin: u.Scheme + "://" + strings.ToLower(u.Host), URL: robotsURL, Availability: string(f.Availability),
		FetchedAt: time.Now().UnixMilli()}
	if status != 0 {
		row.StatusCode = &status
	}
	if err != nil {
		row.Error = ptr(err.Error())
	}
	if f.Availability == robots.Available {
		row.Body = ptr(textBody(body))
	}
	if serr := e.w.Submit(ctx, store.SaveRobotsFile{Row: row}); serr != nil {
		e.log.Debug("save robots.txt", "err", serr)
	}
}

// fetchLLMsTxt fetches /llms.txt of the start origin (G10) and records it
// with the links it lists. Spider mode only. The listed URLs are queued
// only when the frontier is exhausted (queueLLMsLinks), so they never
// change the click depth of pages the crawl reaches through links.
func (e *Engine) fetchLLMsTxt(ctx context.Context, start *url.URL) error {
	origin := start.Scheme + "://" + strings.ToLower(start.Host)
	llmsURL := origin + "/llms.txt"
	row := store.LLMsTxtRow{Origin: origin, URL: llmsURL, FetchedAt: time.Now().UnixMilli()}
	release, err := e.hosts.acquire(ctx, start.Host)
	if err != nil {
		return fmt.Errorf("llms.txt: %w", err)
	}
	resp, note, err := e.politeGet(ctx, llmsURL, "text/markdown, text/plain;q=0.9, */*;q=0.5", "", true)
	release()
	if err != nil {
		return fmt.Errorf("llms.txt: %w", err)
	}
	base, _ := url.Parse(llmsURL)
	if resp != nil {
		if t, err := url.Parse(resp.URL); err == nil && t.IsAbs() {
			base = t
		}
	}
	if note != "" {
		row.Error = &note
	}
	if resp != nil {
		row.StatusCode, row.ContentType = ptr(resp.StatusCode), strPtr(resp.ContentType)
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			body := textBody(resp.Body)
			row.Body = &body
			doc := aiaccess.ParseLLMsTxt(body, base, resp.ContentType)
			for i, l := range doc.Links {
				lr := store.LLMsLinkRow{Ordinal: i, Section: strPtr(l.Section), Title: strPtr(l.Title), URL: l.URL, Optional: l.Optional}
				if nu, err := urlx.Parse(l.URL, nil, e.norm); err == nil && (nu.Scheme == "http" || nu.Scheme == "https") {
					s := nu.String()
					h := urlx.Hash(s)
					lr.URL, lr.URLHash = s, &h
				}
				row.Links = append(row.Links, lr)
			}
		}
	}
	if err := e.w.Submit(ctx, store.SaveLLMsTxt{Row: row}); err != nil {
		return fmt.Errorf("llms.txt: %w", err)
	}
	return nil
}

// queueLLMsLinks queues the URLs the stored llms.txt files list that the
// crawl has not met, so the analysis can check that each answers 200 and
// is indexable. URLs already in the frontier keep their row.
func (e *Engine) queueLLMsLinks(ctx context.Context) error {
	files, err := e.st.LLMsTxtFiles(ctx)
	if err != nil {
		return fmt.Errorf("llms.txt links: %w", err)
	}
	var queue []store.NewURL
	seen := map[int64]bool{}
	for _, f := range files {
		for _, l := range f.Links {
			if l.URLHash == nil || seen[*l.URLHash] {
				continue
			}
			seen[*l.URLHash] = true
			nu, err := url.Parse(l.URL)
			if err != nil {
				continue
			}
			queue = append(queue, e.llmsEntry(nu, l.URL, *l.URLHash))
		}
	}
	if len(queue) == 0 {
		return nil
	}
	if err := e.w.Exec(ctx, store.EnqueueURLs{URLs: queue}); err != nil {
		return fmt.Errorf("llms.txt links: %w", err)
	}
	return nil
}

// llmsEntry is the frontier entry of a URL an llms.txt lists and the crawl
// did not reach: depth 1 (one step from the start host's llms.txt),
// subject to the same scope, depth and filter rules as a link.
func (e *Engine) llmsEntry(nu *url.URL, s string, h int64) store.NewURL {
	n := store.NewURL{URL: s, Hash: h, Host: strings.ToLower(nu.Host), Depth: 1, DiscoveredVia: ViaLLMsTxt, State: store.StateQueued,
		IsInternal: e.internal(nu)}
	switch {
	case !n.IsInternal:
		if !e.cfg.Filters.CheckExternal {
			n.State, n.SkipReason = store.StateSkipped, ptr(SkipExternalNotChecked)
		}
	case e.cfg.Limits.MaxDepth > 0 && n.Depth > e.cfg.Limits.MaxDepth:
		n.State, n.SkipReason = store.StateSkipped, ptr(SkipMaxDepth)
	default:
		if reason := e.filter(s); reason != "" {
			n.State, n.SkipReason = store.StateSkipped, ptr(reason)
		}
	}
	return n
}
