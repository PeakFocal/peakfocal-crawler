# Screaming Frog issue coverage

> **Status of 15 December 2026, at v0.1.0 (61 rules).** v0.2.0 adds 24 rules ([MINOR_RELEASES.md](MINOR_RELEASES.md) lists them and the nine that were dropped). The counts and rows below have not been recomputed.

15 December 2026 · compares the rule catalogue (`internal/rules/catalogue.go`, 61 rules) with the issue list on https://www.screamingfrog.co.uk/seo-spider/issues/

**This is a gap list, not a parity claim.** [FEATURE_MATRIX.md](FEATURE_MATRIX.md) states that the project makes no claim of parity with a commercial crawler. This file does not change that. Issue names belong to Screaming Frog Ltd and appear here only to say what is and is not checked.

For the same comparison against other tools, see [COMPETITOR_COVERAGE.md](COMPETITOR_COVERAGE.md).

**Method and limits.**
- The page lists 348 issues. Its title says "over 300". The issue names were read from the page in a browser on 15 Dec 2026. A plain fetch of the page returns HTTP 403 and shows no issue names.
- Names were read in full for every group except PageSpeed, Analytics, Search Console and Accessibility. For those, only the counts (19, 4, 10, 92) were taken from the page, plus the Accessibility names used in the appendix. Four of those five were read from the page in a browser. "Form Elements Require Labels" comes from a search-engine copy of the page only: a second visit hit a bot check ("Just a moment..."), so it could not be re-read and no attempt was made to pass the check. All four groups are out of scope or nearly so, so no match depends on the unread names.
- Each issue was matched to a rule by what the rule tests (`docs/RULES.md`), not by rule id. Nothing was run. The JavaScript matches go by rule description only.
- **Tracked**: a rule tests the same thing. **Partial**: a rule tests part of it. A different default threshold still counts as tracked, except where noted (see "Threshold differences"). The appendix lists all 55 matches.
- The 15 AI-access rules and a few others (`REDIRECT_TO_ERROR`, `CONFLICTING_ROBOTS_DIRECTIVES`, `CANONICAL_CHAIN`, `IMAGE_BROKEN`, `SITEMAP_NON_200`, `AX_CLICK_NON_INTERACTIVE`) have no match on the page.
- "Out of scope" means a v1 non-goal in [PRD section 10](PRD.md#10-non-goals-for-v1).

## Result

348 issues: **39 tracked, 16 partial, 293 not tracked.** Of the 293, 129 are v1 non-goals, so 164 are in scope and not built.

| Screaming Frog group | Issues | Tracked | Partial | Not tracked |
| --- | ---: | ---: | ---: | ---: |
| Response Codes | 15 | 8 | 3 | 4 |
| Security | 12 | 1 | 0 | 11 |
| URL | 11 | 0 | 0 | 11 |
| Page Titles | 9 | 3 | 1 | 5 |
| Meta Description | 8 | 3 | 0 | 5 |
| H1 | 6 | 2 | 0 | 4 |
| H2 | 5 | 0 | 0 | 5 |
| Content | 11 | 2 | 0 | 9 |
| Images | 8 | 2 | 1 | 5 |
| Canonicals | 10 | 2 | 2 | 6 |
| Pagination | 7 | 0 | 0 | 7 |
| Directives | 10 | 1 | 0 | 9 |
| Hreflang | 14 | 3 | 0 | 11 |
| JavaScript | 16 | 6 | 5 | 5 |
| Links | 13 | 0 | 0 | 13 |
| AMP | 16 | 0 | 0 | 16 |
| Structured Data | 6 | 2 | 0 | 4 |
| Social | 24 | 0 | 0 | 24 |
| Sitemaps | 6 | 3 | 0 | 3 |
| Mobile | 6 | 0 | 0 | 6 |
| Validation | 10 | 0 | 0 | 10 |
| Accessibility | 92 | 1 | 4 | 87 |
| PageSpeed | 19 | 0 | 0 | 19 |
| Analytics | 4 | 0 | 0 | 4 |
| Search Console | 10 | 0 | 0 | 10 |
| **Total** | **348** | **39** | **16** | **293** |

## Threshold differences

The default values differ from Screaming Frog's. "Title too short" counts as partial in the totals. The other two count as tracked.

| Check | PeakFocal default | Screaming Frog |
| --- | --- | --- |
| Title too short | 10 characters | Below 30 characters (**partial**) |
| Meta description too long | 160 characters | Over 155 characters |
| Oversized image | 200 KB | Over 100 KB |

All three are configurable (F4). None is a search engine limit.

## Out of scope for v1 (129 issues)

| Group | Issues | Why |
| --- | ---: | --- |
| Accessibility (not matched) | 87 | General accessibility is a non-goal. We check three agent-facing items and `lang`. |
| PageSpeed | 19 | Performance audits and PageSpeed Insights are non-goals. |
| Search Console | 10 | Integrations are non-goals. |
| Security headers | 5 | Security-header audits are a non-goal. Missing HSTS, CSP, X-Content-Type-Options, X-Frame-Options and Referrer-Policy headers. |
| Analytics | 4 | Integrations are non-goals. |
| Structured data validation | 4 | Validation errors and warnings, plain and rich result. Schema validation is a non-goal. |

## In scope and not built (164 issues)

Names are Screaming Frog's. "Data captured" means the page record already holds the field, so only a rule is missing. This was checked against `internal/parse/pagedata.go` and `parse.go` on 15 Dec 2026. Where the label is missing, the data was not found or not verified.

**Response Codes (4):** Internal Redirection (3XX), Internal Redirection (Meta Refresh) *(data captured)*, Internal Redirection (HTTP Refresh), Internal Redirection (JavaScript).

**Security (6 in scope):** HTTP URLs, Form URL Insecure, Form On HTTP URL, Unsafe Cross Origin Links, Protocol-Relative Resource Links, Bad Content Type.

**URL (11):** Multiple Slashes, Contains A Space, Broken Bookmark, Non ASCII Characters, Uppercase, Repetitive Path, Internal Search, Parameters, GA Tracking Parameters, Underscores, Over 115 Characters.

**Page Titles (5):** Multiple *(data captured)*, Outside `<head>`, Over 561 Pixels, Below 200 Pixels, Same as H1.

**Meta Description (5):** Multiple *(data captured)*, Outside `<head>`, Below 70 Characters, Over 985 Pixels, Below 400 Pixels.

**H1 (4):** Alt Text in h1, Non-sequential *(data captured)*, Duplicate *(data captured)*, Over 70 Characters.

**H2 (5):** Missing, Multiple, Non-sequential, Duplicate, Over 70 Characters (all headings are captured).

**Content (9):** Near Duplicates *(computed, no rule: the SimHash is stored and the analysis step finds near duplicates, but no catalogue rule reports them)*, Soft 404 Pages, Lorem Ipsum Placeholder, Semantically Similar, Low Relevance Content, Spelling Errors, Grammar Errors, Readability Difficult, Readability Very Difficult.

**Images (5):** Background Images, Alt Text Over 100 Characters, Incorrectly Sized Images, Missing Size Attributes, Missing Image Title.

**Canonicals (6):** Missing *(data captured)*, Invalid Attribute In Annotation, Contains Fragment URL *(not verified)*, Outside `<head>` *(data captured)*, Unlinked, Canonical Is Relative *(not captured: the parser stores the resolved absolute URL only)*.

**Pagination (7, mostly not captured: only `rel=next` and `rel=prev` from `<head>` are stored, with no status, anchor or position data):** Pagination URL Not In Anchor Tag, Non-200 Pagination URLs, Unlinked Pagination URLs, Multiple Pagination URLs, Pagination Loop, Sequence Error, Non-Indexable.

**Directives (9, robots meta and `X-Robots-Tag` captured, including a flag for tags in the body):** Outside `<head>`, NoImageIndex, Nofollow, None, Unavailable_After, NoSnippet, NoODP, NoYDIR, NoTranslate.

**Hreflang (11, language code and URL captured; tag position is not, and target status needs checking):** Non-200 Hreflang URLs, Inconsistent Language & Region Confirmation Links, Non-Canonical Return Links, Noindex Returns Links, Multiple Entries, Self Reference Only, Not Using Canonical, Outside `<head>`, Unlinked Hreflang URLs, Mismatch with HTML Lang Attribute, Missing X-Default.

**JavaScript (5):** Uses Old AJAX Crawling Scheme URLs, Uses Old AJAX Crawling Scheme Meta Fragment Tag, Contains JavaScript Content, Meta Description Only in Rendered HTML, Meta Description Updated by JavaScript.

**Links (13, link data with anchors and rel is captured):** Pages With Empty Anchor Tags, Outlinks To Localhost, Pages With Uncrawlable Internal Outlinks, Pages Without Internal Outlinks, Non-Indexable Page Inlinks Only, Internal Nofollow Outlinks, Pages With High External Outlinks, Pages With High Internal Outlinks, Follow & Nofollow Internal Inlinks To Page, Internal Nofollow Inlinks Only, Pages With High Crawl Depth, Internal Outlinks With No Anchor Text, Non-Descriptive Anchor Text In Internal Outlinks.

**Sitemaps (3):** XML Sitemap With Over 50k URLs, XML Sitemap Over 50mb, URLs In Multiple Sitemaps.

**Mobile (6):** Viewport Not Set, Content Not Sized Correctly, Illegible Font Size, Contains Unsupported Plugins, Target Size, Mobile Alternate Link.

**Validation (10):** Missing `<head>` Tag, Multiple `<head>` Tags, Missing `<body>` Tag, Multiple `<body>` Tags, HTML Document Over 2MB, Resource Over 2MB, Invalid HTML Elements In `<head>`, `<body>` Element Preceding `<html>`, `<head>` Not First In `<html>` Element, High Carbon Rating.

**AMP (16):** Non-200 Response, Missing Non-AMP Return Link, Missing Canonical to Non-AMP, Non-Indexable Canonical, Missing `<html amp>` Tag, Missing/Invalid Doctype HTML Tag, Missing Head Tag, Missing Body Tag, Missing Canonical, Missing/Invalid Meta Charset Tag, Missing/Invalid Meta Viewport Tag, Missing/Invalid AMP Script, Missing/Invalid AMP Boilerplate, Contains Disallowed HTML, Other Validation Errors, Indexable.

**Social (24):** Missing OG Tags, Incomplete OG Tags, Multiple OG Tags, OG Tags Outside `<head>`, Duplicate OG Title, Duplicate OG Description, Non-Canonical OG URL, Non-200 OG Image URL, Invalid OG Image, Relative OG Image URL, OG Image Over 5MB, OG Image Incorrect Size or Ratio, and the same twelve for X Cards (including X Cards Using Property).

## What this says about priorities

- The largest block (Titles, H1, H2, most Canonicals, Directives, most Hreflang, Links) needs only new rules, because the data is already in the page record. Pagination, Canonical Is Relative and hreflang position need new capture first.
- Several Screaming Frog issues have no published search engine source: pixel widths, readability, spelling and grammar, H1 length, repetitive paths. The project rule "no invented rules" means these cannot be added until a source exists. See [MINOR_RELEASES.md](MINOR_RELEASES.md).
- Our own differentiator, the 15 AI-access rules, has no counterpart on this page. Matching Screaming Frog on breadth is not the stated positioning ([COMPETITORS.md](COMPETITORS.md)).

## Appendix: the 55 matches

T = tracked, P = partial. Anything not listed here is not tracked.

| Screaming Frog issue | PeakFocal rule | | Reason |
| --- | --- | --- | --- |
| Internal Client Error (4XX) | `CLIENT_ERROR_4XX`, `BROKEN_INTERNAL_LINK` | T | Same status class |
| Internal Server Error (5XX) | `SERVER_ERROR_5XX` | T | Same status class |
| Internal Redirect Loop | `REDIRECT_LOOP` | T | |
| Internal Redirect Chain | `REDIRECT_CHAIN` | T | Our default flags more than 1 hop |
| Internal Blocked by Robots.txt | `BLOCKED_BY_ROBOTS` | T | |
| Internal Blocked Resource | `BLOCKED_RESOURCES` | T | |
| External Client Error (4XX) | `BROKEN_EXTERNAL_LINK` | T | Rule covers 4xx and 5xx |
| External Server Error (5XX) | `BROKEN_EXTERNAL_LINK` | T | |
| Internal No Response | `BROKEN_INTERNAL_LINK` | P | Rule says "could not be fetched", reported per linking page |
| External No Response | `BROKEN_EXTERNAL_LINK` | P | Same |
| External Blocked Resource | `BLOCKED_RESOURCES` | P | Rule text does not say external |
| Mixed Content | `MIXED_CONTENT` | T | |
| Page Titles: Missing | `TITLE_MISSING` | T | |
| Page Titles: Duplicate | `TITLE_DUPLICATE` | T | |
| Page Titles: Over 60 Characters | `TITLE_TOO_LONG` | T | Default 60 |
| Page Titles: Below 30 Characters | `TITLE_TOO_SHORT` | P | Default 10 |
| Meta Description: Missing | `DESCRIPTION_MISSING` | T | |
| Meta Description: Duplicate | `DESCRIPTION_DUPLICATE` | T | |
| Meta Description: Over 155 Characters | `DESCRIPTION_TOO_LONG` | T | Default 160 |
| H1: Missing | `H1_MISSING` | T | |
| H1: Multiple | `H1_MULTIPLE` | T | |
| Exact Duplicates | `CONTENT_DUPLICATE` | T | |
| Low Content Pages | `LOW_WORD_COUNT` | T | Default 200 words |
| Images: Missing Alt Attribute | `IMAGE_MISSING_ALT` | T | |
| Images: Missing Alt Text | `IMAGE_MISSING_ALT` | P | Screaming Frog also counts an empty alt. An empty alt is valid for decorative images, so we do not report it |
| Images: Over 100 kb | `IMAGE_OVERSIZED` | T | Default 200 KB |
| Canonicals: Multiple Conflicting | `CONFLICTING_CANONICALS` | T | |
| Canonicals: Canonicalised | `CANONICALISED` | T | |
| Canonicals: Non-Indexable Canonical | `CANONICAL_TO_NON_200` | P | Non-200 target only; a noindex target is not covered |
| Canonicals: Multiple | `CONFLICTING_CANONICALS` | P | Only when the URLs differ |
| Directives: Noindex | `NOINDEX` | T | Meta tag and header |
| Hreflang: Missing Return Links | `HREFLANG_NO_RETURN` | T | |
| Hreflang: Incorrect Language & Region Codes | `HREFLANG_INVALID_LANG` | T | |
| Hreflang: Missing Self Reference | `HREFLANG_MISSING_SELF` | T | |
| JavaScript: Pages with Blocked Resources | `BLOCKED_RESOURCES` | T | |
| JavaScript: Pages With JavaScript Errors | `JS_CONSOLE_ERRORS` | T | |
| JavaScript: Page Title Updated by JavaScript | `TITLE_CHANGED_BY_JS` | T | |
| JavaScript: H1 Updated by JavaScript | `H1_CHANGED_BY_JS` | T | |
| JavaScript: Canonical Mismatch | `CANONICAL_CHANGED_BY_JS` | T | |
| JavaScript: Contains JavaScript Links | `LINKS_ONLY_AFTER_JS` | T | |
| JavaScript: Noindex Only in Original HTML | `ROBOTS_CHANGED_BY_JS` | P | Rule reports a changed or removed robots meta tag |
| JavaScript: Nofollow Only in Original HTML | `ROBOTS_CHANGED_BY_JS` | P | Same |
| JavaScript: Page Title Only in Rendered HTML | `TITLE_CHANGED_BY_JS` | P | Rule reports a change, not a title that exists only after rendering |
| JavaScript: H1 Only in Rendered HTML | `H1_CHANGED_BY_JS` | P | Same |
| JavaScript: Canonical Only in Rendered HTML | `CANONICAL_CHANGED_BY_JS` | P | Same |
| Structured Data: Missing | `STRUCTURED_DATA_MISSING` | T | |
| Structured Data: Parse Errors | `STRUCTURED_DATA_PARSE_ERROR` | T | |
| Sitemaps: URLs Not In Sitemap | `NOT_IN_SITEMAP` | T | |
| Sitemaps: Orphan URLs | `ORPHAN_PAGE` | T | |
| Sitemaps: Non-Indexable URLs In Sitemap | `SITEMAP_NON_INDEXABLE` | T | Noindex or canonicalised |
| Accessibility: HTML Element Requires Lang Attribute | `HTML_LANG_MISSING` | T | |
| Accessibility: Buttons Require Discernible Text | `AX_UNNAMED_CONTROL` | P | Rendered page only |
| Accessibility: Links Require Discernible Text | `AX_UNNAMED_CONTROL` | P | Same |
| Accessibility: Input Buttons Require Discernible Text | `AX_UNNAMED_CONTROL` | P | Same |
| Accessibility: Form Elements Require Labels | `AX_UNLABELLED_FIELD` | P | Rendered page only |

The JavaScript matches go by rule text only. No test was run to confirm them. If a match moves, change the totals here, the totals in [MINOR_RELEASES.md](MINOR_RELEASES.md) and the row in `README.md`.
