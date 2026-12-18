// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func fastOptions() *Options {
	return &Options{SlowDelay: 50 * time.Millisecond, HangDelay: 2 * time.Second, OversizeBytes: 64 << 10, GeneratedPages: 20, HugeSitemap: true}
}

// client never follows redirects, so tests see each hop.
func client() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type got struct {
	status int
	header http.Header
	body   []byte
}

func get(t *testing.T, url string, hdr ...string) got {
	t.Helper()
	return do(t, http.MethodGet, url, hdr...)
}

func do(t *testing.T, method, url string, hdr ...string) got {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, nil)
	require.NoError(t, err)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := client().Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return got{status: res.StatusCode, header: res.Header, body: b}
}

func TestEveryCaseHasRoutes(t *testing.T) {
	byCase := map[string]int{}
	for _, r := range Routes() {
		byCase[r.Case]++
	}
	for _, c := range Cases() {
		require.Positive(t, byCase[c], "case %q has no route", c)
	}
	for c := range byCase {
		require.Contains(t, Cases(), c, "route case %q is not in Cases()", c)
	}
}

func TestRoutesAnswerWithExpectedStatus(t *testing.T) {
	s := NewServer(t, fastOptions())
	for _, r := range Routes() {
		base := s.URL
		if r.Host == ExternalHost {
			base = s.ExternalURL
		}
		g := get(t, base+r.Path)
		require.Equal(t, r.Status, g.status, "%s %s", r.Case, r.Path)
	}
}

func TestHomeLinksResolve(t *testing.T) {
	s := NewServer(t, fastOptions())
	home := get(t, s.URL+"/")
	require.Equal(t, http.StatusOK, home.status)
	hrefs := regexp.MustCompile(`href="(/[^"]*)"`).FindAllStringSubmatch(string(home.body), -1)
	require.Greater(t, len(hrefs), 60)
	for _, m := range hrefs {
		path := strings.ReplaceAll(m[1], "&amp;", "&")
		// A crawler resolves dot segments before requesting (RFC 3986
		// section 5.2.4), so the raw form is not requested here.
		if strings.HasPrefix(path, "//") || strings.Contains(path, "..") {
			continue
		}
		g := get(t, s.URL+path)
		require.NotEqual(t, http.StatusNotFound, g.status, "home links to missing %s", path)
	}
}

func TestTokensAreExpanded(t *testing.T) {
	s := NewServer(t, fastOptions())
	for _, r := range Routes() {
		if r.Path == "/large/oversized" || r.Path == "/large/chunked" || strings.HasSuffix(r.Path, ".gz") || strings.HasSuffix(r.Path, ".png") {
			continue
		}
		base := s.URL
		if r.Host == ExternalHost {
			base = s.ExternalURL
		}
		g := get(t, base+r.Path)
		require.NotContains(t, string(g.body), "{{", r.Path)
		for _, vs := range g.header {
			for _, v := range vs {
				require.NotContains(t, v, "{{", r.Path)
			}
		}
	}
}

func TestDeterministicAcrossInstances(t *testing.T) {
	a := NewServer(t, fastOptions())
	b := NewServer(t, fastOptions())
	norm := func(s *Site, body []byte) string {
		out := strings.ReplaceAll(string(body), s.URL, "BASE")
		out = strings.ReplaceAll(out, s.ExternalURL, "EXT")
		out = strings.ReplaceAll(out, strings.TrimPrefix(s.URL, "http://"), "HOST")
		return strings.ReplaceAll(out, s.URL[strings.LastIndexByte(s.URL, ':'):]+"/", ":PORT/")
	}
	for _, r := range Routes() {
		if r.Host != MainHost || strings.HasPrefix(r.Path, "/slow/") {
			continue
		}
		ga, gb := get(t, a.URL+r.Path), get(t, b.URL+r.Path)
		if r.Path == "/sitemaps/gen.xml.gz" || r.Path == "/sitemaps/huge.xml.gz" {
			// The compressed bytes embed the port, so compare the XML.
			ga.body, gb.body = gunzip(t, ga.body), gunzip(t, gb.body)
		}
		require.Equal(t, norm(a, ga.body), norm(b, gb.body), r.Path)
		require.Equal(t, ga.status, gb.status, r.Path)
	}
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	require.NoError(t, err)
	out, err := io.ReadAll(zr)
	require.NoError(t, err)
	return out
}

func TestRobotsTxt(t *testing.T) {
	s := NewServer(t, fastOptions())
	g := get(t, s.URL+"/robots.txt")
	body := string(g.body)
	require.Contains(t, g.header.Get("Content-Type"), "text/plain")
	for _, want := range []string{
		"Disallow: /*?sessionid=", "Disallow: /*.pdf$", "Allow: /blog/drafts/public$",
		"User-agent: GPTBot", "User-agent: OAI-SearchBot", "User-agent: ClaudeBot", "User-agent: Google-Extended",
		"User-agent: PerplexityBot\nUser-agent: CCBot", "Content-Signal: search=yes, ai-input=yes, ai-train=no",
		"Content-Usage: train-ai=n", "Sitemap: " + s.URL + "/sitemap_index.xml",
	} {
		require.Contains(t, body, want)
	}
}

type sitemapIndex struct {
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

type urlset struct {
	URLs []struct {
		Loc   string `xml:"loc"`
		Links []struct {
			Hreflang string `xml:"hreflang,attr"`
			Href     string `xml:"href,attr"`
		} `xml:"http://www.w3.org/1999/xhtml link"`
	} `xml:"url"`
}

func TestSitemaps(t *testing.T) {
	s := NewServer(t, fastOptions())
	var idx sitemapIndex
	require.NoError(t, xml.Unmarshal(get(t, s.URL+"/sitemap_index.xml").body, &idx))
	require.Len(t, idx.Sitemaps, 8)
	for _, sm := range idx.Sitemaps {
		require.True(t, strings.HasPrefix(sm.Loc, s.URL+"/sitemaps/"), sm.Loc)
	}

	var pages urlset
	require.NoError(t, xml.Unmarshal(get(t, s.URL+"/sitemaps/pages.xml").body, &pages))
	locs := map[string]bool{}
	for _, u := range pages.URLs {
		locs[u.Loc] = true
	}
	require.True(t, locs[s.URL+"/orphan/in-sitemap-only"], "orphan listed")
	require.True(t, locs[s.URL+"/status/404"], "non-200 listed")
	require.True(t, locs[s.ExternalURL+"/ok"], "off-host URL listed")
	require.False(t, locs[s.URL+"/contact"], "a crawled page is missing from the sitemap")

	var gen urlset
	require.NoError(t, xml.Unmarshal(gunzip(t, get(t, s.URL+"/sitemaps/gen.xml.gz").body), &gen))
	require.Len(t, gen.URLs, 20)

	var intl urlset
	require.NoError(t, xml.Unmarshal(get(t, s.URL+"/sitemaps/intl.xml").body, &intl))
	require.Len(t, intl.URLs, 2)
	require.Len(t, intl.URLs[0].Links, 2)

	var broken urlset
	require.Error(t, xml.Unmarshal(get(t, s.URL+"/sitemaps/malformed.xml").body, &broken))
}

func TestRedirects(t *testing.T) {
	s := NewServer(t, fastOptions())
	chain := []string{"/redirect/chain-1", "/redirect/chain-2", "/redirect/chain-3"}
	want := []string{"/redirect/chain-2", "/redirect/chain-3", s.URL + "/redirect/final"}
	for i, p := range chain {
		require.Equal(t, want[i], get(t, s.URL+p).header.Get("Location"))
	}
	require.Equal(t, "/redirect/loop-b", get(t, s.URL+"/redirect/loop-a").header.Get("Location"))
	require.Equal(t, "/redirect/loop-a", get(t, s.URL+"/redirect/loop-b").header.Get("Location"))
	require.Equal(t, s.ExternalURL+"/ok", get(t, s.URL+"/redirect/external").header.Get("Location"))
	require.Empty(t, get(t, s.URL+"/redirect/no-location").header.Get("Location"))

	// Following too-many walks 12 hops before reaching a page.
	p, hops := "/redirect/too-many", 0
	for ; hops < 20; hops++ {
		g := get(t, s.URL+p)
		if g.status == http.StatusOK {
			break
		}
		p = g.header.Get("Location")
	}
	require.Equal(t, 12, hops)
}

func TestCanonicalAndRobotsHeaders(t *testing.T) {
	s := NewServer(t, fastOptions())
	require.Equal(t, "<"+s.URL+"/canonical/target>; rel=\"canonical\"", get(t, s.URL+"/canonical/header").header.Get("Link"))
	require.Equal(t, "noindex", get(t, s.URL+"/noindex/header").header.Get("X-Robots-Tag"))
	require.Equal(t, "otherbot: noindex", get(t, s.URL+"/noindex/header-other-bot").header.Get("X-Robots-Tag"))
	require.Contains(t, string(get(t, s.URL+"/canonical/to-target").body), `<link rel="canonical" href="`+s.URL+"/canonical/target\">")
	require.Contains(t, string(get(t, s.URL+"/noindex/meta").body), `<meta name="robots" content="noindex">`)
}

func TestHreflang(t *testing.T) {
	s := NewServer(t, fastOptions())
	en := string(get(t, s.URL+"/intl/en/").body)
	fr := string(get(t, s.URL+"/intl/fr/").body)
	de := string(get(t, s.URL+"/intl/de/").body)
	require.Contains(t, en, `hreflang="fr" href="`+s.URL+"/intl/fr/")
	require.Contains(t, fr, `hreflang="en" href="`+s.URL+"/intl/en/")
	require.Contains(t, de, `hreflang="en" href="`+s.URL+"/intl/en/")
	require.NotContains(t, en, `hreflang="de"`, "en must not return the link from de")
	require.Contains(t, get(t, s.URL+"/intl/header").header.Get("Link"), `hreflang="es"`)
}

func TestDuplicates(t *testing.T) {
	s := NewServer(t, fastOptions())
	require.Equal(t, get(t, s.URL+"/dup/page-1").body, get(t, s.URL+"/dup/page-2").body)
	require.Equal(t, get(t, s.URL+"/dup/page-1").body, get(t, s.URL+"/dup/page-1?sort=asc").body)
	require.NotEqual(t, get(t, s.URL+"/dup/page-1").body, get(t, s.URL+"/dup/same-title").body)
}

func TestEncodings(t *testing.T) {
	s := NewServer(t, fastOptions())
	l := get(t, s.URL+"/charset/latin1")
	require.Equal(t, "text/html; charset=ISO-8859-1", l.header.Get("Content-Type"))
	require.False(t, utf8.Valid(l.body), "latin1 body must not be valid UTF-8")
	require.Contains(t, string(l.body), "Caf\xe9")

	w := get(t, s.URL+"/charset/windows-1252")
	require.Equal(t, "text/html", w.header.Get("Content-Type"))
	require.Contains(t, string(w.body), `<meta charset="windows-1252">`)
	require.True(t, bytes.Contains(w.body, []byte{0x93}) && bytes.Contains(w.body, []byte{0x80}))

	sj := get(t, s.URL+"/charset/shift-jis")
	require.True(t, bytes.Contains(sj.body, []byte{0x93, 0xFA, 0x96, 0x7B, 0x8C, 0xEA}))
	require.True(t, bytes.HasPrefix(get(t, s.URL+"/charset/utf8-bom").body, []byte{0xEF, 0xBB, 0xBF}))
}

func TestMalformedContentTypes(t *testing.T) {
	s := NewServer(t, fastOptions())
	require.Empty(t, get(t, s.URL+"/malformed/no-content-type").header.Get("Content-Type"))
	require.Equal(t, "text/plain; charset=utf-8", get(t, s.URL+"/malformed/text-plain").header.Get("Content-Type"))
	require.Contains(t, string(get(t, s.URL+"/malformed/nul-bytes").body), "\x00")
}

func TestOversized(t *testing.T) {
	s := NewServer(t, fastOptions())
	o := get(t, s.URL+"/large/oversized")
	require.Len(t, o.body, 64<<10)
	require.Equal(t, "65536", o.header.Get("Content-Length"))
	require.True(t, bytes.HasSuffix(o.body, []byte("</html>\n")))
	c := get(t, s.URL+"/large/chunked")
	require.Len(t, c.body, 64<<10)
	require.Empty(t, c.header.Get("Content-Length"))
	require.Equal(t, int64(21<<20), DefaultOptions().OversizeBytes, "default exceeds the 20 MB response limit")
}

func TestSlowAndHang(t *testing.T) {
	s := NewServer(t, fastOptions())
	start := time.Now()
	require.Equal(t, http.StatusOK, get(t, s.URL+"/slow/page").status)
	require.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond)

	tr := get(t, s.URL+"/slow/trickle")
	require.Contains(t, string(tr.body), "</html>")

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/slow/hang", nil)
	require.NoError(t, err)
	res, err := client().Do(req)
	if err == nil {
		res.Body.Close()
	}
	require.Error(t, err, "hang must outlast a short client timeout")
}

func TestRateLimit(t *testing.T) {
	s := NewServer(t, fastOptions())
	first := get(t, s.URL+"/ratelimit/once")
	require.Equal(t, http.StatusTooManyRequests, first.status)
	require.Equal(t, "1", first.header.Get("Retry-After"))
	require.Equal(t, http.StatusOK, get(t, s.URL+"/ratelimit/once").status)
	require.Equal(t, http.StatusTooManyRequests, get(t, s.URL+"/ratelimit/always").status)
	_, err := http.ParseTime(get(t, s.URL+"/ratelimit/http-date").header.Get("Retry-After"))
	require.NoError(t, err)

	// A fresh instance starts again with a 429: crawls stay reproducible.
	s2 := NewServer(t, fastOptions())
	require.Equal(t, http.StatusTooManyRequests, get(t, s2.URL+"/ratelimit/once").status)
}

func TestJavaScriptPages(t *testing.T) {
	s := NewServer(t, fastOptions())
	app := string(get(t, s.URL+"/js/app").body)
	require.Contains(t, app, `<div id="root"></div>`)
	require.NotContains(t, app, "<h1>", "raw HTML has no content")
	require.Contains(t, string(get(t, s.URL+"/static/app.js").body), "document.title")
	cc := string(get(t, s.URL+"/js/canonical-change").body)
	require.Contains(t, cc, "<title>Raw title before rendering</title>")
	require.Contains(t, cc, s.URL+"/canonical/target", "script rewrites the canonical")
	var api map[string]string
	require.NoError(t, json.Unmarshal(get(t, s.URL+"/api/content.json").body, &api))
}

func TestMarkdownNegotiation(t *testing.T) {
	s := NewServer(t, fastOptions())
	html := get(t, s.URL+"/markdown/negotiated")
	require.Contains(t, html.header.Get("Content-Type"), "text/html")
	require.Equal(t, "Accept", html.header.Get("Vary"))
	require.Contains(t, string(html.body), `type="text/markdown" href="/markdown/negotiated.md"`)

	md := get(t, s.URL+"/markdown/negotiated", "Accept", "text/markdown, text/html;q=0.9")
	require.Equal(t, "text/markdown; charset=utf-8", md.header.Get("Content-Type"))
	require.Equal(t, "Accept", md.header.Get("Vary"))
	require.NotEmpty(t, md.header.Get("X-Markdown-Tokens"))
	require.True(t, strings.HasPrefix(string(md.body), "# Markdown negotiation"))

	nv := get(t, s.URL+"/markdown/no-vary", "Accept", "text/markdown")
	require.Contains(t, nv.header.Get("Content-Type"), "text/markdown")
	require.Empty(t, nv.header.Get("Vary"))

	ho := get(t, s.URL+"/markdown/html-only", "Accept", "text/markdown")
	require.Contains(t, ho.header.Get("Content-Type"), "text/html")
}

func TestLLMSTxt(t *testing.T) {
	s := NewServer(t, fastOptions())
	body := string(get(t, s.URL+"/llms.txt").body)
	require.True(t, strings.HasPrefix(body, "# Acme Widgets\n"))
	require.Contains(t, body, "\n> ")
	require.Contains(t, body, "("+s.URL+"/status/404)")
	ext := string(get(t, s.ExternalURL+"/llms.txt").body)
	require.False(t, strings.HasPrefix(ext, "# "), "external llms.txt is malformed on purpose")
}

func TestStructuredData(t *testing.T) {
	s := NewServer(t, fastOptions())
	re := regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	for path, valid := range map[string]bool{"/structured/article": true, "/structured/product": true, "/structured/graph": true, "/structured/invalid-json": false} {
		blocks := re.FindAllStringSubmatch(string(get(t, s.URL+path).body), -1)
		require.NotEmpty(t, blocks, path)
		for _, b := range blocks {
			var v any
			require.Equal(t, valid, json.Unmarshal([]byte(b[1]), &v) == nil, path)
		}
	}
	require.Empty(t, re.FindAllString(string(get(t, s.URL+"/structured/none").body), -1))
}

func TestImages(t *testing.T) {
	s := NewServer(t, fastOptions())
	g := string(get(t, s.URL+"/images/gallery").body)
	require.Contains(t, g, `<img src="/static/img/photo.png">`, "an image without alt")
	require.Contains(t, g, `alt="Acme logo"`)
	large := get(t, s.URL+"/static/img/large.png")
	require.Greater(t, len(large.body), 400_000)
	cfg, err := png.DecodeConfig(bytes.NewReader(large.body))
	require.NoError(t, err)
	require.Equal(t, 400, cfg.Width)
}

func TestExternalHost(t *testing.T) {
	s := NewServer(t, fastOptions())
	require.NotEqual(t, s.URL, s.ExternalURL)
	ok := string(get(t, s.ExternalURL+"/ok").body)
	require.Contains(t, ok, `href="/deeper"`)
	require.Contains(t, ok, s.URL+"/about")
	require.Contains(t, string(get(t, s.URL+"/links/external").body), s.ExternalURL+"/ok")
}

func TestGeneratedPages(t *testing.T) {
	s := NewServer(t, fastOptions())
	require.Contains(t, string(get(t, s.URL+"/gen/0").body), `href="/gen/1"`)
	require.Equal(t, http.StatusOK, get(t, s.URL+"/gen/19").status)
	require.Equal(t, http.StatusNotFound, get(t, s.URL+"/gen/20").status)
	require.Equal(t, http.StatusNotFound, get(t, s.URL+"/gen/01").status)
	require.Equal(t, http.StatusNotFound, get(t, s.URL+"/gen/x").status)
}

func TestMethods(t *testing.T) {
	s := NewServer(t, fastOptions())
	h := do(t, http.MethodHead, s.URL+"/about")
	require.Equal(t, http.StatusOK, h.status)
	require.Empty(t, h.body)
	require.Equal(t, http.StatusMethodNotAllowed, do(t, http.MethodPost, s.URL+"/about").status)
}

func TestStartFixedAddress(t *testing.T) {
	s, err := Start(context.Background(), *fastOptions(), "127.0.0.1:0", "127.0.0.1:0")
	require.NoError(t, err)
	defer s.Close()
	require.Equal(t, http.StatusOK, get(t, s.URL+"/").status)
	_, err = Start(context.Background(), Options{}, "256.0.0.1:1", "")
	require.Error(t, err)
}
