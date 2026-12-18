// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// This file is the rule catalogue (handoff section 10): every shipped
// rule is declared here, once, with its id, category, severity, kind,
// scope, rationale, thresholds and the wording of its findings. The same
// declarations drive the checks (pagechecks.go and sitechecks.go hold the
// check functions), the stored findings and docs/RULES.md, which
// TestRulesDoc keeps in step (go generate ./internal/rules or make
// rules-doc).
//
// Rules never invent SEO facts. Each links to a search engine's
// documentation or a published standard; every link was fetched and
// returned 200 on RationaleCheckedOn (TestRationaleLinksVerified fails on
// a link missing from verifiedLinks). Thresholds are configurable
// defaults, not facts. No rule claims that a robots.txt setting
// guarantees inclusion, exclusion, training behaviour or AI citation.

//go:generate go test -run TestRulesDoc -update .

// RationaleCheckedOn is the date every rationale link was last fetched
// and returned HTTP 200 (a one-off check, never run by the tests).
const RationaleCheckedOn = "2026-12-18"

// Rationale links, each fetched on RationaleCheckedOn.
var (
	linkTitle = Link{Title: "Google Search Central: Influencing title links in Google Search",
		URL: "https://developers.google.com/search/docs/appearance/title-link"}
	linkSnippet = Link{Title: "Google Search Central: Control your snippets in search results",
		URL: "https://developers.google.com/search/docs/appearance/snippet"}
	linkStatusCodes = Link{Title: "Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search",
		URL: "https://developers.google.com/crawling/docs/troubleshooting/http-status-codes"}
	linkSiteMove = Link{Title: "Google Search Central: Site moves with URL changes (avoid chaining redirects)",
		URL: "https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes"}
	linkRFC9110Redirect = Link{Title: "RFC 9110 HTTP Semantics, section 15.4 Redirection 3xx",
		URL: "https://www.rfc-editor.org/rfc/rfc9110.html#section-15.4"}
	linkLinks = Link{Title: "Google Search Central: Link best practices for Google",
		URL: "https://developers.google.com/search/docs/crawling-indexing/links-crawlable"}
	linkBlockIndexing = Link{Title: "Google Search Central: Block search indexing with noindex",
		URL: "https://developers.google.com/search/docs/crawling-indexing/block-indexing"}
	linkRobotsMeta = Link{Title: "Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications",
		URL: "https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag"}
	linkRobotsIntro = Link{Title: "Google Search Central: Introduction to robots.txt",
		URL: "https://developers.google.com/search/docs/crawling-indexing/robots/intro"}
	linkRFC9309 = Link{Title: "RFC 9309 Robots Exclusion Protocol",
		URL: "https://www.rfc-editor.org/rfc/rfc9309.html"}
	linkConsolidate = Link{Title: "Google Search Central: How to specify a canonical URL with rel=\"canonical\" and other methods",
		URL: "https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls"}
	linkCanonicalization = Link{Title: "Google Search Central: What is URL canonicalization",
		URL: "https://developers.google.com/search/docs/crawling-indexing/canonicalization"}
	linkHeadings = Link{Title: "W3C WAI Tutorials: Headings",
		URL: "https://www.w3.org/WAI/tutorials/page-structure/headings/"}
	linkStarter = Link{Title: "Google Search Central: SEO Starter Guide",
		URL: "https://developers.google.com/search/docs/fundamentals/seo-starter-guide"}
	linkHelpful = Link{Title: "Google Search Central: Creating helpful, reliable, people-first content",
		URL: "https://developers.google.com/search/docs/fundamentals/creating-helpful-content"}
	linkHreflang = Link{Title: "Google Search Central: Tell Google about localized versions of your page",
		URL: "https://developers.google.com/search/docs/specialty/international/localized-versions"}
	linkBCP47 = Link{Title: "RFC 5646 Tags for Identifying Languages (BCP 47)",
		URL: "https://www.rfc-editor.org/rfc/rfc5646.html"}
	linkImages = Link{Title: "Google Search Central: Google image SEO best practices",
		URL: "https://developers.google.com/search/docs/appearance/google-images"}
	linkHTMLAlt = Link{Title: "WHATWG HTML Standard: Requirements for providing text to act as an alternative for images",
		URL: "https://html.spec.whatwg.org/multipage/images.html#alt"}
	linkBuildSitemap = Link{Title: "Google Search Central: Build and submit a sitemap",
		URL: "https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap"}
	linkSitemapsOverview = Link{Title: "Google Search Central: Learn about sitemaps",
		URL: "https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview"}
	linkSitemapsProtocol = Link{Title: "sitemaps.org: Sitemaps XML format",
		URL: "https://www.sitemaps.org/protocol.html"}
	linkHTMLTitle = Link{Title: "WHATWG HTML Standard: The title element",
		URL: "https://html.spec.whatwg.org/multipage/semantics.html#the-title-element"}
	linkHTMLMetaNames = Link{Title: "WHATWG HTML Standard: Standard metadata names (description)",
		URL: "https://html.spec.whatwg.org/multipage/semantics.html#standard-metadata-names"}
	linkRedirects = Link{Title: "Google Search Central: Redirects and Google Search",
		URL: "https://developers.google.com/search/docs/crawling-indexing/301-redirects"}
	linkRobotsSpec = Link{Title: "Google Crawling Infrastructure: How Google interprets the robots.txt specification",
		URL: "https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec"}
	linkJSBasics = Link{Title: "Google Search Central: Understand the JavaScript SEO basics",
		URL: "https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics"}
	linkFixJS = Link{Title: "Google Search Central: Fix Search-related JavaScript problems",
		URL: "https://developers.google.com/search/docs/crawling-indexing/javascript/fix-search-javascript"}
	linkStructured = Link{Title: "Google Search Central: Introduction to structured data markup in Google Search",
		URL: "https://developers.google.com/search/docs/appearance/structured-data/intro-structured-data"}
	linkJSONLD = Link{Title: "W3C JSON-LD 1.1",
		URL: "https://www.w3.org/TR/json-ld11/"}

	// AI access (Phase 3).
	linkOpenAIBots = Link{Title: "OpenAI: Overview of OpenAI crawlers",
		URL: "https://developers.openai.com/api/docs/bots"}
	linkAnthropicBots = Link{Title: "Anthropic: Does Anthropic crawl data from the web, and how can site owners block the crawler?",
		URL: "https://support.claude.com/en/articles/8896518-does-anthropic-crawl-data-from-the-web-and-how-can-site-owners-block-the-crawler"}
	linkGoogleCrawlers = Link{Title: "Google Crawling Infrastructure: Google's common crawlers",
		URL: "https://developers.google.com/crawling/docs/crawlers-fetchers/google-common-crawlers"}
	linkContentSignals = Link{Title: "Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy",
		URL: "https://blog.cloudflare.com/content-signals-policy/"}
	linkAIPrefAttach = Link{Title: "IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP",
		URL: "https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt"}
	linkAIPrefVocab = Link{Title: "IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences",
		URL: "https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt"}
	linkLLMsTxt = Link{Title: "llmstxt.org: The /llms.txt file",
		URL: "https://llmstxt.org/"}
	linkRFC9110Vary = Link{Title: "RFC 9110 HTTP Semantics, section 12.5.5 Vary",
		URL: "https://www.rfc-editor.org/rfc/rfc9110.html#section-12.5.5"}
	linkRFC9110Negotiation = Link{Title: "RFC 9110 HTTP Semantics, section 12 Content Negotiation",
		URL: "https://www.rfc-editor.org/rfc/rfc9110.html#section-12"}
	linkRFC9111Vary = Link{Title: "RFC 9111 HTTP Caching, section 4.1 Calculating Cache Keys with the Vary Header Field",
		URL: "https://www.rfc-editor.org/rfc/rfc9111.html#section-4.1"}
	linkHTMLAlternate = Link{Title: "WHATWG HTML Standard: Link type \"alternate\"",
		URL: "https://html.spec.whatwg.org/multipage/links.html#rel-alternate"}
	linkWCAGNameRoleValue = Link{Title: "W3C WCAG 2.2: Understanding Success Criterion 4.1.2 Name, Role, Value",
		URL: "https://www.w3.org/WAI/WCAG22/Understanding/name-role-value.html"}
	linkWCAGLabels = Link{Title: "W3C WCAG 2.2: Understanding Success Criterion 3.3.2 Labels or Instructions",
		URL: "https://www.w3.org/WAI/WCAG22/Understanding/labels-or-instructions.html"}
	linkWCAGKeyboard = Link{Title: "W3C WCAG 2.2: Understanding Success Criterion 2.1.1 Keyboard",
		URL: "https://www.w3.org/WAI/WCAG22/Understanding/keyboard.html"}

	// Phase 4.
	linkMixedContent = Link{Title: "W3C Mixed Content",
		URL: "https://www.w3.org/TR/mixed-content/"}
	linkWebDevMixed = Link{Title: "web.dev: What is mixed content?",
		URL: "https://web.dev/articles/what-is-mixed-content"}
	linkWCAGLanguage = Link{Title: "W3C WCAG 2.2: Understanding Success Criterion 3.1.1 Language of Page",
		URL: "https://www.w3.org/WAI/WCAG22/Understanding/language-of-page.html"}
)

// verifiedLinks lists every rationale URL checked on RationaleCheckedOn.
func verifiedLinks() []Link {
	return []Link{linkTitle, linkSnippet, linkStatusCodes, linkSiteMove, linkRFC9110Redirect, linkLinks, linkBlockIndexing,
		linkRobotsMeta, linkRobotsIntro, linkRFC9309, linkConsolidate, linkCanonicalization, linkHeadings, linkStarter, linkHelpful,
		linkHreflang, linkBCP47, linkImages, linkHTMLAlt, linkBuildSitemap, linkSitemapsOverview, linkSitemapsProtocol,
		linkJSBasics, linkFixJS, linkStructured, linkJSONLD,
		linkOpenAIBots, linkAnthropicBots, linkGoogleCrawlers, linkContentSignals, linkAIPrefAttach, linkAIPrefVocab, linkLLMsTxt,
		linkRFC9110Vary, linkRFC9110Negotiation, linkRFC9111Vary, linkHTMLAlternate, linkWCAGNameRoleValue, linkWCAGLabels,
		linkWCAGKeyboard,
		linkMixedContent, linkWebDevMixed, linkWCAGLanguage,
		linkHTMLTitle, linkHTMLMetaNames, linkRedirects, linkRobotsSpec}
}

func links(l ...Link) []Link { return l }

// Default returns the catalogue of every shipped rule.
func Default() (*Catalogue, error) {
	return NewCatalogue(catalogue()...)
}

// catalogue declares every rule. Phase 2 shipped 43, Phase 3 added 15 AI
// access rules and Phase 4 adds MIXED_CONTENT, HTML_LANG_MISSING and
// STRUCTURED_DATA_MISSING (61), and SOFT_404 (62); v0.2.0 adds 24 (86, catalogue_v02.go).
func catalogueV01() []Rule {
	return []Rule{
		// Response and links.
		site(Meta{ID: "BROKEN_INTERNAL_LINK", Title: "Page links to an internal URL that answers with an error",
			Category: CategoryResponseLinks, Severity: SeverityError,
			Rationale: links(linkStatusCodes, linkLinks),
			Why:       "The linked URL answered this crawler with a 4xx or 5xx status or could not be fetched. Google does not use content from URLs that return 4xx or 5xx status codes, and visitors following the link reach an error.",
			Fix:       "Point each link at a working URL (the moved page, or a related page), or restore the target; remove links to content that is gone.",
			Validate:  "Re-crawl: no link on the page leads to an internal URL with status 400 or above or a fetch error."}, checkBrokenInternalLinks),
		site(Meta{ID: "BROKEN_EXTERNAL_LINK", Title: "Page links to an external URL that answers with an error",
			Category: CategoryResponseLinks, Severity: SeverityWarning,
			Rationale: links(linkStatusCodes, linkLinks),
			Why:       "The external URL answered this crawler with a 4xx or 5xx status or could not be fetched, so visitors following the link may reach an error page. Some sites refuse automated clients (401, 403 or 429), so check the URL in a browser before changing the link.",
			Fix:       "Update each link to the external page's current address or remove it.",
			Validate:  "Re-crawl with external link checks on: no link on the page leads to an external URL with status 400 or above or a fetch error."}, checkBrokenExternalLinks),
		page(Meta{ID: "CLIENT_ERROR_4XX", Title: "Internal URL answers with a 4xx client error",
			Category: CategoryResponseLinks, Severity: SeverityError,
			Rationale: links(linkStatusCodes),
			Why:       "Google does not index URLs that return a 4xx status code, and drops indexed URLs that start returning one. 429 is reported with server errors, as Google treats it that way.",
			Fix:       "Restore the page, redirect it to its replacement with a 301 or 308, or remove the internal links and sitemap entries that lead to it.",
			Validate:  "Re-crawl: the URL answers 2xx (or redirects to a 2xx page), or nothing on the site links to it any more."}, checkClientError),
		page(Meta{ID: "SOFT_404", Title: "Page answers 2xx but reads as a \"not found\" error page",
			Category: CategoryResponseLinks, Severity: SeverityWarning,
			Rationale:  links(linkStatusCodes),
			Thresholds: []Threshold{{Name: "max_main_words", Default: 100, Unit: "words", Doc: "A review default only: Google names an empty page or an error message but gives no word count. A page whose main content is longer is taken to have real content and is not reported."}},
			Why:        "Google states that when a URL answers with a 2xx status but its content suggests an error, such as an empty page or an error message, Search Console reports a soft 404. This rule is a heuristic of this tool, not Google's test: it needs a \"not found\" message (English phrases only) in the title or H1, and a main content of at most max_main_words words. When the main content was not measured, the URL is reported on the message alone and its evidence is labelled \"one signal\".",
			Fix:        "If the page is gone, make the URL answer 404 or 410, or redirect it to its replacement with a 301 or 308. If the page is real, change the title or heading that reads as an error and give the page its content.",
			Validate:   "Re-crawl: the URL answers 404 or 410 or redirects, or its title and H1 no longer read as a \"not found\" message, or its main content is longer than max_main_words."}, checkSoft404),
		page(Meta{ID: "SERVER_ERROR_5XX", Title: "Internal URL answers with a 5xx server error or 429",
			Category: CategoryResponseLinks, Severity: SeverityError,
			Rationale: links(linkStatusCodes),
			Why:       "Google ignores content from URLs that answer 5xx, slows its crawling of the site, and eventually drops indexed URLs that keep answering 5xx; it treats 429 as a server error too.",
			Fix:       "Find out why the server fails for this URL (logs, timeouts, capacity) and make it answer 200 with the page, or a deliberate 404 or 410 if the page is gone.",
			Validate:  "Re-crawl: the URL answers a status below 500 and not 429."}, checkServerError),
		site(Meta{ID: "REDIRECT_CHAIN", Title: "Internal URL redirects through a chain of redirects",
			Category: CategoryResponseLinks, Severity: SeverityWarning,
			Rationale:  links(linkSiteMove, linkStatusCodes),
			Thresholds: []Threshold{{Name: "max_hops", Default: 1, Unit: "hops", Doc: "Redirects allowed before the final URL; Google advises redirecting to the final destination directly (one hop) and keeping chains short, ideally no more than 3 and fewer than 5. Googlebot follows up to 10 hops."}},
			Why:        "Each extra redirect adds latency for users, not every user agent follows long chains, and Googlebot follows at most 10 hops. Google advises redirecting to the final destination directly.",
			Fix:        "Change the first redirect to point straight at the final URL, and update internal links to use the final URL.",
			Validate:   "Re-crawl: the URL reaches its final URL in no more redirects than max_hops."}, checkRedirectChain),
		site(Meta{ID: "REDIRECT_LOOP", Title: "Internal URL is caught in a redirect loop",
			Category: CategoryResponseLinks, Severity: SeverityError,
			Rationale: links(linkRFC9110Redirect, linkStatusCodes),
			Why:       "The redirects lead back to a URL already visited, so no client reaches a page. RFC 9110 asks clients to detect and stop such loops, which means the URL never resolves.",
			Fix:       "Break the loop: make one URL in the chain answer 200 with the content, and point the others at it.",
			Validate:  "Re-crawl: following the redirects from this URL ends at a URL that answers 200."}, checkRedirectLoop),
		site(Meta{ID: "REDIRECT_TO_ERROR", Title: "Internal URL redirects to a URL that does not answer 2xx",
			Category: CategoryResponseLinks, Severity: SeverityError,
			Rationale: links(linkStatusCodes),
			Why:       "The redirect ends at a URL that answers with an error, cannot be fetched or stops redirecting nowhere (for example a redirect without a Location header or more than 10 hops); Google reports such failed redirections and indexes nothing for them.",
			Fix:       "Point the redirect at a URL that answers 200, or answer 404 or 410 here if the content is gone.",
			Validate:  "Re-crawl: the redirects from this URL end at a URL with a 2xx status."}, checkRedirectToError),
		page(Meta{ID: "MIXED_CONTENT", Title: "https page loads scripts, stylesheets or frames over plain http",
			Category: CategoryResponseLinks, Severity: SeverityWarning,
			Rationale: links(linkMixedContent, linkWebDevMixed),
			Why:       "The page is served over https but its raw HTML loads blockable content (a script, stylesheet, frame, embedded object, text track, or a preload of such a resource) from an http URL. The W3C Mixed Content specification has browsers block such requests, so the page can lose its styling, behaviour or embedded content for visitors, and for any agent that renders it. Images, audio and video over http are upgradeable (browsers upgrade them to https) and are listed as evidence but do not trigger the rule.",
			Fix:       "Load every subresource over https: change the http:// URLs to https:// (or to relative URLs on the same https site), after checking that each resource is available over https.",
			Validate:  "Re-crawl: the page's raw HTML loads no script, stylesheet, frame, object, embed, track or preload of them from an http:// URL."}, checkMixedContent),

		// Indexability.
		page(Meta{ID: "NOINDEX", Title: "Page has a noindex rule",
			Category: CategoryIndexability, Severity: SeverityNotice,
			Rationale: links(linkBlockIndexing, linkRobotsMeta),
			Why:       "A noindex rule in a robots meta tag or X-Robots-Tag header that applies to all crawlers or to Googlebot keeps the page out of Google Search. That is right for pages that should not appear in search and a problem for pages that should.",
			Fix:       "If the page should appear in search, remove the noindex rule from the robots meta tag and the X-Robots-Tag header; otherwise no change is needed.",
			Validate:  "Re-crawl: the page is indexable, or the noindex rule is still present because it is intended."}, checkNoindex),
		page(Meta{ID: "BLOCKED_BY_ROBOTS", Title: "Internal URL is disallowed by robots.txt",
			Category: CategoryIndexability, Severity: SeverityNotice,
			Rationale: links(linkRobotsIntro, linkRFC9309),
			Why:       "robots.txt disallows crawling this URL for the user agent of the crawl, so crawlers that follow robots.txt for that agent do not fetch it. robots.txt controls crawling, not indexing: Google may still index a disallowed URL without its content.",
			Fix:       "If the URL should be crawled, remove or narrow the matching Disallow line; to keep a page out of Google, use noindex on a crawlable page instead.",
			Validate:  "Re-crawl: the URL is fetched, or the matching robots.txt line is still there because it is intended."}, checkBlockedByRobots),
		page(Meta{ID: "CANONICALISED", Title: "Page names another URL as canonical",
			Category: CategoryIndexability, Severity: SeverityNotice,
			Rationale: links(linkConsolidate, linkCanonicalization),
			Why:       "A rel=\"canonical\" link to another URL is a strong signal that the other URL should be the canonical one, so this URL is unlikely to be shown in search results. That is right for duplicates and a problem for pages meant to rank on their own.",
			Fix:       "If this page should appear in search on its own, make its canonical point to itself; otherwise keep it and link internally to the canonical URL.",
			Validate:  "Re-crawl: the page's canonical names the page itself, or still names the intended canonical URL."}, checkCanonicalised),
		site(Meta{ID: "CANONICAL_TO_NON_200", Title: "Canonical URL does not answer 200",
			Category: CategoryIndexability, Severity: SeverityWarning,
			Rationale: links(linkConsolidate, linkStatusCodes),
			Why:       "The page names a canonical URL that redirects, answers with an error or cannot be fetched. Google does not index URLs that answer 4xx or 5xx, so the canonical signal points at a URL that cannot be the canonical page.",
			Fix:       "Point rel=\"canonical\" at the final, working URL of the preferred page (status 200).",
			Validate:  "Re-crawl: the canonical URL answers 200."}, checkCanonicalToNon200),
		page(Meta{ID: "CONFLICTING_CANONICALS", Title: "Page names more than one canonical URL",
			Category: CategoryIndexability, Severity: SeverityWarning,
			Rationale: links(linkConsolidate),
			Why:       "The page's rel=\"canonical\" links in the HTML head and HTTP Link headers name different URLs. Google asks not to specify different URLs as canonical for the same page using different techniques, so the page gives no clear preference.",
			Fix:       "Keep one canonical URL: remove the extra rel=\"canonical\" links, or make the HTML and the HTTP header name the same URL.",
			Validate:  "Re-crawl: every canonical link of the page names the same URL."}, checkConflictingCanonicals),
		page(Meta{ID: "CONFLICTING_ROBOTS_DIRECTIVES", Title: "Page has conflicting robots rules",
			Category: CategoryIndexability, Severity: SeverityNotice,
			Rationale: links(linkRobotsMeta),
			Why:       "The robots meta tags and X-Robots-Tag headers that apply to Googlebot contradict each other (index and noindex, or follow and nofollow). Google applies the more restrictive rule, which may not be what was intended.",
			Fix:       "Keep one set of rules for the page: remove the robots meta tag or header value that is not intended.",
			Validate:  "Re-crawl: the robots rules that apply to the page no longer contradict each other."}, checkConflictingRobots),

		// On-page.
		page(Meta{ID: "TITLE_MISSING", Title: "Page has no title or an empty title",
			Category: CategoryOnPage, Severity: SeverityWarning,
			Rationale: links(linkTitle),
			Why:       "Google asks that every page has a title in the <title> element; it is a main source of the title link shown in search results.",
			Fix:       "Add one <title> element in <head> with a concise, descriptive title for this page.",
			Validate:  "Re-crawl: the page has a non-empty <title> in the raw HTML."}, checkTitleMissing),
		site(Meta{ID: "TITLE_DUPLICATE", Title: "Several indexable pages share the same title",
			Category: CategoryOnPage, Severity: SeverityWarning,
			Rationale: links(linkTitle),
			Why:       "Google asks for distinct text in the <title> element of each page and to avoid repeated or boilerplate titles, which make pages hard to tell apart in search results.",
			Fix:       "Give each page a title that describes its own content; if the pages are duplicates, consolidate them with a canonical URL or a redirect.",
			Validate:  "Re-crawl: no other indexable page has the same title."}, checkDuplicate("title", "title")),
		page(Meta{ID: "TITLE_TOO_LONG", Title: "Title is longer than the configured maximum",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale:  links(linkTitle),
			Thresholds: []Threshold{{Name: "max_chars", Default: 60, Unit: "characters", Doc: "A display default, not a Google limit: Google sets no maximum title length and truncates title links as needed, typically to fit the device width."}},
			Why:        "Google advises against unnecessarily long or verbose titles; long titles are truncated in search results, so the end of the title may not be seen.",
			Fix:        "Shorten the title to the words that describe the page, putting the most distinctive part first.",
			Validate:   "Re-crawl: the title has no more characters than max_chars."}, checkTitleTooLong),
		page(Meta{ID: "TITLE_TOO_SHORT", Title: "Title is shorter than the configured minimum",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale:  links(linkTitle),
			Thresholds: []Threshold{{Name: "min_chars", Default: 10, Unit: "characters", Doc: "A review default, not a Google rule: very short titles tend to be vague descriptors such as \"Home\"."}},
			Why:        "Google asks for descriptive titles and gives vague descriptors such as \"Home\" as an example to avoid; a very short title rarely describes the page.",
			Fix:        "Write a title that says what this page is about, so it can be told apart from other pages in search results.",
			Validate:   "Re-crawl: the title has at least min_chars characters."}, checkTitleTooShort),
		page(Meta{ID: "DESCRIPTION_MISSING", Title: "Page has no meta description",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale: links(linkSnippet),
			Why:       "Google may use the meta description for the snippet in search results when it describes the page better than on-page text; without one, Google builds the snippet from the page content.",
			Fix:       "Add a <meta name=\"description\"> with a short, specific summary of this page.",
			Validate:  "Re-crawl: the page has a non-empty meta description."}, checkDescriptionMissing),
		site(Meta{ID: "DESCRIPTION_DUPLICATE", Title: "Several indexable pages share the same meta description",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale: links(linkSnippet),
			Why:       "Google notes that identical or similar descriptions on every page of a site are not helpful when individual pages appear in search results, and asks for descriptions that describe each page.",
			Fix:       "Write a description for each page from its own content, or generate one programmatically from page data.",
			Validate:  "Re-crawl: no other indexable page has the same meta description."}, checkDuplicate("description", "meta_description")),
		page(Meta{ID: "DESCRIPTION_TOO_LONG", Title: "Meta description is longer than the configured maximum",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale:  links(linkSnippet),
			Thresholds: []Threshold{{Name: "max_chars", Default: 160, Unit: "characters", Doc: "A display default, not a Google limit: Google sets no maximum length and truncates snippets as needed, typically to fit the device width."}},
			Why:        "Snippets are truncated in search results as needed, so the end of a long description may not be shown.",
			Fix:        "Put the most useful part of the description first and cut what is not needed.",
			Validate:   "Re-crawl: the meta description has no more characters than max_chars."}, checkDescriptionTooLong),
		page(Meta{ID: "H1_MISSING", Title: "Page has no H1 heading",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale: links(linkHeadings, linkStarter),
			Why:       "The W3C accessibility tutorial uses a rank 1 heading (<h1>) as the page's main heading, which helps screen reader users find the main content. Google's SEO Starter Guide recommends headings to help users navigate, and says the number and order of headings do not matter to Google Search.",
			Fix:       "Mark up the page's main heading as <h1> with text that describes the page.",
			Validate:  "Re-crawl: the page has an <h1> with text in the raw HTML."}, checkH1Missing),
		page(Meta{ID: "H1_MULTIPLE", Title: "Page has more than one H1 heading",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale: links(linkHeadings, linkStarter),
			Why:       "Several rank 1 headings make the main heading of the page unclear to screen reader users, who navigate by heading rank (W3C accessibility tutorial). Google's SEO Starter Guide says the number and order of headings do not matter to Google Search, so this is a structure check, not a ranking one.",
			Fix:       "Keep one <h1> for the page's main heading and make the others lower-rank headings that nest under it.",
			Validate:  "Re-crawl: the page has exactly one <h1>."}, checkH1Multiple),
		page(Meta{ID: "HTML_LANG_MISSING", Title: "Page does not declare its language",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale: links(linkWCAGLanguage),
			Why:       "The html element has no lang attribute (or an empty one) in the raw HTML or, when the page was rendered, in the rendered DOM, so the page's language cannot be programmatically determined. WCAG 2.2 success criterion 3.1.1 asks for it; screen readers, translation tools and software that processes the text use it to read the content correctly.",
			Fix:       "Add the page's main language to the html element, for example <html lang=\"en\">.",
			Validate:  "Re-crawl: the page's html element has a non-empty lang attribute."}, checkHTMLLangMissing),
		page(Meta{ID: "LOW_WORD_COUNT", Title: "Page has fewer words than the configured minimum",
			Category: CategoryOnPage, Severity: SeverityNotice,
			Rationale:  links(linkHelpful),
			Thresholds: []Threshold{{Name: "min_words", Default: 200, Unit: "words", Doc: "A review default only: Google states it has no preferred word count. Pages under it are listed so a person can judge whether they offer enough substance."}},
			Why:        "Google states it has no preferred word count; its guidance asks whether content provides substantial, complete information. A page with very little text may not, so it is listed for review.",
			Fix:        "Check whether the page fully serves its purpose; add the information a visitor needs, merge it with a related page, or keep it if it is complete as it is.",
			Validate:   "Re-crawl: the page has at least min_words words of visible text, or a person has confirmed it is complete."}, checkLowWordCount),
		site(Meta{ID: "CONTENT_DUPLICATE", Title: "Several indexable pages have exactly the same content",
			Category: CategoryOnPage, Severity: SeverityWarning,
			Rationale: links(linkCanonicalization, linkConsolidate),
			Why:       "When the same content is reachable at several URLs, Google picks one as canonical and treats the others as duplicates; without a canonical preference the site does not choose which URL is shown.",
			Fix:       "Choose the preferred URL and point the duplicates at it with rel=\"canonical\" or a redirect, or make each page's content distinct.",
			Validate:  "Re-crawl: no other indexable page has the same visible text."}, checkDuplicate("content", "")),

		// Canonicals and international.
		site(Meta{ID: "CANONICAL_CHAIN", Title: "Canonical URL names yet another canonical URL",
			Category: CategoryCanonicalsIntl, Severity: SeverityNotice,
			Rationale: links(linkConsolidate),
			Why:       "The page names a canonical URL whose own canonical names a different URL (or leads back in a loop), so the page does not point at the preferred URL directly. Google treats rel=\"canonical\" as a strong signal that the named URL should become canonical; Google's documentation does not address chains, and this tool reports them because the named URL itself points elsewhere.",
			Fix:       "Point every page's canonical directly at the final preferred URL, which should name itself as canonical.",
			Validate:  "Re-crawl: the canonical URL of the page names itself as canonical."}, checkCanonicalChain),
		site(Meta{ID: "HREFLANG_NO_RETURN", Title: "hreflang annotation has no return link",
			Category: CategoryCanonicalsIntl, Severity: SeverityWarning,
			Rationale: links(linkHreflang),
			Why:       "Google ignores hreflang annotations that are not confirmed by the other page: if page A names page B as an alternate, B must name A in return.",
			Fix:       "Add the missing return annotation on the alternate page, so each language version lists all the others.",
			Validate:  "Re-crawl: every alternate named by the page names the page in return."}, checkHreflangNoReturn),
		site(Meta{ID: "HREFLANG_INVALID_LANG", Title: "hreflang value is not a language code Google supports",
			Category: CategoryCanonicalsIntl, Severity: SeverityWarning,
			Rationale: links(linkHreflang, linkBCP47),
			Why:       "Google supports a language code in ISO 639-1 format, optionally with an ISO 15924 script (zh-Hant) and an officially assigned ISO 3166-1 Alpha 2 region (en-GB), or x-default. Other codes, such as es-419 or a country code alone, are not supported, and reserved region codes such as UK, EU or UN have no effect.",
			Fix:       "Correct the value, for example en, en-GB, zh-Hant or x-default.",
			Validate:  "Re-crawl: every hreflang value of the page is a language code Google supports, or x-default."}, checkHreflangInvalid),
		site(Meta{ID: "HREFLANG_MISSING_SELF", Title: "hreflang annotations do not include the page itself",
			Category: CategoryCanonicalsIntl, Severity: SeverityNotice,
			Rationale: links(linkHreflang),
			Why:       "Google's guidelines say each language version must list itself as well as all other language versions.",
			Fix:       "Add an hreflang annotation for the page's own URL and language, using the same method (HTML, HTTP header or sitemap) as the others.",
			Validate:  "Re-crawl: the page's hreflang annotations include its own URL."}, checkHreflangMissingSelf),

		// Images.
		page(Meta{ID: "IMAGE_MISSING_ALT", Title: "Image has no alt attribute",
			Category: CategoryImages, Severity: SeverityWarning,
			Rationale: links(linkHTMLAlt, linkImages),
			Why:       "The HTML standard requires an alt attribute on images, with narrow exceptions such as an image captioned by its figure (empty for purely decorative ones). Google uses alt text to understand the image's subject, and it serves people using screen readers.",
			Fix:       "Add an alt attribute to each image: a short description of what the image shows, or alt=\"\" if it is purely decorative.",
			Validate:  "Re-crawl: every <img> on the page has an alt attribute."}, checkImageMissingAlt),
		site(Meta{ID: "IMAGE_OVERSIZED", Title: "Image file is larger than the configured maximum",
			Category: CategoryImages, Severity: SeverityNotice,
			Rationale:  links(linkImages),
			Thresholds: []Threshold{{Name: "max_kb", Default: 200, Unit: "kilobytes", Doc: "A review default, not a published limit (1 kilobyte = 1,024 bytes, from the Content-Length header). Checked only when image checks are on (check_images)."}},
			Why:        "Google notes that images are often the largest contributor to page size, which makes pages slow and expensive to load, and recommends image optimisation and responsive images.",
			Fix:        "Compress the image, serve it at the size it is displayed (srcset), or use a more efficient format.",
			Validate:   "Re-crawl with image checks on: every image on the page is at most max_kb kilobytes."}, checkImageOversized),
		site(Meta{ID: "IMAGE_BROKEN", Title: "Image file answers with an error",
			Category: CategoryImages, Severity: SeverityWarning,
			Rationale: links(linkImages, linkStatusCodes),
			Why:       "The image URL answered with a 4xx or 5xx status or could not be fetched, so the image does not show and cannot appear in Google Images.",
			Fix:       "Fix the image URL or restore the file; remove the image if it is gone.",
			Validate:  "Re-crawl with image checks on: every image on the page answers 2xx."}, checkImageBroken),

		// Sitemaps.
		site(Meta{ID: "SITEMAP_NON_200", Title: "Sitemap lists a URL that does not answer 200",
			Category: CategorySitemaps, Severity: SeverityWarning,
			Rationale: links(linkBuildSitemap, linkStatusCodes),
			Why:       "Google asks to include in a sitemap the URLs you want to see in search results; a listed URL that redirects, answers with an error or cannot be fetched is not one of them.",
			Fix:       "Remove the URL from the sitemap, or list its final working URL instead.",
			Validate:  "Re-crawl: every URL the sitemaps list answers 200."}, checkSitemapNon200),
		site(Meta{ID: "SITEMAP_NON_INDEXABLE", Title: "Sitemap lists a URL that is noindex or canonicalised",
			Category: CategorySitemaps, Severity: SeverityWarning,
			Rationale: links(linkBuildSitemap, linkConsolidate),
			Why:       "A sitemap should list the canonical URLs you want shown in search results. A listed URL with a noindex rule, or one that names another URL as canonical, sends a conflicting signal.",
			Fix:       "List only canonical, indexable URLs: remove this URL from the sitemap or list its canonical URL instead.",
			Validate:  "Re-crawl: every URL the sitemaps list is indexable."}, checkSitemapNonIndexable),
		site(Meta{ID: "ORPHAN_PAGE", Title: "Page is not linked from any crawled page",
			Category: CategorySitemaps, Severity: SeverityWarning,
			Rationale: links(linkLinks, linkSitemapsOverview),
			Why:       "Google finds pages mainly through links and asks that every page you care about has a link from at least one other page on the site. This page was found only another way (a sitemap, a canonical or hreflang reference).",
			Fix:       "Link to the page from a relevant page or from the site navigation, or remove it if it is no longer needed.",
			Validate:  "Re-crawl: at least one crawled page links to this page."}, checkOrphan),
		site(Meta{ID: "NOT_IN_SITEMAP", Title: "Indexable page is missing from the sitemaps",
			Category: CategorySitemaps, Severity: SeverityNotice,
			Rationale: links(linkSitemapsOverview, linkBuildSitemap),
			Why:       "The site has sitemaps, but this indexable page is not in any of them. A sitemap tells search engines which pages you think are important and helps them discover URLs; it does not guarantee crawling or indexing.",
			Fix:       "Add the page's canonical URL to a sitemap, or make it non-indexable if it should not be in search.",
			Validate:  "Re-crawl: the page is listed in a sitemap."}, checkNotInSitemap),

		// JavaScript.
		page(Meta{ID: "TITLE_CHANGED_BY_JS", Title: "JavaScript changes the title",
			Category: CategoryJavaScript, Severity: SeverityNotice,
			Rationale: links(linkJSBasics),
			Why:       "The title in the rendered page differs from the raw HTML. Google can use a title set by JavaScript, but not all bots can run JavaScript, and those see only the raw title.",
			Fix:       "Put the final title in the server-rendered HTML.",
			Validate:  "Re-crawl with rendering: the raw and rendered titles are the same."}, checkChangedByJS(store.DiffTitle, "title")),
		page(Meta{ID: "CANONICAL_CHANGED_BY_JS", Title: "JavaScript changes or removes the canonical URL",
			Category: CategoryJavaScript, Severity: SeverityWarning,
			Rationale: links(linkJSBasics, linkConsolidate),
			Why:       "The raw HTML names one canonical URL and the rendered page names a different one or none. Google says not to use JavaScript to change the canonical URL to anything other than the URL specified in the original HTML.",
			Fix:       "Set the canonical URL in the server-rendered HTML and keep JavaScript from changing it.",
			Validate:  "Re-crawl with rendering: the rendered canonical equals the raw canonical."}, checkCanonicalChangedByJS),
		page(Meta{ID: "ROBOTS_CHANGED_BY_JS", Title: "JavaScript changes or removes the robots meta tag",
			Category: CategoryJavaScript, Severity: SeverityWarning,
			Rationale: links(linkJSBasics, linkRobotsMeta),
			Why:       "The raw HTML has robots meta rules that the rendered page changes or removes. When Google sees noindex it may skip rendering, so changing or removing it with JavaScript may not work as expected.",
			Fix:       "Serve the intended robots meta rules in the raw HTML; if the page should be indexed, do not put noindex in the original page code.",
			Validate:  "Re-crawl with rendering: the raw and rendered robots meta tags are the same."}, checkRobotsChangedByJS),
		page(Meta{ID: "H1_CHANGED_BY_JS", Title: "JavaScript changes the main heading",
			Category: CategoryJavaScript, Severity: SeverityNotice,
			Rationale: links(linkJSBasics),
			Why:       "The first H1 of the rendered page differs from the raw HTML. Not all bots can run JavaScript, and those see only the raw heading.",
			Fix:       "Put the main heading in the server-rendered HTML.",
			Validate:  "Re-crawl with rendering: the raw and rendered first H1 are the same."}, checkChangedByJS(store.DiffH1, "h1")),
		page(Meta{ID: "LINKS_ONLY_AFTER_JS", Title: "Page has links that exist only after JavaScript runs",
			Category: CategoryJavaScript, Severity: SeverityNotice,
			Rationale: links(linkJSBasics, linkLinks),
			Why:       "Links found only in the rendered page are invisible to bots that do not run JavaScript; Google can discover them only after rendering, and only when they are <a> elements with an href.",
			Fix:       "Include important links as <a href> elements in the server-rendered HTML.",
			Validate:  "Re-crawl with rendering: the rendered page has no links that the raw HTML lacks."}, checkLinksOnlyAfterJS),
		page(Meta{ID: "JS_CONSOLE_ERRORS", Title: "Page logs JavaScript errors while rendering",
			Category: CategoryJavaScript, Severity: SeverityNotice,
			Rationale: links(linkFixJS),
			Why:       "Errors and uncaught exceptions while the page renders can stop content from appearing. Google's JavaScript troubleshooting guide recommends checking the console output and collecting JavaScript errors.",
			Fix:       "Reproduce the errors in a browser's developer tools and fix them, starting with uncaught exceptions.",
			Validate:  "Re-crawl with rendering: the page logs no console errors or uncaught exceptions."}, checkConsoleErrors),
		page(Meta{ID: "BLOCKED_RESOURCES", Title: "robots.txt blocks resources the page loads",
			Category: CategoryJavaScript, Severity: SeverityWarning,
			Rationale: links(linkJSBasics, linkRobotsIntro),
			Why:       "Scripts, styles or data the page requests are disallowed by robots.txt for the crawl's user agent. Google does not render JavaScript from blocked files, so content that depends on them may be missing for Google.",
			Fix:       "Allow crawling of the resources the page needs to render, or stop depending on them.",
			Validate:  "Re-crawl with rendering: no request of the page is blocked by robots.txt."}, checkBlockedResources),

		// Structured data.
		page(Meta{ID: "STRUCTURED_DATA_MISSING", Title: "Indexable page has no structured data",
			Category: CategoryStructuredData, Severity: SeverityNotice,
			Rationale: links(linkStructured),
			Why:       "Neither the raw HTML nor the rendered DOM has a JSON-LD, microdata or RDFa block. Google uses structured data it finds to understand the content of a page and to make it eligible for rich results; structured data is optional and its absence is not an error, but a page without it gives search engines and other machines no explicit description of what it is about.",
			Fix:       "Where a structured data type fits the page (for example Article, Product, Organization or BreadcrumbList), add it as JSON-LD that describes content visible on the page.",
			Validate:  "Re-crawl: the page has at least one structured data block that parses."}, checkStructuredDataMissing),
		page(Meta{ID: "STRUCTURED_DATA_PARSE_ERROR", Title: "Structured data block cannot be parsed",
			Category: CategoryStructuredData, Severity: SeverityWarning,
			Rationale: links(linkStructured, linkJSONLD),
			Why:       "A JSON-LD, microdata or RDFa block is malformed (for JSON-LD, the script is not valid JSON). Google uses structured data only when the markup is valid.",
			Fix:       "Fix the syntax of the block and check it with a structured data validator.",
			Validate:  "Re-crawl: every structured data block on the page parses."}, checkStructuredParse),

		// AI access (Phase 3, handoff section 9). robots.txt and usage
		// preferences are requests to crawlers; no rule says what any
		// provider will do with them.
		site(Meta{ID: "AI_SEARCH_BLOCKED_TRAINING_ALLOWED", Title: "robots.txt blocks a vendor's AI search crawler but allows its training crawler",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkRFC9309, linkOpenAIBots, linkAnthropicBots),
			Why:       "Vendors document separate user agents for model training and for AI search, and say each robots.txt setting is independent. This robots.txt disallows a vendor's AI search crawler at the site root (/) while allowing the same vendor's training crawler there; that combination is easy to produce by mixing up the tokens, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.",
			Fix:       "Decide per purpose which crawlers may fetch the site, then give each user agent the group you intend (for example allow the AI search crawler and disallow the training crawler).",
			Validate:  "Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended."}, checkAIFlag(aiaccess.FlagSearchBlockedTrainingAllowed)),
		site(Meta{ID: "AI_SEARCH_BLOCKED_SEARCH_ALLOWED", Title: "robots.txt allows a vendor's search crawler but blocks its AI search crawler",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkRFC9309, linkOpenAIBots, linkGoogleCrawlers),
			Why:       "Vendors document separate user agents for their search engine and for AI search, each controlled by its own robots.txt group. This robots.txt allows a vendor's search crawler at the site root (/) but disallows the same vendor's AI search crawler there; that is easy to do by accident when only the familiar token is allowed, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.",
			Fix:       "Decide whether the AI search crawler should fetch the site, and give its user agent the group you intend.",
			Validate:  "Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended."}, checkAIFlag(aiaccess.FlagAISearchBlockedSearchAllowed)),
		site(Meta{ID: "AI_BOT_BLOCKED_BY_WILDCARD", Title: "AI search or user-triggered agents fall under a \"*\" group that blocks the site root",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkRFC9309, linkOpenAIBots, linkGoogleCrawlers),
			Why:       "RFC 9309 applies the \"*\" group to every crawler that no group names. This robots.txt allows the site root (/) to some named crawlers but disallows it in the \"*\" group, so AI search crawlers and user-triggered fetchers with no group of their own are blocked there too, which may be unintended. Agents whose vendor says they follow the rules for other search crawlers when unnamed are left out.",
			Fix:       "If these agents should reach the site, give them their own groups with the rules you intend; if not, nothing needs to change.",
			Validate:  "Re-crawl: the AI access matrix shows the intended access for each AI search and user-triggered agent."}, checkAIFlag(aiaccess.FlagBlockedByWildcard)),
		site(Meta{ID: "USAGE_PREF_UNRECOGNISED", Title: "robots.txt has usage preferences that are not recognised",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkContentSignals, linkAIPrefAttach, linkAIPrefVocab),
			Why:       "A Content-Signal line uses a key other than search, ai-input or ai-train, or a value other than yes or no, or a Content-Usage line is not a valid Structured Fields dictionary or gives one of the vocabulary's labels (train-ai, ai-use, search) a value other than y or n, or the line sits outside any user-agent group. Such a preference is absent or unknown to a crawler that reads these lines, so it expresses nothing. Labels outside the vocabulary are ignored, as the draft asks, and not reported.",
			Fix:       "Correct the line, for example \"Content-Signal: search=yes, ai-train=no\" or \"Content-Usage: train-ai=n\", inside the user-agent group it is meant for.",
			Validate:  "Re-crawl: every usage-preference line in robots.txt is recognised."}, checkUsagePrefUnrecognised),
		site(Meta{ID: "USAGE_PREF_CONFLICT", Title: "robots.txt usage preferences contradict each other or have no effect",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkAIPrefAttach, linkAIPrefVocab, linkContentSignals),
			Why:       "One group gives the same preference two different values, or a preference applies only to paths the same group disallows. The AI Preferences attachment draft says usage preferences apply only to what may be crawled, so a preference on a disallowed path has no effect, and conflicting Content-Usage values combine as disallowed.",
			Fix:       "Keep one value per preference in each group and attach preferences only to paths the group allows.",
			Validate:  "Re-crawl: the usage-preference lines of each group agree and apply to crawlable paths."}, checkUsagePrefConflict),
		page(Meta{ID: "USAGE_PREF_HEADER_UNRECOGNISED", Title: "Page sends usage-preference headers that are not recognised",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkAIPrefAttach, linkAIPrefVocab, linkContentSignals),
			Why:       "The Content-Usage response header is not a valid Structured Fields dictionary or gives one of the labels train-ai, ai-use and search a value other than y or n, or a Content-Signal header (a Cloudflare convention) uses keys or values other than search, ai-input, ai-train and yes or no. The AI Preferences vocabulary treats such preferences as unknown; labels outside the vocabulary are ignored and not reported.",
			Fix:       "Send a valid value, for example \"Content-Usage: train-ai=n\", or remove the header.",
			Validate:  "Re-crawl: the page's usage-preference headers are recognised."}, checkUsagePrefHeader),
		site(Meta{ID: "LLMS_TXT_MALFORMED", Title: "llms.txt does not follow the llms.txt format",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkLLMsTxt),
			Why:       "The proposal at llmstxt.org asks for an H1 with the site's name, an optional summary, and H2 sections listing links as \"- [name](url): notes\". Agents that read the file expect that structure. Evidence that llms.txt affects how any system uses a site is weak, so this is a notice.",
			Fix:       "Start the file with \"# Site name\", keep notes out of headings other than H2, and write every list item as a Markdown link.",
			Validate:  "Re-crawl: llms.txt parses with no problems."}, checkLLMsMalformed),
		site(Meta{ID: "LLMS_TXT_LINK_ERROR", Title: "llms.txt lists a URL that does not answer 200",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkLLMsTxt, linkStatusCodes),
			Why:       "An agent following llms.txt reaches an error, a redirect or nothing at this URL. Evidence that llms.txt affects how any system uses a site is weak, so this is a notice.",
			Fix:       "List the final URL of each page, restore missing pages, or remove the entry.",
			Validate:  "Re-crawl: every URL listed in llms.txt answers 200."}, checkLLMsLinks(false)),
		site(Meta{ID: "LLMS_TXT_LINK_NOT_INDEXABLE", Title: "llms.txt lists a URL that is not indexable",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkLLMsTxt, linkBlockIndexing, linkConsolidate),
			Why:       "The listed page answers 200 but has a noindex rule or names another URL as canonical, so the file points agents at a page the site itself keeps out of search or treats as a duplicate.",
			Fix:       "List the canonical, indexable version of the page, or remove the entry.",
			Validate:  "Re-crawl: every URL listed in llms.txt answers 200 and is indexable."}, checkLLMsLinks(true)),
		page(Meta{ID: "MARKDOWN_NO_VARY", Title: "Markdown served by content negotiation without Vary: Accept",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkRFC9110Vary, linkRFC9111Vary),
			Why:       "The URL returns Markdown for Accept: text/markdown and HTML otherwise, but the response does not list Accept in Vary. RFC 9110 asks origin servers to send Vary on cacheable responses chosen by request headers, and caches use it to tell the representations apart (RFC 9111 section 4.1); without it a shared cache can serve the Markdown to browsers or the HTML to agents. The check does not judge whether the response is cacheable; a response marked no-store needs no Vary.",
			Fix:       "Send Vary: Accept on every response of the URL, HTML and Markdown alike.",
			Validate:  "Re-crawl: the Markdown response of the page lists Accept in Vary."}, checkMarkdownNoVary),
		page(Meta{ID: "MARKDOWN_ALTERNATE_BROKEN", Title: "Declared Markdown version does not answer with Markdown",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkHTMLAlternate, linkLLMsTxt),
			Why:       "The page declares an alternate representation of type text/markdown (a link element or Link header), but that URL answers with an error or with content that is not Markdown or plain text, so agents that follow it get nothing useful.",
			Fix:       "Serve the Markdown version at the declared URL with status 200 and Content-Type text/markdown, or remove the declaration.",
			Validate:  "Re-crawl: the declared Markdown URL answers 200 with a Markdown or plain-text content type."}, checkMarkdownAlternate),
		page(Meta{ID: "MARKDOWN_PARITY_GAP", Title: "Served Markdown leaves out content of the HTML page",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale:  links(linkRFC9110Negotiation, linkLLMsTxt),
			Thresholds: []Threshold{{Name: "min_coverage", Default: 0.8, Unit: "share of phrases", Doc: "Lowest share of the main content's word 3-grams the served Markdown must contain (this tool's default)."}},
			Why:        "The Markdown the site serves for this page (negotiated, declared or as a .md twin) lacks sections or much of the text of the HTML page's main content. RFC 9110 describes negotiated responses as representations of one resource, and llmstxt.org proposes the Markdown file as a clean version of the page; agents that read it see less than people do.",
			Fix:        "Generate the Markdown version from the same source as the HTML so both carry the same main content.",
			Validate:   "Re-crawl: the served Markdown covers the main content at or above the threshold and lacks no section."}, checkMarkdownParity),
		page(Meta{ID: "AX_UNNAMED_CONTROL", Title: "Rendered page has controls without an accessible name",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkWCAGNameRoleValue),
			Why:       "Buttons, links, menu items or tabs have no accessible name in the accessibility tree. WCAG 2.2 success criterion 4.1.2 requires a programmatic name for every user interface component; browsing agents and assistive technology find controls by that name.",
			Fix:       "Give each control visible text, or an aria-label or aria-labelledby when it shows only an icon.",
			Validate:  "Re-crawl with rendering: no control in the accessibility tree lacks a name."}, checkAX(aiaccess.AXUnnamed)),
		page(Meta{ID: "AX_UNLABELLED_FIELD", Title: "Rendered page has form fields without a label",
			Category: CategoryAIAccess, Severity: SeverityWarning,
			Rationale: links(linkWCAGLabels, linkWCAGNameRoleValue),
			Why:       "Text boxes, check boxes, radio buttons, selects or similar fields have no accessible name, so nothing tells an agent or a screen reader what to enter. WCAG 2.2 success criteria 3.3.2 and 4.1.2 ask for labels and programmatic names on inputs.",
			Fix:       "Associate a <label> with each field, or give it aria-labelledby or aria-label.",
			Validate:  "Re-crawl with rendering: every form field in the accessibility tree has a name."}, checkAX(aiaccess.AXUnlabelled)),
		page(Meta{ID: "AX_CLICK_NON_INTERACTIVE", Title: "Rendered page has click handlers on non-interactive elements",
			Category: CategoryAIAccess, Severity: SeverityNotice,
			Rationale: links(linkWCAGKeyboard, linkWCAGNameRoleValue),
			Why:       "Elements such as div or span have click listeners but no interactive role, so the accessibility tree does not expose them as something that can be activated, and they may not be reachable by keyboard (WCAG 2.2 success criteria 2.1.1 and 4.1.2). Browsing agents that act through the tree may not find them. Handlers delegated to the document or body cannot be attributed and are not reported.",
			Fix:       "Use a button or a link for the action, or give the element a role, a tabindex and keyboard handling.",
			Validate:  "Re-crawl with rendering: no non-interactive element in the tree has a click listener."}, checkAX(aiaccess.AXClick)),
	}
}

// catalogue returns the v0.1.0 rules followed by the v0.2.0 rules
// (catalogue_v02.go).
func catalogue() []Rule { return append(catalogueV01(), catalogueV02()...) }

// rulePriorities grades every rule's effort to fix and impact (Phase 4).
// Effort: low is a template, header, configuration or single-line change;
// medium is content or several templates; high is server, rendering or
// architecture work. Impact: high when the problem keeps pages or content
// from being crawled, indexed or extracted, medium when it degrades what
// crawlers and agents get, low for polish. Rules whose finding may well
// be intended (NOINDEX, BLOCKED_BY_ROBOTS, CANONICALISED) are medium so
// they never appear as quick wins. These are editorial grades, not facts;
// the report orders quick wins and actions by them (docs/RUBRIC.md).
func rulePriorities() map[string][2]Level {
	l, m, h := LevelLow, LevelMedium, LevelHigh
	return map[string][2]Level{
		// Response and links.
		"BROKEN_INTERNAL_LINK": {l, h}, "BROKEN_EXTERNAL_LINK": {l, l}, "CLIENT_ERROR_4XX": {m, h}, "SOFT_404": {l, m}, "SERVER_ERROR_5XX": {h, h},
		"REDIRECT_CHAIN": {l, m}, "REDIRECT_LOOP": {l, h}, "REDIRECT_TO_ERROR": {l, h}, "MIXED_CONTENT": {l, m},
		// Indexability.
		"NOINDEX": {l, m}, "BLOCKED_BY_ROBOTS": {l, m}, "CANONICALISED": {l, m}, "CANONICAL_TO_NON_200": {l, m},
		"CONFLICTING_CANONICALS": {l, m}, "CONFLICTING_ROBOTS_DIRECTIVES": {l, m},
		// On-page.
		"TITLE_MISSING": {l, h}, "TITLE_DUPLICATE": {m, m}, "TITLE_TOO_LONG": {l, l}, "TITLE_TOO_SHORT": {l, l},
		"DESCRIPTION_MISSING": {l, l}, "DESCRIPTION_DUPLICATE": {m, l}, "DESCRIPTION_TOO_LONG": {l, l},
		"H1_MISSING": {l, m}, "H1_MULTIPLE": {l, l}, "HTML_LANG_MISSING": {l, m}, "LOW_WORD_COUNT": {h, m},
		"CONTENT_DUPLICATE": {m, m},
		// Canonicals and international.
		"CANONICAL_CHAIN": {l, m}, "HREFLANG_NO_RETURN": {m, m}, "HREFLANG_INVALID_LANG": {l, m}, "HREFLANG_MISSING_SELF": {l, l},
		// Images.
		"IMAGE_MISSING_ALT": {m, m}, "IMAGE_OVERSIZED": {m, l}, "IMAGE_BROKEN": {l, m},
		// Sitemaps.
		"SITEMAP_NON_200": {l, m}, "SITEMAP_NON_INDEXABLE": {l, m}, "ORPHAN_PAGE": {m, h}, "NOT_IN_SITEMAP": {l, m},
		// JavaScript.
		"TITLE_CHANGED_BY_JS": {m, m}, "CANONICAL_CHANGED_BY_JS": {m, h}, "ROBOTS_CHANGED_BY_JS": {m, h}, "H1_CHANGED_BY_JS": {m, l},
		"LINKS_ONLY_AFTER_JS": {h, h}, "JS_CONSOLE_ERRORS": {m, l}, "BLOCKED_RESOURCES": {l, h},
		// Structured data.
		"STRUCTURED_DATA_PARSE_ERROR": {l, m}, "STRUCTURED_DATA_MISSING": {m, m},
		// AI access.
		"AI_SEARCH_BLOCKED_TRAINING_ALLOWED": {l, h}, "AI_SEARCH_BLOCKED_SEARCH_ALLOWED": {l, h}, "AI_BOT_BLOCKED_BY_WILDCARD": {l, h},
		"USAGE_PREF_UNRECOGNISED": {l, m}, "USAGE_PREF_CONFLICT": {l, m}, "USAGE_PREF_HEADER_UNRECOGNISED": {l, m},
		"LLMS_TXT_MALFORMED": {l, l}, "LLMS_TXT_LINK_ERROR": {l, l}, "LLMS_TXT_LINK_NOT_INDEXABLE": {l, l},
		"MARKDOWN_NO_VARY": {l, m}, "MARKDOWN_ALTERNATE_BROKEN": {l, m}, "MARKDOWN_PARITY_GAP": {m, m},
		"AX_UNNAMED_CONTROL": {l, m}, "AX_UNLABELLED_FIELD": {l, m}, "AX_CLICK_NON_INTERACTIVE": {m, l},
		// v0.2.0.
		"TITLE_MULTIPLE": {l, l}, "DESCRIPTION_MULTIPLE": {l, l}, "HEADING_LEVEL_SKIPPED": {l, l}, "NEAR_DUPLICATE": {m, m},
		"CANONICAL_MISSING": {l, m}, "CANONICAL_OUTSIDE_HEAD": {l, m}, "CANONICAL_HTTPS_TO_HTTP": {l, m}, "CANONICAL_TO_NONINDEXABLE": {l, m},
		"NOFOLLOW": {l, m}, "SNIPPET_RESTRICTED": {l, l}, "PAGE_EXPIRY": {l, l}, "NOIMAGEINDEX": {l, l}, "NOTRANSLATE": {l, l},
		"META_REFRESH_REDIRECT": {l, m}, "INTERNAL_LINK_TO_REDIRECT": {l, l}, "HREFLANG_NO_XDEFAULT": {l, l},
		"ROBOTS_TXT_UNREACHABLE": {h, h}, "ROBOTS_TXT_SYNTAX": {l, m},
		"SITEMAP_INVALID": {l, m}, "SITEMAP_EMPTY": {l, m}, "SITEMAP_NOT_IN_ROBOTS": {l, l}, "SITEMAP_HTTP_URLS": {l, m},
		"SITEMAP_LASTMOD_INVALID": {l, l}, "SITEMAP_TOO_MANY_URLS": {l, m},
	}
}

// priorityOf returns a rule's effort and impact; an id missing from
// rulePriorities gets empty levels, which catalogue validation refuses.
func priorityOf(id string) (effort, impact Level) {
	p := rulePriorities()[id]
	return p[0], p[1]
}
