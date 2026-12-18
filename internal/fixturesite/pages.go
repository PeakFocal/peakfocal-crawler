// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"fmt"
	"net/http"
	"strings"
)

// Tokens replaced in every static body when the handler is built.
const (
	tokBase = "{{BASE}}" // main host base URL, no trailing slash
	tokExt  = "{{EXT}}"  // external host base URL
	tokHost = "{{HOST}}" // main host:port
	tokPort = "{{PORT}}" // main host port
)

// staticPages returns every fixed route of the main host. Bodies still
// contain the URL tokens.
func staticPages() map[string]resp {
	p := map[string]resp{}
	add := func(path string, r resp) { p[path] = r }
	page := func(path, body string) { add(path, htmlResp(body)) }

	// ---- Link graph -------------------------------------------------
	page("/", doc{title: "Acme Widgets: fixture home", desc: "The home page of the fixture site, linking to every test case.", body: homeBody}.render())
	page("/about", simple(1, "About Acme Widgets", "Who we are and what the fixture site is for.", `<h2 id="team">Team</h2><p>Ada, Grace and Linus.</p>`))
	page("/contact", simple(2, "Contact Acme Widgets", "How to reach the fixture team.", `<p><a href="mailto:hello@example.com">Email us</a> or <a href="tel:+15550100">call</a>.</p>`))
	page("/privacy", simple(3, "Privacy policy", "The fixture site's privacy policy.", ""))
	page("/products/", simple(4, "Products", "Every widget we make.", `<ul><li><a href="/products/widget-a">Widget A</a></li><li><a href="/products/widget-b">Widget B</a></li></ul>`))
	page("/products/widget-a", simple(5, "Widget A", "Widget A is the first widget.", `<p><a href="/products/">All products</a></p>`))
	page("/products/widget-b", simple(6, "Widget B", "Widget B is the second widget.", `<p><a href="/products/widget-a">Compare with Widget A</a></p>`))
	for i := 1; i <= 5; i++ {
		page(fmt.Sprintf("/blog/post-%d", i), simple(10+i, fmt.Sprintf("Blog post %d", i), fmt.Sprintf("Summary of blog post %d.", i),
			fmt.Sprintf(`<p><a href="/blog/">Back to the blog</a> <a href="/blog/post-%d">Next post</a></p>`, i%5+1)))
	}
	page("/café", simple(20, "Café page", "A page whose path needs percent-encoding.", ""))
	page("/orphan/in-sitemap-only", simple(21, "Orphan page", "Listed in the sitemap but linked from nowhere.", ""))
	page("/private/allowed-page", simple(22, "Allowed private page", "Allowed by a more specific robots.txt rule.", ""))
	page("/private/secret", simple(23, "Secret page", "Disallowed by robots.txt for every user agent.", ""))
	page("/search", simple(24, "Search", "Search results; session URLs are disallowed by a wildcard rule.", ""))
	page("/blog/drafts/public", simple(25, "Public draft", "Allowed by an Allow rule ending in $.", ""))
	page("/blog/drafts/secret", simple(26, "Secret draft", "Disallowed by robots.txt.", ""))
	page("/blocked-for-us/page", simple(27, "Blocked for our crawler", "Disallowed only in the group for this crawler's own token.", ""))
	add("/files/report.pdf", resp{status: http.StatusOK, ctype: "application/pdf", body: []byte("%PDF-1.4\n% fixture placeholder\n%%EOF\n")})
	page("/links/broken", simple(28, "Broken links", "A page that links to missing and failing URLs.", `<ul>
<li><a href="/status/404">Missing page</a></li>
<li><a href="/status/500">Server error</a></li>
<li><a href="/does-not-exist">Never existed</a></li>
<li><a href="{{EXT}}/404">External missing page</a></li>
<li><a href="{{EXT}}/500">External server error</a></li>
</ul>`))
	page("/links/external", simple(29, "External links", "Links to the external host with several rel values.", `<ul>
<li><a href="{{EXT}}/ok">External page</a></li>
<li><a href="{{EXT}}/redirect">External redirect</a></li>
<li><a href="{{EXT}}/slow">Slow external page</a></li>
<li><a href="{{EXT}}/ok?ref=fixture" rel="nofollow">Nofollow link</a></li>
<li><a href="{{EXT}}/ok?ref=ad" rel="sponsored">Sponsored link</a></li>
<li><a href="{{EXT}}/ok?ref=ugc" rel="ugc nofollow">User-generated link</a></li>
<li><a href="{{EXT}}/ok" target="_blank" rel="noopener">New tab</a></li>
</ul>`))

	// ---- Status codes ----------------------------------------------
	add("/status/404", withStatus(htmlResp(simple(30, "Not found", "This page does not exist.", "")), http.StatusNotFound))
	add("/status/410", withStatus(htmlResp(simple(31, "Gone", "This page was removed.", "")), http.StatusGone))
	add("/status/500", withStatus(htmlResp(simple(32, "Server error", "The server failed.", "")), http.StatusInternalServerError))
	add("/status/503", withHeader(withStatus(htmlResp(simple(33, "Unavailable", "Try again later.", "")), http.StatusServiceUnavailable), "Retry-After", "2"))

	// ---- Redirects -------------------------------------------------
	page("/redirects/", simple(40, "Redirects", "Every redirect case.", `<ul>
<li><a href="/redirect/301">301</a></li><li><a href="/redirect/302">302</a></li>
<li><a href="/redirect/303">303</a></li><li><a href="/redirect/307">307</a></li>
<li><a href="/redirect/308">308</a></li><li><a href="/redirect/chain-1">Chain</a></li>
<li><a href="/redirect/loop-a">Loop</a></li><li><a href="/redirect/self">Self loop</a></li>
<li><a href="/redirect/too-many">Too many hops</a></li><li><a href="/redirect/to-404">To 404</a></li>
<li><a href="/redirect/external">To external host</a></li><li><a href="/redirect/relative">Relative Location</a></li>
<li><a href="/redirect/no-location">No Location header</a></li>
<li><a href="/redirect/meta-refresh">Meta refresh</a></li><li><a href="/redirect/js">JavaScript redirect</a></li>
</ul>`))
	redirect := func(from string, code int, to string) {
		add(from, withHeader(resp{status: code, ctype: "text/html; charset=utf-8", body: []byte("<a href=\"" + to + "\">Moved</a>\n")}, "Location", to))
	}
	redirect("/redirect/301", http.StatusMovedPermanently, "/about")
	redirect("/redirect/302", http.StatusFound, "/about")
	redirect("/redirect/303", http.StatusSeeOther, "/about")
	redirect("/redirect/307", http.StatusTemporaryRedirect, "/about")
	redirect("/redirect/308", http.StatusPermanentRedirect, "/about")
	redirect("/redirect/chain-1", http.StatusMovedPermanently, "/redirect/chain-2")
	redirect("/redirect/chain-2", http.StatusFound, "/redirect/chain-3")
	redirect("/redirect/chain-3", http.StatusMovedPermanently, "{{BASE}}/redirect/final")
	page("/redirect/final", simple(41, "Redirect chain target", "The end of a three-hop redirect chain.", ""))
	redirect("/redirect/loop-a", http.StatusMovedPermanently, "/redirect/loop-b")
	redirect("/redirect/loop-b", http.StatusMovedPermanently, "/redirect/loop-a")
	redirect("/redirect/self", http.StatusFound, "/redirect/self")
	redirect("/redirect/too-many", http.StatusFound, "/redirect/hop/1")
	for i := 1; i <= 11; i++ {
		to := fmt.Sprintf("/redirect/hop/%d", i+1)
		if i == 11 {
			to = "/about"
		}
		redirect(fmt.Sprintf("/redirect/hop/%d", i), http.StatusFound, to)
	}
	redirect("/redirect/to-404", http.StatusMovedPermanently, "/status/404")
	redirect("/redirect/external", http.StatusMovedPermanently, "{{EXT}}/ok")
	redirect("/redirect/relative", http.StatusMovedPermanently, "../about")
	add("/redirect/no-location", resp{status: http.StatusFound, ctype: "text/html; charset=utf-8", body: []byte("<p>Redirect without a Location header</p>\n")})
	page("/redirect/meta-refresh", doc{title: "Meta refresh", desc: "Redirects with a meta refresh.", head: `<meta http-equiv="refresh" content="0; url=/about">`, body: "<p>Redirecting to <a href=\"/about\">About</a>.</p>"}.render())
	page("/redirect/js", doc{title: "JavaScript redirect", desc: "Redirects with JavaScript.", body: `<p>Redirecting.</p><script>location.replace("/about");</script>`}.render())

	// ---- Canonicals ------------------------------------------------
	canon := func(path string, seed int, title, href, extra string) {
		page(path, doc{title: title, desc: "Canonical case: " + title + ".", head: `<link rel="canonical" href="` + href + `">` + extra,
			body: "<h1>" + title + "</h1>\n" + para(seed, 150)}.render())
	}
	canon("/canonical/self", 50, "Self canonical", "{{BASE}}/canonical/self", "")
	canon("/canonical/to-target", 51, "Canonicalised page", "{{BASE}}/canonical/target", "")
	canon("/canonical/target", 52, "Canonical target", "{{BASE}}/canonical/target", "")
	canon("/canonical/relative", 53, "Relative canonical", "target", "")
	canon("/canonical/chain-a", 54, "Canonical chain start", "{{BASE}}/canonical/chain-b", "")
	canon("/canonical/chain-b", 55, "Canonical chain middle", "{{BASE}}/canonical/target", "")
	canon("/canonical/to-404", 56, "Canonical to a 404", "{{BASE}}/status/404", "")
	canon("/canonical/to-redirect", 57, "Canonical to a redirect", "{{BASE}}/redirect/301", "")
	canon("/canonical/to-noindex", 58, "Canonical to a noindex page", "{{BASE}}/noindex/meta", "")
	canon("/canonical/external", 59, "Canonical to another host", "{{EXT}}/ok", "")
	canon("/canonical/multiple", 60, "Two canonicals", "{{BASE}}/canonical/target", `
<link rel="canonical" href="{{BASE}}/canonical/self">`)
	canon("/canonical/in-body", 61, "Canonical in body", "{{BASE}}/canonical/self", "")
	// Move the second page's canonical into <body>, where Google ignores it.
	p["/canonical/in-body"] = htmlResp(doc{title: "Canonical in body", desc: "The canonical link sits in the body.",
		body: `<h1>Canonical in body</h1><link rel="canonical" href="{{BASE}}/canonical/target">` + para(61, 150)}.render())
	add("/canonical/header", withHeader(htmlResp(doc{title: "Header canonical", desc: "Canonical sent as an HTTP Link header.", body: "<h1>Header canonical</h1>\n" + para(62, 150)}.render()),
		"Link", `<{{BASE}}/canonical/target>; rel="canonical"`))
	add("/canonical/conflict-header", withHeader(htmlResp(doc{title: "Conflicting canonicals", desc: "HTML and header canonicals disagree.", head: `<link rel="canonical" href="{{BASE}}/canonical/self">`, body: "<h1>Conflicting canonicals</h1>\n" + para(63, 150)}.render()),
		"Link", `<{{BASE}}/canonical/target>; rel="canonical"`))

	// ---- Indexability directives ----------------------------------
	robotsMeta := func(path string, seed int, title, head string) {
		page(path, doc{title: title, desc: "Indexability case: " + title + ".", head: head, body: "<h1>" + title + "</h1>\n" + para(seed, 150)}.render())
	}
	robotsMeta("/noindex/meta", 70, "Meta noindex", `<meta name="robots" content="noindex">`)
	robotsMeta("/noindex/nofollow", 71, "Meta noindex nofollow", `<meta name="robots" content="noindex, nofollow">`)
	robotsMeta("/noindex/none", 72, "Meta robots none", `<meta name="robots" content="none">`)
	robotsMeta("/noindex/googlebot", 73, "Googlebot noindex", `<meta name="googlebot" content="noindex">`)
	robotsMeta("/noindex/index-follow", 74, "Explicit index follow", `<meta name="robots" content="index, follow">`)
	robotsMeta("/noindex/canonical-conflict", 75, "Noindex with canonical", `<meta name="robots" content="noindex"><link rel="canonical" href="{{BASE}}/about">`)
	robotsMeta("/noindex/in-body", 76, "Robots meta in body", "")
	p["/noindex/in-body"] = htmlResp(doc{title: "Robots meta in body", desc: "The robots meta tag sits in the body.", body: `<h1>Robots meta in body</h1><meta name="robots" content="noindex">` + para(76, 150)}.render())
	add("/noindex/header", withHeader(htmlResp(doc{title: "Header noindex", desc: "X-Robots-Tag noindex.", body: "<h1>Header noindex</h1>\n" + para(77, 150)}.render()), "X-Robots-Tag", "noindex"))
	add("/noindex/header-other-bot", withHeader(htmlResp(doc{title: "Header noindex for another bot", desc: "X-Robots-Tag aimed at a different crawler.", body: "<h1>Other bot</h1>\n" + para(78, 150)}.render()), "X-Robots-Tag", "otherbot: noindex"))
	add("/noindex/header-and-meta", withHeader(htmlResp(doc{title: "Header nofollow, meta noindex", desc: "Directives split across header and HTML.", head: `<meta name="robots" content="noindex">`, body: "<h1>Split directives</h1>\n" + para(79, 150)}.render()), "X-Robots-Tag", "nofollow"))
	add("/noindex/pdf.pdf", withHeader(resp{status: http.StatusOK, ctype: "application/pdf", body: []byte("%PDF-1.4\n%%EOF\n")}, "X-Robots-Tag", "noindex"))

	// ---- Hreflang --------------------------------------------------
	alt := func(lang, href string) string {
		return `<link rel="alternate" hreflang="` + lang + `" href="` + href + `">`
	}
	page("/intl/en/", doc{lang: "en", title: "International: English", desc: "English version.", head: alt("en", "{{BASE}}/intl/en/") + alt("fr", "{{BASE}}/intl/fr/") + alt("x-default", "{{BASE}}/intl/en/"), body: "<h1>English</h1>\n" + para(90, 150) + `<p><a href="/intl/fr/">Français</a> <a href="/intl/de/">Deutsch</a></p>`}.render())
	page("/intl/fr/", doc{lang: "fr", title: "International : français", desc: "Version française.", head: alt("fr", "{{BASE}}/intl/fr/") + alt("en", "{{BASE}}/intl/en/") + alt("x-default", "{{BASE}}/intl/en/"), body: "<h1>Français</h1>\n" + para(91, 150)}.render())
	page("/intl/de/", doc{lang: "de", title: "International: Deutsch", desc: "Deutsche Version ohne Rückverweis.", head: alt("de", "{{BASE}}/intl/de/") + alt("en", "{{BASE}}/intl/en/"), body: "<h1>Deutsch</h1>\n" + para(92, 150)}.render())
	page("/intl/invalid", doc{title: "Invalid hreflang values", desc: "Hreflang values that are not valid language codes.", head: alt("english", "{{BASE}}/intl/en/") + alt("en-UK", "{{BASE}}/intl/en/") + alt("xx", "{{BASE}}/intl/fr/") + alt("es", "{{BASE}}/status/404"), body: "<h1>Invalid hreflang</h1>\n" + para(93, 150)}.render())
	add("/intl/header", withHeader(htmlResp(doc{lang: "es", title: "Hreflang in a header", desc: "Hreflang sent as Link headers.", body: "<h1>Español</h1>\n" + para(94, 150)}.render()),
		"Link", `<{{BASE}}/intl/header>; rel="alternate"; hreflang="es", <{{BASE}}/intl/en/>; rel="alternate"; hreflang="en"`))
	page("/intl/sitemap-a", doc{lang: "en", title: "Sitemap hreflang A", desc: "Alternates declared only in the sitemap.", body: "<h1>A</h1>\n" + para(95, 150)}.render())
	page("/intl/sitemap-b", doc{lang: "nl", title: "Sitemap hreflang B", desc: "Alternatieven alleen in de sitemap.", body: "<h1>B</h1>\n" + para(96, 150)}.render())

	// ---- Duplicates ------------------------------------------------
	dup := doc{title: "Duplicate page", desc: "This description is shared by duplicate pages.", body: "<h1>Duplicate page</h1>\n" + para(100, 200)}.render()
	page("/dup/page-1", dup)
	page("/dup/page-2", dup)
	page("/dup/same-title", doc{title: "Duplicate page", desc: "A different description on a page with a shared title.", body: "<h1>Same title, different content</h1>\n" + para(101, 200)}.render())
	page("/dup/same-description", doc{title: "Shared description", desc: "This description is shared by duplicate pages.", body: "<h1>Same description</h1>\n" + para(102, 200)}.render())
	page("/dup/same-h1", doc{title: "Shared heading", desc: "A page whose H1 matches another page's.", body: "<h1>Duplicate page</h1>\n" + para(103, 200)}.render())
	page("/dup/near", doc{title: "Near duplicate", desc: "Almost the same content as the duplicate pages.", body: "<h1>Near duplicate</h1>\n" + strings.Replace(para(100, 200), "<p>", "<p>Changed ", 1)}.render())
	page("/dup/", simple(104, "Duplicates", "Duplicate content cases.", `<ul>
<li><a href="/dup/page-1">Page 1</a></li><li><a href="/dup/page-2">Page 2</a></li>
<li><a href="/dup/page-1?sort=asc">Page 1 with a parameter</a></li>
<li><a href="/dup/same-title">Same title</a></li><li><a href="/dup/same-description">Same description</a></li>
<li><a href="/dup/same-h1">Same H1</a></li><li><a href="/dup/near">Near duplicate</a></li>
</ul>`))

	// ---- On-page ---------------------------------------------------
	page("/onpage/no-title", doc{noTitle: true, desc: "This page has no title element.", body: "<h1>No title</h1>\n" + para(110, 150)}.render())
	page("/onpage/empty-title", doc{title: "", desc: "This page has an empty title.", body: "<h1>Empty title</h1>\n" + para(111, 150)}.render())
	page("/onpage/whitespace-title", doc{title: "   ", desc: "This page has a whitespace-only title.", body: "<h1>Whitespace title</h1>\n" + para(112, 150)}.render())
	page("/onpage/long-title", doc{title: "An extremely long page title that keeps going well past any reasonable display width in results", desc: "A page with a long title.", body: "<h1>Long title</h1>\n" + para(113, 150)}.render())
	page("/onpage/short-title", doc{title: "Hi", desc: "A page with a very short title.", body: "<h1>Short title</h1>\n" + para(114, 150)}.render())
	page("/onpage/two-titles", doc{title: "First title", desc: "A page with two title elements.", head: "<title>Second title</title>", body: "<h1>Two titles</h1>\n" + para(115, 150)}.render())
	page("/onpage/no-description", doc{title: "No description", noDesc: true, body: "<h1>No description</h1>\n" + para(116, 150)}.render())
	page("/onpage/empty-description", doc{title: "Empty description", desc: "", body: "<h1>Empty description</h1>\n" + para(117, 150)}.render())
	page("/onpage/long-description", doc{title: "Long description", desc: strings.Repeat("This meta description runs on for far too long. ", 6), body: "<h1>Long description</h1>\n" + para(118, 150)}.render())
	page("/onpage/two-descriptions", doc{title: "Two descriptions", desc: "First description.", head: `<meta name="description" content="Second description.">`, body: "<h1>Two descriptions</h1>\n" + para(119, 150)}.render())
	page("/onpage/no-h1", doc{title: "No H1", desc: "A page without an H1.", body: "<h2>Only an H2</h2>\n" + para(120, 150)}.render())
	page("/onpage/multiple-h1", doc{title: "Multiple H1", desc: "A page with three H1 elements.", body: "<h1>First</h1>\n" + para(121, 60) + "<h1>Second</h1>\n<h1>Third</h1>"}.render())
	page("/onpage/empty-h1", doc{title: "Empty H1", desc: "A page with an empty H1.", body: "<h1></h1>\n" + para(122, 150)}.render())
	page("/onpage/thin", doc{title: "Thin content", desc: "A page with very little text.", body: "<h1>Thin</h1>\n<p>" + prose(123, 20) + "</p>"}.render())
	page("/onpage/soft-404", doc{title: "Page not found", desc: "An error page served with status 200.",
		body: "<h1>Page not found</h1>\n<p>Sorry, the page you are looking for does not exist. <a href=\"/\">Go to the home page</a>.</p>"}.render())
	page("/onpage/headings", doc{title: "Heading outline", desc: "Every heading level, with one level skipped.", body: `<h1>Level one</h1><h2>Level two</h2><h3>Level three</h3><h4>Level four</h4><h5>Level five</h5><h6>Level six</h6>
<h2>Second section</h2><h4>Skipped level</h4><h2><span>Nested</span> <em>markup</em></h2>` + para(124, 150)}.render())
	page("/onpage/", simple(125, "On-page cases", "Titles, descriptions, headings and word counts.", `<ul>
<li><a href="/onpage/no-title">No title</a></li><li><a href="/onpage/empty-title">Empty title</a></li>
<li><a href="/onpage/whitespace-title">Whitespace title</a></li><li><a href="/onpage/long-title">Long title</a></li>
<li><a href="/onpage/short-title">Short title</a></li><li><a href="/onpage/two-titles">Two titles</a></li>
<li><a href="/onpage/no-description">No description</a></li><li><a href="/onpage/empty-description">Empty description</a></li>
<li><a href="/onpage/long-description">Long description</a></li><li><a href="/onpage/two-descriptions">Two descriptions</a></li>
<li><a href="/onpage/no-h1">No H1</a></li><li><a href="/onpage/multiple-h1">Multiple H1</a></li>
<li><a href="/onpage/empty-h1">Empty H1</a></li><li><a href="/onpage/thin">Thin</a></li>
<li><a href="/onpage/headings">Headings</a></li><li><a href="/onpage/soft-404">Soft 404</a></li>
</ul>`))

	// ---- Robots directives that limit a page's appearance ------------
	robotsMeta("/directives/snippet", 300, "No snippet", `<meta name="robots" content="nosnippet">`)
	robotsMeta("/directives/expiry", 301, "Page with an expiry date", `<meta name="robots" content="unavailable_after: 2030-01-01">`)
	robotsMeta("/directives/noimageindex", 302, "No image index", `<meta name="robots" content="noimageindex">`)
	robotsMeta("/directives/notranslate", 303, "No translation", `<meta name="googlebot" content="notranslate">`)
	page("/directives/", simple(304, "Directive cases", "Robots rules that limit snippets, images, translation and lifetime.", `<ul>
<li><a href="/directives/snippet">No snippet</a></li><li><a href="/directives/expiry">Expiry date</a></li>
<li><a href="/directives/noimageindex">No image index</a></li><li><a href="/directives/notranslate">No translation</a></li>
</ul>`))

	// ---- Malformed HTML --------------------------------------------
	page("/malformed/unclosed", "<!DOCTYPE html>\n<html><head><title>Unclosed tags</title><meta name=\"description\" content=\"Tags left open.\">\n<body><div><p>Paragraph with <b>bold and <i>italic text\n<div><a href=\"/about\">About link inside unclosed markup</a>\n<h1>Heading after unclosed tags\n<p>"+prose(130, 80)+"\n<table><tr><td>Cell<td>Cell two\n")
	page("/malformed/head-in-body", "<!DOCTYPE html>\n<html><body><title>Title in body</title><meta name=\"description\" content=\"Head elements inside body.\"><h1>Head in body</h1><p>"+prose(131, 80)+"</p></body></html>\n")
	page("/malformed/bare", "<title>Bare document</title><h1>Bare document</h1><p>No doctype, no html, head or body elements. "+prose(132, 60)+"</p><a href=/about>Unquoted href</a>\n")
	page("/malformed/broken-attributes", "<!DOCTYPE html>\n<html><head><title>Broken attributes</title></head><body><h1 class=\"a\" class=\"b\">Duplicate attributes</h1><a href=\"/about\" class=\"x>Unterminated quote</a><a href='/contact'>Single quotes</a><a hReF=\"/privacy\">Mixed-case attribute</a><p>"+prose(133, 60)+"</p></body></html>\n")
	add("/malformed/nul-bytes", htmlResp("<!DOCTYPE html>\n<html><head><title>NUL\x00bytes</title></head><body><h1>NUL bytes</h1><p>Text\x00with\x00NULs. "+prose(134, 40)+"</p></body></html>\n"))
	add("/malformed/text-plain", resp{status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte(simple(135, "HTML served as text/plain", "Wrong content type.", ""))})
	add("/malformed/no-content-type", resp{status: http.StatusOK, noCtype: true, body: []byte(simple(136, "No content type", "Served without a Content-Type header.", ""))})
	page("/malformed/", simple(137, "Malformed HTML", "Malformed markup cases.", `<ul>
<li><a href="/malformed/unclosed">Unclosed</a></li><li><a href="/malformed/head-in-body">Head in body</a></li>
<li><a href="/malformed/bare">Bare</a></li><li><a href="/malformed/broken-attributes">Broken attributes</a></li>
<li><a href="/malformed/nul-bytes">NUL bytes</a></li><li><a href="/malformed/text-plain">Text/plain</a></li>
<li><a href="/malformed/no-content-type">No content type</a></li>
</ul>`))

	// ---- Character encodings ---------------------------------------
	add("/charset/latin1", resp{status: http.StatusOK, ctype: "text/html; charset=ISO-8859-1", body: latin1(
		"<!DOCTYPE html>\n<html lang=\"fr\"><head><title>Café crème brûlée</title><meta name=\"description\" content=\"Encodé en ISO-8859-1.\"></head><body><h1>Crème brûlée à la café</h1><p>Déjà vu, naïve façade, garçon. " + prose(140, 40) + "</p></body></html>\n")})
	add("/charset/windows-1252", resp{status: http.StatusOK, ctype: "text/html", body: append(append([]byte(
		"<!DOCTYPE html>\n<html><head><meta charset=\"windows-1252\"><title>Smart quotes "),
		0x93, 'q', 'u', 'o', 't', 'e', 'd', 0x94, ' ', 0x80, '5', ' ', 0x96, ' ', 'd', 'a', 's', 'h'),
		[]byte("</title></head><body><h1>Windows-1252 declared in a meta tag</h1><p>"+prose(141, 40)+"</p></body></html>\n")...)})
	add("/charset/http-equiv", resp{status: http.StatusOK, ctype: "text/html", body: latin1(
		"<!DOCTYPE html>\n<html><head><meta http-equiv=\"Content-Type\" content=\"text/html; charset=iso-8859-1\"><title>Señor niño</title></head><body><h1>Año</h1><p>" + prose(142, 40) + "</p></body></html>\n")})
	add("/charset/header-wins", resp{status: http.StatusOK, ctype: "text/html; charset=utf-8", body: []byte(
		"<!DOCTYPE html>\n<html><head><meta charset=\"iso-8859-1\"><title>Header says UTF-8: café</title></head><body><h1>Naïve</h1><p>" + prose(143, 40) + "</p></body></html>\n")})
	add("/charset/utf8-bom", resp{status: http.StatusOK, ctype: "text/html", body: append([]byte{0xEF, 0xBB, 0xBF}, []byte(
		"<!DOCTYPE html>\n<html><head><title>UTF-8 with BOM: Zürich</title></head><body><h1>Zürich</h1><p>"+prose(144, 40)+"</p></body></html>\n")...)})
	// 日本語 in Shift_JIS is 93 FA 96 7B 8C EA.
	add("/charset/shift-jis", resp{status: http.StatusOK, ctype: "text/html; charset=Shift_JIS", body: append(append([]byte(
		"<!DOCTYPE html>\n<html lang=\"ja\"><head><title>"), 0x93, 0xFA, 0x96, 0x7B, 0x8C, 0xEA),
		[]byte("</title></head><body><h1>Shift_JIS</h1><p>"+prose(145, 40)+"</p></body></html>\n")...)})
	page("/charset/", simple(146, "Character encodings", "Non-UTF-8 pages.", `<ul>
<li><a href="/charset/latin1">ISO-8859-1 header</a></li><li><a href="/charset/windows-1252">windows-1252 meta</a></li>
<li><a href="/charset/http-equiv">http-equiv charset</a></li><li><a href="/charset/header-wins">Header and meta disagree</a></li>
<li><a href="/charset/utf8-bom">UTF-8 BOM</a></li><li><a href="/charset/shift-jis">Shift_JIS</a></li>
</ul>`))

	// ---- Structured data -------------------------------------------
	ld := func(json string) string { return `<script type="application/ld+json">` + json + "</script>" }
	page("/structured/article", doc{title: "Article with JSON-LD", desc: "A valid Article block.", head: ld(`{"@context":"https://schema.org","@type":"Article","headline":"Article with JSON-LD","author":{"@type":"Person","name":"Ada Lovelace"},"datePublished":"2026-01-15"}`), body: "<h1>Article with JSON-LD</h1>\n" + para(150, 200)}.render())
	page("/structured/product", doc{title: "Product with two blocks", desc: "Product and BreadcrumbList blocks.", head: ld(`{"@context":"https://schema.org","@type":"Product","name":"Widget A","sku":"W-A","offers":{"@type":"Offer","price":"19.00","priceCurrency":"EUR"}}`) + "\n" + ld(`{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[{"@type":"ListItem","position":1,"name":"Products","item":"{{BASE}}/products/"}]}`), body: "<h1>Widget A</h1>\n" + para(151, 150)}.render())
	page("/structured/graph", doc{title: "JSON-LD graph", desc: "An @graph with two nodes.", head: ld(`{"@context":"https://schema.org","@graph":[{"@type":"Organization","name":"Acme Widgets","url":"{{BASE}}/"},{"@type":"WebSite","name":"Acme Widgets","url":"{{BASE}}/"}]}`), body: "<h1>Graph</h1>\n" + para(152, 150)}.render())
	page("/structured/invalid-json", doc{title: "Broken JSON-LD", desc: "A JSON-LD block that fails to parse.", head: ld(`{"@context":"https://schema.org","@type":"Article","headline":"Broken",}`), body: "<h1>Broken JSON-LD</h1>\n" + para(153, 150)}.render())
	page("/structured/microdata", doc{title: "Microdata recipe", desc: "Microdata markup.", body: `<div itemscope itemtype="https://schema.org/Recipe"><h1 itemprop="name">Lemon cake</h1><span itemprop="recipeYield">8 slices</span></div>` + para(154, 150)}.render())
	page("/structured/rdfa", doc{title: "RDFa person", desc: "RDFa markup.", body: `<div vocab="https://schema.org/" typeof="Person"><h1 property="name">Grace Hopper</h1><span property="jobTitle">Rear admiral</span></div>` + para(155, 150)}.render())
	page("/structured/none", doc{title: "Article without structured data", desc: "An article page with no structured data.", body: "<article><h1>Article without structured data</h1>\n" + para(156, 200) + "</article>"}.render())
	page("/structured/js-injected", doc{title: "JSON-LD added by JavaScript", desc: "Structured data exists only after rendering.", body: `<h1>Injected JSON-LD</h1><script>var s=document.createElement("script");s.type="application/ld+json";s.text=JSON.stringify({"@context":"https://schema.org","@type":"Article","headline":"Injected"});document.head.appendChild(s);</script>` + para(157, 150)}.render())

	// ---- Images ----------------------------------------------------
	page("/images/gallery", doc{title: "Image gallery", desc: "Images with and without alt text.", body: `<h1>Image gallery</h1>
<img src="/static/img/logo.png" alt="Acme logo" width="64" height="64">
<img src="/static/img/photo.png">
<img src="/static/img/photo.png?v=2" alt="">
<img src="/static/img/photo.png?v=3" alt="   ">
<img src="/static/img/large.png" alt="A large uncompressed image" width="400" height="400">
<img src="/static/img/missing.png" alt="Broken image">
<img src="/static/img/logo.png" srcset="/static/img/logo.png 1x, /static/img/large.png 2x" alt="Responsive logo">
<picture><source srcset="/static/img/photo.png" type="image/png"><img src="/static/img/logo.png" alt="Picture element"></picture>
<img data-src="/static/img/photo.png" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" alt="Lazy image">
<img src="{{EXT}}/img/photo.png" alt="External image">
<a href="/about"><img src="/static/img/logo.png" alt="About us"></a>
<a href="/contact"><img src="/static/img/logo.png"></a>` + para(160, 120)}.render())

	// ---- Markdown and llms.txt (static parts) ----------------------
	add("/markdown/negotiated.md", resp{status: http.StatusOK, ctype: "text/markdown; charset=utf-8", body: []byte(markdownTwin())})
	// Not linked: the declared Markdown alternate redirects to the twin.
	page("/markdown/alternate-redirect", doc{title: "Alternate behind a redirect", desc: "The Markdown alternate redirects.",
		head: `<link rel="alternate" type="text/markdown" href="/markdown/old.md">`, body: markdownHTMLBody()}.render())
	add("/markdown/old.md", withHeader(resp{status: http.StatusMovedPermanently, ctype: "text/html; charset=utf-8", body: []byte("Moved\n")},
		"Location", "/markdown/negotiated.md"))
	page("/markdown/html-only", doc{title: "HTML only", desc: "Ignores Accept: text/markdown.", body: "<h1>HTML only</h1>\n" + para(171, 150)}.render())
	// ---- Agent view: usage-preference headers and accessibility ------
	add("/ai/content-usage", withHeader(htmlResp(doc{title: "Usage preference header", desc: "Sends a valid Content-Usage header.",
		body: "<h1>Usage preference header</h1>\n" + para(173, 150)}.render()), "Content-Usage", "train-ai=n, search=y"))
	add("/ai/content-usage-invalid", withHeader(htmlResp(doc{title: "Unrecognised usage preferences",
		desc: "Sends Content-Usage and Content-Signal values that are not recognised.",
		body: "<h1>Unrecognised usage preferences</h1>\n" + para(174, 150)}.render()),
		"Content-Usage", "train-ai=maybe", "Content-Signal", "ai-train=perhaps"))
	page("/a11y/controls", doc{title: "Controls without names", desc: "Controls an agent cannot identify.", body: a11yBody + para(175, 120)}.render())
	add("/llms.txt", resp{status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte(llmsTxt)})
	add("/llms-full.txt", resp{status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte("# Acme Widgets\n\n> Full text of the fixture documentation.\n\n" + prose(172, 120) + "\n")})

	// ---- JavaScript-built pages -------------------------------------
	page("/js/", simple(180, "JavaScript cases", "Pages built or changed by client-side JavaScript.", `<ul>
<li><a href="/js/app">Client-side app</a></li><li><a href="/js/canonical-change">Canonical and title change</a></li>
<li><a href="/js/noindex-injected">Noindex added</a></li><li><a href="/js/noindex-removed">Noindex removed</a></li>
<li><a href="/js/console-error">Console error</a></li><li><a href="/js/fetch-content">Fetched content</a></li>
<li><a href="/js/blocked-resource">Blocked resource</a></li><li><a href="/js/framework-root">Framework root</a></li>
<li><a href="/js/links-only-rendered">Links only after rendering</a></li><li><a href="/js/slow-render">Slow render</a></li>
<li><a href="/structured/js-injected">JSON-LD injected</a></li>
</ul>`))
	page("/js/app", "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title></title>\n<script src=\"/static/app.js\" defer></script>\n</head>\n<body>\n<div id=\"root\"></div>\n<noscript>This page needs JavaScript.</noscript>\n</body>\n</html>\n")
	page("/js/only-linked-by-js", simple(181, "Linked only from JavaScript", "Reachable only through a link that JavaScript inserts.", ""))
	page("/js/canonical-change", doc{title: "Raw title before rendering", desc: "Raw description before rendering.", head: `<link rel="canonical" href="{{BASE}}/js/canonical-change">`,
		body: "<h1 id=\"h\">Raw heading</h1>\n" + para(182, 150) + `<script>
document.title = "Rendered title after JavaScript";
document.querySelector('link[rel="canonical"]').setAttribute("href", "{{BASE}}/canonical/target");
document.querySelector('meta[name="description"]').setAttribute("content", "Rendered description after JavaScript.");
document.getElementById("h").textContent = "Rendered heading";
</script>`}.render())
	page("/js/noindex-injected", doc{title: "Noindex added by JavaScript", desc: "The raw HTML is indexable; rendering adds noindex.",
		body: "<h1>Noindex injected</h1>\n" + para(183, 150) + `<script>var m=document.createElement("meta");m.name="robots";m.content="noindex";document.head.appendChild(m);</script>`}.render())
	page("/js/noindex-removed", doc{title: "Noindex removed by JavaScript", desc: "The raw HTML has noindex; rendering removes it.", head: `<meta name="robots" content="noindex">`,
		body: "<h1>Noindex removed</h1>\n" + para(184, 150) + `<script>document.querySelector('meta[name="robots"]').remove();</script>`}.render())
	page("/js/console-error", doc{title: "Console errors", desc: "Logs a console error and throws.",
		body: "<h1>Console errors</h1>\n" + para(185, 150) + `<script>console.error("fixture: deliberate console error");</script><script>throw new Error("fixture: deliberate uncaught error");</script>`}.render())
	page("/js/fetch-content", doc{title: "Content fetched by JavaScript", desc: "Body text arrives from a JSON endpoint.",
		body: `<h1>Fetched content</h1><div id="out"></div><script>fetch("/api/content.json").then(function(r){return r.json()}).then(function(d){document.getElementById("out").innerHTML="<p>"+d.text+"</p>"});</script>`}.render())
	page("/js/blocked-resource", doc{title: "Resource blocked by robots.txt", desc: "Loads a script from a disallowed path.", head: `<script src="/private/tracker.js"></script>`,
		body: "<h1>Blocked resource</h1>\n" + para(186, 150)}.render())
	page("/js/framework-root", "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Framework root</title></head><body><div id=\"__next\"></div><script>document.getElementById(\"__next\").innerHTML=\"<h1>Rendered by a framework</h1><p>"+strings.ReplaceAll(prose(187, 60), "\n", " ")+"</p>\";</script></body></html>\n")
	page("/js/links-only-rendered", doc{title: "Links only after rendering", desc: "Navigation links are inserted by JavaScript.", bare: true,
		body: `<h1>Links only after rendering</h1><nav id="n"></nav><script>["/about","/contact","/js/only-linked-by-js"].forEach(function(h){var a=document.createElement("a");a.href=h;a.textContent=h;document.getElementById("n").appendChild(a)});</script>` + para(188, 120)}.render())
	page("/js/slow-render", doc{title: "Slow render", desc: "Content appears 1.5 seconds after load.",
		body: `<h1>Slow render</h1><div id="late"></div><script>setTimeout(function(){document.getElementById("late").innerHTML="<p>Late content arrived.</p>"},1500);</script>`}.render())
	add("/static/app.js", resp{status: http.StatusOK, ctype: "text/javascript; charset=utf-8", body: []byte(appJS)})
	add("/static/style.css", resp{status: http.StatusOK, ctype: "text/css; charset=utf-8", body: []byte("body{font-family:sans-serif}\n")})
	// Not linked from anywhere: list-mode tests crawl it, under the strict
	// policy through a public-looking name, and check that the browser
	// never reaches the loopback address (Site.Hits of the probe stays 0).
	page("/js/private-subresource", doc{title: "Private subresources", desc: "Loads scripts from loopback and internal addresses.",
		body: "<h1>Private subresources</h1>\n" + para(189, 60) +
			`<script src="{{BASE}}/static/private-probe.js?via=literal"></script>
<script src="http://localhost:{{PORT}}/static/private-probe.js?via=localhost"></script>
<script src="http://internal.test:{{PORT}}/static/private-probe.js?via=name"></script>
<script src="/redirect/to-loopback-probe"></script>
<script>fetch("{{BASE}}/static/private-probe.js?via=fetch").catch(function(){});</script>
<script>try{var w=new Worker(URL.createObjectURL(new Blob(['fetch("{{BASE}}/static/private-probe.js?via=worker").catch(function(){})'],{type:"text/javascript"})));}catch(e){}</script>`}.render())
	// Not linked either: an alert() during load must not stall rendering.
	page("/js/alert", doc{title: "Alert on load", desc: "Opens a JavaScript dialog while loading.",
		body: "<h1>Alert on load</h1>\n" + para(190, 60) + `<script>alert("fixture: dialog");document.title="After the dialog";</script>`}.render())
	redirect("/redirect/to-loopback-probe", http.StatusFound, "{{BASE}}/static/private-probe.js?via=redirect")
	add("/static/private-probe.js", resp{status: http.StatusOK, ctype: "text/javascript; charset=utf-8", body: []byte("window.probe = (window.probe || 0) + 1;\n")})
	add("/private/tracker.js", resp{status: http.StatusOK, ctype: "text/javascript; charset=utf-8", body: []byte("window.tracked = true;\n")})
	add("/api/content.json", resp{status: http.StatusOK, ctype: "application/json", body: []byte(`{"text":"Text fetched from the API after load."}` + "\n")})

	// ---- robots.txt and sitemaps ------------------------------------
	add("/robots.txt", resp{status: http.StatusOK, ctype: "text/plain; charset=utf-8", body: []byte(robotsTxt())})
	return p
}

// appJS builds the /js/app page entirely on the client.
const appJS = `(function () {
  document.title = "Client-side app";
  var m = document.createElement("meta");
  m.name = "description";
  m.content = "Every element of this page is created by JavaScript.";
  document.head.appendChild(m);
  var root = document.getElementById("root");
  root.innerHTML =
    "<h1>Client-side app</h1>" +
    "<p>This text exists only after JavaScript runs. It has enough words to look like real content for a crawler that renders pages.</p>" +
    "<p><a href=\"/js/only-linked-by-js\">A page linked only from JavaScript</a> and <a href=\"/about\">About</a>.</p>";
})();
`

// markdownSections is the main content of the Markdown negotiation pages,
// shared by their HTML and Markdown versions so both carry the same
// content (the parity check compares them).
func markdownSections() [][2]string {
	return [][2]string{
		{"", "This page is also served as Markdown. " + prose(180, 60)},
		{"Details", "The HTML version and this Markdown version carry the same main content. " + prose(181, 60)},
		{"Usage", prose(182, 60)},
	}
}

// markdownTwin is the Markdown version of the negotiation pages.
func markdownTwin() string {
	var b strings.Builder
	b.WriteString("# Markdown negotiation\n")
	for _, s := range markdownSections() {
		if s[0] != "" {
			b.WriteString("\n## " + s[0] + "\n")
		}
		b.WriteString("\n" + s[1] + "\n")
	}
	return b.String()
}

// markdownHTMLBody is the HTML version of the same content.
func markdownHTMLBody() string {
	var b strings.Builder
	b.WriteString("<h1>Markdown negotiation</h1>\n")
	for _, s := range markdownSections() {
		if s[0] != "" {
			b.WriteString("<h2>" + s[0] + "</h2>\n")
		}
		b.WriteString("<p>" + s[1] + "</p>\n")
	}
	return b.String()
}

// a11yBody has a button and a field with no accessible name and a click
// handler on a non-interactive element, beside correctly named ones.
const a11yBody = `<h1>Controls without names</h1>
<form action="/search">
<button type="button"></button>
<input type="text" name="q">
<label>Email <input type="email" name="email"></label>
<button type="submit">Search</button>
</form>
<div class="card" onclick="this.classList.toggle('open')">Open the card</div>
`

const llmsTxt = `# Acme Widgets

> Fixture documentation for crawler tests. Every link below exercises a check.

Acme Widgets makes widgets. This file follows the llms.txt proposal.

## Docs

- [About](/about): who we are
- [Products]({{BASE}}/products/): every widget
- [Markdown page]({{BASE}}/markdown/negotiated.md): a Markdown twin

## Optional

- [Missing page]({{BASE}}/status/404): returns 404
- [Noindex page]({{BASE}}/noindex/meta): not indexable
- [Redirected page]({{BASE}}/redirect/301): redirects
- [Partner]({{EXT}}/ok): another host
`
