// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// handler serves the main host. Its maps are built once and only read
// afterwards; the rate-limit counters are the only mutable state and are
// guarded by mu.
type handler struct {
	opts   Options
	base   string
	ext    string
	static map[string]resp
	images map[string][]byte

	mu   sync.Mutex
	hits map[string]int
	// seen counts every request by path, for tests that must prove a
	// URL was never requested (Site.Hits).
	seen map[string]int
}

// NewHandler returns the main host's handler. base and ext are the base
// URLs of the main and external hosts, with no trailing slash.
func NewHandler(base, ext string, opts Options) http.Handler { return newHandler(base, ext, opts) }

func newHandler(base, ext string, opts Options) *handler {
	opts = opts.withDefaults()
	h := &handler{opts: opts, base: base, ext: ext, hits: map[string]int{}, seen: map[string]int{}}
	h.static = staticPages()
	for path, r := range h.static {
		r.body = h.expand(r.body)
		for k, vs := range r.header {
			for i, v := range vs {
				vs[i] = string(h.expand([]byte(v)))
			}
			r.header[k] = vs
		}
		h.static[path] = r
	}
	h.images = map[string][]byte{
		"/static/img/logo.png":  solidPNG(64, 64, color.RGBA{R: 200, G: 40, B: 40, A: 255}),
		"/static/img/photo.png": solidPNG(320, 240, color.RGBA{R: 40, G: 120, B: 200, A: 255}),
		"/static/img/large.png": noisePNG(400, 400),
	}
	return h
}

func (h *handler) expand(b []byte) []byte {
	host := strings.TrimPrefix(h.base, "http://")
	port := host[strings.LastIndexByte(host, ':')+1:]
	b = bytes.ReplaceAll(b, []byte(tokBase), []byte(h.base))
	b = bytes.ReplaceAll(b, []byte(tokExt), []byte(h.ext))
	b = bytes.ReplaceAll(b, []byte(tokPort), []byte(port))
	return bytes.ReplaceAll(b, []byte(tokHost), []byte(host))
}

// count records a request for Hits.
func (h *handler) count(path string) {
	h.mu.Lock()
	h.seen[path]++
	h.mu.Unlock()
}

// hitsOf returns how many requests a path received.
func (h *handler) hitsOf(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seen[path]
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Path
	h.count(path)
	switch {
	case strings.HasPrefix(path, "/gen/"):
		h.generated(w, r)
		return
	case path == "/blog/":
		h.blog(w, r)
		return
	case strings.HasPrefix(path, "/slow/"):
		h.slow(w, r)
		return
	case strings.HasPrefix(path, "/large/"):
		h.large(w, r)
		return
	case strings.HasPrefix(path, "/ratelimit/"):
		h.ratelimit(w, r)
		return
	case path == "/markdown/negotiated" || path == "/markdown/no-vary" || path == "/markdown/mismatch":
		h.markdown(w, r)
		return
	case path == "/markdown/throttled":
		// Not linked: answers 429 when asked for Markdown, so the probe
		// must back off and stop.
		if acceptsMarkdown(r) {
			serve(w, r, withHeader(withStatus(htmlResp("<h1>Too many requests</h1>\n"), http.StatusTooManyRequests), "Retry-After", "1"))
			return
		}
		res := htmlResp(doc{title: "Throttled Markdown", desc: "Answers 429 to Accept: text/markdown.", body: markdownHTMLBody()}.render())
		res.body = h.expand(res.body)
		serve(w, r, res)
		return
	case path == "/sitemap_index.xml" || path == "/sitemap.xml" || strings.HasPrefix(path, "/sitemaps/"):
		h.sitemap(w, r)
		return
	}
	if img, ok := h.images[path]; ok {
		serve(w, r, resp{status: http.StatusOK, ctype: "image/png", body: img})
		return
	}
	if res, ok := h.static[path]; ok {
		serve(w, r, res)
		return
	}
	serve(w, r, h.static["/status/404"])
}

func serve(w http.ResponseWriter, r *http.Request, res resp) {
	hdr := w.Header()
	for k, vs := range res.header {
		for _, v := range vs {
			hdr.Add(k, v)
		}
	}
	if res.noCtype {
		hdr["Content-Type"] = nil
	} else if res.ctype != "" {
		hdr.Set("Content-Type", res.ctype)
	}
	hdr.Set("Content-Length", strconv.Itoa(len(res.body)))
	status := res.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(res.body)
	}
}

// page prepares an HTML body, expanding URL tokens.
func (h *handler) page(body string) resp { return htmlResp(string(h.expand([]byte(body)))) }

// generated serves /gen/N: a binary tree of pages for throughput tests.
func (h *handler) generated(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/gen/"))
	if err != nil || n < 0 || n >= h.opts.GeneratedPages || strconv.Itoa(n) != strings.TrimPrefix(r.URL.Path, "/gen/") {
		serve(w, r, h.static["/status/404"])
		return
	}
	var links strings.Builder
	links.WriteString("<ul>\n")
	for _, c := range []int{2*n + 1, 2*n + 2, n + 1} {
		if c < h.opts.GeneratedPages {
			fmt.Fprintf(&links, "<li><a href=\"/gen/%d\">Generated page %d</a></li>\n", c, c)
		}
	}
	links.WriteString("<li><a href=\"/\">Home</a></li>\n</ul>\n")
	body := doc{title: fmt.Sprintf("Generated page %d", n), desc: fmt.Sprintf("Generated page %d of %d.", n, h.opts.GeneratedPages),
		body: fmt.Sprintf("<h1>Generated page %d</h1>\n", n) + para(1000+n, 120) + links.String()}.render()
	serve(w, r, htmlResp(string(h.expand([]byte(body)))))
}

// blog serves the paginated blog index: /blog/ and /blog/?page=2.
func (h *handler) blog(w http.ResponseWriter, r *http.Request) {
	page := r.URL.Query().Get("page")
	var d doc
	switch page {
	case "", "1":
		d = doc{title: "Blog", desc: "Fixture blog, page 1.", head: `<link rel="next" href="{{BASE}}/blog/?page=2">`,
			body: "<h1>Blog</h1>\n<ul><li><a href=\"/blog/post-1\">Post 1</a></li><li><a href=\"/blog/post-2\">Post 2</a></li><li><a href=\"/blog/post-3\">Post 3</a></li></ul>\n<a href=\"/blog/?page=2\" rel=\"next\">Older posts</a>\n" + para(200, 80)}
	case "2":
		d = doc{title: "Blog, page 2", desc: "Fixture blog, page 2.", head: `<link rel="prev" href="{{BASE}}/blog/">`,
			body: "<h1>Blog, page 2</h1>\n<ul><li><a href=\"/blog/post-4\">Post 4</a></li><li><a href=\"/blog/post-5\">Post 5</a></li></ul>\n<a href=\"/blog/\" rel=\"prev\">Newer posts</a>\n" + para(201, 80)}
	default:
		serve(w, r, h.static["/status/404"])
		return
	}
	serve(w, r, htmlResp(string(h.expand([]byte(d.render())))))
}

func (h *handler) slow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wait := func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
	switch r.URL.Path {
	case "/slow/page":
		if wait(h.opts.SlowDelay) {
			serve(w, r, h.page(simple(210, "Slow page", "Answers after a delay.", "")))
		}
	case "/slow/hang":
		if wait(h.opts.HangDelay) {
			serve(w, r, h.page(simple(211, "Hanging page", "Answers only after a very long delay.", "")))
		}
	case "/slow/trickle":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		body := string(h.expand([]byte(simple(212, "Trickled page", "The body arrives in ten parts.", ""))))
		step := (len(body) + 9) / 10
		fl, _ := w.(http.Flusher)
		for i := 0; i < len(body); i += step {
			if i > 0 && !wait(h.opts.SlowDelay/10) {
				return
			}
			_, _ = io.WriteString(w, body[i:min(i+step, len(body))])
			if fl != nil {
				fl.Flush()
			}
		}
	default:
		serve(w, r, h.static["/status/404"])
	}
}

// large streams an HTML body of OversizeBytes without holding it in memory.
func (h *handler) large(w http.ResponseWriter, r *http.Request) {
	chunked := r.URL.Path == "/large/chunked"
	if !chunked && r.URL.Path != "/large/oversized" {
		serve(w, r, h.static["/status/404"])
		return
	}
	head := "<!DOCTYPE html>\n<html><head><title>Oversized page</title></head><body><h1>Oversized page</h1>\n"
	tail := "</body></html>\n"
	filler := "<p>" + strings.ReplaceAll(prose(220, 60), "\n", " ") + "</p>\n"
	total := h.opts.OversizeBytes
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !chunked {
		w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	fl, _ := w.(http.Flusher)
	written := int64(0)
	write := func(s string) bool {
		if rem := total - written; int64(len(s)) > rem {
			s = s[:rem]
		}
		n, err := io.WriteString(w, s)
		written += int64(n)
		return err == nil && written < total
	}
	if !write(head) {
		return
	}
	for written < total-int64(len(tail)) {
		if r.Context().Err() != nil {
			return
		}
		chunk := filler
		if rem := total - int64(len(tail)) - written; int64(len(chunk)) > rem {
			chunk = strings.Repeat(" ", int(rem))
		}
		if !write(chunk) {
			return
		}
		if chunked && fl != nil {
			fl.Flush()
		}
	}
	write(tail)
}

// ratelimit serves 429 and 503 responses with Retry-After.
func (h *handler) ratelimit(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ratelimit/always":
		serve(w, r, withHeader(withStatus(htmlResp("<h1>Too many requests</h1>\n"), http.StatusTooManyRequests), "Retry-After", "1"))
	case "/ratelimit/once":
		h.mu.Lock()
		h.hits[r.URL.Path]++
		n := h.hits[r.URL.Path]
		h.mu.Unlock()
		if n == 1 {
			serve(w, r, withHeader(withStatus(htmlResp("<h1>Too many requests</h1>\n"), http.StatusTooManyRequests), "Retry-After", "1"))
			return
		}
		serve(w, r, h.page(simple(230, "Rate limited once", "Answers 429 to the first request, then 200.", "")))
	case "/ratelimit/http-date":
		// A fixed date in the past: retry immediately, deterministically.
		serve(w, r, withHeader(withStatus(htmlResp("<h1>Service unavailable</h1>\n"), http.StatusServiceUnavailable), "Retry-After", "Wed, 21 Oct 2015 07:28:00 GMT"))
	default:
		serve(w, r, h.static["/status/404"])
	}
}

// acceptsMarkdown reports whether the Accept header lists text/markdown.
func acceptsMarkdown(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept"), ",") {
		mt := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if strings.EqualFold(mt, "text/markdown") {
			return true
		}
	}
	return false
}

// markdown serves pages that negotiate Markdown on Accept: text/markdown.
func (h *handler) markdown(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	vary := path != "/markdown/no-vary"
	md := markdownTwin()
	if path == "/markdown/mismatch" {
		md = "# Markdown negotiation\n\nOnly a fragment of the HTML content.\n"
	}
	var res resp
	if acceptsMarkdown(r) {
		res = resp{status: http.StatusOK, ctype: "text/markdown; charset=utf-8", body: []byte(md)}
		res = withHeader(res, "X-Markdown-Tokens", strconv.Itoa(len(strings.Fields(md))))
	} else {
		head := ""
		if path == "/markdown/negotiated" {
			head = `<link rel="alternate" type="text/markdown" href="/markdown/negotiated.md">`
		}
		body := markdownHTMLBody()
		res = htmlResp(doc{title: "Markdown negotiation", desc: "Serves Markdown for Accept: text/markdown.", head: head, body: body}.render())
		res.body = h.expand(res.body)
	}
	if vary {
		res = withHeader(res, "Vary", "Accept")
	}
	serve(w, r, res)
}

func (h *handler) sitemap(w http.ResponseWriter, r *http.Request) {
	xmlResp := func(s string) resp {
		return resp{status: http.StatusOK, ctype: "application/xml; charset=utf-8", body: h.expand([]byte(s))}
	}
	urlset := func(entries ...string) string {
		return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
` + strings.Join(entries, "") + "</urlset>\n"
	}
	entry := func(loc, lastmod string) string {
		e := "<url><loc>" + loc + "</loc>"
		if lastmod != "" {
			e += "<lastmod>" + lastmod + "</lastmod>"
		}
		return e + "</url>\n"
	}
	switch r.URL.Path {
	case "/sitemap_index.xml":
		huge := ""
		if h.opts.HugeSitemap {
			huge = "<sitemap><loc>{{BASE}}/sitemaps/huge.xml.gz</loc></sitemap>\n"
		}
		serve(w, r, xmlResp(`<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
<sitemap><loc>{{BASE}}/sitemaps/pages.xml</loc><lastmod>2026-11-01</lastmod></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/blog.xml</loc></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/intl.xml</loc></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/gen.xml.gz</loc></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/missing.xml</loc></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/malformed.xml</loc></sitemap>
<sitemap><loc>{{BASE}}/sitemaps/empty.xml</loc></sitemap>
`+huge+`</sitemapindex>
`))
	case "/sitemap.xml", "/sitemaps/pages.xml":
		serve(w, r, xmlResp(urlset(
			entry("{{BASE}}/", "2026-11-01"),
			entry("{{BASE}}/about", "2026-10-01T12:00:00+00:00"),
			entry("{{BASE}}/products/", ""),
			entry("{{BASE}}/products/widget-a", ""),
			entry("{{BASE}}/products/widget-b", ""),
			entry("{{BASE}}/status/404", ""),
			entry("{{BASE}}/redirect/301", ""),
			entry("{{BASE}}/noindex/meta", ""),
			entry("{{BASE}}/canonical/to-target", ""),
			entry("{{BASE}}/private/secret", ""),
			entry("{{BASE}}/orphan/in-sitemap-only", "2026-09-30"),
			entry("{{EXT}}/ok", ""),
		)))
	case "/sitemaps/blog.xml":
		serve(w, r, xmlResp(urlset(
			entry("{{BASE}}/blog/", ""),
			entry("{{BASE}}/blog/post-1", "2026-01-01"),
			entry("{{BASE}}/blog/post-2", "2026-02-01"),
			entry("{{BASE}}/blog/post-3", "not-a-date"),
		)))
	case "/sitemaps/intl.xml":
		alt := func(lang, href string) string {
			return `<xhtml:link rel="alternate" hreflang="` + lang + `" href="` + href + `"/>`
		}
		a := "{{BASE}}/intl/sitemap-a"
		b := "{{BASE}}/intl/sitemap-b"
		serve(w, r, xmlResp(urlset(
			"<url><loc>"+a+"</loc>"+alt("en", a)+alt("nl", b)+"</url>\n",
			"<url><loc>"+b+"</loc>"+alt("nl", b)+alt("en", a)+"</url>\n",
		)))
	case "/sitemaps/gen.xml.gz":
		var entries []string
		for i := range h.opts.GeneratedPages {
			entries = append(entries, entry(fmt.Sprintf("{{BASE}}/gen/%d", i), ""))
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(h.expand([]byte(urlset(entries...))))
		_ = zw.Close()
		serve(w, r, resp{status: http.StatusOK, ctype: "application/gzip", body: buf.Bytes()})
	case "/sitemaps/empty.xml":
		serve(w, r, xmlResp(urlset()))
	case "/sitemaps/huge.xml.gz":
		// One more entry than the protocol allows, all naming one page,
		// so a crawl reads exactly 50,000 and records the cut. It is
		// gzipped, so it stays small on the wire.
		entries := make([]string, 50001)
		for i := range entries {
			entries[i] = entry("{{BASE}}/about", "")
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(h.expand([]byte(urlset(entries...))))
		_ = zw.Close()
		serve(w, r, resp{status: http.StatusOK, ctype: "application/gzip", body: buf.Bytes()})
	case "/sitemaps/malformed.xml":
		serve(w, r, xmlResp("<?xml version=\"1.0\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\"><url><loc>{{BASE}}/about</loc></url><url><loc>\n"))
	default:
		serve(w, r, h.static["/status/404"])
	}
}

// NewExternalHandler returns the handler of the external host, which
// stands in for third-party sites.
func NewExternalHandler(base, ext string, opts Options) http.Handler {
	opts = opts.withDefaults()
	exp := func(s string) []byte {
		s = strings.ReplaceAll(s, tokBase, base)
		return []byte(strings.ReplaceAll(s, tokExt, ext))
	}
	pages := map[string]resp{
		"/":              htmlResp(string(exp(simple(300, "Partner home", "The external host's home page.", `<a href="/ok">OK page</a>`)))),
		"/ok":            htmlResp(string(exp(simple(301, "Partner page", "An external page that links further.", `<a href="/deeper">Deeper page</a> <a href="{{BASE}}/about">Back to the fixture</a>`)))),
		"/deeper":        htmlResp(string(exp(simple(302, "Deeper partner page", "Must never be crawled: external links are checked, not followed.", "")))),
		"/404":           withStatus(htmlResp(string(exp(simple(303, "Partner not found", "Missing.", "")))), http.StatusNotFound),
		"/500":           withStatus(htmlResp(string(exp(simple(304, "Partner error", "Failing.", "")))), http.StatusInternalServerError),
		"/redirect":      withHeader(resp{status: http.StatusMovedPermanently, ctype: "text/html; charset=utf-8", body: []byte("Moved\n")}, "Location", "/ok"),
		"/robots.txt":    {status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte(externalRobotsTxt)},
		"/llms.txt":      {status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte("partner links without a title\nhttp://example.invalid/\n")},
		"/img/photo.png": {status: http.StatusOK, ctype: "image/png", body: solidPNG(32, 32, color.RGBA{G: 160, A: 255})},
	}
	notFound := pages["/404"]
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			t := time.NewTimer(opts.SlowDelay)
			defer t.Stop()
			select {
			case <-r.Context().Done():
				return
			case <-t.C:
			}
			serve(w, r, htmlResp(string(exp(simple(305, "Slow partner page", "Answers after a delay.", "")))))
			return
		}
		if res, ok := pages[r.URL.Path]; ok {
			serve(w, r, res)
			return
		}
		serve(w, r, notFound)
	})
}

func solidPNG(wd, ht int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, wd, ht))
	for y := range ht {
		for x := range wd {
			img.Set(x, y, c)
		}
	}
	return encodePNG(img)
}

// noisePNG is deterministic but incompressible, so the file is large
// (about 480 KB at 400x400).
func noisePNG(wd, ht int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, wd, ht))
	x := uint32(2463534242)
	for i := range img.Pix {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		img.Pix[i] = byte(x)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(fmt.Sprintf("fixture: encode png: %v", err)) // in-memory encode of a valid image cannot fail
	}
	return buf.Bytes()
}
