// SPDX-License-Identifier: Apache-2.0

package fixturesite

import "github.com/PeakFocal/peakfocal-crawler/internal/brand"

// homeBody links to every case, and includes link forms a URL normaliser
// must handle.
const homeBody = `<h1>Acme Widgets</h1>
<p>Fixture site home. Every test case is reachable from here, except the orphan page.</p>
<h2>Sections</h2>
<ul>
<li><a href="/about">About</a></li>
<li><a href="/products/">Products</a></li>
<li><a href="/blog/">Blog</a></li>
<li><a href="/redirects/">Redirects</a></li>
<li><a href="/canonical/self">Canonical: self</a></li>
<li><a href="/canonical/to-target">Canonical: to target</a></li>
<li><a href="/canonical/relative">Canonical: relative</a></li>
<li><a href="/canonical/chain-a">Canonical: chain</a></li>
<li><a href="/canonical/to-404">Canonical: to 404</a></li>
<li><a href="/canonical/to-redirect">Canonical: to redirect</a></li>
<li><a href="/canonical/to-noindex">Canonical: to noindex</a></li>
<li><a href="/canonical/external">Canonical: external</a></li>
<li><a href="/canonical/multiple">Canonical: multiple</a></li>
<li><a href="/canonical/in-body">Canonical: in body</a></li>
<li><a href="/canonical/header">Canonical: header</a></li>
<li><a href="/canonical/conflict-header">Canonical: header conflict</a></li>
<li><a href="/noindex/meta">Noindex: meta</a></li>
<li><a href="/noindex/nofollow">Noindex: nofollow</a></li>
<li><a href="/noindex/none">Noindex: none</a></li>
<li><a href="/noindex/googlebot">Noindex: googlebot</a></li>
<li><a href="/noindex/index-follow">Noindex: index follow</a></li>
<li><a href="/noindex/canonical-conflict">Noindex: with canonical</a></li>
<li><a href="/noindex/in-body">Noindex: in body</a></li>
<li><a href="/noindex/header">Noindex: header</a></li>
<li><a href="/noindex/header-other-bot">Noindex: header for another bot</a></li>
<li><a href="/noindex/header-and-meta">Noindex: header and meta</a></li>
<li><a href="/noindex/pdf.pdf">Noindex: PDF</a></li>
<li><a href="/intl/en/">International</a></li>
<li><a href="/intl/invalid">Hreflang: invalid</a></li>
<li><a href="/intl/header">Hreflang: header</a></li>
<li><a href="/intl/sitemap-a">Hreflang: sitemap A</a></li>
<li><a href="/intl/sitemap-b">Hreflang: sitemap B</a></li>
<li><a href="/dup/">Duplicates</a></li>
<li><a href="/onpage/">On-page</a></li>
<li><a href="/directives/">Robots directives</a></li>
<li><a href="/malformed/">Malformed HTML</a></li>
<li><a href="/charset/">Encodings</a></li>
<li><a href="/large/oversized">Oversized response</a></li>
<li><a href="/large/chunked">Oversized chunked response</a></li>
<li><a href="/slow/page">Slow response</a></li>
<li><a href="/slow/trickle">Trickled response</a></li>
<li><a href="/ratelimit/once">Rate limited once</a></li>
<li><a href="/ratelimit/always">Always rate limited</a></li>
<li><a href="/ratelimit/http-date">503 with a date</a></li>
<li><a href="/status/410">Gone</a></li>
<li><a href="/status/503">Unavailable</a></li>
<li><a href="/links/broken">Broken links</a></li>
<li><a href="/links/external">External links</a></li>
<li><a href="/js/">JavaScript</a></li>
<li><a href="/markdown/negotiated">Markdown negotiation</a></li>
<li><a href="/markdown/no-vary">Markdown without Vary</a></li>
<li><a href="/markdown/mismatch">Markdown mismatch</a></li>
<li><a href="/markdown/html-only">HTML only</a></li>
<li><a href="/ai/content-usage">Usage preference header</a></li>
<li><a href="/ai/content-usage-invalid">Unrecognised usage preferences</a></li>
<li><a href="/a11y/controls">Controls without names</a></li>
<li><a href="/structured/article">Structured data: article</a></li>
<li><a href="/structured/product">Structured data: product</a></li>
<li><a href="/structured/graph">Structured data: graph</a></li>
<li><a href="/structured/invalid-json">Structured data: invalid</a></li>
<li><a href="/structured/microdata">Structured data: microdata</a></li>
<li><a href="/structured/rdfa">Structured data: RDFa</a></li>
<li><a href="/structured/none">Structured data: none</a></li>
<li><a href="/images/gallery">Images</a></li>
<li><a href="/gen/0">Generated pages</a></li>
</ul>
<h2>Robots cases</h2>
<ul>
<li><a href="/private/secret">Disallowed</a></li>
<li><a href="/private/allowed-page">Allowed by a longer rule</a></li>
<li><a href="/search?sessionid=abc123">Disallowed by a wildcard</a></li>
<li><a href="/search?q=widgets">Allowed search</a></li>
<li><a href="/files/report.pdf">Disallowed by a $ rule</a></li>
<li><a href="/files/report.pdf?download=1">Not matched by the $ rule</a></li>
<li><a href="/blog/drafts/public">Allowed draft</a></li>
<li><a href="/blog/drafts/secret">Disallowed draft</a></li>
<li><a href="/blocked-for-us/page">Disallowed for this crawler only</a></li>
</ul>
<h2>Link forms</h2>
<ul>
<li><a href="/about#team">Fragment</a></li>
<li><a href="/about?utm_source=newsletter&amp;utm_medium=email">Tracking parameters</a></li>
<li><a href="/blog/../about">Dot segments</a></li>
<li><a href="HTTP://{{HOST}}/products/">Upper-case scheme</a></li>
<li><a href="/caf%c3%a9">Lower-case percent-encoding</a></li>
<li><a href="/caf%C3%A9">Upper-case percent-encoding</a></li>
<li><a href="products/widget-a">Relative path</a></li>
<li><a href="//{{HOST}}/contact">Scheme-relative</a></li>
<li><a href="{{BASE}}/privacy">Absolute</a></li>
<li><a href="/products/" rel="nofollow">Nofollow internal</a></li>
<li><a href="/about"></a></li>
<li><a href="/blog/"><img src="/static/img/logo.png" alt="Blog logo link"></a></li>
<li><a href="mailto:hello@example.com">Mail</a></li>
<li><a href="tel:+15550100">Phone</a></li>
<li><a href="javascript:void(0)">Script</a></li>
<li><a href="">Empty href</a></li>
<li><a>No href</a></li>
<li><a href="ftp://{{HOST}}/file">Other scheme</a></li>
</ul>
<aside><a href="/privacy">Aside link</a></aside>
`

// robotsTxt has wildcard and $ rules, longest-match cases, AI user-agent
// groups and usage-preference lines. The groups are test data, not a claim
// about how any vendor behaves.
func robotsTxt() string {
	return `# Fixture robots.txt
User-agent: *
Crawl delay 10
Disallow: /private/
Allow: /private/allowed-page
Disallow: /*?sessionid=
Disallow: /*.pdf$
Disallow: /blog/drafts/
Allow: /blog/drafts/public$
Content-Signal: search=yes, ai-input=yes, ai-train=no

User-agent: ` + brand.UserAgentToken + `
Disallow: /private/
Allow: /private/allowed-page
Disallow: /*?sessionid=
Disallow: /*.pdf$
Disallow: /blog/drafts/
Allow: /blog/drafts/public$
Disallow: /blocked-for-us/

User-agent: Googlebot
Allow: /

User-agent: GPTBot
Disallow: /

User-agent: OAI-SearchBot
Disallow: /

User-agent: ChatGPT-User
Allow: /

User-agent: Google-Extended
Disallow: /

User-agent: ClaudeBot
Disallow: /blog/
Allow: /

User-agent: Claude-SearchBot
Disallow: /

User-agent: PerplexityBot
User-agent: CCBot
Disallow: /
Content-Usage: train-ai=n

User-agent: Applebot-Extended
Disallow: /private/
Content-Signal: ai-train=maybe

Sitemap: {{BASE}}/sitemap_index.xml
`
}

// externalRobotsTxt belongs to the external host.
const externalRobotsTxt = `User-agent: *
Disallow: /private/
`
