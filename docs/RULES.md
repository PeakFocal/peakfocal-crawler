# Rules

Generated from internal/rules/catalogue.go by `go generate ./internal/rules` (or `make rules-doc`). Do not edit by hand.

86 rules. Every rule links to the documentation or standard it is based on; every link returned HTTP 200 when checked on 2026-12-18. Thresholds are configurable defaults, not facts: override them with `rules.thresholds` ("RULE_ID.threshold_name" = value) in a profile, and turn rules off with `rules.disabled`. Page rules run as each result is written; site rules run in the analysis pass. No rule claims that a robots.txt setting guarantees inclusion, exclusion, training behaviour or AI citation. Effort (the typical work to fix) and impact (how much the problem can hold back crawling, indexing or extraction) are this tool's editorial grades; the audit report orders quick wins and actions by them (docs/RUBRIC.md).

## response_links

### BROKEN_EXTERNAL_LINK

Page links to an external URL that answers with an error.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: The external URL answered this crawler with a 4xx or 5xx status or could not be fetched, so visitors following the link may reach an error page. Some sites refuse automated clients (401, 403 or 429), so check the URL in a browser before changing the link.
- Fix: Update each link to the external page's current address or remove it.
- Validate: Re-crawl with external link checks on: no link on the page leads to an external URL with status 400 or above or a fetch error.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes) [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable)

### BROKEN_INTERNAL_LINK

Page links to an internal URL that answers with an error.

- Severity: error
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: The linked URL answered this crawler with a 4xx or 5xx status or could not be fetched. Google does not use content from URLs that return 4xx or 5xx status codes, and visitors following the link reach an error.
- Fix: Point each link at a working URL (the moved page, or a related page), or restore the target; remove links to content that is gone.
- Validate: Re-crawl: no link on the page leads to an internal URL with status 400 or above or a fetch error.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes) [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable)

### CLIENT_ERROR_4XX

Internal URL answers with a 4xx client error.

- Severity: error
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: high
- Why: Google does not index URLs that return a 4xx status code, and drops indexed URLs that start returning one. 429 is reported with server errors, as Google treats it that way.
- Fix: Restore the page, redirect it to its replacement with a 301 or 308, or remove the internal links and sitemap entries that lead to it.
- Validate: Re-crawl: the URL answers 2xx (or redirects to a 2xx page), or nothing on the site links to it any more.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### INTERNAL_LINK_TO_REDIRECT

Page links to an internal URL that redirects.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: Google's guide to site moves asks for internal links to be changed from the old URLs to the new ones, which saves visitors and crawlers a request and keeps link signals on one address.
- Fix: Change each link to the URL the redirect leads to.
- Validate: Re-crawl: no link on the page leads to an internal URL that redirects.
- Rationale: [Google Search Central: Site moves with URL changes (avoid chaining redirects)](https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes) [Google Search Central: Redirects and Google Search](https://developers.google.com/search/docs/crawling-indexing/301-redirects)

### META_REFRESH_REDIRECT

Page redirects with a meta refresh.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Google treats an instant meta refresh as a permanent redirect and a delayed one as temporary, but a server-side redirect (301 or 308) is the more reliable signal, and visitors and crawlers that do not read the HTML never see a meta refresh.
- Fix: Replace the meta refresh with a server-side redirect to the target.
- Validate: Re-crawl: the page has no &lt;meta http-equiv="refresh"&gt; with a URL.
- Rationale: [Google Search Central: Redirects and Google Search](https://developers.google.com/search/docs/crawling-indexing/301-redirects)

### MIXED_CONTENT

https page loads scripts, stylesheets or frames over plain http.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The page is served over https but its raw HTML loads blockable content (a script, stylesheet, frame, embedded object, text track, or a preload of such a resource) from an http URL. The W3C Mixed Content specification has browsers block such requests, so the page can lose its styling, behaviour or embedded content for visitors, and for any agent that renders it. Images, audio and video over http are upgradeable (browsers upgrade them to https) and are listed as evidence but do not trigger the rule.
- Fix: Load every subresource over https: change the http:// URLs to https:// (or to relative URLs on the same https site), after checking that each resource is available over https.
- Validate: Re-crawl: the page's raw HTML loads no script, stylesheet, frame, object, embed, track or preload of them from an http:// URL.
- Rationale: [W3C Mixed Content](https://www.w3.org/TR/mixed-content/) [web.dev: What is mixed content?](https://web.dev/articles/what-is-mixed-content)

### REDIRECT_CHAIN

Internal URL redirects through a chain of redirects.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Threshold max_hops: 1 hops (default). Redirects allowed before the final URL; Google advises redirecting to the final destination directly (one hop) and keeping chains short, ideally no more than 3 and fewer than 5. Googlebot follows up to 10 hops.
- Why: Each extra redirect adds latency for users, not every user agent follows long chains, and Googlebot follows at most 10 hops. Google advises redirecting to the final destination directly.
- Fix: Change the first redirect to point straight at the final URL, and update internal links to use the final URL.
- Validate: Re-crawl: the URL reaches its final URL in no more redirects than max_hops.
- Rationale: [Google Search Central: Site moves with URL changes (avoid chaining redirects)](https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### REDIRECT_LOOP

Internal URL is caught in a redirect loop.

- Severity: error
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: The redirects lead back to a URL already visited, so no client reaches a page. RFC 9110 asks clients to detect and stop such loops, which means the URL never resolves.
- Fix: Break the loop: make one URL in the chain answer 200 with the content, and point the others at it.
- Validate: Re-crawl: following the redirects from this URL ends at a URL that answers 200.
- Rationale: [RFC 9110 HTTP Semantics, section 15.4 Redirection 3xx](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.4) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### REDIRECT_TO_ERROR

Internal URL redirects to a URL that does not answer 2xx.

- Severity: error
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: The redirect ends at a URL that answers with an error, cannot be fetched or stops redirecting nowhere (for example a redirect without a Location header or more than 10 hops); Google reports such failed redirections and indexes nothing for them.
- Fix: Point the redirect at a URL that answers 200, or answer 404 or 410 here if the content is gone.
- Validate: Re-crawl: the redirects from this URL end at a URL with a 2xx status.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### SERVER_ERROR_5XX

Internal URL answers with a 5xx server error or 429.

- Severity: error
- Kind: deterministic
- Scope: page
- Effort: high
- Impact: high
- Why: Google ignores content from URLs that answer 5xx, slows its crawling of the site, and eventually drops indexed URLs that keep answering 5xx; it treats 429 as a server error too.
- Fix: Find out why the server fails for this URL (logs, timeouts, capacity) and make it answer 200 with the page, or a deliberate 404 or 410 if the page is gone.
- Validate: Re-crawl: the URL answers a status below 500 and not 429.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### SOFT_404

Page answers 2xx but reads as a "not found" error page.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Threshold max_main_words: 100 words (default). A review default only: Google names an empty page or an error message but gives no word count. A page whose main content is longer is taken to have real content and is not reported.
- Why: Google states that when a URL answers with a 2xx status but its content suggests an error, such as an empty page or an error message, Search Console reports a soft 404. This rule is a heuristic of this tool, not Google's test: it needs a "not found" message (English phrases only) in the title or H1, and a main content of at most max_main_words words. When the main content was not measured, the URL is reported on the message alone and its evidence is labelled "one signal".
- Fix: If the page is gone, make the URL answer 404 or 410, or redirect it to its replacement with a 301 or 308. If the page is real, change the title or heading that reads as an error and give the page its content.
- Validate: Re-crawl: the URL answers 404 or 410 or redirects, or its title and H1 no longer read as a "not found" message, or its main content is longer than max_main_words.
- Rationale: [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

## indexability

### BLOCKED_BY_ROBOTS

Internal URL is disallowed by robots.txt.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: robots.txt disallows crawling this URL for the user agent of the crawl, so crawlers that follow robots.txt for that agent do not fetch it. robots.txt controls crawling, not indexing: Google may still index a disallowed URL without its content.
- Fix: If the URL should be crawled, remove or narrow the matching Disallow line; to keep a page out of Google, use noindex on a crawlable page instead.
- Validate: Re-crawl: the URL is fetched, or the matching robots.txt line is still there because it is intended.
- Rationale: [Google Search Central: Introduction to robots.txt](https://developers.google.com/search/docs/crawling-indexing/robots/intro) [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

### CANONICALISED

Page names another URL as canonical.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: A rel="canonical" link to another URL is a strong signal that the other URL should be the canonical one, so this URL is unlikely to be shown in search results. That is right for duplicates and a problem for pages meant to rank on their own.
- Fix: If this page should appear in search on its own, make its canonical point to itself; otherwise keep it and link internally to the canonical URL.
- Validate: Re-crawl: the page's canonical names the page itself, or still names the intended canonical URL.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization)

### CANONICAL_TO_NON_200

Canonical URL does not answer 200.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The page names a canonical URL that redirects, answers with an error or cannot be fetched. Google does not index URLs that answer 4xx or 5xx, so the canonical signal points at a URL that cannot be the canonical page.
- Fix: Point rel="canonical" at the final, working URL of the preferred page (status 200).
- Validate: Re-crawl: the canonical URL answers 200.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### CONFLICTING_CANONICALS

Page names more than one canonical URL.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The page's rel="canonical" links in the HTML head and HTTP Link headers name different URLs. Google asks not to specify different URLs as canonical for the same page using different techniques, so the page gives no clear preference.
- Fix: Keep one canonical URL: remove the extra rel="canonical" links, or make the HTML and the HTTP header name the same URL.
- Validate: Re-crawl: every canonical link of the page names the same URL.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### CONFLICTING_ROBOTS_DIRECTIVES

Page has conflicting robots rules.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The robots meta tags and X-Robots-Tag headers that apply to Googlebot contradict each other (index and noindex, or follow and nofollow). Google applies the more restrictive rule, which may not be what was intended.
- Fix: Keep one set of rules for the page: remove the robots meta tag or header value that is not intended.
- Validate: Re-crawl: the robots rules that apply to the page no longer contradict each other.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### NOFOLLOW

Page has a nofollow robots rule.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: A nofollow (or none) robots rule asks Google not to follow the links on the page, so pages that are linked only from it may not be discovered through it. It may well be intended.
- Fix: If the links should be followed, remove nofollow or none from the robots meta tag or X-Robots-Tag header; if it is intended, no change is needed.
- Validate: Re-crawl: no robots rule that applies to Googlebot says nofollow or none.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### NOIMAGEINDEX

Page has a noimageindex rule.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: A noimageindex rule asks Google not to index the images on the page. It may well be intended.
- Fix: If the images should be findable, remove noimageindex from the robots meta tag or X-Robots-Tag header.
- Validate: Re-crawl: no robots rule that applies to Googlebot says noimageindex.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### NOINDEX

Page has a noindex rule.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: A noindex rule in a robots meta tag or X-Robots-Tag header that applies to all crawlers or to Googlebot keeps the page out of Google Search. That is right for pages that should not appear in search and a problem for pages that should.
- Fix: If the page should appear in search, remove the noindex rule from the robots meta tag and the X-Robots-Tag header; otherwise no change is needed.
- Validate: Re-crawl: the page is indexable, or the noindex rule is still present because it is intended.
- Rationale: [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing) [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### NOTRANSLATE

Page has a notranslate rule.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: A notranslate rule asks Google not to offer a translation of the page in search results. It may well be intended.
- Fix: If translation should be offered, remove notranslate from the robots meta tag or X-Robots-Tag header.
- Validate: Re-crawl: no robots rule that applies to Googlebot says notranslate.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### PAGE_EXPIRY

Page has an unavailable_after rule.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: An unavailable_after rule asks Google to stop showing the page in search results after the given date. The crawler does not compare the date with the clock, so a date that has passed is reported the same way as a future one.
- Fix: Check that the date is intended; remove unavailable_after if the page should stay in search results.
- Validate: Re-crawl: no robots rule that applies to Googlebot has unavailable_after.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### ROBOTS_TXT_SYNTAX

robots.txt has lines that may be ignored.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: Google ignores invalid lines in robots.txt, and RFC 9309 tells a crawler to use the rules it can parse. A line without a colon, a rule before any user-agent line or a path that does not start with / may be ignored by a crawler that follows RFC 9309, so the rule the author meant may not be applied.
- Fix: Correct each listed line so it reads "field: value", put each rule under a user-agent line, and start each path with /.
- Validate: Re-crawl: robots.txt has no line that the parser cannot use as written.
- Rationale: [Google Crawling Infrastructure: How Google interprets the robots.txt specification](https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec) [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

### ROBOTS_TXT_UNREACHABLE

robots.txt answers with a server error.

- Severity: error
- Kind: deterministic
- Scope: site
- Effort: high
- Impact: high
- Why: When robots.txt answers 5xx or 429, Google stops crawling the site at first and keeps trying to fetch the file, and RFC 9309 tells a crawler to assume that everything is disallowed when the file cannot be reached. A missing robots.txt (4xx) is not a finding: it means nothing is disallowed.
- Fix: Find out why the robots.txt URL fails and make it answer 200, or a plain 404 if the site has no robots.txt.
- Validate: Re-crawl: robots.txt answers 2xx or 4xx other than 429.
- Rationale: [Google Crawling Infrastructure: How Google interprets the robots.txt specification](https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec) [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

### SNIPPET_RESTRICTED

Page restricts its snippet.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: A nosnippet or max-snippet:0 rule tells Google not to show a text snippet for the page in search results. It may well be intended.
- Fix: If a snippet is wanted, remove nosnippet or raise max-snippet in the robots meta tag or X-Robots-Tag header.
- Validate: Re-crawl: no robots rule that applies to Googlebot says nosnippet or max-snippet:0.
- Rationale: [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag) [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

## on_page

### CONTENT_DUPLICATE

Several indexable pages have exactly the same content.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: medium
- Why: When the same content is reachable at several URLs, Google picks one as canonical and treats the others as duplicates; without a canonical preference the site does not choose which URL is shown.
- Fix: Choose the preferred URL and point the duplicates at it with rel="canonical" or a redirect, or make each page's content distinct.
- Validate: Re-crawl: no other indexable page has the same visible text.
- Rationale: [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### DESCRIPTION_DUPLICATE

Several indexable pages share the same meta description.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: low
- Why: Google notes that identical or similar descriptions on every page of a site are not helpful when individual pages appear in search results, and asks for descriptions that describe each page.
- Fix: Write a description for each page from its own content, or generate one programmatically from page data.
- Validate: Re-crawl: no other indexable page has the same meta description.
- Rationale: [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

### DESCRIPTION_MISSING

Page has no meta description.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: Google may use the meta description for the snippet in search results when it describes the page better than on-page text; without one, Google builds the snippet from the page content.
- Fix: Add a &lt;meta name="description"&gt; with a short, specific summary of this page.
- Validate: Re-crawl: the page has a non-empty meta description.
- Rationale: [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

### DESCRIPTION_MULTIPLE

Page has more than one meta description.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: The HTML Standard allows no more than one meta element named description per document. Google may use the meta description for the snippet, and with several it is not clear which one is meant.
- Fix: Keep one &lt;meta name="description"&gt; and remove the others, including any a plugin or theme adds.
- Validate: Re-crawl: the page has exactly one meta description.
- Rationale: [WHATWG HTML Standard: Standard metadata names (description)](https://html.spec.whatwg.org/multipage/semantics.html#standard-metadata-names) [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

### DESCRIPTION_TOO_LONG

Meta description is longer than the configured maximum.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Threshold max_chars: 160 characters (default). A display default, not a Google limit: Google sets no maximum length and truncates snippets as needed, typically to fit the device width.
- Why: Snippets are truncated in search results as needed, so the end of a long description may not be shown.
- Fix: Put the most useful part of the description first and cut what is not needed.
- Validate: Re-crawl: the meta description has no more characters than max_chars.
- Rationale: [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

### H1_MISSING

Page has no H1 heading.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The W3C accessibility tutorial uses a rank 1 heading (&lt;h1&gt;) as the page's main heading, which helps screen reader users find the main content. Google's SEO Starter Guide recommends headings to help users navigate, and says the number and order of headings do not matter to Google Search.
- Fix: Mark up the page's main heading as &lt;h1&gt; with text that describes the page.
- Validate: Re-crawl: the page has an &lt;h1&gt; with text in the raw HTML.
- Rationale: [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/) [Google Search Central: SEO Starter Guide](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)

### H1_MULTIPLE

Page has more than one H1 heading.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: Several rank 1 headings make the main heading of the page unclear to screen reader users, who navigate by heading rank (W3C accessibility tutorial). Google's SEO Starter Guide says the number and order of headings do not matter to Google Search, so this is a structure check, not a ranking one.
- Fix: Keep one &lt;h1&gt; for the page's main heading and make the others lower-rank headings that nest under it.
- Validate: Re-crawl: the page has exactly one &lt;h1&gt;.
- Rationale: [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/) [Google Search Central: SEO Starter Guide](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)

### HEADING_LEVEL_SKIPPED

Heading level skips a rank.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: The W3C tutorial on headings says that skipping heading ranks, such as an &lt;h4&gt; straight after an &lt;h2&gt;, can be confusing and should be avoided where possible. Headings are how readers and tools skim the structure of a page.
- Fix: Use the next heading level down for each subsection, and style headings with CSS rather than by choosing a different level.
- Validate: Re-crawl: no heading is more than one level deeper than the heading before it.
- Rationale: [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/)

### HTML_LANG_MISSING

Page does not declare its language.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The html element has no lang attribute (or an empty one) in the raw HTML or, when the page was rendered, in the rendered DOM, so the page's language cannot be programmatically determined. WCAG 2.2 success criterion 3.1.1 asks for it; screen readers, translation tools and software that processes the text use it to read the content correctly.
- Fix: Add the page's main language to the html element, for example &lt;html lang="en"&gt;.
- Validate: Re-crawl: the page's html element has a non-empty lang attribute.
- Rationale: [W3C WCAG 2.2: Understanding Success Criterion 3.1.1 Language of Page](https://www.w3.org/WAI/WCAG22/Understanding/language-of-page.html)

### LOW_WORD_COUNT

Page has fewer words than the configured minimum.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: high
- Impact: medium
- Threshold min_words: 200 words (default). A review default only: Google states it has no preferred word count. Pages under it are listed so a person can judge whether they offer enough substance.
- Why: Google states it has no preferred word count; its guidance asks whether content provides substantial, complete information. A page with very little text may not, so it is listed for review.
- Fix: Check whether the page fully serves its purpose; add the information a visitor needs, merge it with a related page, or keep it if it is complete as it is.
- Validate: Re-crawl: the page has at least min_words words of visible text, or a person has confirmed it is complete.
- Rationale: [Google Search Central: Creating helpful, reliable, people-first content](https://developers.google.com/search/docs/fundamentals/creating-helpful-content)

### NEAR_DUPLICATE

Several pages have nearly the same content.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: medium
- Why: When pages carry almost the same content, Google groups them as duplicates and picks one as canonical. Nearly identical pages are found by comparing a SimHash of the visible text of each page, which is a similarity estimate, not proof; the distance is set by analysis.near_duplicate_distance.
- Fix: Check whether the pages are meant to differ. If not, point them at one preferred URL with rel="canonical" or a redirect; if they are, make their content distinct.
- Validate: Re-crawl: the page is in no near-duplicate group.
- Rationale: [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### TITLE_DUPLICATE

Several indexable pages share the same title.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: medium
- Why: Google asks for distinct text in the &lt;title&gt; element of each page and to avoid repeated or boilerplate titles, which make pages hard to tell apart in search results.
- Fix: Give each page a title that describes its own content; if the pages are duplicates, consolidate them with a canonical URL or a redirect.
- Validate: Re-crawl: no other indexable page has the same title.
- Rationale: [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

### TITLE_MISSING

Page has no title or an empty title.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: high
- Why: Google asks that every page has a title in the &lt;title&gt; element; it is a main source of the title link shown in search results.
- Fix: Add one &lt;title&gt; element in &lt;head&gt; with a concise, descriptive title for this page.
- Validate: Re-crawl: the page has a non-empty &lt;title&gt; in the raw HTML.
- Rationale: [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

### TITLE_MULTIPLE

Page has more than one <title> element.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Why: The HTML Standard allows no more than one title element per document. When a page has several, which one a search engine uses for the title link is not under the site's control.
- Fix: Keep one &lt;title&gt; in the &lt;head&gt; and remove the others, including any a script or plugin adds.
- Validate: Re-crawl: the page has exactly one &lt;title&gt; element.
- Rationale: [WHATWG HTML Standard: The title element](https://html.spec.whatwg.org/multipage/semantics.html#the-title-element) [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

### TITLE_TOO_LONG

Title is longer than the configured maximum.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Threshold max_chars: 60 characters (default). A display default, not a Google limit: Google sets no maximum title length and truncates title links as needed, typically to fit the device width.
- Why: Google advises against unnecessarily long or verbose titles; long titles are truncated in search results, so the end of the title may not be seen.
- Fix: Shorten the title to the words that describe the page, putting the most distinctive part first.
- Validate: Re-crawl: the title has no more characters than max_chars.
- Rationale: [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

### TITLE_TOO_SHORT

Title is shorter than the configured minimum.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: low
- Threshold min_chars: 10 characters (default). A review default, not a Google rule: very short titles tend to be vague descriptors such as "Home".
- Why: Google asks for descriptive titles and gives vague descriptors such as "Home" as an example to avoid; a very short title rarely describes the page.
- Fix: Write a title that says what this page is about, so it can be told apart from other pages in search results.
- Validate: Re-crawl: the title has at least min_chars characters.
- Rationale: [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

## canonicals_international

### CANONICAL_CHAIN

Canonical URL names yet another canonical URL.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The page names a canonical URL whose own canonical names a different URL (or leads back in a loop), so the page does not point at the preferred URL directly. Google treats rel="canonical" as a strong signal that the named URL should become canonical; Google's documentation does not address chains, and this tool reports them because the named URL itself points elsewhere.
- Fix: Point every page's canonical directly at the final preferred URL, which should name itself as canonical.
- Validate: Re-crawl: the canonical URL of the page names itself as canonical.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### CANONICAL_HTTPS_TO_HTTP

https page names an http canonical URL.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Google prefers an https page over an equivalent http page as the canonical, and lists an https page whose rel="canonical" points to the http page as a conflicting signal that can make Google choose the http URL.
- Fix: Change the canonical URL to the https address of the page.
- Validate: Re-crawl: the canonical URL of the https page uses https.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### CANONICAL_MISSING

Indexable page has no canonical URL.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Google recommends a rel="canonical" link on the canonical page itself (a self-referential canonical), so that the page keeps its preferred URL when it is also reachable with other parameters or paths.
- Fix: Add &lt;link rel="canonical" href="..."&gt; with the page's preferred absolute URL to the &lt;head&gt;.
- Validate: Re-crawl: the page names a canonical URL in its &lt;head&gt; or in a Link header.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### CANONICAL_OUTSIDE_HEAD

Canonical link is in the <body>.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Google accepts a rel="canonical" link element only inside the &lt;head&gt;. A canonical link in the &lt;body&gt;, often a sign of markup injected by a script or a broken &lt;head&gt;, is ignored.
- Fix: Move the canonical link into the &lt;head&gt;, and check for unclosed or misplaced elements that end the &lt;head&gt; early.
- Validate: Re-crawl: the page has no rel=canonical link in the &lt;body&gt;.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### CANONICAL_TO_NONINDEXABLE

Canonical URL is noindex or blocked by robots.txt.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: Google advises against using noindex to stop a page from being chosen as canonical, because noindex removes the page from Search completely, and a page blocked by robots.txt cannot be read to see its content or its noindex rule. A canonical URL that is either of these gives search engines nothing to consolidate to.
- Fix: Point the canonical at an indexable page, or remove the noindex rule or the robots.txt block from the canonical page.
- Validate: Re-crawl: each canonical URL is an indexable page that robots.txt allows.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing)

### HREFLANG_INVALID_LANG

hreflang value is not a language code Google supports.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: Google supports a language code in ISO 639-1 format, optionally with an ISO 15924 script (zh-Hant) and an officially assigned ISO 3166-1 Alpha 2 region (en-GB), or x-default. Other codes, such as es-419 or a country code alone, are not supported, and reserved region codes such as UK, EU or UN have no effect.
- Fix: Correct the value, for example en, en-GB, zh-Hant or x-default.
- Validate: Re-crawl: every hreflang value of the page is a language code Google supports, or x-default.
- Rationale: [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions) [RFC 5646 Tags for Identifying Languages (BCP 47)](https://www.rfc-editor.org/rfc/rfc5646.html)

### HREFLANG_MISSING_SELF

hreflang annotations do not include the page itself.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: Google's guidelines say each language version must list itself as well as all other language versions.
- Fix: Add an hreflang annotation for the page's own URL and language, using the same method (HTML, HTTP header or sitemap) as the others.
- Validate: Re-crawl: the page's hreflang annotations include its own URL.
- Rationale: [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

### HREFLANG_NO_RETURN

hreflang annotation has no return link.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: medium
- Why: Google ignores hreflang annotations that are not confirmed by the other page: if page A names page B as an alternate, B must name A in return.
- Fix: Add the missing return annotation on the alternate page, so each language version lists all the others.
- Validate: Re-crawl: every alternate named by the page names the page in return.
- Rationale: [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

### HREFLANG_NO_XDEFAULT

hreflang annotations have no x-default.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: Google suggests a fallback page for users whose language or region matches none of the alternates, marked with the reserved x-default value, especially on language selectors and pages that redirect by location. Only pages with at least two alternates are checked.
- Fix: Add an hreflang="x-default" annotation that names the fallback page, on every page of the set.
- Validate: Re-crawl: the page's hreflang annotations include x-default.
- Rationale: [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

## images

### IMAGE_BROKEN

Image file answers with an error.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The image URL answered with a 4xx or 5xx status or could not be fetched, so the image does not show and cannot appear in Google Images.
- Fix: Fix the image URL or restore the file; remove the image if it is gone.
- Validate: Re-crawl with image checks on: every image on the page answers 2xx.
- Rationale: [Google Search Central: Google image SEO best practices](https://developers.google.com/search/docs/appearance/google-images) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### IMAGE_MISSING_ALT

Image has no alt attribute.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: medium
- Why: The HTML standard requires an alt attribute on images, with narrow exceptions such as an image captioned by its figure (empty for purely decorative ones). Google uses alt text to understand the image's subject, and it serves people using screen readers.
- Fix: Add an alt attribute to each image: a short description of what the image shows, or alt="" if it is purely decorative.
- Validate: Re-crawl: every &lt;img&gt; on the page has an alt attribute.
- Rationale: [WHATWG HTML Standard: Requirements for providing text to act as an alternative for images](https://html.spec.whatwg.org/multipage/images.html#alt) [Google Search Central: Google image SEO best practices](https://developers.google.com/search/docs/appearance/google-images)

### IMAGE_OVERSIZED

Image file is larger than the configured maximum.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: low
- Threshold max_kb: 200 kilobytes (default). A review default, not a published limit (1 kilobyte = 1,024 bytes, from the Content-Length header). Checked only when image checks are on (check_images).
- Why: Google notes that images are often the largest contributor to page size, which makes pages slow and expensive to load, and recommends image optimisation and responsive images.
- Fix: Compress the image, serve it at the size it is displayed (srcset), or use a more efficient format.
- Validate: Re-crawl with image checks on: every image on the page is at most max_kb kilobytes.
- Rationale: [Google Search Central: Google image SEO best practices](https://developers.google.com/search/docs/appearance/google-images)

## sitemaps

### NOT_IN_SITEMAP

Indexable page is missing from the sitemaps.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The site has sitemaps, but this indexable page is not in any of them. A sitemap tells search engines which pages you think are important and helps them discover URLs; it does not guarantee crawling or indexing.
- Fix: Add the page's canonical URL to a sitemap, or make it non-indexable if it should not be in search.
- Validate: Re-crawl: the page is listed in a sitemap.
- Rationale: [Google Search Central: Learn about sitemaps](https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

### ORPHAN_PAGE

Page is not linked from any crawled page.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: medium
- Impact: high
- Why: Google finds pages mainly through links and asks that every page you care about has a link from at least one other page on the site. This page was found only another way (a sitemap, a canonical or hreflang reference).
- Fix: Link to the page from a relevant page or from the site navigation, or remove it if it is no longer needed.
- Validate: Re-crawl: at least one crawled page links to this page.
- Rationale: [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable) [Google Search Central: Learn about sitemaps](https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview)

### SITEMAP_EMPTY

Sitemap lists no URLs.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The sitemaps.org protocol requires a url entry with a loc in a urlset. A sitemap with none tells search engines nothing.
- Fix: Fill the sitemap with the URLs you want indexed, or remove it and its robots.txt line.
- Validate: Re-crawl: the sitemap lists at least one URL.
- Rationale: [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html)

### SITEMAP_HTTP_URLS

https sitemap lists http URLs.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: Google treats every URL in a sitemap as a suggested canonical, and prefers the https version of a page as canonical. An http URL in a sitemap served over https suggests the less preferred address.
- Fix: List the https address of each page in the sitemap.
- Validate: Re-crawl: no URL in the sitemap uses http.
- Rationale: [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html)

### SITEMAP_INVALID

Sitemap cannot be read.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: The sitemap answered 200 but is not a sitemap or sitemap index in the sitemaps.org format (for example it is not well-formed XML), so search engines cannot read the URLs it lists.
- Fix: Regenerate the sitemap in the sitemaps.org XML format, UTF-8 encoded, and check it opens as XML.
- Validate: Re-crawl: the sitemap parses as a urlset or sitemapindex.
- Rationale: [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

### SITEMAP_LASTMOD_INVALID

Sitemap has an invalid lastmod date.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: The sitemaps.org protocol says lastmod should be in W3C Datetime format (YYYY-MM-DD, optionally with a time and time zone). A value in another format may be ignored. A missing lastmod is not a finding, because the tag is optional.
- Fix: Write each lastmod as a W3C Datetime, for example 2026-12-18 or 2026-12-18T09:30:00+00:00.
- Validate: Re-crawl: every lastmod in the sitemap is a valid W3C Datetime.
- Rationale: [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

### SITEMAP_NON_200

Sitemap lists a URL that does not answer 200.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: Google asks to include in a sitemap the URLs you want to see in search results; a listed URL that redirects, answers with an error or cannot be fetched is not one of them.
- Fix: Remove the URL from the sitemap, or list its final working URL instead.
- Validate: Re-crawl: every URL the sitemaps list answers 200.
- Rationale: [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### SITEMAP_NON_INDEXABLE

Sitemap lists a URL that is noindex or canonicalised.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: A sitemap should list the canonical URLs you want shown in search results. A listed URL with a noindex rule, or one that names another URL as canonical, sends a conflicting signal.
- Fix: List only canonical, indexable URLs: remove this URL from the sitemap or list its canonical URL instead.
- Validate: Re-crawl: every URL the sitemaps list is indexable.
- Rationale: [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### SITEMAP_NOT_IN_ROBOTS

Sitemap is not named in robots.txt.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: A Sitemap line in robots.txt is one way to tell search engines where a sitemap is; it is optional, because a sitemap can also be submitted in Search Console.
- Fix: Add a line "Sitemap: &lt;full sitemap URL&gt;" to robots.txt if you want crawlers to find the sitemap there.
- Validate: Re-crawl: robots.txt has a Sitemap line naming the sitemap.
- Rationale: [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html)

### SITEMAP_TOO_MANY_URLS

Sitemap has more than 50,000 URLs.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: A sitemap file may list at most 50,000 URLs; Google asks for no more than that or 50 MB uncompressed. Only the first 50,000 entries were read here, and search engines may ignore the rest.
- Fix: Split the sitemap into several files and list them in a sitemap index.
- Validate: Re-crawl: each sitemap file lists at most 50,000 URLs.
- Rationale: [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

## javascript

### BLOCKED_RESOURCES

robots.txt blocks resources the page loads.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: high
- Why: Scripts, styles or data the page requests are disallowed by robots.txt for the crawl's user agent. Google does not render JavaScript from blocked files, so content that depends on them may be missing for Google.
- Fix: Allow crawling of the resources the page needs to render, or stop depending on them.
- Validate: Re-crawl with rendering: no request of the page is blocked by robots.txt.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics) [Google Search Central: Introduction to robots.txt](https://developers.google.com/search/docs/crawling-indexing/robots/intro)

### CANONICAL_CHANGED_BY_JS

JavaScript changes or removes the canonical URL.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: high
- Why: The raw HTML names one canonical URL and the rendered page names a different one or none. Google says not to use JavaScript to change the canonical URL to anything other than the URL specified in the original HTML.
- Fix: Set the canonical URL in the server-rendered HTML and keep JavaScript from changing it.
- Validate: Re-crawl with rendering: the rendered canonical equals the raw canonical.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### H1_CHANGED_BY_JS

JavaScript changes the main heading.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: low
- Why: The first H1 of the rendered page differs from the raw HTML. Not all bots can run JavaScript, and those see only the raw heading.
- Fix: Put the main heading in the server-rendered HTML.
- Validate: Re-crawl with rendering: the raw and rendered first H1 are the same.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics)

### JS_CONSOLE_ERRORS

Page logs JavaScript errors while rendering.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: low
- Why: Errors and uncaught exceptions while the page renders can stop content from appearing. Google's JavaScript troubleshooting guide recommends checking the console output and collecting JavaScript errors.
- Fix: Reproduce the errors in a browser's developer tools and fix them, starting with uncaught exceptions.
- Validate: Re-crawl with rendering: the page logs no console errors or uncaught exceptions.
- Rationale: [Google Search Central: Fix Search-related JavaScript problems](https://developers.google.com/search/docs/crawling-indexing/javascript/fix-search-javascript)

### LINKS_ONLY_AFTER_JS

Page has links that exist only after JavaScript runs.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: high
- Impact: high
- Why: Links found only in the rendered page are invisible to bots that do not run JavaScript; Google can discover them only after rendering, and only when they are &lt;a&gt; elements with an href.
- Fix: Include important links as &lt;a href&gt; elements in the server-rendered HTML.
- Validate: Re-crawl with rendering: the rendered page has no links that the raw HTML lacks.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics) [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable)

### ROBOTS_CHANGED_BY_JS

JavaScript changes or removes the robots meta tag.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: high
- Why: The raw HTML has robots meta rules that the rendered page changes or removes. When Google sees noindex it may skip rendering, so changing or removing it with JavaScript may not work as expected.
- Fix: Serve the intended robots meta rules in the raw HTML; if the page should be indexed, do not put noindex in the original page code.
- Validate: Re-crawl with rendering: the raw and rendered robots meta tags are the same.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics) [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

### TITLE_CHANGED_BY_JS

JavaScript changes the title.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: medium
- Why: The title in the rendered page differs from the raw HTML. Google can use a title set by JavaScript, but not all bots can run JavaScript, and those see only the raw title.
- Fix: Put the final title in the server-rendered HTML.
- Validate: Re-crawl with rendering: the raw and rendered titles are the same.
- Rationale: [Google Search Central: Understand the JavaScript SEO basics](https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics)

## structured_data

### STRUCTURED_DATA_MISSING

Indexable page has no structured data.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: medium
- Why: Neither the raw HTML nor the rendered DOM has a JSON-LD, microdata or RDFa block. Google uses structured data it finds to understand the content of a page and to make it eligible for rich results; structured data is optional and its absence is not an error, but a page without it gives search engines and other machines no explicit description of what it is about.
- Fix: Where a structured data type fits the page (for example Article, Product, Organization or BreadcrumbList), add it as JSON-LD that describes content visible on the page.
- Validate: Re-crawl: the page has at least one structured data block that parses.
- Rationale: [Google Search Central: Introduction to structured data markup in Google Search](https://developers.google.com/search/docs/appearance/structured-data/intro-structured-data)

### STRUCTURED_DATA_PARSE_ERROR

Structured data block cannot be parsed.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: A JSON-LD, microdata or RDFa block is malformed (for JSON-LD, the script is not valid JSON). Google uses structured data only when the markup is valid.
- Fix: Fix the syntax of the block and check it with a structured data validator.
- Validate: Re-crawl: every structured data block on the page parses.
- Rationale: [Google Search Central: Introduction to structured data markup in Google Search](https://developers.google.com/search/docs/appearance/structured-data/intro-structured-data) [W3C JSON-LD 1.1](https://www.w3.org/TR/json-ld11/)

## ai_access

### AI_BOT_BLOCKED_BY_WILDCARD

AI search or user-triggered agents fall under a "*" group that blocks the site root.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: RFC 9309 applies the "*" group to every crawler that no group names. This robots.txt allows the site root (/) to some named crawlers but disallows it in the "*" group, so AI search crawlers and user-triggered fetchers with no group of their own are blocked there too, which may be unintended. Agents whose vendor says they follow the rules for other search crawlers when unnamed are left out.
- Fix: If these agents should reach the site, give them their own groups with the rules you intend; if not, nothing needs to change.
- Validate: Re-crawl: the AI access matrix shows the intended access for each AI search and user-triggered agent.
- Rationale: [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html) [OpenAI: Overview of OpenAI crawlers](https://developers.openai.com/api/docs/bots) [Google Crawling Infrastructure: Google's common crawlers](https://developers.google.com/crawling/docs/crawlers-fetchers/google-common-crawlers)

### AI_SEARCH_BLOCKED_SEARCH_ALLOWED

robots.txt allows a vendor's search crawler but blocks its AI search crawler.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: Vendors document separate user agents for their search engine and for AI search, each controlled by its own robots.txt group. This robots.txt allows a vendor's search crawler at the site root (/) but disallows the same vendor's AI search crawler there; that is easy to do by accident when only the familiar token is allowed, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.
- Fix: Decide whether the AI search crawler should fetch the site, and give its user agent the group you intend.
- Validate: Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended.
- Rationale: [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html) [OpenAI: Overview of OpenAI crawlers](https://developers.openai.com/api/docs/bots) [Google Crawling Infrastructure: Google's common crawlers](https://developers.google.com/crawling/docs/crawlers-fetchers/google-common-crawlers)

### AI_SEARCH_BLOCKED_TRAINING_ALLOWED

robots.txt blocks a vendor's AI search crawler but allows its training crawler.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: high
- Why: Vendors document separate user agents for model training and for AI search, and say each robots.txt setting is independent. This robots.txt disallows a vendor's AI search crawler at the site root (/) while allowing the same vendor's training crawler there; that combination is easy to produce by mixing up the tokens, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.
- Fix: Decide per purpose which crawlers may fetch the site, then give each user agent the group you intend (for example allow the AI search crawler and disallow the training crawler).
- Validate: Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended.
- Rationale: [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html) [OpenAI: Overview of OpenAI crawlers](https://developers.openai.com/api/docs/bots) [Anthropic: Does Anthropic crawl data from the web, and how can site owners block the crawler?](https://support.claude.com/en/articles/8896518-does-anthropic-crawl-data-from-the-web-and-how-can-site-owners-block-the-crawler)

### AX_CLICK_NON_INTERACTIVE

Rendered page has click handlers on non-interactive elements.

- Severity: notice
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: low
- Why: Elements such as div or span have click listeners but no interactive role, so the accessibility tree does not expose them as something that can be activated, and they may not be reachable by keyboard (WCAG 2.2 success criteria 2.1.1 and 4.1.2). Browsing agents that act through the tree may not find them. Handlers delegated to the document or body cannot be attributed and are not reported.
- Fix: Use a button or a link for the action, or give the element a role, a tabindex and keyboard handling.
- Validate: Re-crawl with rendering: no non-interactive element in the tree has a click listener.
- Rationale: [W3C WCAG 2.2: Understanding Success Criterion 2.1.1 Keyboard](https://www.w3.org/WAI/WCAG22/Understanding/keyboard.html) [W3C WCAG 2.2: Understanding Success Criterion 4.1.2 Name, Role, Value](https://www.w3.org/WAI/WCAG22/Understanding/name-role-value.html)

### AX_UNLABELLED_FIELD

Rendered page has form fields without a label.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Text boxes, check boxes, radio buttons, selects or similar fields have no accessible name, so nothing tells an agent or a screen reader what to enter. WCAG 2.2 success criteria 3.3.2 and 4.1.2 ask for labels and programmatic names on inputs.
- Fix: Associate a &lt;label&gt; with each field, or give it aria-labelledby or aria-label.
- Validate: Re-crawl with rendering: every form field in the accessibility tree has a name.
- Rationale: [W3C WCAG 2.2: Understanding Success Criterion 3.3.2 Labels or Instructions](https://www.w3.org/WAI/WCAG22/Understanding/labels-or-instructions.html) [W3C WCAG 2.2: Understanding Success Criterion 4.1.2 Name, Role, Value](https://www.w3.org/WAI/WCAG22/Understanding/name-role-value.html)

### AX_UNNAMED_CONTROL

Rendered page has controls without an accessible name.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: Buttons, links, menu items or tabs have no accessible name in the accessibility tree. WCAG 2.2 success criterion 4.1.2 requires a programmatic name for every user interface component; browsing agents and assistive technology find controls by that name.
- Fix: Give each control visible text, or an aria-label or aria-labelledby when it shows only an icon.
- Validate: Re-crawl with rendering: no control in the accessibility tree lacks a name.
- Rationale: [W3C WCAG 2.2: Understanding Success Criterion 4.1.2 Name, Role, Value](https://www.w3.org/WAI/WCAG22/Understanding/name-role-value.html)

### LLMS_TXT_LINK_ERROR

llms.txt lists a URL that does not answer 200.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: An agent following llms.txt reaches an error, a redirect or nothing at this URL. Evidence that llms.txt affects how any system uses a site is weak, so this is a notice.
- Fix: List the final URL of each page, restore missing pages, or remove the entry.
- Validate: Re-crawl: every URL listed in llms.txt answers 200.
- Rationale: [llmstxt.org: The /llms.txt file](https://llmstxt.org/) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

### LLMS_TXT_LINK_NOT_INDEXABLE

llms.txt lists a URL that is not indexable.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: The listed page answers 200 but has a noindex rule or names another URL as canonical, so the file points agents at a page the site itself keeps out of search or treats as a duplicate.
- Fix: List the canonical, indexable version of the page, or remove the entry.
- Validate: Re-crawl: every URL listed in llms.txt answers 200 and is indexable.
- Rationale: [llmstxt.org: The /llms.txt file](https://llmstxt.org/) [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

### LLMS_TXT_MALFORMED

llms.txt does not follow the llms.txt format.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: low
- Why: The proposal at llmstxt.org asks for an H1 with the site's name, an optional summary, and H2 sections listing links as "- [name](url): notes". Agents that read the file expect that structure. Evidence that llms.txt affects how any system uses a site is weak, so this is a notice.
- Fix: Start the file with "# Site name", keep notes out of headings other than H2, and write every list item as a Markdown link.
- Validate: Re-crawl: llms.txt parses with no problems.
- Rationale: [llmstxt.org: The /llms.txt file](https://llmstxt.org/)

### MARKDOWN_ALTERNATE_BROKEN

Declared Markdown version does not answer with Markdown.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The page declares an alternate representation of type text/markdown (a link element or Link header), but that URL answers with an error or with content that is not Markdown or plain text, so agents that follow it get nothing useful.
- Fix: Serve the Markdown version at the declared URL with status 200 and Content-Type text/markdown, or remove the declaration.
- Validate: Re-crawl: the declared Markdown URL answers 200 with a Markdown or plain-text content type.
- Rationale: [WHATWG HTML Standard: Link type "alternate"](https://html.spec.whatwg.org/multipage/links.html#rel-alternate) [llmstxt.org: The /llms.txt file](https://llmstxt.org/)

### MARKDOWN_NO_VARY

Markdown served by content negotiation without Vary: Accept.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The URL returns Markdown for Accept: text/markdown and HTML otherwise, but the response does not list Accept in Vary. RFC 9110 asks origin servers to send Vary on cacheable responses chosen by request headers, and caches use it to tell the representations apart (RFC 9111 section 4.1); without it a shared cache can serve the Markdown to browsers or the HTML to agents. The check does not judge whether the response is cacheable; a response marked no-store needs no Vary.
- Fix: Send Vary: Accept on every response of the URL, HTML and Markdown alike.
- Validate: Re-crawl: the Markdown response of the page lists Accept in Vary.
- Rationale: [RFC 9110 HTTP Semantics, section 12.5.5 Vary](https://www.rfc-editor.org/rfc/rfc9110.html#section-12.5.5) [RFC 9111 HTTP Caching, section 4.1 Calculating Cache Keys with the Vary Header Field](https://www.rfc-editor.org/rfc/rfc9111.html#section-4.1)

### MARKDOWN_PARITY_GAP

Served Markdown leaves out content of the HTML page.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: medium
- Impact: medium
- Threshold min_coverage: 0.8 share of phrases (default). Lowest share of the main content's word 3-grams the served Markdown must contain (this tool's default).
- Why: The Markdown the site serves for this page (negotiated, declared or as a .md twin) lacks sections or much of the text of the HTML page's main content. RFC 9110 describes negotiated responses as representations of one resource, and llmstxt.org proposes the Markdown file as a clean version of the page; agents that read it see less than people do.
- Fix: Generate the Markdown version from the same source as the HTML so both carry the same main content.
- Validate: Re-crawl: the served Markdown covers the main content at or above the threshold and lacks no section.
- Rationale: [RFC 9110 HTTP Semantics, section 12 Content Negotiation](https://www.rfc-editor.org/rfc/rfc9110.html#section-12) [llmstxt.org: The /llms.txt file](https://llmstxt.org/)

### USAGE_PREF_CONFLICT

robots.txt usage preferences contradict each other or have no effect.

- Severity: notice
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: One group gives the same preference two different values, or a preference applies only to paths the same group disallows. The AI Preferences attachment draft says usage preferences apply only to what may be crawled, so a preference on a disallowed path has no effect, and conflicting Content-Usage values combine as disallowed.
- Fix: Keep one value per preference in each group and attach preferences only to paths the group allows.
- Validate: Re-crawl: the usage-preference lines of each group agree and apply to crawlable paths.
- Rationale: [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt) [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/)

### USAGE_PREF_HEADER_UNRECOGNISED

Page sends usage-preference headers that are not recognised.

- Severity: warning
- Kind: deterministic
- Scope: page
- Effort: low
- Impact: medium
- Why: The Content-Usage response header is not a valid Structured Fields dictionary or gives one of the labels train-ai, ai-use and search a value other than y or n, or a Content-Signal header (a Cloudflare convention) uses keys or values other than search, ai-input, ai-train and yes or no. The AI Preferences vocabulary treats such preferences as unknown; labels outside the vocabulary are ignored and not reported.
- Fix: Send a valid value, for example "Content-Usage: train-ai=n", or remove the header.
- Validate: Re-crawl: the page's usage-preference headers are recognised.
- Rationale: [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt) [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/)

### USAGE_PREF_UNRECOGNISED

robots.txt has usage preferences that are not recognised.

- Severity: warning
- Kind: deterministic
- Scope: site
- Effort: low
- Impact: medium
- Why: A Content-Signal line uses a key other than search, ai-input or ai-train, or a value other than yes or no, or a Content-Usage line is not a valid Structured Fields dictionary or gives one of the vocabulary's labels (train-ai, ai-use, search) a value other than y or n, or the line sits outside any user-agent group. Such a preference is absent or unknown to a crawler that reads these lines, so it expresses nothing. Labels outside the vocabulary are ignored, as the draft asks, and not reported.
- Fix: Correct the line, for example "Content-Signal: search=yes, ai-train=no" or "Content-Usage: train-ai=n", inside the user-agent group it is meant for.
- Validate: Re-crawl: every usage-preference line in robots.txt is recognised.
- Rationale: [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/) [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt)
