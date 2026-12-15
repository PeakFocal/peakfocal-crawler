# Competitor issue coverage

15 December 2026 · compares the rule catalogue (61 rules, `internal/rules/catalogue.go`) with the public issue lists of eight other tools. It extends [SF_COVERAGE.md](SF_COVERAGE.md) (Screaming Frog) and [COMPETITORS.md](COMPETITORS.md) (positioning).

**This is a gap list, not a parity claim.** [FEATURE_MATRIX.md](FEATURE_MATRIX.md) states that the project makes no claim of parity with a commercial crawler. This file does not change that. Tool and issue names belong to their owners and appear here only to say what is and is not checked.

## Method and limits

- Six research agents read the public pages or source code of eight tools on 15 Dec 2026 (one agent read the three open-source crawlers). Each agent classified each issue against our 61 rules by meaning. Nothing was run.
- I recounted the status totals from the agents' tables with a script. They match the agents' reports. I did not spot-check any single classification.
- The per-item tables (name, status, matching rule, source URL) are not in the repo. They are in the session scratchpad: `/private/tmp/claude-501/s/154696106710/scratchpad/competitor-sitebulb.md`, `competitor-semrush.md`, `competitor-ahrefs.md`, `competitor-lumar.md`, `competitor-oss.md` and `competitor-openseo.md`. A reboot or cleanup can remove them. Save them under `docs/` if you want the audit trail kept.
- Statuses are the agents' judgement from rule text. They are not test results. I did not re-read every row.
- Every page was read through a fetch tool that summarises text, so some names may not be exact.
- "In scope" means not a v1 non-goal in [PRD section 10](PRD.md#10-non-goals-for-v1). The agents applied that list.
- No page was blocked, except one Lumar help page (HTTP 403). The Lumar agent stopped there and tried no other route.
- The lists are not equal in kind. Sitebulb, Semrush, Ahrefs and OpenSEO publish issue lists. Lumar publishes API report templates. Scrawly publishes a check manifest. SiteOne and CrawlObserver publish no list, so their rows come from source files and a README.

## Results by tool

| Tool | Source of the list | Items | Tracked | Partial | Not tracked | Out of scope | Other | In-scope items we track or partly track |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Sitebulb | 15 hint group pages | 338 | 49 | 27 | 151 | 111 | 0 | 76 of 227 (33%) |
| Semrush Site Audit | Knowledge base article and API page | 102 | 26 | 8 | 57 | 10 | 1 unverified | 34 of 91 (37%) |
| Ahrefs Site Audit | Help centre articles (**partial list**; Ahrefs says 170+) | 85 | 29 | 6 | 28 | 22 | 0 | 35 of 63 (56%) |
| Lumar | API report templates (not issue names) | 682 | 58 | 20 | 88 | 452 | 64 inventory | 78 of 166 (47%) (see note) |
| Scrawly | `docs/CHECK_MANIFEST.yaml` | 241 | 49 | 25 | 120 | 47 | 0 | 74 of 194 (38%) |
| SiteOne | Analyser source files (**partial list**) | 79 | 18 | 6 | 9 | 46 | 0 | 24 of 33 (73%) |
| OpenSEO | `AUDIT_ISSUE_TYPES` in the public source | 33 | 21 | 2 | 8 | 2 | 0 | 23 of 31 (74%) |
| CrawlObserver | README (signals, not checks; indicative only) | 24 | 7 | 9 | 3 | 5 | 0 | not computed |
| Screaming Frog (for reference) | Issues page | 348 | 39 | 16 | 293 | 129 of the 293 | 0 | 55 of 219 (25%) |

Read the last column with care. The percentage is lower for tools with long lists, and the lists differ in kind. It is not a ranking of tools.

- **Scrawly claims 250 or more checks.** Its manifest lists 241. 19 entries are marked deferred. About ten checks appear under two groups. The number of distinct, implemented checks is lower than 241.
- **Lumar's 682 templates** are API folders and report slugs. Most are accessibility, speed and schema reports. The agent classified 452 as out of scope and 64 as inventory (segments and positive lists, not issues). It read the API sitemap and 37 report pages and classified every other row from its slug alone. The four "AI bot blocked" rows probably match our AI-access rules, so "not tracked" may be too high by four. One Lumar help page returned HTTP 403, and the agent stopped there.
- **Sitebulb's 338 hints** include 98 accessibility hints. 86 of those are out of scope.
- **OpenSEO** is a broad SEO suite with a site audit. It has 33 audit checks. Three of its "not tracked" rows are notices that a crawl stopped early (rate, time or page limit). They are not page findings.

## Where the tools agree

These are in-scope checks that several tools report and we do not. The "tools" column counts the tools whose lists include a check in that theme. Agreement across tools is a reason to look at a theme. It is not a source for a rule. Each rule still needs a published source (`CLAUDE.md`, "No invented rules"). The sources named are leads from memory, not checked links.

| Theme | Example checks | Tools | What we have today | Source lead | Suggested release |
| --- | --- | --- | --- | --- | --- |
| **robots.txt and sitemap files** | robots.txt missing or 5xx; robots.txt format errors; robots.txt at the wrong location or content type; sitemap missing; sitemap not named in robots.txt; sitemap XML invalid; empty, broken or disallowed sitemaps; HTTP URLs in an HTTPS sitemap; `lastmod` missing | Semrush, Ahrefs, Sitebulb, Lumar, Scrawly (5) | Rules for URLs inside a sitemap (`SITEMAP_NON_200`, `SITEMAP_NON_INDEXABLE`, `NOT_IN_SITEMAP`). No rule for the files themselves. | Google robots.txt specification; RFC 9309; sitemaps.org protocol | v0.2.0. The store already holds `robots_files` (status, availability, body), `sitemaps` (status, error, URL count) and `sitemap_entries.lastmod`. Robots.txt syntax errors may need parser work (not verified). |
| **Canonical target quality** | canonical to an HTTP or HTTPS variant; to a disallowed URL; to a noindex URL; malformed or empty canonical; in HTML and header; to the homepage; parameter URL not canonicalised | Sitebulb, Ahrefs, Lumar, Scrawly (4) | `CANONICAL_TO_NON_200`, `CANONICALISED`, `CONFLICTING_CANONICALS`, `CANONICAL_CHAIN` | Google: canonicalization | **Decided 15 Dec 2026: added.** v0.2.0 for HTTP or HTTPS variants and for disallowed or noindex targets (the target page is in the `urls` table). "Malformed or empty canonical" needs capture first (the parser keeps only the resolved URL): v0.3.0. |
| **Hreflang details** | relative URLs; several methods at once; targets that are disallowed, noindex or canonicalised; conflicts in one page; language code and HTML `lang` mismatch; one URL for many languages; inconsistent across HTML, sitemap and header | Semrush, Ahrefs, Sitebulb, Lumar, Scrawly (5) | `HREFLANG_NO_RETURN`, `HREFLANG_INVALID_LANG`, `HREFLANG_MISSING_SELF` | Google: localized versions | v0.2.0 for target status, several methods, conflicts and HTML, sitemap and header differences (the `hreflang` table has a `source` column and a `target_id`). "Relative URLs" needs capture first: v0.3.0. |
| **HTTP and HTTPS consistency** | HTTP does not redirect to HTTPS; HTTPS page links to HTTP; HTTPS redirects to HTTP; HTTP URLs in a sitemap; homepage not on HTTPS | Semrush, Ahrefs, Sitebulb, Lumar, Scrawly (5) | `MIXED_CONTENT` only | Google: HTTPS | v0.3.0 (joins the Proposed HTTPS rows) |
| **Redirect hygiene** | temporary redirects (302 or 307) where permanent is meant; links to redirecting URLs; trailing-slash and case redirects; redirects on page resources and images; external redirects | Ahrefs, Sitebulb, Lumar, Scrawly (4) | `REDIRECT_CHAIN`, `REDIRECT_LOOP`, `REDIRECT_TO_ERROR`. `INTERNAL_LINK_TO_REDIRECT` is already planned. | Google: redirects | v0.2.0 and v0.3.0 |
| **Broken CSS and JavaScript files** | broken internal or external CSS and JS | Ahrefs, Semrush, Lumar (3) | `BLOCKED_RESOURCES`, `JS_CONSOLE_ERRORS`. The status of a static subresource is not stored. | Google: JavaScript SEO basics | v0.3.0. Needs capture: static subresources store only URL, element and `blockable`, with no status. |
| **Link quality** | malformed, empty or whitespace `href`; non-HTTP protocol links; pages with one internal inlink; missing `rel=sponsored` or `rel=ugc`; nofollow on outgoing links | Sitebulb, Semrush, Lumar, Scrawly (4) | None | Google: link best practices; Google: qualify outbound links | v0.3.0 (joins the link rows) |
| **URL hygiene beyond the v0.3.0 list** | session IDs in the query string; many or repeated parameters; double-encoded URLs; very long URLs; trailing-slash inconsistency; `www` and non-`www` both resolve; duplicate homepage versions | Sitebulb, Semrush, Lumar, Scrawly (4) | None | Google: URL structure; RFC 3986 | v0.3.0 |
| **Viewport and mobile alternates** | viewport tag missing, with a fixed width, or blocking zoom; mobile alternate mismatch | Sitebulb, Semrush, Lumar (3) | None | Google: mobile-first indexing | v0.3.0 (extends `VIEWPORT_MISSING`) |
| **HTML document basics** | no doctype; no character encoding; frames; empty heading tags; meta keywords tag present; HTML empty or missing | Semrush, Scrawly, Sitebulb (3) | `HTML_LANG_MISSING` only | HTML Standard | Backlog; low value |
| **AI-search checks** | llms.txt missing; AI bots blocked; content behind login or interaction; schema type missing; WebMCP annotations | Semrush, Scrawly, Lumar (3) | 15 AI-access rules. A `llms.txt` file that exists is checked. A missing one is not a finding. | None for llms.txt in a search engine document | Owner decision (below) |

## What is not worth building

These appear in several tools but have no published search engine or standards source that I know of. The reasons are from memory, not checked.

- **Text-to-HTML ratio, content relevance and topic scores** (Semrush, Scrawly, Lumar). They are model scores or ratios with no published threshold.
- **Google Analytics and Tag Manager code present or duplicated** (Sitebulb). This is an integration check.
- **Crawl-budget waste, boilerplate-heavy pages, "answer capsule" structure** (Scrawly). These are judgements, not crawl facts.
- **Missing FAQ, Organization or Article schema** (Scrawly). This is schema recommendation, close to the schema validation non-goal.
- **Certificates, TLS versions, SNI** (Semrush). Close to the security-header non-goal.

## What this means for the roadmap

[MINOR_RELEASES.md](MINOR_RELEASES.md) plans about 49 Screaming Frog issues in v0.2.0 to v0.4.0. This comparison adds themes that the Screaming Frog list does not cover:

1. **robots.txt and sitemap file checks.** Five tools report them and Screaming Frog does not. This is the clearest gap.
2. **Canonical target quality** and **hreflang details.** These extend rows that are already planned.
3. **HTTP and HTTPS consistency, link quality and URL hygiene.** These fit v0.3.0.

Nothing in the roadmap changes until the owner approves it. The questions below need an owner answer.

## Decisions for the owner

1. **Add the robots.txt and sitemap file theme to v0.2.0?** *Decided 15 Dec 2026: yes.* The rules are in [MINOR_RELEASES.md](MINOR_RELEASES.md). Most of the data is already stored. Only robots.txt syntax errors may need parser work.
2. **Missing `llms.txt` as a finding?** Semrush and Scrawly check for it. We check a file that exists. No search engine document asks for it, and `CLAUDE.md` forbids claiming a robots.txt or llms.txt setting guarantees AI citation. Recommended: no finding. Keep it in the AI access audit as information only.
3. **Certificate and TLS checks.** Semrush reports them. They are close to the security non-goal. Recommended: keep as non-goal.
4. **Crawl-stopped notices.** OpenSEO reports when a crawl stops on a limit. Check that our report says why a crawl is incomplete. This is a report change, not a rule.

## Appendix: in-scope items no rule covers

Generated from the agents' tables on 15 Dec 2026. Each list holds the rows marked "not tracked" whose Screaming Frog column is "no" or "unsure". Rows the Screaming Frog page also names are in [SF_COVERAGE.md](SF_COVERAGE.md). Names are as the agents recorded them. Lumar names are API slugs.

Two notes on the data: Lumar's four "AI bot blocked" rows probably match our AI-access rules, and the agent marked them not tracked. I did not change them. Scrawly ids (A03, K07 and so on) are its manifest ids. "[deferred]" marks entries the manifest itself calls deferred.

### Sitebulb (78)

Canonical points to HTTP version; Canonical is malformed or empty; Canonical points to HTTPS version; Canonical points to a disallowed URL; Canonicalized URL is noindex, nofollow; URL contains a form with a GET method; Isolated URL - only found via a noindex,follow; Isolated URL - only linked from other isolated URLs; Multiple nofollow directives; Multiple noindex directives; Nofollow in HTML and HTTP header; Canonical points to homepage; Canonical tag in HTML and HTTP header; Base URL malformed or empty; Multiple, mismatched base URLs; Multiple base URLs; Has link with a URL referencing a local or UNC file path; Has a link with whitespace in href attribute; Has only one followed internal linking URL; Has outgoing links with malformed href data; Has link to a non-HTTP protocol; Has an anchored image with no alt text; Has incoming followed links that do not use descriptive anchor text; Has a link with an empty href attribute; Has link with a URL in onclick attribute; HTML is missing or empty; `<h1>` length too short; Title and meta description are the same; External URL redirect broken (4XX or 5XX); Resource URL redirect broken (4XX or 5XX); Page resource URL redirects back to itself; Page resource URL is part of a chained redirect loop; Internal redirects from trailing slash mismatch; Internal redirects from case normalization; Redirected page resource URLs; External redirected URLs; Query string contains session ID parameters; Query string contains a question mark; Query string contains repetitive parameters; URL contains more than one Google Tag Manager code; URL contains more than one Google Analytics code; Query string contains more than three parameters; Query string contains paginated parameters; Query string contains search or filter parameters; Query string contains sort parameters; URL contains no Google Tag Manager code; URL contains no Google Analytics code; Disallowed URL in XML Sitemaps; HTTPS URL links to an HTTP URL; Invalid incoming hreflang annotations; Noindex URL has incoming hreflang; Canonicalized URL has incoming hreflang; Has outgoing hreflang annotations to disallowed URLs; Disallowed URL has incoming hreflang; Has conflicting incoming hreflang annotations; Has conflicting outgoing hreflang annotations; Has multiple self-referencing hreflang annotations; Has outgoing hreflang annotation to multiple URLs; Has outgoing hreflang annotations using relative URLs; Invalid HTML lang attribute; Missing hreflang annotations; Has hreflang annotations using multiple methods; Has hreflang annotations without HTML lang; Hreflang annotation also x-default; AMP Page URL is disallowed; AMP Page URL is noindex; amphtml link only found in rendered DOM; AMP Page URL loops; Technically duplicate URLs; Multiple viewport `<meta>` tags were found in the `<head>`; Has one or more image-map `<map>` tags; The viewport `<meta>` tag does not have a width set; The viewport `<meta>` tag has a specific width set; The viewport `<meta>` tag has a maximum-scale set; The viewport `<meta>` tag has a minimum-scale set; The viewport `<meta>` tag initial-scale is incorrect; The viewport `<meta>` tag is missing an initial-scale; The viewport `<meta>` tag prevents the user from scaling.

### Semrush (36)

Hreflang conflicts within page source code; Pages couldn't be crawled (incorrect URL formats); Format errors in Robots.txt file; Format errors in sitemap.xml files; Pages with a WWW resolve issue; Issues with expiring or expired certificate; Issues with old security protocol; Issues with incorrect certificate name; No redirect or canonical to HTTPS homepage from HTTP version; AMP style and layout issues; AMP templating issues; Issues with broken internal JavaScript and CSS files; Subdomains don't support secure encryption algorithms; Malformed links; Missing the viewport width value; Pages with low text-HTML ratio; Sitemap.xml not indicated in robots.txt; Pages without character encoding declared; Pages without doctype declared; Pages containing frames; Sitemap.xml not found; Subdomains don't support SNI; Homepage does not use HTTPS encryption; HTTP URLs in sitemap.xml for HTTPS site; Links on HTTPS pages leading to HTTP page; Too long link URLs; Llms.txt not found (AI Search); Too much content (AI Search); Outdated Content (AI Search); Low Semantic HTML Usage (AI Search); Content not optimized (AI Search); Pages with only one incoming internal link (page heading runs on into "source formatted as page link"; API calls it "Pages with only one internal link"); Outgoing external links containing no follow attributes; Robots.txt not found; Issues with broken external JavaScript and CSS files; Resources formatted as page link.

### Ahrefs (13)

CSS broken; Page referenced for more than one language in hreflang; JavaScript broken; Page has links to redirect; Page has broken JavaScript; HTML lang attribute invalid; 302 redirect; Nofollow in HTML and HTTP header; Canonical from HTTP to HTTPS; HTTPS to HTTP redirect; Canonical from HTTPS to HTTP; Format of the following Sitemaps is invalid; Hreflang defined but HTML lang missing.

### Lumar (56)

`adult_rated_pages`; `ai_bot_blocked` (AI Bot Blocked); `amphtml_non_rel_alted`; `bing_ai_blocked` (Bing AI Blocked); `broken_css` (Broken CSS); `broken_js`; `canonicalized_noindexed_pages` (Canonicalized and noindexed Pages); `chatgpt_blocked` (ChatGPT Blocked); `common_crawl_blocked` (Common Crawl Blocked); `discouraged_viewport_types` (Discouraged Viewport Types); `double_encoded_urls` (Double Encoded URLs); `duplicate_urls`; `excessive_redirects_in` (Excessive Redirects In); `good_description_relevance`; `google_ai_blocked` (Google AI Blocked); `high_canonicals_in` (Multiple Canonical Links In); `high_content_relevance`; `high_h1_relevance`; `high_page_relevance`; `high_title_relevance`; `http_non_redirecting_to_https`; `low_content_relevance`; `low_description_relevance`; `low_h1_relevance`; `low_page_relevance`; `low_title_relevance`; `max_content_size`; `max_mobile_description_length`; `medium_content_relevance`; `medium_description_relevance`; `medium_h1_relevance`; `medium_page_relevance`; `medium_title_relevance`; `mobile_alternates_in_sitemaps` (Mobile Alternates in Sitemaps); `mobile_alternates_noindex` (Noindexed Mobile Alternates); `noarchive_pages` (Noarchive Pages); `non_301_redirects` (Non-301 Redirects); `non_indexable_hreflang_links_in`; `overlapping_topic_pages`; `pages_with_ambiguous_topic`; `pages_with_third_party_cookies`; `pages_without_topic`; `redirecting_image_urls` (Redirecting Images); `separate_mobile_content_mismatch` (Mobile Content Mismatch); `separate_mobile_links_in_mismatch`; `separate_mobile_links_out_mismatch`; `separate_mobile_wordcount_mismatch`; `uncategorised_http_response_codes` (Uncategorized HTTP Response Codes); `external_redirects` (External Redirects); `empty_sitemaps` (Empty Sitemaps); `sitemaps_broken_disallowed` (Broken/Disallowed Sitemaps); `thin_topics`; `malformed_urls` (Malformed URLs); `sitemaps_disallowed_malformed_links`; `links_from_https_to_http`; `unique_external_redirects` (Unique External Redirects).

### Scrawly (67)

A03 Robots.txt missing / returns 5xx [deferred]; A06 noindex+follow vs noindex,nofollow mismatch; A11 Crawl-budget waste: low-value indexable URLs (params, faceted); A12 Non-indexable page receiving internal links [deferred]; B08 Temporary redirect (302/307) that should be 301/308; B13 HTTP to HTTPS redirect missing; B14 Mixed redirect status across templates; C10 Parameterized URL not canonicalized to clean URL; D09 Meta description too thin for AI; D16 Empty heading tags; D18 Meta keywords tag present; E07 Boilerplate-heavy pages; E10 Low text-to-HTML ratio; E11 Content hidden behind tabs/accordions/JS interactions; E12 Missing/duplicate publish + modified dates; F02 Pages with only 1 internal inlink; F07 Internal links to non-canonical / redirected URLs; F11 No breadcrumb / weak hierarchical linking; F12 Internal link to HTTP from HTTPS page; G02 Outbound links to redirecting URLs; G03 Links to non-secure (HTTP) external resources; G04 Missing rel on sponsored/UGC links; H11 Missing image sitemap entries; I07 hreflang in HTML vs sitemap vs header inconsistency; J04 Legacy Microdata/RDFa where JSON-LD expected; J07 Missing Organization / LocalBusiness / Website schema; J08 Missing Breadcrumb schema; J09 Missing Article/author/date schema; J10 Missing FAQ/HowTo/Product/Review schema where applicable; J13 Schema present in response vs render mismatch; K01 Sitemap missing / not referenced in robots.txt; K07 Invalid XML / malformed sitemap; K08 lastmod missing or clearly inaccurate; K10 Sitemap not auto-updating; L04 Wildcard/pattern errors; L05 Robots.txt not at root / wrong content-type; L06 Sitemap directive missing; L07 Crawl-delay set high; O05 Mobile vs desktop content parity gap; O06 Intrusive interstitials/pop-ups on mobile; P06 Client-side-only routing without SSR/prerender; Q05 Content interactive but hidden from a11y tree; Q06 Improper role/parent-child nesting; R04 CDN/WAF silently blocks AI bots; R06 Content behind login/paywall/interaction; R07 Missing answer-capsule structure; R09 Missing author + freshness signals; R10 Missing/weak entity + Organization/Website schema; R12 No first-party structured facts exposed; S01 Missing llms.txt at root; S03 llms.txt is a link dump; S04 Optional llms-full.txt absent; S06 Accessibility tree integrity fail; S07 Interactive-but-invisible-to-a11y-tree elements; S09 Forms lack WebMCP declarative annotations; S10 WebMCP tool schema invalid / incomplete; S11 Key flows not agent-completable; S12 Dynamic JS tool/element registration timing issues; T06 Deep/over-nested path structure; T07 Non-descriptive URLs; T08 Trailing-slash inconsistency; U04 Infinite scroll with no paginated URLs; U05 Missing view-all or crawl path for deep lists; V10 Staging/dev site indexable; W03 Favicon missing / broken; W04 Missing 404 template / unhelpful 404; W05 Multiple homepage versions resolve 200.

### SiteOne (5)

Heading depth limit (max level 3); Invalid inline SVG; Missing quotes on attributes; Non-clickable phone numbers; HTML structural issues (invalid HTML).

### OpenSEO (3)

Crawl stopped early: rate limit; Crawl stopped early: time limit; Crawl stopped early: page limit.

