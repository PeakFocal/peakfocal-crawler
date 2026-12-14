// SPDX-License-Identifier: Apache-2.0

package parse

import (
	"context"
	"io"
	"math/bits"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

func mustParse(t *testing.T, base, doc string) *PageData {
	t.Helper()
	u, err := url.Parse(base)
	require.NoError(t, err)
	p, err := Parse(context.Background(), strings.NewReader(doc), u, SourceRaw)
	require.NoError(t, err)
	return p
}

const page = `<!DOCTYPE html><html lang="en-GB"><head>
<meta charset="UTF-8">
<title> My  page </title>
<meta name="description" content="A  description.">
<meta name="robots" content="noindex, nofollow">
<meta name="googlebot" content="nosnippet">
<link rel="canonical" href="/canonical">
<link rel="alternate" hreflang="fr" href="/fr/">
<link rel="alternate" type="text/markdown" href="/page.md">
<link rel="next" href="?page=2">
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[{"@type":"Organization"},{"@type":["WebSite","Thing"]}]}</script>
<script type="application/ld+json">{"broken": </script>
</head><body>
<header><a href="/">Home</a></header>
<nav><a href="/about#team" rel="NoFollow ugc">About us</a></nav>
<main><h1>Main heading</h1><h2>Sub</h2>
<p>One two three four five.</p>
<a href="https://other.example/x"><img src="/logo.png" alt=" Logo  text " width="64" height="32"></a>
<img src="/no-alt.png">
<a href="mailto:a@b.c">Mail</a>
<div itemscope itemtype="https://schema.org/Recipe"><span itemprop="name">Cake</span><div itemprop="author" itemscope itemtype="https://schema.org/Person"></div></div>
<div vocab="https://schema.org/" typeof="Person"><span property="name">Ada</span></div>
<link rel="canonical" href="/body-canonical">
<script>var hidden = "not counted";</script>
</main>
<footer><a href="/privacy" rel="sponsored">Privacy</a></footer>
</body></html>`

func TestParseFields(t *testing.T) {
	p := mustParse(t, "http://h.test/dir/page", page)
	require.Equal(t, SourceRaw, p.Source)
	require.Equal(t, "en-GB", p.Lang)
	require.Equal(t, "utf-8", p.Charset)
	require.Equal(t, "My page", p.Title)
	require.Equal(t, "A description.", p.MetaDescription)
	require.Equal(t, []string{"http://h.test/canonical"}, p.Canonicals)
	require.Equal(t, []string{"http://h.test/body-canonical"}, p.BodyCanonicals)
	require.Equal(t, []RobotsMeta{{Name: "robots", Content: "noindex, nofollow"}, {Name: "googlebot", Content: "nosnippet"}}, p.Robots)
	require.Equal(t, []Hreflang{{Lang: "fr", Href: "http://h.test/fr/"}}, p.Hreflang)
	require.Equal(t, []string{"http://h.test/page.md"}, p.MarkdownAlternates)
	require.Equal(t, "http://h.test/dir/page?page=2", p.Pagination.Next)
	require.Equal(t, []Heading{{1, "Main heading"}, {2, "Sub"}}, p.Headings)
	require.Equal(t, []string{"Main heading"}, p.H1s())
}

func TestParseLinks(t *testing.T) {
	p := mustParse(t, "http://h.test/dir/page", page)
	require.Len(t, p.Links, 5)
	home, about, ext, mail, privacy := p.Links[0], p.Links[1], p.Links[2], p.Links[3], p.Links[4]
	require.Equal(t, PositionHeader, home.Position)
	require.Equal(t, "http://h.test/about", about.URL, "fragment removed")
	require.Equal(t, PositionNav, about.Position)
	require.True(t, about.Nofollow)
	require.True(t, about.UGC)
	require.Equal(t, "nofollow ugc", about.Rel)
	require.Equal(t, PositionMain, ext.Position)
	require.Equal(t, "Logo text", ext.ImageAlt)
	require.Equal(t, "", ext.Anchor)
	require.Equal(t, "mailto", mail.Scheme)
	require.Equal(t, PositionFooter, privacy.Position)
	require.True(t, privacy.Sponsored)
	require.False(t, privacy.Nofollow)
}

func TestParseImagesAndText(t *testing.T) {
	p := mustParse(t, "http://h.test/dir/page", page)
	require.Len(t, p.Images, 2)
	require.Equal(t, Image{Src: "http://h.test/logo.png", Alt: "Logo text", HasAlt: true, Width: 64, Height: 32, InLink: true}, p.Images[0])
	require.False(t, p.Images[1].HasAlt)
	require.False(t, p.Images[1].InLink)
	require.NotContains(t, strings.Join(strings.Fields(p.Title), " "), "hidden")
	// Visible words: Home About us Main heading Sub One two three four five. Mail Cake Ada Privacy
	require.Equal(t, 15, p.WordCount)
	require.Len(t, p.ContentHash, 16)
}

func TestParseStructuredData(t *testing.T) {
	p := mustParse(t, "http://h.test/", page)
	require.Len(t, p.StructuredData, 4)
	ld := p.StructuredData[0]
	require.Equal(t, FormatJSONLD, ld.Format)
	require.True(t, ld.ParseOK)
	require.Equal(t, []string{"Organization", "Thing", "WebSite"}, ld.Types)
	require.False(t, p.StructuredData[1].ParseOK)
	require.NotEmpty(t, p.StructuredData[1].ParseError)
	require.Equal(t, StructuredBlock{Format: FormatMicrodata, Types: []string{"https://schema.org/Recipe"}, ParseOK: true}, p.StructuredData[2], "nested itemprop item is not a separate block")
	require.Equal(t, FormatRDFa, p.StructuredData[3].Format)
}

func TestParseMissingAndDuplicated(t *testing.T) {
	p := mustParse(t, "http://h.test/", "<html><head><title>A</title><title>B</title><meta name=description content=x><meta name=description content=y></head><body><h1>1</h1><h1>2</h1></body></html>")
	require.Equal(t, "A", p.Title)
	require.Equal(t, []string{"A", "B"}, p.Titles)
	require.Equal(t, []string{"x", "y"}, p.Descriptions)
	require.Len(t, p.H1s(), 2)

	empty := mustParse(t, "http://h.test/", "<html><body><p>no head</p></body></html>")
	require.Empty(t, empty.Titles)
	require.Empty(t, empty.Title)
	require.Empty(t, empty.Canonicals)
	require.Empty(t, empty.Robots)
	require.Equal(t, 2, empty.WordCount)
}

func TestContentHashIgnoresWhitespaceOnly(t *testing.T) {
	a := mustParse(t, "http://h.test/", "<p>one   two\nthree</p>")
	b := mustParse(t, "http://h.test/", "<div><p>one two</p> three</div>")
	c := mustParse(t, "http://h.test/", "<p>one two four</p>")
	require.Equal(t, a.ContentHash, b.ContentHash)
	require.NotEqual(t, a.ContentHash, c.ContentHash)
}

func TestParseCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	u, _ := url.Parse("http://h.test/")
	_, err := Parse(ctx, strings.NewReader("<p>x</p>"), u, SourceRaw)
	require.ErrorIs(t, err, context.Canceled)
}

// TestFixturePages parses fixture pages that later phases rely on.
func TestFixturePages(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 5})
	get := func(path string) *PageData {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, site.URL+path, nil)
		require.NoError(t, err)
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		u, _ := url.Parse(site.URL + path)
		p, err := Parse(context.Background(), strings.NewReader(string(body)), u, SourceRaw)
		require.NoError(t, err)
		return p
	}
	home := get("/")
	require.Greater(t, len(home.Links), 80)
	require.Equal(t, site.URL+"/about", home.Links[1].URL)

	require.Empty(t, get("/onpage/no-title").Titles)
	require.Len(t, get("/onpage/two-titles").Titles, 2)
	require.Len(t, get("/onpage/multiple-h1").H1s(), 3)
	require.Equal(t, []string{site.URL + "/canonical/target"}, get("/canonical/to-target").Canonicals)
	require.Len(t, get("/canonical/multiple").Canonicals, 2)
	require.Equal(t, []string{site.URL + "/canonical/target"}, get("/canonical/in-body").BodyCanonicals)
	require.Equal(t, "noindex", get("/noindex/meta").Robots[0].Content)
	require.True(t, get("/noindex/in-body").Robots[0].InBody)
	require.Len(t, get("/intl/en/").Hreflang, 3)
	js := get("/js/app")
	require.Empty(t, js.Title)
	require.Empty(t, js.Headings, "raw HTML of a client-side app has no content")
	require.Equal(t, site.URL+"/blog/?page=2", get("/blog/").Pagination.Next)
	sd := get("/structured/product").StructuredData
	require.Len(t, sd, 2)
	require.False(t, get("/structured/invalid-json").StructuredData[0].ParseOK)

	// Malformed markup still yields fields.
	un := get("/malformed/unclosed")
	require.Equal(t, "Unclosed tags", un.Title)
	require.NotEmpty(t, un.H1s())
	require.Equal(t, "Title in body", get("/malformed/head-in-body").Title)
}

func TestSimHash(t *testing.T) {
	words := strings.Fields("the quick brown fox jumps over the lazy dog near the river bank today while birds sing loudly in the tall green trees")
	a := SimHash(words)
	assert.Equal(t, a, SimHash(words), "deterministic")
	changed := append([]string{"Changed"}, words...)
	assert.LessOrEqual(t, bits.OnesCount64(a^SimHash(changed)), 8, "one extra word moves few bits")
	other := strings.Fields("completely different text about databases indexes queries and transactions with locks and pages written to disk every second")
	assert.Greater(t, bits.OnesCount64(a^SimHash(other)), 12, "unrelated text is far away")
	assert.Zero(t, SimHash(nil))
	assert.NotZero(t, SimHash([]string{"one", "two"}))
	assert.Equal(t, SimHash([]string{"Word"}), SimHash([]string{"word"}), "case does not matter")
}

func TestScriptsAndAppRoot(t *testing.T) {
	p := mustParse(t, "http://h/", `<html><head><script src="/a.js"></script><script>var x = 1;</script>
<script type="application/ld+json">{"@type":"Thing"}</script></head>
<body><div id="__next"></div><p>Text</p></body></html>`)
	assert.Equal(t, 2, p.ScriptCount, "JSON-LD is not a script")
	assert.Equal(t, len("var x = 1;"), p.ScriptBytes)
	assert.Equal(t, "#__next", p.AppRoot)

	p = mustParse(t, "http://h/", `<html><body><div id="root"><h1>Server rendered</h1></div></body></html>`)
	assert.Empty(t, p.AppRoot, "a mount point with content was rendered on the server")
	p = mustParse(t, "http://h/", `<html><body><div data-reactroot=""></div></body></html>`)
	assert.Equal(t, "[data-reactroot]", p.AppRoot)
	p = mustParse(t, "http://h/", `<html><body><div id="content"></div></body></html>`)
	assert.Empty(t, p.AppRoot)
}
func TestSubresources(t *testing.T) {
	doc := `<!DOCTYPE html><html><head>
<link rel="stylesheet" href="http://cdn.test/a.css">
<link rel="icon" href="http://cdn.test/favicon.ico">
<link rel="alternate stylesheet" href="http://cdn.test/alt.css" title="Alt">
<link rel="preload" as="script" href="http://cdn.test/pre.js">
<link rel="preload" as="image" href="http://cdn.test/pre.png">
<link rel="modulepreload" href="http://cdn.test/mod.js">
<script src="/app.js"></script>
<script type="application/ld+json">{}</script>
<script>inline()</script>
</head><body>
<img src="http://cdn.test/i.png" alt="">
<img alt="no source">
<iframe src="http://frame.test/"></iframe>
<object data="http://cdn.test/o.swf"></object>
<embed src="//cdn.test/e.swf">
<video src="http://cdn.test/v.mp4" poster="http://cdn.test/poster.png"><source src="http://cdn.test/v.webm"><track src="http://cdn.test/t.vtt"></video>
<input type="image" src="http://cdn.test/go.png" alt="Go"><input type="text" src="http://cdn.test/no.png">
<picture><source srcset="http://cdn.test/p.webp"><img src="https://cdn.test/p.png" alt=""></picture>
<script src="javascript:void(0)"></script>
<a href="http://cdn.test/link">a link is not a subresource</a>
</body></html>`
	p := mustParse(t, "https://h.test/page", doc)
	var got []string
	for _, s := range p.Subresources {
		b := "upgradeable"
		if s.Blockable {
			b = "blockable"
		}
		got = append(got, s.Element+" "+s.URL+" "+b)
	}
	assert.Equal(t, []string{
		"stylesheet http://cdn.test/a.css blockable",
		"preload http://cdn.test/pre.js blockable",
		"preload http://cdn.test/pre.png upgradeable",
		"preload http://cdn.test/mod.js blockable",
		"script https://h.test/app.js blockable",
		"img http://cdn.test/i.png upgradeable",
		"iframe http://frame.test/ blockable",
		"object http://cdn.test/o.swf blockable",
		"embed https://cdn.test/e.swf blockable",
		"video http://cdn.test/v.mp4 upgradeable",
		"img http://cdn.test/poster.png upgradeable",
		"source http://cdn.test/v.webm upgradeable",
		"track http://cdn.test/t.vtt blockable",
		"img http://cdn.test/go.png upgradeable",
		"img https://cdn.test/p.png upgradeable",
	}, got)

	// A page without subresources has none, and the list is capped.
	assert.Empty(t, mustParse(t, "https://h.test/", "<p>text</p>").Subresources)
	many := strings.Repeat(`<script src="/x.js"></script>`, MaxSubresources+5)
	assert.Len(t, mustParse(t, "https://h.test/", many).Subresources, MaxSubresources)
}
