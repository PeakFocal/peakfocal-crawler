// SPDX-License-Identifier: Apache-2.0

package fixturesite

import "net/http"

// Host names which fixture host serves a route.
type Host int

// Hosts.
const (
	MainHost Host = iota
	ExternalHost
)

// Route is one URL of the fixture and the status it answers the first plain
// GET to a fresh server with (no redirect following, no special Accept
// header).
type Route struct {
	Case   string
	Host   Host
	Path   string
	Status int
}

// Routes lists the routes that cover each case in handoff section 14, plus
// supporting pages. Tests elsewhere can use it to find a case's URLs
// without hard-coding paths.
func Routes() []Route {
	ok, moved, found := http.StatusOK, http.StatusMovedPermanently, http.StatusFound
	r := func(c, p string, s int) Route { return Route{Case: c, Host: MainHost, Path: p, Status: s} }
	x := func(c, p string, s int) Route { return Route{Case: c, Host: ExternalHost, Path: p, Status: s} }
	return []Route{
		r("link graph", "/", ok), r("link graph", "/about", ok), r("link graph", "/products/", ok),
		r("link graph", "/blog/", ok), r("link graph", "/blog/?page=2", ok), r("link graph", "/blog/post-1", ok),
		r("link graph", "/gen/0", ok), r("link graph", "/orphan/in-sitemap-only", ok), r("link graph", "/caf%C3%A9", ok),
		r("redirect chain", "/redirect/chain-1", moved), r("redirect chain", "/redirect/chain-2", found),
		r("redirect chain", "/redirect/chain-3", moved), r("redirect chain", "/redirect/final", ok),
		r("redirect chain", "/redirect/too-many", found), r("redirect chain", "/redirect/hop/11", found),
		r("redirect chain", "/redirect/301", moved), r("redirect chain", "/redirect/302", found),
		r("redirect chain", "/redirect/303", http.StatusSeeOther), r("redirect chain", "/redirect/307", http.StatusTemporaryRedirect),
		r("redirect chain", "/redirect/308", http.StatusPermanentRedirect), r("redirect chain", "/redirect/relative", moved),
		r("redirect chain", "/redirect/external", moved), r("redirect chain", "/redirect/to-404", moved),
		r("redirect chain", "/redirect/no-location", found), r("redirect chain", "/redirect/meta-refresh", ok),
		r("redirect chain", "/redirect/js", ok),
		r("redirect loop", "/redirect/loop-a", moved), r("redirect loop", "/redirect/loop-b", moved), r("redirect loop", "/redirect/self", found),
		r("404 and 500", "/status/404", http.StatusNotFound), r("404 and 500", "/does-not-exist", http.StatusNotFound),
		r("404 and 500", "/status/500", http.StatusInternalServerError), r("404 and 500", "/status/410", http.StatusGone),
		r("404 and 500", "/status/503", http.StatusServiceUnavailable), r("404 and 500", "/links/broken", ok),
		r("canonical", "/canonical/self", ok), r("canonical", "/canonical/to-target", ok), r("canonical", "/canonical/target", ok),
		r("canonical", "/canonical/relative", ok), r("canonical", "/canonical/chain-a", ok), r("canonical", "/canonical/chain-b", ok),
		r("canonical", "/canonical/to-404", ok), r("canonical", "/canonical/to-redirect", ok), r("canonical", "/canonical/to-noindex", ok),
		r("canonical", "/canonical/external", ok), r("canonical", "/canonical/multiple", ok), r("canonical", "/canonical/in-body", ok),
		r("canonical", "/canonical/header", ok), r("canonical", "/canonical/conflict-header", ok),
		r("noindex", "/noindex/meta", ok), r("noindex", "/noindex/nofollow", ok), r("noindex", "/noindex/none", ok),
		r("noindex", "/noindex/googlebot", ok), r("noindex", "/noindex/index-follow", ok), r("noindex", "/noindex/canonical-conflict", ok),
		r("noindex", "/noindex/in-body", ok), r("noindex", "/noindex/header", ok), r("noindex", "/noindex/header-other-bot", ok),
		r("noindex", "/noindex/header-and-meta", ok), r("noindex", "/noindex/pdf.pdf", ok),
		r("robots.txt", "/robots.txt", ok), r("robots.txt", "/private/secret", ok), r("robots.txt", "/private/allowed-page", ok),
		r("robots.txt", "/search?sessionid=abc123", ok), r("robots.txt", "/files/report.pdf", ok),
		r("robots.txt", "/blog/drafts/public", ok), r("robots.txt", "/blog/drafts/secret", ok), r("robots.txt", "/blocked-for-us/page", ok),
		r("sitemap", "/sitemap_index.xml", ok), r("sitemap", "/sitemap.xml", ok), r("sitemap", "/sitemaps/pages.xml", ok),
		r("sitemap", "/sitemaps/blog.xml", ok), r("sitemap", "/sitemaps/intl.xml", ok), r("sitemap", "/sitemaps/gen.xml.gz", ok),
		r("sitemap", "/sitemaps/malformed.xml", ok), r("sitemap", "/sitemaps/missing.xml", http.StatusNotFound),
		r("sitemap", "/sitemaps/empty.xml", ok), r("sitemap", "/sitemaps/huge.xml.gz", ok),
		r("directives", "/directives/", ok), r("directives", "/directives/snippet", ok), r("directives", "/directives/expiry", ok),
		r("directives", "/directives/noimageindex", ok), r("directives", "/directives/notranslate", ok),
		r("hreflang", "/intl/en/", ok), r("hreflang", "/intl/fr/", ok), r("hreflang", "/intl/de/", ok), r("hreflang", "/intl/invalid", ok),
		r("hreflang", "/intl/header", ok), r("hreflang", "/intl/sitemap-a", ok), r("hreflang", "/intl/sitemap-b", ok),
		r("duplicates", "/dup/page-1", ok), r("duplicates", "/dup/page-2", ok), r("duplicates", "/dup/page-1?sort=asc", ok),
		r("duplicates", "/dup/same-title", ok), r("duplicates", "/dup/same-description", ok), r("duplicates", "/dup/same-h1", ok),
		r("duplicates", "/dup/near", ok),
		r("on-page", "/onpage/no-title", ok), r("on-page", "/onpage/empty-title", ok), r("on-page", "/onpage/whitespace-title", ok),
		r("on-page", "/onpage/long-title", ok), r("on-page", "/onpage/short-title", ok), r("on-page", "/onpage/two-titles", ok),
		r("on-page", "/onpage/no-description", ok), r("on-page", "/onpage/empty-description", ok), r("on-page", "/onpage/long-description", ok),
		r("on-page", "/onpage/two-descriptions", ok), r("on-page", "/onpage/no-h1", ok), r("on-page", "/onpage/multiple-h1", ok),
		r("on-page", "/onpage/empty-h1", ok), r("on-page", "/onpage/thin", ok), r("on-page", "/onpage/headings", ok),
		r("on-page", "/onpage/soft-404", ok),
		r("malformed HTML", "/malformed/unclosed", ok), r("malformed HTML", "/malformed/head-in-body", ok), r("malformed HTML", "/malformed/bare", ok),
		r("malformed HTML", "/malformed/broken-attributes", ok), r("malformed HTML", "/malformed/nul-bytes", ok),
		r("malformed HTML", "/malformed/text-plain", ok), r("malformed HTML", "/malformed/no-content-type", ok),
		r("non-UTF-8", "/charset/latin1", ok), r("non-UTF-8", "/charset/windows-1252", ok), r("non-UTF-8", "/charset/http-equiv", ok),
		r("non-UTF-8", "/charset/header-wins", ok), r("non-UTF-8", "/charset/utf8-bom", ok), r("non-UTF-8", "/charset/shift-jis", ok),
		r("oversized", "/large/oversized", ok), r("oversized", "/large/chunked", ok),
		r("slow", "/slow/page", ok), r("slow", "/slow/trickle", ok),
		r("429 Retry-After", "/ratelimit/once", http.StatusTooManyRequests), // first request only
		r("429 Retry-After", "/ratelimit/always", http.StatusTooManyRequests), r("429 Retry-After", "/ratelimit/http-date", http.StatusServiceUnavailable),
		r("client-side JavaScript", "/js/app", ok), r("client-side JavaScript", "/static/app.js", ok), r("client-side JavaScript", "/js/framework-root", ok),
		r("client-side JavaScript", "/js/links-only-rendered", ok), r("client-side JavaScript", "/js/only-linked-by-js", ok),
		r("client-side JavaScript", "/js/fetch-content", ok), r("client-side JavaScript", "/js/console-error", ok),
		r("client-side JavaScript", "/js/blocked-resource", ok), r("client-side JavaScript", "/js/slow-render", ok),
		r("client-side JavaScript", "/js/private-subresource", ok), r("client-side JavaScript", "/static/private-probe.js", ok),
		r("client-side JavaScript", "/redirect/to-loopback-probe", found), r("client-side JavaScript", "/js/alert", ok),
		r("changed after rendering", "/js/canonical-change", ok), r("changed after rendering", "/js/noindex-injected", ok),
		r("changed after rendering", "/js/noindex-removed", ok), r("changed after rendering", "/structured/js-injected", ok),
		r("markdown negotiation", "/markdown/negotiated", ok), r("markdown negotiation", "/markdown/negotiated.md", ok),
		r("markdown negotiation", "/markdown/no-vary", ok), r("markdown negotiation", "/markdown/mismatch", ok),
		r("markdown negotiation", "/markdown/html-only", ok), r("markdown negotiation", "/markdown/throttled", ok),
		r("markdown negotiation", "/markdown/alternate-redirect", ok), r("markdown negotiation", "/markdown/old.md", moved),
		r("llms.txt", "/llms.txt", ok), r("llms.txt", "/llms-full.txt", ok),
		r("usage preferences", "/ai/content-usage", ok), r("usage preferences", "/ai/content-usage-invalid", ok),
		r("accessibility", "/a11y/controls", ok),
		r("JSON-LD", "/structured/article", ok), r("JSON-LD", "/structured/product", ok), r("JSON-LD", "/structured/graph", ok),
		r("JSON-LD", "/structured/invalid-json", ok), r("JSON-LD", "/structured/microdata", ok), r("JSON-LD", "/structured/rdfa", ok),
		r("JSON-LD", "/structured/none", ok),
		r("images", "/images/gallery", ok), r("images", "/static/img/logo.png", ok), r("images", "/static/img/large.png", ok),
		r("images", "/static/img/missing.png", http.StatusNotFound),
		r("external links", "/links/external", ok),
		x("external links", "/", ok), x("external links", "/ok", ok), x("external links", "/deeper", ok),
		x("external links", "/404", http.StatusNotFound), x("external links", "/500", http.StatusInternalServerError),
		x("external links", "/redirect", moved), x("external links", "/robots.txt", ok), x("external links", "/img/photo.png", ok),
		x("llms.txt", "/llms.txt", ok),
	}
}

// Cases lists the case names of handoff section 14 that Routes must cover.
func Cases() []string {
	return []string{
		"link graph", "redirect chain", "redirect loop", "404 and 500", "canonical", "noindex", "robots.txt",
		"sitemap", "hreflang", "duplicates", "malformed HTML", "non-UTF-8", "oversized", "slow",
		"429 Retry-After", "client-side JavaScript", "changed after rendering", "markdown negotiation",
		"llms.txt", "JSON-LD", "images", "external links",
		// Not named in section 14, but needed by the on-page rules and
		// the agent-view checks (Phase 3).
		"on-page", "usage preferences", "accessibility", "directives",
	}
}
