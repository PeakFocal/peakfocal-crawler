# Crawl report: `fixture`

Site: `{{BASE}}/`. Generated at {{TIME}} by PeakFocal Crawler dev.

## 1. Crawl overview

The crawl found 190 URLs: 182 URLs on this site and 8 URLs on other sites. It fetched 166 internal URLs, 162 of them with the HTML content type; 119 of those 162 (73%) are indexable.

17 URLs could not be fetched or answered with an error (5 client errors, 4 server errors, 8 fetch errors).

64 issue types found: 5 errors, 29 warnings and 30 notices.

| Site health | URLs |
| --- | --- |
| Redirects (3xx) | 19 |
| Client errors (4xx) | 5 |
| Server errors (5xx) | 4 |
| Fetch errors | 8 |
| Not indexable | 43 |

### Fix first

| Severity | Issue | URLs | Share of pages fetched |
| --- | --- | --- | --- |
| error | REDIRECT_TO_ERROR: Internal URL redirects to a URL that does not answer 2xx | 4 | 2% |
| error | SERVER_ERROR_5XX: Internal URL answers with a 5xx server error or 429 | 4 | 2% |
| error | CLIENT_ERROR_4XX: Internal URL answers with a 4xx client error | 3 | 2% |
| error | REDIRECT_LOOP: Internal URL is caught in a redirect loop | 3 | 2% |
| error | BROKEN_INTERNAL_LINK: Page links to an internal URL that answers with an error | 2 | 1% |

The full list is in sections 3 to 7.

### Pages by click depth

| Depth | Pages |
| --- | --- |
| Depth 0 | 1 |
| Depth 1 | 72 |
| Depth 2 | 81 |
| Depth 3 | 8 |

## 2. Summary and AI Readiness score

**AI Readiness score: 75 / 100**

Coverage: 81% of the rubric's weighted checks could be assessed. Scored with rubric version 1 (embedded).

This crawl fetched 166 internal URLs, 138 of them HTML pages that answered successfully. It produced 64 findings: 5 errors, 29 warnings and 30 notices.

The AI Readiness score summarises four areas: whether AI crawlers may fetch the site, whether its content can be extracted as text, whether it carries structured data, and whether its pages can be found through internal links and sitemaps. 41 technical findings (titles, descriptions, images, hreflang and similar) are counted beside the score and do not change it.

Start with the blockers (section 4), then the quick wins (section 3). Every finding says why it matters, how to fix it and how to confirm the fix with a new crawl.

The score is this tool's own diagnostic framework. It predicts neither search rankings nor AI citations.

| Category | Weight | Score | Checks assessed | Coverage |
| --- | --- | --- | --- | --- |
| AI crawler access | 30 | 61 | 7 of 7 | 100% |
| Content extractability | 30 | 85 | 6 of 15 | 46% |
| Structured data | 15 | 52 | 2 of 2 | 100% |
| Internal discoverability | 25 | 93 | 11 of 12 | 90% |

Technical findings (not in the score): 41 (0 errors, 17 warnings, 24 notices).

### Checks not assessed

These checks could not run on this crawl. They count as not assessed, not as failed, and are left out of the score.

| Check | Category | Why it was not assessed |
| --- | --- | --- |
| MIXED_CONTENT: https page loads scripts, stylesheets or frames over plain http | Content extractability | no HTML page was fetched over https (mixed content applies to https pages only) |
| BLOCKED_RESOURCES: robots.txt blocks resources the page loads | Content extractability | no page was rendered (rendering off or failed) |
| TITLE_CHANGED_BY_JS: JavaScript changes the title | Content extractability | no page was rendered (rendering off or failed) |
| H1_CHANGED_BY_JS: JavaScript changes the main heading | Content extractability | no page was rendered (rendering off or failed) |
| CANONICAL_CHANGED_BY_JS: JavaScript changes or removes the canonical URL | Content extractability | no page was rendered (rendering off or failed) |
| ROBOTS_CHANGED_BY_JS: JavaScript changes or removes the robots meta tag | Content extractability | no page was rendered (rendering off or failed) |
| AX_UNNAMED_CONTROL: Rendered page has controls without an accessible name | Content extractability | no accessibility tree was checked (needs rendering) |
| AX_UNLABELLED_FIELD: Rendered page has form fields without a label | Content extractability | no accessibility tree was checked (needs rendering) |
| AX_CLICK_NON_INTERACTIVE: Rendered page has click handlers on non-interactive elements | Content extractability | no accessibility tree was checked (needs rendering) |
| LINKS_ONLY_AFTER_JS: Page has links that exist only after JavaScript runs | Internal discoverability | no page was rendered (rendering off or failed) |

## 3. Quick wins

### AI_SEARCH_BLOCKED_TRAINING_ALLOWED: robots.txt blocks a vendor's AI search crawler but allows its training crawler

- **What we found:** `robots.txt disallows Anthropic's AI search crawler Claude-SearchBot at the site root (/) but allows its model-training crawler ClaudeBot there; this may be unintended, so check that it is what you want`
- **Why it matters:** Vendors document separate user agents for model training and for AI search, and say each robots.txt setting is independent. This robots.txt disallows a vendor's AI search crawler at the site root (/) while allowing the same vendor's training crawler there; that combination is easy to produce by mixing up the tokens, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.
- **Fix:** Decide per purpose which crawlers may fetch the site, then give each user agent the group you intend (for example allow the AI search crawler and disallow the training crawler).
- **How to confirm:** Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended.
- **URLs affected:** 1, for example `{{BASE}}/`
- **Estimated score gain:** about +7.1 points

### TITLE_MISSING: Page has no title or an empty title

- **What we found:** `Page has no title or an empty title (4 URLs)`
- **Why it matters:** Google asks that every page has a title in the &lt;title&gt; element; it is a main source of the title link shown in search results.
- **Fix:** Add one &lt;title&gt; element in &lt;head&gt; with a concise, descriptive title for this page.
- **How to confirm:** Re-crawl: the page has a non-empty &lt;title&gt; in the raw HTML.
- **URLs affected:** 4, for example `{{BASE}}/js/app`
- **Estimated score gain:** about +0.2 points


## 4. Blockers

### SERVER_ERROR_5XX: Internal URL answers with a 5xx server error or 429

- **What we found:** `Internal URL answers with a 5xx server error or 429 (4 URLs)`
- **Why it matters:** Google ignores content from URLs that answer 5xx, slows its crawling of the site, and eventually drops indexed URLs that keep answering 5xx; it treats 429 as a server error too.
- **Fix:** Find out why the server fails for this URL (logs, timeouts, capacity) and make it answer 200 with the page, or a deliberate 404 or 410 if the page is gone.
- **How to confirm:** Re-crawl: the URL answers a status below 500 and not 429.
- **URLs affected:** 4, for example `{{BASE}}/ratelimit/always`
- **Estimated score gain:** about +0.1 points

### BROKEN_INTERNAL_LINK: Page links to an internal URL that answers with an error

- **What we found:** `Page links to an internal URL that answers with an error (2 URLs)`
- **Why it matters:** The linked URL answered this crawler with a 4xx or 5xx status or could not be fetched. Google does not use content from URLs that return 4xx or 5xx status codes, and visitors following the link reach an error.
- **Fix:** Point each link at a working URL (the moved page, or a related page), or restore the target; remove links to content that is gone.
- **How to confirm:** Re-crawl: no link on the page leads to an internal URL with status 400 or above or a fetch error.
- **URLs affected:** 2, for example `{{BASE}}/`
- **Estimated score gain:** about +0.1 points

### REDIRECT_TO_ERROR: Internal URL redirects to a URL that does not answer 2xx

- **What we found:** `Internal URL redirects to a URL that does not answer 2xx (4 URLs)`
- **Why it matters:** The redirect ends at a URL that answers with an error, cannot be fetched or stops redirecting nowhere (for example a redirect without a Location header or more than 10 hops); Google reports such failed redirections and indexes nothing for them.
- **Fix:** Point the redirect at a URL that answers 200, or answer 404 or 410 here if the content is gone.
- **How to confirm:** Re-crawl: the redirects from this URL end at a URL with a 2xx status.
- **URLs affected:** 4, for example `{{BASE}}/redirect/hop/1`
- **Estimated score gain:** about +0.1 points

### REDIRECT_LOOP: Internal URL is caught in a redirect loop

- **What we found:** `Internal URL is caught in a redirect loop (3 URLs)`
- **Why it matters:** The redirects lead back to a URL already visited, so no client reaches a page. RFC 9110 asks clients to detect and stop such loops, which means the URL never resolves.
- **Fix:** Break the loop: make one URL in the chain answer 200 with the content, and point the others at it.
- **How to confirm:** Re-crawl: following the redirects from this URL ends at a URL that answers 200.
- **URLs affected:** 3, for example `{{BASE}}/redirect/loop-a`
- **Estimated score gain:** about +0.1 points

### CLIENT_ERROR_4XX: Internal URL answers with a 4xx client error

- **What we found:** `Internal URL answers with a 4xx client error (3 URLs)`
- **Why it matters:** Google does not index URLs that return a 4xx status code, and drops indexed URLs that start returning one. 429 is reported with server errors, as Google treats it that way.
- **Fix:** Restore the page, redirect it to its replacement with a 301 or 308, or remove the internal links and sitemap entries that lead to it.
- **How to confirm:** Re-crawl: the URL answers 2xx (or redirects to a 2xx page), or nothing on the site links to it any more.
- **URLs affected:** 3, for example `{{BASE}}/does-not-exist`
- **Estimated score gain:** about +0.1 points


## 5. Findings by category

### Response codes and links

#### BROKEN_INTERNAL_LINK: Page links to an internal URL that answers with an error

- Severity: error
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: high
- URLs affected: 2

**What we found:** `Page links to an internal URL that answers with an error (2 URLs)`

**Why it matters:** The linked URL answered this crawler with a 4xx or 5xx status or could not be fetched. Google does not use content from URLs that return 4xx or 5xx status codes, and visitors following the link reach an error.

**Fix:** Point each link at a working URL (the moved page, or a related page), or restore the target; remove links to content that is gone.

**How to confirm:** Re-crawl: no link on the page leads to an internal URL with status 400 or above or a fetch error.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes) [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable)

**Example URLs:**

- `{{BASE}}/`
- `{{BASE}}/links/broken`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | raw | `link` | `{{BASE}}/ratelimit/always (429)` |
| `{{BASE}}/` | raw | `link` | `{{BASE}}/ratelimit/http-date (503)` |
| `{{BASE}}/` | raw | `link` | `{{BASE}}/status/410 (410)` |
| `{{BASE}}/` | raw | `link` | `{{BASE}}/status/503 (503)` |
| `{{BASE}}/links/broken` | raw | `link` | `{{BASE}}/status/404 (404)` |
| `{{BASE}}/links/broken` | raw | `link` | `{{BASE}}/status/500 (500)` |
| `{{BASE}}/links/broken` | raw | `link` | `{{BASE}}/does-not-exist (404)` |

**URLs by path pattern**: `{{BASE}}/` (1), `{{BASE}}/links/*` (1).

#### CLIENT_ERROR_4XX: Internal URL answers with a 4xx client error

- Severity: error
- Counts toward: AI Readiness score, Internal discoverability
- Effort: medium; impact: high
- URLs affected: 3

**What we found:** `Internal URL answers with a 4xx client error (3 URLs)`

**Why it matters:** Google does not index URLs that return a 4xx status code, and drops indexed URLs that start returning one. 429 is reported with server errors, as Google treats it that way.

**Fix:** Restore the page, redirect it to its replacement with a 301 or 308, or remove the internal links and sitemap entries that lead to it.

**How to confirm:** Re-crawl: the URL answers 2xx (or redirects to a 2xx page), or nothing on the site links to it any more.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/does-not-exist`
- `{{BASE}}/status/404`
- `{{BASE}}/status/410`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/does-not-exist` | response | `status` | `404` |
| `{{BASE}}/status/404` | response | `status` | `404` |
| `{{BASE}}/status/410` | response | `status` | `410` |

**URLs by path pattern**: `{{BASE}}/status/*` (2), `{{BASE}}/*` (1).

#### REDIRECT_LOOP: Internal URL is caught in a redirect loop

- Severity: error
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: high
- URLs affected: 3

**What we found:** `Internal URL is caught in a redirect loop (3 URLs)`

**Why it matters:** The redirects lead back to a URL already visited, so no client reaches a page. RFC 9110 asks clients to detect and stop such loops, which means the URL never resolves.

**Fix:** Break the loop: make one URL in the chain answer 200 with the content, and point the others at it.

**How to confirm:** Re-crawl: following the redirects from this URL ends at a URL that answers 200.

**Based on:** [RFC 9110 HTTP Semantics, section 15.4 Redirection 3xx](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.4) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/redirect/loop-a`
- `{{BASE}}/redirect/loop-b`
- `{{BASE}}/redirect/self`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/loop-a` | response | `redirect_path` | `{{BASE}}/redirect/loop-a -> {{BASE}}/redirect/loop-b -> {{BASE}}/redirect/loop-a` |
| `{{BASE}}/redirect/loop-b` | response | `redirect_path` | `{{BASE}}/redirect/loop-b -> {{BASE}}/redirect/loop-a -> {{BASE}}/redirect/loop-b` |
| `{{BASE}}/redirect/self` | response | `redirect_path` | `{{BASE}}/redirect/self -> {{BASE}}/redirect/self` |

**URLs by path pattern**: `{{BASE}}/redirect/*` (3).

#### REDIRECT_TO_ERROR: Internal URL redirects to a URL that does not answer 2xx

- Severity: error
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: high
- URLs affected: 4

**What we found:** `Internal URL redirects to a URL that does not answer 2xx (4 URLs)`

**Why it matters:** The redirect ends at a URL that answers with an error, cannot be fetched or stops redirecting nowhere (for example a redirect without a Location header or more than 10 hops); Google reports such failed redirections and indexes nothing for them.

**Fix:** Point the redirect at a URL that answers 200, or answer 404 or 410 here if the content is gone.

**How to confirm:** Re-crawl: the redirects from this URL end at a URL with a 2xx status.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/redirect/hop/1`
- `{{BASE}}/redirect/no-location`
- `{{BASE}}/redirect/to-404`
- `{{BASE}}/redirect/too-many`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/hop/1` | response | `redirect` | `the redirect fails: too many redirects` |
| `{{BASE}}/redirect/no-location` | response | `redirect` | `the redirect fails: redirect without a Location header` |
| `{{BASE}}/redirect/to-404` | response | `redirect` | `{{BASE}}/status/404 answers 404` |
| `{{BASE}}/redirect/too-many` | response | `redirect` | `the redirect fails: too many redirects` |

**URLs by path pattern**: `{{BASE}}/redirect/*` (4).

#### SERVER_ERROR_5XX: Internal URL answers with a 5xx server error or 429

- Severity: error
- Counts toward: AI Readiness score, AI crawler access
- Effort: high; impact: high
- URLs affected: 4

**What we found:** `Internal URL answers with a 5xx server error or 429 (4 URLs)`

**Why it matters:** Google ignores content from URLs that answer 5xx, slows its crawling of the site, and eventually drops indexed URLs that keep answering 5xx; it treats 429 as a server error too.

**Fix:** Find out why the server fails for this URL (logs, timeouts, capacity) and make it answer 200 with the page, or a deliberate 404 or 410 if the page is gone.

**How to confirm:** Re-crawl: the URL answers a status below 500 and not 429.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/ratelimit/always`
- `{{BASE}}/ratelimit/http-date`
- `{{BASE}}/status/500`
- `{{BASE}}/status/503`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/ratelimit/always` | response | `status` | `429` |
| `{{BASE}}/ratelimit/http-date` | response | `status` | `503` |
| `{{BASE}}/status/500` | response | `status` | `500` |
| `{{BASE}}/status/503` | response | `status` | `503` |

**URLs by path pattern**: `{{BASE}}/ratelimit/*` (2), `{{BASE}}/status/*` (2).

#### BROKEN_EXTERNAL_LINK: Page links to an external URL that answers with an error

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page links to 2 URL(s) that answer with an error, first: {{EXT}}/404 (404).`

**Why it matters:** The external URL answered this crawler with a 4xx or 5xx status or could not be fetched, so visitors following the link may reach an error page. Some sites refuse automated clients (401, 403 or 429), so check the URL in a browser before changing the link.

**Fix:** Update each link to the external page's current address or remove it.

**How to confirm:** Re-crawl with external link checks on: no link on the page leads to an external URL with status 400 or above or a fetch error.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes) [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable)

**Example URLs:**

- `{{BASE}}/links/broken`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/links/broken` | raw | `link` | `{{EXT}}/404 (404)` |
| `{{BASE}}/links/broken` | raw | `link` | `{{EXT}}/500 (500)` |

#### META_REFRESH_REDIRECT: Page redirects with a meta refresh

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The page redirects to /about with a meta refresh after 0 second(s).`

**Why it matters:** Google treats an instant meta refresh as a permanent redirect and a delayed one as temporary, but a server-side redirect (301 or 308) is the more reliable signal, and visitors and crawlers that do not read the HTML never see a meta refresh.

**Fix:** Replace the meta refresh with a server-side redirect to the target.

**How to confirm:** Re-crawl: the page has no &lt;meta http-equiv="refresh"&gt; with a URL.

**Based on:** [Google Search Central: Redirects and Google Search](https://developers.google.com/search/docs/crawling-indexing/301-redirects)

**Example URLs:**

- `{{BASE}}/redirect/meta-refresh`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/meta-refresh` | raw | `meta_refresh` | `0; url=/about` |

#### REDIRECT_CHAIN: Internal URL redirects through a chain of redirects

- Severity: warning
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 5
- Threshold (a configurable default): max\_hops = 1 hops

**What we found:** `Internal URL redirects through a chain of redirects (5 URLs)`

**Why it matters:** Each extra redirect adds latency for users, not every user agent follows long chains, and Googlebot follows at most 10 hops. Google advises redirecting to the final destination directly.

**Fix:** Change the first redirect to point straight at the final URL, and update internal links to use the final URL.

**How to confirm:** Re-crawl: the URL reaches its final URL in no more redirects than max\_hops.

**Based on:** [Google Search Central: Site moves with URL changes (avoid chaining redirects)](https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/redirect/chain-1`
- `{{BASE}}/redirect/chain-2`
- `{{BASE}}/redirect/hop/1`
- `{{BASE}}/redirect/hop/2`
- `{{BASE}}/redirect/too-many`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/chain-1` | response | `redirect_hops` | `3` |
| `{{BASE}}/redirect/chain-1` | response | `final_url` | `{{BASE}}/redirect/final` |
| `{{BASE}}/redirect/chain-2` | response | `redirect_hops` | `2` |
| `{{BASE}}/redirect/chain-2` | response | `final_url` | `{{BASE}}/redirect/final` |
| `{{BASE}}/redirect/hop/1` | response | `redirect_hops` | `11` |
| `{{BASE}}/redirect/hop/1` | response | `final_url` | `{{BASE}}/about` |
| `{{BASE}}/redirect/hop/2` | response | `redirect_hops` | `10` |
| `{{BASE}}/redirect/hop/2` | response | `final_url` | `{{BASE}}/about` |
| `{{BASE}}/redirect/too-many` | response | `redirect_hops` | `11` |
| `{{BASE}}/redirect/too-many` | response | `final_url` | `{{BASE}}/redirect/hop/11` |

**URLs by path pattern**: `{{BASE}}/redirect/*` (5).

#### SOFT_404: Page answers 2xx but reads as a "not found" error page

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1
- Threshold (a configurable default): max\_main\_words = 100 words

**What we found:** `The URL answered 200 and its title reads "Page not found", and its main content has 15 words (at most 100).`

**Why it matters:** Google states that when a URL answers with a 2xx status but its content suggests an error, such as an empty page or an error message, Search Console reports a soft 404. This rule is a heuristic of this tool, not Google's test: it needs a "not found" message (English phrases only) in the title or H1, and a main content of at most max\_main\_words words. When the main content was not measured, the URL is reported on the message alone and its evidence is labelled "one signal".

**Fix:** If the page is gone, make the URL answer 404 or 410, or redirect it to its replacement with a 301 or 308. If the page is real, change the title or heading that reads as an error and give the page its content.

**How to confirm:** Re-crawl: the URL answers 404 or 410 or redirects, or its title and H1 no longer read as a "not found" message, or its main content is longer than max\_main\_words.

**Based on:** [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/onpage/soft-404`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/soft-404` | raw | `title` | `"Page not found"` |
| `{{BASE}}/onpage/soft-404` | raw | `main_content_words` | `15` |

#### INTERNAL_LINK_TO_REDIRECT: Page links to an internal URL that redirects

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page links to 12 internal URL(s) that redirect, first: {{BASE}}/redirect/301 (redirects to {{BASE}}/about).`

**Why it matters:** Google's guide to site moves asks for internal links to be changed from the old URLs to the new ones, which saves visitors and crawlers a request and keeps link signals on one address.

**Fix:** Change each link to the URL the redirect leads to.

**How to confirm:** Re-crawl: no link on the page leads to an internal URL that redirects.

**Based on:** [Google Search Central: Site moves with URL changes (avoid chaining redirects)](https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes) [Google Search Central: Redirects and Google Search](https://developers.google.com/search/docs/crawling-indexing/301-redirects)

**Example URLs:**

- `{{BASE}}/redirects/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/301 (redirects to {{BASE}}/about)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/302 (redirects to {{BASE}}/about)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/303 (redirects to {{BASE}}/about)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/307 (redirects to {{BASE}}/about)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/308 (redirects to {{BASE}}/about)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/chain-1 (redirects to {{BASE}}/redirect/final)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/loop-a (redirects to {{BASE}}/redirect/loop-a)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/self (redirects to {{BASE}}/redirect/self)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/too-many (redirects to {{BASE}}/redirect/hop/11)` |
| `{{BASE}}/redirects/` | raw | `link` | `{{BASE}}/redirect/to-404 (redirects to {{BASE}}/status/404)` |

### Indexability

#### CANONICAL_TO_NON_200: Canonical URL does not answer 200

- Severity: warning
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 2

**What we found:** `Canonical URL does not answer 200 (2 URLs)`

**Why it matters:** The page names a canonical URL that redirects, answers with an error or cannot be fetched. Google does not index URLs that answer 4xx or 5xx, so the canonical signal points at a URL that cannot be the canonical page.

**Fix:** Point rel="canonical" at the final, working URL of the preferred page (status 200).

**How to confirm:** Re-crawl: the canonical URL answers 200.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/canonical/to-404`
- `{{BASE}}/canonical/to-redirect`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/to-404` | raw | `canonical` | `{{BASE}}/status/404 (answers 404)` |
| `{{BASE}}/canonical/to-redirect` | raw | `canonical` | `{{BASE}}/redirect/301 (answers 301)` |

**URLs by path pattern**: `{{BASE}}/canonical/*` (2).

#### CONFLICTING_CANONICALS: Page names more than one canonical URL

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 2

**What we found:** `Page names more than one canonical URL (2 URLs)`

**Why it matters:** The page's rel="canonical" links in the HTML head and HTTP Link headers name different URLs. Google asks not to specify different URLs as canonical for the same page using different techniques, so the page gives no clear preference.

**Fix:** Keep one canonical URL: remove the extra rel="canonical" links, or make the HTML and the HTTP header name the same URL.

**How to confirm:** Re-crawl: every canonical link of the page names the same URL.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/canonical/conflict-header`
- `{{BASE}}/canonical/multiple`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/conflict-header` | raw | `canonical` | `{{BASE}}/canonical/self` |
| `{{BASE}}/canonical/conflict-header` | header | `canonical` | `{{BASE}}/canonical/target` |
| `{{BASE}}/canonical/multiple` | raw | `canonical` | `{{BASE}}/canonical/target` |
| `{{BASE}}/canonical/multiple` | raw | `canonical` | `{{BASE}}/canonical/self` |

**URLs by path pattern**: `{{BASE}}/canonical/*` (2).

#### ROBOTS_TXT_SYNTAX: robots.txt has lines that may be ignored

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `robots.txt has 1 line(s) or part(s) that are ignored, first: line 3: Crawl delay 10 (no colon between field and value).`

**Why it matters:** Google ignores invalid lines in robots.txt, and RFC 9309 tells a crawler to use the rules it can parse. A line without a colon, a rule before any user-agent line or a path that does not start with / may be ignored by a crawler that follows RFC 9309, so the rule the author meant may not be applied.

**Fix:** Correct each listed line so it reads "field: value", put each rule under a user-agent line, and start each path with /.

**How to confirm:** Re-crawl: robots.txt has no line that the parser cannot use as written.

**Based on:** [Google Crawling Infrastructure: How Google interprets the robots.txt specification](https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec) [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | robots | `{{BASE}}/robots.txt` | `line 3: Crawl delay 10 (no colon between field and value)` |

#### BLOCKED_BY_ROBOTS: Internal URL is disallowed by robots.txt

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 6

**What we found:** `Internal URL is disallowed by robots.txt (6 URLs)`

**Why it matters:** robots.txt disallows crawling this URL for the user agent of the crawl, so crawlers that follow robots.txt for that agent do not fetch it. robots.txt controls crawling, not indexing: Google may still index a disallowed URL without its content.

**Fix:** If the URL should be crawled, remove or narrow the matching Disallow line; to keep a page out of Google, use noindex on a crawlable page instead.

**How to confirm:** Re-crawl: the URL is fetched, or the matching robots.txt line is still there because it is intended.

**Based on:** [Google Search Central: Introduction to robots.txt](https://developers.google.com/search/docs/crawling-indexing/robots/intro) [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html)

**Example URLs:**

- `{{BASE}}/blocked-for-us/page`
- `{{BASE}}/blog/drafts/secret`
- `{{BASE}}/files/report.pdf`
- `{{BASE}}/noindex/pdf.pdf`
- `{{BASE}}/private/secret`
- and 1 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/blocked-for-us/page` | robots | `robots_line` | `line 19: Disallow: /blocked-for-us/` |
| `{{BASE}}/blog/drafts/secret` | robots | `robots_line` | `line 17: Disallow: /blog/drafts/` |
| `{{BASE}}/files/report.pdf` | robots | `robots_line` | `line 16: Disallow: /*.pdf$` |
| `{{BASE}}/noindex/pdf.pdf` | robots | `robots_line` | `line 16: Disallow: /*.pdf$` |
| `{{BASE}}/private/secret` | robots | `robots_line` | `line 13: Disallow: /private/` |

**URLs by path pattern**: `{{BASE}}/blocked-for-us/*` (1), `{{BASE}}/blog/*` (1), `{{BASE}}/files/*` (1), `{{BASE}}/noindex/*` (1), `{{BASE}}/private/*` (1), `{{BASE}}/search?*` (1).

#### CANONICALISED: Page names another URL as canonical

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 9

**What we found:** `Page names another URL as canonical (9 URLs)`

**Why it matters:** A rel="canonical" link to another URL is a strong signal that the other URL should be the canonical one, so this URL is unlikely to be shown in search results. That is right for duplicates and a problem for pages meant to rank on their own.

**Fix:** If this page should appear in search on its own, make its canonical point to itself; otherwise keep it and link internally to the canonical URL.

**How to confirm:** Re-crawl: the page's canonical names the page itself, or still names the intended canonical URL.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization)

**Example URLs:**

- `{{BASE}}/canonical/chain-a`
- `{{BASE}}/canonical/chain-b`
- `{{BASE}}/canonical/external`
- `{{BASE}}/canonical/header`
- `{{BASE}}/canonical/relative`
- and 4 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/chain-a` | raw | `canonical` | `{{BASE}}/canonical/chain-b` |
| `{{BASE}}/canonical/chain-b` | raw | `canonical` | `{{BASE}}/canonical/target` |
| `{{BASE}}/canonical/external` | raw | `canonical` | `{{EXT}}/ok` |
| `{{BASE}}/canonical/header` | header | `canonical` | `{{BASE}}/canonical/target` |
| `{{BASE}}/canonical/relative` | raw | `canonical` | `{{BASE}}/canonical/target` |

**URLs by path pattern**: `{{BASE}}/canonical/*` (9).

#### NOFOLLOW: Page has a nofollow robots rule

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 3

**What we found:** `Page has a nofollow robots rule (3 URLs)`

**Why it matters:** A nofollow (or none) robots rule asks Google not to follow the links on the page, so pages that are linked only from it may not be discovered through it. It may well be intended.

**Fix:** If the links should be followed, remove nofollow or none from the robots meta tag or X-Robots-Tag header; if it is intended, no change is needed.

**How to confirm:** Re-crawl: no robots rule that applies to Googlebot says nofollow or none.

**Based on:** [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

**Example URLs:**

- `{{BASE}}/noindex/header-and-meta`
- `{{BASE}}/noindex/nofollow`
- `{{BASE}}/noindex/none`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/noindex/header-and-meta` | raw | `meta_robots` | `noindex` |
| `{{BASE}}/noindex/header-and-meta` | header | `x_robots_tag` | `nofollow` |
| `{{BASE}}/noindex/nofollow` | raw | `meta_robots` | `noindex, nofollow` |
| `{{BASE}}/noindex/none` | raw | `meta_robots` | `none` |

**URLs by path pattern**: `{{BASE}}/noindex/*` (3).

#### NOIMAGEINDEX: Page has a noimageindex rule

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `A robots rule that applies to Googlebot says noimageindex.`

**Why it matters:** A noimageindex rule asks Google not to index the images on the page. It may well be intended.

**Fix:** If the images should be findable, remove noimageindex from the robots meta tag or X-Robots-Tag header.

**How to confirm:** Re-crawl: no robots rule that applies to Googlebot says noimageindex.

**Based on:** [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

**Example URLs:**

- `{{BASE}}/directives/noimageindex`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/directives/noimageindex` | raw | `meta_robots` | `noimageindex` |

#### NOINDEX: Page has a noindex rule

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 9

**What we found:** `Page has a noindex rule (9 URLs)`

**Why it matters:** A noindex rule in a robots meta tag or X-Robots-Tag header that applies to all crawlers or to Googlebot keeps the page out of Google Search. That is right for pages that should not appear in search and a problem for pages that should.

**Fix:** If the page should appear in search, remove the noindex rule from the robots meta tag and the X-Robots-Tag header; otherwise no change is needed.

**How to confirm:** Re-crawl: the page is indexable, or the noindex rule is still present because it is intended.

**Based on:** [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing) [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

**Example URLs:**

- `{{BASE}}/js/noindex-removed`
- `{{BASE}}/noindex/canonical-conflict`
- `{{BASE}}/noindex/googlebot`
- `{{BASE}}/noindex/header`
- `{{BASE}}/noindex/header-and-meta`
- and 4 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/js/noindex-removed` | raw | `meta_robots` | `noindex` |
| `{{BASE}}/noindex/canonical-conflict` | raw | `meta_robots` | `noindex` |
| `{{BASE}}/noindex/googlebot` | raw | `meta_robots` | `googlebot: noindex` |
| `{{BASE}}/noindex/header` | header | `x_robots_tag` | `noindex` |
| `{{BASE}}/noindex/header-and-meta` | raw | `meta_robots` | `noindex` |
| `{{BASE}}/noindex/header-and-meta` | header | `x_robots_tag` | `nofollow` |

**URLs by path pattern**: `{{BASE}}/noindex/*` (8), `{{BASE}}/js/*` (1).

#### NOTRANSLATE: Page has a notranslate rule

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `A robots rule that applies to Googlebot says notranslate.`

**Why it matters:** A notranslate rule asks Google not to offer a translation of the page in search results. It may well be intended.

**Fix:** If translation should be offered, remove notranslate from the robots meta tag or X-Robots-Tag header.

**How to confirm:** Re-crawl: no robots rule that applies to Googlebot says notranslate.

**Based on:** [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

**Example URLs:**

- `{{BASE}}/directives/notranslate`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/directives/notranslate` | raw | `meta_robots` | `googlebot: notranslate` |

#### PAGE_EXPIRY: Page has an unavailable\_after rule

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `A robots rule that applies to Googlebot says unavailable_after:2030-01-01.`

**Why it matters:** An unavailable\_after rule asks Google to stop showing the page in search results after the given date. The crawler does not compare the date with the clock, so a date that has passed is reported the same way as a future one.

**Fix:** Check that the date is intended; remove unavailable\_after if the page should stay in search results.

**How to confirm:** Re-crawl: no robots rule that applies to Googlebot has unavailable\_after.

**Based on:** [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag)

**Example URLs:**

- `{{BASE}}/directives/expiry`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/directives/expiry` | raw | `meta_robots` | `unavailable_after: 2030-01-01` |

#### SNIPPET_RESTRICTED: Page restricts its snippet

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `A robots rule that applies to Googlebot says nosnippet.`

**Why it matters:** A nosnippet or max-snippet:0 rule tells Google not to show a text snippet for the page in search results. It may well be intended.

**Fix:** If a snippet is wanted, remove nosnippet or raise max-snippet in the robots meta tag or X-Robots-Tag header.

**How to confirm:** Re-crawl: no robots rule that applies to Googlebot says nosnippet or max-snippet:0.

**Based on:** [Google Search Central: Robots meta tag, data-nosnippet, and X-Robots-Tag specifications](https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag) [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

**Example URLs:**

- `{{BASE}}/directives/snippet`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/directives/snippet` | raw | `meta_robots` | `nosnippet` |

### On-page content

#### CONTENT_DUPLICATE: Several indexable pages have exactly the same content

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: medium
- URLs affected: 12

**What we found:** `Several indexable pages have exactly the same content (12 URLs)`

**Why it matters:** When the same content is reachable at several URLs, Google picks one as canonical and treats the others as duplicates; without a canonical preference the site does not choose which URL is shown.

**Fix:** Choose the preferred URL and point the duplicates at it with rel="canonical" or a redirect, or make each page's content distinct.

**How to confirm:** Re-crawl: no other indexable page has the same visible text.

**Based on:** [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/dup/page-1`
- `{{BASE}}/dup/page-1?sort=asc`
- `{{BASE}}/dup/page-2`
- and 7 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/about` | raw | `content_group` | `13` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `content_group` | `13` |
| `{{BASE}}/dup/page-1` | raw | `content_group` | `16` |
| `{{BASE}}/dup/page-1?sort=asc` | raw | `content_group` | `16` |
| `{{BASE}}/dup/page-2` | raw | `content_group` | `16` |

**URLs by path pattern**: `{{BASE}}/markdown/*` (3), `{{BASE}}/dup/*` (2), `{{BASE}}/js/*` (2), `{{BASE}}/large/*` (2), `{{BASE}}/about` (1), `{{BASE}}/about?*` (1), `{{BASE}}/dup/*?*` (1).

#### DESCRIPTION_MULTIPLE: Page has more than one meta description

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page has 2 meta descriptions; the first is "First description.".`

**Why it matters:** The HTML Standard allows no more than one meta element named description per document. Google may use the meta description for the snippet, and with several it is not clear which one is meant.

**Fix:** Keep one &lt;meta name="description"&gt; and remove the others, including any a plugin or theme adds.

**How to confirm:** Re-crawl: the page has exactly one meta description.

**Based on:** [WHATWG HTML Standard: Standard metadata names (description)](https://html.spec.whatwg.org/multipage/semantics.html#standard-metadata-names) [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

**Example URLs:**

- `{{BASE}}/onpage/two-descriptions`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/two-descriptions` | raw | `description_count` | `2` |

#### TITLE_DUPLICATE: Several indexable pages share the same title

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: medium
- URLs affected: 11

**What we found:** `Several indexable pages share the same title (11 URLs)`

**Why it matters:** Google asks for distinct text in the &lt;title&gt; element of each page and to avoid repeated or boilerplate titles, which make pages hard to tell apart in search results.

**Fix:** Give each page a title that describes its own content; if the pages are duplicates, consolidate them with a canonical URL or a redirect.

**How to confirm:** Re-crawl: no other indexable page has the same title.

**Based on:** [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

**Example URLs:**

- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/dup/page-1`
- `{{BASE}}/dup/page-1?sort=asc`
- `{{BASE}}/dup/page-2`
- and 6 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/about` | raw | `title` | `About Acme Widgets` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `title` | `About Acme Widgets` |
| `{{BASE}}/dup/page-1` | raw | `title` | `Duplicate page` |
| `{{BASE}}/dup/page-1?sort=asc` | raw | `title` | `Duplicate page` |
| `{{BASE}}/dup/page-2` | raw | `title` | `Duplicate page` |

**URLs by path pattern**: `{{BASE}}/dup/*` (3), `{{BASE}}/markdown/*` (3), `{{BASE}}/large/*` (2), `{{BASE}}/about` (1), `{{BASE}}/about?*` (1), `{{BASE}}/dup/*?*` (1).

#### TITLE_MISSING: Page has no title or an empty title

- Severity: warning
- Counts toward: AI Readiness score, Content extractability
- Effort: low; impact: high
- URLs affected: 4

**What we found:** `Page has no title or an empty title (4 URLs)`

**Why it matters:** Google asks that every page has a title in the &lt;title&gt; element; it is a main source of the title link shown in search results.

**Fix:** Add one &lt;title&gt; element in &lt;head&gt; with a concise, descriptive title for this page.

**How to confirm:** Re-crawl: the page has a non-empty &lt;title&gt; in the raw HTML.

**Based on:** [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

**Example URLs:**

- `{{BASE}}/js/app`
- `{{BASE}}/onpage/empty-title`
- `{{BASE}}/onpage/no-title`
- `{{BASE}}/onpage/whitespace-title`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/js/app` | raw | `title` | `""` |
| `{{BASE}}/onpage/empty-title` | raw | `title` | `""` |
| `{{BASE}}/onpage/no-title` | raw | `title` | `(none)` |
| `{{BASE}}/onpage/whitespace-title` | raw | `title` | `""` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (3), `{{BASE}}/js/*` (1).

#### TITLE_MULTIPLE: Page has more than one &lt;title&gt; element

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page has 2 <title> elements; the first is "First title".`

**Why it matters:** The HTML Standard allows no more than one title element per document. When a page has several, which one a search engine uses for the title link is not under the site's control.

**Fix:** Keep one &lt;title&gt; in the &lt;head&gt; and remove the others, including any a script or plugin adds.

**How to confirm:** Re-crawl: the page has exactly one &lt;title&gt; element.

**Based on:** [WHATWG HTML Standard: The title element](https://html.spec.whatwg.org/multipage/semantics.html#the-title-element) [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

**Example URLs:**

- `{{BASE}}/onpage/two-titles`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/two-titles` | raw | `title_count` | `2` |

#### DESCRIPTION_DUPLICATE: Several indexable pages share the same meta description

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: low
- URLs affected: 9

**What we found:** `Several indexable pages share the same meta description (9 URLs)`

**Why it matters:** Google notes that identical or similar descriptions on every page of a site are not helpful when individual pages appear in search results, and asks for descriptions that describe each page.

**Fix:** Write a description for each page from its own content, or generate one programmatically from page data.

**How to confirm:** Re-crawl: no other indexable page has the same meta description.

**Based on:** [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

**Example URLs:**

- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/dup/page-1`
- `{{BASE}}/dup/page-1?sort=asc`
- `{{BASE}}/dup/page-2`
- and 4 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/about` | raw | `meta_description` | `Who we are and what the fixture site is for.` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `meta_description` | `Who we are and what the fixture site is for.` |
| `{{BASE}}/dup/page-1` | raw | `meta_description` | `This description is shared by duplicate pages.` |
| `{{BASE}}/dup/page-1?sort=asc` | raw | `meta_description` | `This description is shared by duplicate pages.` |
| `{{BASE}}/dup/page-2` | raw | `meta_description` | `This description is shared by duplicate pages.` |

**URLs by path pattern**: `{{BASE}}/dup/*` (3), `{{BASE}}/markdown/*` (3), `{{BASE}}/about` (1), `{{BASE}}/about?*` (1), `{{BASE}}/dup/*?*` (1).

#### DESCRIPTION_MISSING: Page has no meta description

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 14

**What we found:** `Page has no meta description (14 URLs)`

**Why it matters:** Google may use the meta description for the snippet in search results when it describes the page better than on-page text; without one, Google builds the snippet from the page content.

**Fix:** Add a &lt;meta name="description"&gt; with a short, specific summary of this page.

**How to confirm:** Re-crawl: the page has a non-empty meta description.

**Based on:** [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

**Example URLs:**

- `{{BASE}}/charset/header-wins`
- `{{BASE}}/charset/http-equiv`
- `{{BASE}}/charset/shift-jis`
- `{{BASE}}/charset/utf8-bom`
- `{{BASE}}/charset/windows-1252`
- and 9 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/charset/header-wins` | raw | `meta_description` | `(none)` |
| `{{BASE}}/charset/http-equiv` | raw | `meta_description` | `(none)` |
| `{{BASE}}/charset/shift-jis` | raw | `meta_description` | `(none)` |
| `{{BASE}}/charset/utf8-bom` | raw | `meta_description` | `(none)` |
| `{{BASE}}/charset/windows-1252` | raw | `meta_description` | `(none)` |

**URLs by path pattern**: `{{BASE}}/charset/*` (5), `{{BASE}}/malformed/*` (3), `{{BASE}}/js/*` (2), `{{BASE}}/large/*` (2), `{{BASE}}/onpage/*` (2).

#### DESCRIPTION_TOO_LONG: Meta description is longer than the configured maximum

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1
- Threshold (a configurable default): max\_chars = 160 characters

**What we found:** `The meta description has 287 characters (maximum 160).`

**Why it matters:** Snippets are truncated in search results as needed, so the end of a long description may not be shown.

**Fix:** Put the most useful part of the description first and cut what is not needed.

**How to confirm:** Re-crawl: the meta description has no more characters than max\_chars.

**Based on:** [Google Search Central: Control your snippets in search results](https://developers.google.com/search/docs/appearance/snippet)

**Example URLs:**

- `{{BASE}}/onpage/long-description`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/long-description` | raw | `meta_description` | `This meta description runs on for far too long. This meta description runs on for far too long. This meta description runs on for far too long. This meta description runs on for far too long. This meta description runs on for far too long. This meta description runs on for far too long.` |

#### H1_MISSING: Page has no H1 heading

- Severity: notice
- Counts toward: AI Readiness score, Content extractability
- Effort: low; impact: medium
- URLs affected: 6

**What we found:** `Page has no H1 heading (6 URLs)`

**Why it matters:** The W3C accessibility tutorial uses a rank 1 heading (&lt;h1&gt;) as the page's main heading, which helps screen reader users find the main content. Google's SEO Starter Guide recommends headings to help users navigate, and says the number and order of headings do not matter to Google Search.

**Fix:** Mark up the page's main heading as &lt;h1&gt; with text that describes the page.

**How to confirm:** Re-crawl: the page has an &lt;h1&gt; with text in the raw HTML.

**Based on:** [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/) [Google Search Central: SEO Starter Guide](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)

**Example URLs:**

- `{{BASE}}/js/app`
- `{{BASE}}/js/framework-root`
- `{{BASE}}/onpage/empty-h1`
- `{{BASE}}/onpage/no-h1`
- `{{BASE}}/redirect/js`
- and 1 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/js/app` | raw | `h1` | `(none)` |
| `{{BASE}}/js/framework-root` | raw | `h1` | `(none)` |
| `{{BASE}}/onpage/empty-h1` | raw | `h1` | `""` |
| `{{BASE}}/onpage/no-h1` | raw | `h1` | `(none)` |
| `{{BASE}}/redirect/js` | raw | `h1` | `(none)` |

**URLs by path pattern**: `{{BASE}}/js/*` (2), `{{BASE}}/onpage/*` (2), `{{BASE}}/redirect/*` (2).

#### H1_MULTIPLE: Page has more than one H1 heading

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page has 3 <h1> elements.`

**Why it matters:** Several rank 1 headings make the main heading of the page unclear to screen reader users, who navigate by heading rank (W3C accessibility tutorial). Google's SEO Starter Guide says the number and order of headings do not matter to Google Search, so this is a structure check, not a ranking one.

**Fix:** Keep one &lt;h1&gt; for the page's main heading and make the others lower-rank headings that nest under it.

**How to confirm:** Re-crawl: the page has exactly one &lt;h1&gt;.

**Based on:** [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/) [Google Search Central: SEO Starter Guide](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)

**Example URLs:**

- `{{BASE}}/onpage/multiple-h1`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/multiple-h1` | raw | `h1` | `First` |
| `{{BASE}}/onpage/multiple-h1` | raw | `h1` | `Second` |
| `{{BASE}}/onpage/multiple-h1` | raw | `h1` | `Third` |

#### HEADING_LEVEL_SKIPPED: Heading level skips a rank

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `1 heading(s) skip a level; the first is h4 "Skipped level" follows h2 "Second section".`

**Why it matters:** The W3C tutorial on headings says that skipping heading ranks, such as an &lt;h4&gt; straight after an &lt;h2&gt;, can be confusing and should be avoided where possible. Headings are how readers and tools skim the structure of a page.

**Fix:** Use the next heading level down for each subsection, and style headings with CSS rather than by choosing a different level.

**How to confirm:** Re-crawl: no heading is more than one level deeper than the heading before it.

**Based on:** [W3C WAI Tutorials: Headings](https://www.w3.org/WAI/tutorials/page-structure/headings/)

**Example URLs:**

- `{{BASE}}/onpage/headings`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/headings` | raw | `heading` | `h4 "Skipped level" follows h2 "Second section"` |

#### HTML_LANG_MISSING: Page does not declare its language

- Severity: notice
- Counts toward: AI Readiness score, Content extractability
- Effort: low; impact: medium
- URLs affected: 11

**What we found:** `Page does not declare its language (11 URLs)`

**Why it matters:** The html element has no lang attribute (or an empty one) in the raw HTML or, when the page was rendered, in the rendered DOM, so the page's language cannot be programmatically determined. WCAG 2.2 success criterion 3.1.1 asks for it; screen readers, translation tools and software that processes the text use it to read the content correctly.

**Fix:** Add the page's main language to the html element, for example &lt;html lang="en"&gt;.

**How to confirm:** Re-crawl: the page's html element has a non-empty lang attribute.

**Based on:** [W3C WCAG 2.2: Understanding Success Criterion 3.1.1 Language of Page](https://www.w3.org/WAI/WCAG22/Understanding/language-of-page.html)

**Example URLs:**

- `{{BASE}}/charset/header-wins`
- `{{BASE}}/charset/http-equiv`
- `{{BASE}}/charset/utf8-bom`
- `{{BASE}}/charset/windows-1252`
- `{{BASE}}/large/chunked`
- and 6 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/charset/header-wins` | raw | `html lang` | `absent` |
| `{{BASE}}/charset/http-equiv` | raw | `html lang` | `absent` |
| `{{BASE}}/charset/utf8-bom` | raw | `html lang` | `absent` |
| `{{BASE}}/charset/windows-1252` | raw | `html lang` | `absent` |
| `{{BASE}}/large/chunked` | raw | `html lang` | `absent` |

**URLs by path pattern**: `{{BASE}}/malformed/*` (5), `{{BASE}}/charset/*` (4), `{{BASE}}/large/*` (2).

#### LOW_WORD_COUNT: Page has fewer words than the configured minimum

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: high; impact: medium
- URLs affected: 97
- Threshold (a configurable default): min\_words = 200 words

**What we found:** `Page has fewer words than the configured minimum (97 URLs)`

**Why it matters:** Google states it has no preferred word count; its guidance asks whether content provides substantial, complete information. A page with very little text may not, so it is listed for review.

**Fix:** Check whether the page fully serves its purpose; add the information a visitor needs, merge it with a related page, or keep it if it is complete as it is.

**How to confirm:** Re-crawl: the page has at least min\_words words of visible text, or a person has confirmed it is complete.

**Based on:** [Google Search Central: Creating helpful, reliable, people-first content](https://developers.google.com/search/docs/fundamentals/creating-helpful-content)

**Example URLs:**

- `{{BASE}}/a11y/controls`
- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/ai/content-usage`
- `{{BASE}}/ai/content-usage-invalid`
- and 92 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/a11y/controls` | raw | `word_count` | `136` |
| `{{BASE}}/about` | raw | `word_count` | `196` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `word_count` | `196` |
| `{{BASE}}/ai/content-usage` | raw | `word_count` | `161` |
| `{{BASE}}/ai/content-usage-invalid` | raw | `word_count` | `161` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (16), `{{BASE}}/js/*` (9), `{{BASE}}/gen/*` (7), `{{BASE}}/intl/*` (7), `{{BASE}}/blog/*` (6), `{{BASE}}/charset/*` (6), `{{BASE}}/malformed/*` (6), `{{BASE}}/structured/*` (6), `{{BASE}}/canonical/*` (5), `{{BASE}}/directives/*` (4), 20 more patterns.

#### NEAR_DUPLICATE: Several pages have nearly the same content

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: medium
- URLs affected: 4

**What we found:** `Several pages have nearly the same content (4 URLs)`

**Why it matters:** When pages carry almost the same content, Google groups them as duplicates and picks one as canonical. Nearly identical pages are found by comparing a SimHash of the visible text of each page, which is a similarity estimate, not proof; the distance is set by analysis.near\_duplicate\_distance.

**Fix:** Check whether the pages are meant to differ. If not, point them at one preferred URL with rel="canonical" or a redirect; if they are, make their content distinct.

**How to confirm:** Re-crawl: the page is in no near-duplicate group.

**Based on:** [Google Search Central: What is URL canonicalization](https://developers.google.com/search/docs/crawling-indexing/canonicalization) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/dup/near`
- `{{BASE}}/dup/page-1`
- `{{BASE}}/dup/page-1?sort=asc`
- `{{BASE}}/dup/page-2`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/dup/near` | raw | `near_content_group` | `18` |
| `{{BASE}}/dup/page-1` | raw | `near_content_group` | `18` |
| `{{BASE}}/dup/page-1?sort=asc` | raw | `near_content_group` | `18` |
| `{{BASE}}/dup/page-2` | raw | `near_content_group` | `18` |

**URLs by path pattern**: `{{BASE}}/dup/*` (3), `{{BASE}}/dup/*?*` (1).

#### TITLE_TOO_LONG: Title is longer than the configured maximum

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1
- Threshold (a configurable default): max\_chars = 60 characters

**What we found:** `The title has 95 characters (maximum 60).`

**Why it matters:** Google advises against unnecessarily long or verbose titles; long titles are truncated in search results, so the end of the title may not be seen.

**Fix:** Shorten the title to the words that describe the page, putting the most distinctive part first.

**How to confirm:** Re-crawl: the title has no more characters than max\_chars.

**Based on:** [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

**Example URLs:**

- `{{BASE}}/onpage/long-title`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/onpage/long-title` | raw | `title` | `An extremely long page title that keeps going well past any reasonable display width in results` |

#### TITLE_TOO_SHORT: Title is shorter than the configured minimum

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 14
- Threshold (a configurable default): min\_chars = 10 characters

**What we found:** `Title is shorter than the configured minimum (14 URLs)`

**Why it matters:** Google asks for descriptive titles and gives vague descriptors such as "Home" as an example to avoid; a very short title rarely describes the page.

**Fix:** Write a title that says what this page is about, so it can be told apart from other pages in search results.

**How to confirm:** Re-crawl: the title has at least min\_chars characters.

**Based on:** [Google Search Central: Influencing title links in Google Search](https://developers.google.com/search/docs/appearance/title-link)

**Example URLs:**

- `{{BASE}}/blog/`
- `{{BASE}}/caf%C3%A9`
- `{{BASE}}/charset/shift-jis`
- `{{BASE}}/malformed/nul-bytes`
- `{{BASE}}/markdown/html-only`
- and 9 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/blog/` | raw | `title` | `Blog` |
| `{{BASE}}/caf%C3%A9` | raw | `title` | `Café page` |
| `{{BASE}}/charset/shift-jis` | raw | `title` | `日本語` |
| `{{BASE}}/malformed/nul-bytes` | raw | `title` | `NUL�bytes` |
| `{{BASE}}/markdown/html-only` | raw | `title` | `HTML only` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (3), `{{BASE}}/products/*` (2), `{{BASE}}/*` (1), `{{BASE}}/blog/` (1), `{{BASE}}/charset/*` (1), `{{BASE}}/malformed/*` (1), `{{BASE}}/markdown/*` (1), `{{BASE}}/products/` (1), `{{BASE}}/redirects/` (1), `{{BASE}}/search?*` (1), 1 more patterns.

### Canonicals and international

#### CANONICAL_OUTSIDE_HEAD: Canonical link is in the &lt;body&gt;

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The page has 1 rel=canonical link(s) in the <body>, which search engines ignore; the first is {{BASE}}/canonical/target.`

**Why it matters:** Google accepts a rel="canonical" link element only inside the &lt;head&gt;. A canonical link in the &lt;body&gt;, often a sign of markup injected by a script or a broken &lt;head&gt;, is ignored.

**Fix:** Move the canonical link into the &lt;head&gt;, and check for unclosed or misplaced elements that end the &lt;head&gt; early.

**How to confirm:** Re-crawl: the page has no rel=canonical link in the &lt;body&gt;.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/canonical/in-body`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/in-body` | raw | `body_canonical` | `{{BASE}}/canonical/target` |

#### CANONICAL_TO_NONINDEXABLE: Canonical URL is noindex or blocked by robots.txt

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The canonical URL {{BASE}}/noindex/meta has a noindex rule.`

**Why it matters:** Google advises against using noindex to stop a page from being chosen as canonical, because noindex removes the page from Search completely, and a page blocked by robots.txt cannot be read to see its content or its noindex rule. A canonical URL that is either of these gives search engines nothing to consolidate to.

**Fix:** Point the canonical at an indexable page, or remove the noindex rule or the robots.txt block from the canonical page.

**How to confirm:** Re-crawl: each canonical URL is an indexable page that robots.txt allows.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls) [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing)

**Example URLs:**

- `{{BASE}}/canonical/to-noindex`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/to-noindex` | raw | `canonical` | `{{BASE}}/noindex/meta (has a noindex rule)` |

#### HREFLANG_INVALID_LANG: hreflang value is not a language code Google supports

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `3 hreflang value(s) are not language codes Google supports, first: english {{BASE}}/intl/en/.`

**Why it matters:** Google supports a language code in ISO 639-1 format, optionally with an ISO 15924 script (zh-Hant) and an officially assigned ISO 3166-1 Alpha 2 region (en-GB), or x-default. Other codes, such as es-419 or a country code alone, are not supported, and reserved region codes such as UK, EU or UN have no effect.

**Fix:** Correct the value, for example en, en-GB, zh-Hant or x-default.

**How to confirm:** Re-crawl: every hreflang value of the page is a language code Google supports, or x-default.

**Based on:** [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions) [RFC 5646 Tags for Identifying Languages (BCP 47)](https://www.rfc-editor.org/rfc/rfc5646.html)

**Example URLs:**

- `{{BASE}}/intl/invalid`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `english {{BASE}}/intl/en/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `en-UK {{BASE}}/intl/en/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `xx {{BASE}}/intl/fr/` |

#### HREFLANG_NO_RETURN: hreflang annotation has no return link

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: medium
- URLs affected: 3

**What we found:** `hreflang annotation has no return link (3 URLs)`

**Why it matters:** Google ignores hreflang annotations that are not confirmed by the other page: if page A names page B as an alternate, B must name A in return.

**Fix:** Add the missing return annotation on the alternate page, so each language version lists all the others.

**How to confirm:** Re-crawl: every alternate named by the page names the page in return.

**Based on:** [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

**Example URLs:**

- `{{BASE}}/intl/de/`
- `{{BASE}}/intl/header`
- `{{BASE}}/intl/invalid`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/intl/de/` | raw | `hreflang` | `en {{BASE}}/intl/en/` |
| `{{BASE}}/intl/header` | header | `hreflang` | `en {{BASE}}/intl/en/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `english {{BASE}}/intl/en/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `en-UK {{BASE}}/intl/en/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `xx {{BASE}}/intl/fr/` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `es {{BASE}}/status/404` |

**URLs by path pattern**: `{{BASE}}/intl/*` (3).

#### CANONICAL_CHAIN: Canonical URL names yet another canonical URL

- Severity: notice
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The canonical URL names another canonical URL: {{BASE}}/canonical/chain-a -> {{BASE}}/canonical/chain-b -> {{BASE}}/canonical/target.`

**Why it matters:** The page names a canonical URL whose own canonical names a different URL (or leads back in a loop), so the page does not point at the preferred URL directly. Google treats rel="canonical" as a strong signal that the named URL should become canonical; Google's documentation does not address chains, and this tool reports them because the named URL itself points elsewhere.

**Fix:** Point every page's canonical directly at the final preferred URL, which should name itself as canonical.

**How to confirm:** Re-crawl: the canonical URL of the page names itself as canonical.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/canonical/chain-a`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/chain-a` | raw | `canonical_path` | `{{BASE}}/canonical/chain-a -> {{BASE}}/canonical/chain-b -> {{BASE}}/canonical/target` |

#### CANONICAL_MISSING: Indexable page has no canonical URL

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 115

**What we found:** `Indexable page has no canonical URL (115 URLs)`

**Why it matters:** Google recommends a rel="canonical" link on the canonical page itself (a self-referential canonical), so that the page keeps its preferred URL when it is also reachable with other parameters or paths.

**Fix:** Add &lt;link rel="canonical" href="..."&gt; with the page's preferred absolute URL to the &lt;head&gt;.

**How to confirm:** Re-crawl: the page names a canonical URL in its &lt;head&gt; or in a Link header.

**Based on:** [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/`
- `{{BASE}}/a11y/controls`
- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/ai/content-usage`
- and 110 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | raw | `canonical` | `(none)` |
| `{{BASE}}/a11y/controls` | raw | `canonical` | `(none)` |
| `{{BASE}}/about` | raw | `canonical` | `(none)` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `canonical` | `(none)` |
| `{{BASE}}/ai/content-usage` | raw | `canonical` | `(none)` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (16), `{{BASE}}/js/*` (8), `{{BASE}}/structured/*` (8), `{{BASE}}/gen/*` (7), `{{BASE}}/intl/*` (7), `{{BASE}}/blog/*` (6), `{{BASE}}/charset/*` (6), `{{BASE}}/dup/*` (6), `{{BASE}}/malformed/*` (6), `{{BASE}}/directives/*` (4), 31 more patterns.

#### HREFLANG_MISSING_SELF: hreflang annotations do not include the page itself

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The page's hreflang annotations (raw) do not include the page itself.`

**Why it matters:** Google's guidelines say each language version must list itself as well as all other language versions.

**Fix:** Add an hreflang annotation for the page's own URL and language, using the same method (HTML, HTTP header or sitemap) as the others.

**How to confirm:** Re-crawl: the page's hreflang annotations include its own URL.

**Based on:** [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

**Example URLs:**

- `{{BASE}}/intl/invalid`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `english {{BASE}}/intl/en/` |

#### HREFLANG_NO_XDEFAULT: hreflang annotations have no x-default

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 5

**What we found:** `hreflang annotations have no x-default (5 URLs)`

**Why it matters:** Google suggests a fallback page for users whose language or region matches none of the alternates, marked with the reserved x-default value, especially on language selectors and pages that redirect by location. Only pages with at least two alternates are checked.

**Fix:** Add an hreflang="x-default" annotation that names the fallback page, on every page of the set.

**How to confirm:** Re-crawl: the page's hreflang annotations include x-default.

**Based on:** [Google Search Central: Tell Google about localized versions of your page](https://developers.google.com/search/docs/specialty/international/localized-versions)

**Example URLs:**

- `{{BASE}}/intl/de/`
- `{{BASE}}/intl/header`
- `{{BASE}}/intl/invalid`
- `{{BASE}}/intl/sitemap-a`
- `{{BASE}}/intl/sitemap-b`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/intl/de/` | raw | `hreflang` | `de {{BASE}}/intl/de/` |
| `{{BASE}}/intl/header` | raw | `hreflang` | `es {{BASE}}/intl/header` |
| `{{BASE}}/intl/invalid` | raw | `hreflang` | `english {{BASE}}/intl/en/` |
| `{{BASE}}/intl/sitemap-a` | sitemap | `hreflang` | `en {{BASE}}/intl/sitemap-a` |
| `{{BASE}}/intl/sitemap-b` | sitemap | `hreflang` | `nl {{BASE}}/intl/sitemap-b` |

**URLs by path pattern**: `{{BASE}}/intl/*` (5).

### Images

#### IMAGE_MISSING_ALT: Image has no alt attribute

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: medium; impact: medium
- URLs affected: 1

**What we found:** `2 image(s) on the page have no alt attribute.`

**Why it matters:** The HTML standard requires an alt attribute on images, with narrow exceptions such as an image captioned by its figure (empty for purely decorative ones). Google uses alt text to understand the image's subject, and it serves people using screen readers.

**Fix:** Add an alt attribute to each image: a short description of what the image shows, or alt="" if it is purely decorative.

**How to confirm:** Re-crawl: every &lt;img&gt; on the page has an alt attribute.

**Based on:** [WHATWG HTML Standard: Requirements for providing text to act as an alternative for images](https://html.spec.whatwg.org/multipage/images.html#alt) [Google Search Central: Google image SEO best practices](https://developers.google.com/search/docs/appearance/google-images)

**Example URLs:**

- `{{BASE}}/images/gallery`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/images/gallery` | raw | `img_src` | `{{BASE}}/static/img/photo.png` |
| `{{BASE}}/images/gallery` | raw | `img_src` | `{{BASE}}/static/img/logo.png` |

### Sitemaps

#### ORPHAN_PAGE: Page is not linked from any crawled page

- Severity: warning
- Counts toward: AI Readiness score, Internal discoverability
- Effort: medium; impact: high
- URLs affected: 3

**What we found:** `Page is not linked from any crawled page (3 URLs)`

**Why it matters:** Google finds pages mainly through links and asks that every page you care about has a link from at least one other page on the site. This page was found only another way (a sitemap, a canonical or hreflang reference).

**Fix:** Link to the page from a relevant page or from the site navigation, or remove it if it is no longer needed.

**How to confirm:** Re-crawl: at least one crawled page links to this page.

**Based on:** [Google Search Central: Link best practices for Google](https://developers.google.com/search/docs/crawling-indexing/links-crawlable) [Google Search Central: Learn about sitemaps](https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview)

**Example URLs:**

- `{{BASE}}/canonical/chain-b`
- `{{BASE}}/canonical/target`
- `{{BASE}}/markdown/negotiated.md`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/chain-b` | raw | `inlinks` | `0` |
| `{{BASE}}/canonical/target` | raw | `inlinks` | `0` |
| `{{BASE}}/markdown/negotiated.md` | raw | `inlinks` | `0` |

**URLs by path pattern**: `{{BASE}}/canonical/*` (2), `{{BASE}}/markdown/*` (1).

#### SITEMAP_EMPTY: Sitemap lists no URLs

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The sitemap {{BASE}}/sitemaps/empty.xml lists no URLs.`

**Why it matters:** The sitemaps.org protocol requires a url entry with a loc in a urlset. A sitemap with none tells search engines nothing.

**Fix:** Fill the sitemap with the URLs you want indexed, or remove it and its robots.txt line.

**How to confirm:** Re-crawl: the sitemap lists at least one URL.

**Based on:** [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | sitemap | `{{BASE}}/sitemaps/empty.xml` | `0 url entries` |

#### SITEMAP_INVALID: Sitemap cannot be read

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The sitemap {{BASE}}/sitemaps/malformed.xml could not be read: sitemap: XML syntax error on line 3: unexpected EOF.`

**Why it matters:** The sitemap answered 200 but is not a sitemap or sitemap index in the sitemaps.org format (for example it is not well-formed XML), so search engines cannot read the URLs it lists.

**Fix:** Regenerate the sitemap in the sitemaps.org XML format, UTF-8 encoded, and check it opens as XML.

**How to confirm:** Re-crawl: the sitemap parses as a urlset or sitemapindex.

**Based on:** [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | sitemap | `{{BASE}}/sitemaps/malformed.xml` | `sitemap: XML syntax error on line 3: unexpected EOF` |

#### SITEMAP_NON_200: Sitemap lists a URL that does not answer 200

- Severity: warning
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 2

**What we found:** `Sitemap lists a URL that does not answer 200 (2 URLs)`

**Why it matters:** Google asks to include in a sitemap the URLs you want to see in search results; a listed URL that redirects, answers with an error or cannot be fetched is not one of them.

**Fix:** Remove the URL from the sitemap, or list its final working URL instead.

**How to confirm:** Re-crawl: every URL the sitemaps list answers 200.

**Based on:** [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/redirect/301`
- `{{BASE}}/status/404`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/301` | sitemap | `status` | `301` |
| `{{BASE}}/status/404` | sitemap | `status` | `404` |

**URLs by path pattern**: `{{BASE}}/redirect/*` (1), `{{BASE}}/status/*` (1).

#### SITEMAP_NON_INDEXABLE: Sitemap lists a URL that is noindex or canonicalised

- Severity: warning
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 2

**What we found:** `Sitemap lists a URL that is noindex or canonicalised (2 URLs)`

**Why it matters:** A sitemap should list the canonical URLs you want shown in search results. A listed URL with a noindex rule, or one that names another URL as canonical, sends a conflicting signal.

**Fix:** List only canonical, indexable URLs: remove this URL from the sitemap or list its canonical URL instead.

**How to confirm:** Re-crawl: every URL the sitemaps list is indexable.

**Based on:** [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/canonical/to-target`
- `{{BASE}}/noindex/meta`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/canonical/to-target` | sitemap | `indexability` | `canonicalised` |
| `{{BASE}}/noindex/meta` | sitemap | `indexability` | `noindex` |

**URLs by path pattern**: `{{BASE}}/canonical/*` (1), `{{BASE}}/noindex/*` (1).

#### SITEMAP_TOO_MANY_URLS: Sitemap has more than 50,000 URLs

- Severity: warning
- Counts toward: technical finding (not in the score)
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The sitemap {{BASE}}/sitemaps/huge.xml.gz lists more than 50000 URLs; only the first 50000 were read.`

**Why it matters:** A sitemap file may list at most 50,000 URLs; Google asks for no more than that or 50 MB uncompressed. Only the first 50,000 entries were read here, and search engines may ignore the rest.

**Fix:** Split the sitemap into several files and list them in a sitemap index.

**How to confirm:** Re-crawl: each sitemap file lists at most 50,000 URLs.

**Based on:** [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | sitemap | `{{BASE}}/sitemaps/huge.xml.gz` | `more than 50000 url entries` |

#### NOT_IN_SITEMAP: Indexable page is missing from the sitemaps

- Severity: notice
- Counts toward: AI Readiness score, Internal discoverability
- Effort: low; impact: medium
- URLs affected: 105

**What we found:** `Indexable page is missing from the sitemaps (105 URLs)`

**Why it matters:** The site has sitemaps, but this indexable page is not in any of them. A sitemap tells search engines which pages you think are important and helps them discover URLs; it does not guarantee crawling or indexing.

**Fix:** Add the page's canonical URL to a sitemap, or make it non-indexable if it should not be in search.

**How to confirm:** Re-crawl: the page is listed in a sitemap.

**Based on:** [Google Search Central: Learn about sitemaps](https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

**Example URLs:**

- `{{BASE}}/a11y/controls`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/ai/content-usage`
- `{{BASE}}/ai/content-usage-invalid`
- `{{BASE}}/blog/?page=2`
- and 100 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/a11y/controls` | sitemap | `in_sitemap` | `false` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | sitemap | `in_sitemap` | `false` |
| `{{BASE}}/ai/content-usage` | sitemap | `in_sitemap` | `false` |
| `{{BASE}}/ai/content-usage-invalid` | sitemap | `in_sitemap` | `false` |
| `{{BASE}}/blog/?page=2` | sitemap | `in_sitemap` | `false` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (16), `{{BASE}}/js/*` (9), `{{BASE}}/structured/*` (8), `{{BASE}}/malformed/*` (7), `{{BASE}}/charset/*` (6), `{{BASE}}/dup/*` (6), `{{BASE}}/canonical/*` (5), `{{BASE}}/intl/*` (5), `{{BASE}}/markdown/*` (5), `{{BASE}}/directives/*` (4), 26 more patterns.

#### SITEMAP_LASTMOD_INVALID: Sitemap has an invalid lastmod date

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The sitemap {{BASE}}/sitemaps/blog.xml has 1 entries with a lastmod that is not a W3C Datetime, first: "not-a-date" on {{BASE}}/blog/post-3.`

**Why it matters:** The sitemaps.org protocol says lastmod should be in W3C Datetime format (YYYY-MM-DD, optionally with a time and time zone). A value in another format may be ignored. A missing lastmod is not a finding, because the tag is optional.

**Fix:** Write each lastmod as a W3C Datetime, for example 2026-12-18 or 2026-12-18T09:30:00+00:00.

**How to confirm:** Re-crawl: every lastmod in the sitemap is a valid W3C Datetime.

**Based on:** [sitemaps.org: Sitemaps XML format](https://www.sitemaps.org/protocol.html) [Google Search Central: Build and submit a sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | sitemap | `{{BASE}}/sitemaps/blog.xml` | `{{BASE}}/blog/post-3 lastmod "not-a-date"` |

### Structured data

#### STRUCTURED_DATA_PARSE_ERROR: Structured data block cannot be parsed

- Severity: warning
- Counts toward: AI Readiness score, Structured data
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `1 structured data block(s) fail to parse, first: json-ld: invalid character '}' looking for beginning of object key string.`

**Why it matters:** A JSON-LD, microdata or RDFa block is malformed (for JSON-LD, the script is not valid JSON). Google uses structured data only when the markup is valid.

**Fix:** Fix the syntax of the block and check it with a structured data validator.

**How to confirm:** Re-crawl: every structured data block on the page parses.

**Based on:** [Google Search Central: Introduction to structured data markup in Google Search](https://developers.google.com/search/docs/appearance/structured-data/intro-structured-data) [W3C JSON-LD 1.1](https://www.w3.org/TR/json-ld11/)

**Example URLs:**

- `{{BASE}}/structured/invalid-json`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/structured/invalid-json` | raw | `structured_data` | `json-ld: invalid character '}' looking for beginning of object key string` |

#### STRUCTURED_DATA_MISSING: Indexable page has no structured data

- Severity: notice
- Counts toward: AI Readiness score, Structured data
- Effort: medium; impact: medium
- URLs affected: 114

**What we found:** `Indexable page has no structured data (114 URLs)`

**Why it matters:** Neither the raw HTML nor the rendered DOM has a JSON-LD, microdata or RDFa block. Google uses structured data it finds to understand the content of a page and to make it eligible for rich results; structured data is optional and its absence is not an error, but a page without it gives search engines and other machines no explicit description of what it is about.

**Fix:** Where a structured data type fits the page (for example Article, Product, Organization or BreadcrumbList), add it as JSON-LD that describes content visible on the page.

**How to confirm:** Re-crawl: the page has at least one structured data block that parses.

**Based on:** [Google Search Central: Introduction to structured data markup in Google Search](https://developers.google.com/search/docs/appearance/structured-data/intro-structured-data)

**Example URLs:**

- `{{BASE}}/`
- `{{BASE}}/a11y/controls`
- `{{BASE}}/about`
- `{{BASE}}/about?utm_source=newsletter&utm_medium=email`
- `{{BASE}}/ai/content-usage`
- and 109 more

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | raw | `structured_data` | `0 blocks in the raw HTML` |
| `{{BASE}}/a11y/controls` | raw | `structured_data` | `0 blocks in the raw HTML` |
| `{{BASE}}/about` | raw | `structured_data` | `0 blocks in the raw HTML` |
| `{{BASE}}/about?utm_source=newsletter&utm_medium=email` | raw | `structured_data` | `0 blocks in the raw HTML` |
| `{{BASE}}/ai/content-usage` | raw | `structured_data` | `0 blocks in the raw HTML` |

**URLs by path pattern**: `{{BASE}}/onpage/*` (16), `{{BASE}}/js/*` (9), `{{BASE}}/gen/*` (7), `{{BASE}}/intl/*` (7), `{{BASE}}/blog/*` (6), `{{BASE}}/charset/*` (6), `{{BASE}}/dup/*` (6), `{{BASE}}/malformed/*` (6), `{{BASE}}/canonical/*` (5), `{{BASE}}/directives/*` (4), 31 more patterns.

### AI access

#### AI_SEARCH_BLOCKED_TRAINING_ALLOWED: robots.txt blocks a vendor's AI search crawler but allows its training crawler

- Severity: warning
- Counts toward: AI Readiness score, AI crawler access
- Effort: low; impact: high
- URLs affected: 1

**What we found:** `robots.txt disallows Anthropic's AI search crawler Claude-SearchBot at the site root (/) but allows its model-training crawler ClaudeBot there; this may be unintended, so check that it is what you want`

**Why it matters:** Vendors document separate user agents for model training and for AI search, and say each robots.txt setting is independent. This robots.txt disallows a vendor's AI search crawler at the site root (/) while allowing the same vendor's training crawler there; that combination is easy to produce by mixing up the tokens, so it may be unintended. Whether a crawler honours robots.txt is up to its operator.

**Fix:** Decide per purpose which crawlers may fetch the site, then give each user agent the group you intend (for example allow the AI search crawler and disallow the training crawler).

**How to confirm:** Re-crawl: the AI access matrix shows each vendor's crawlers with the access you intended.

**Based on:** [RFC 9309 Robots Exclusion Protocol](https://www.rfc-editor.org/rfc/rfc9309.html) [OpenAI: Overview of OpenAI crawlers](https://developers.openai.com/api/docs/bots) [Anthropic: Does Anthropic crawl data from the web, and how can site owners block the crawler?](https://support.claude.com/en/articles/8896518-does-anthropic-crawl-data-from-the-web-and-how-can-site-owners-block-the-crawler)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | robots | `{{BASE}}/robots.txt` | `Claude-SearchBot: line 41: Disallow: /` |
| `{{BASE}}/` | robots | `{{BASE}}/robots.txt` | `ClaudeBot: line 38: Allow: /` |
| `{{BASE}}/` | robots | `user_agent_list` | `list embedded, checked 2026-11-22` |

#### MARKDOWN_NO_VARY: Markdown served by content negotiation without Vary: Accept

- Severity: warning
- Counts toward: AI Readiness score, Content extractability
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `The page answers Accept: text/markdown with Markdown but the response has no Vary: Accept.`

**Why it matters:** The URL returns Markdown for Accept: text/markdown and HTML otherwise, but the response does not list Accept in Vary. RFC 9110 asks origin servers to send Vary on cacheable responses chosen by request headers, and caches use it to tell the representations apart (RFC 9111 section 4.1); without it a shared cache can serve the Markdown to browsers or the HTML to agents. The check does not judge whether the response is cacheable; a response marked no-store needs no Vary.

**Fix:** Send Vary: Accept on every response of the URL, HTML and Markdown alike.

**How to confirm:** Re-crawl: the Markdown response of the page lists Accept in Vary.

**Based on:** [RFC 9110 HTTP Semantics, section 12.5.5 Vary](https://www.rfc-editor.org/rfc/rfc9110.html#section-12.5.5) [RFC 9111 HTTP Caching, section 4.1 Calculating Cache Keys with the Vary Header Field](https://www.rfc-editor.org/rfc/rfc9111.html#section-4.1)

**Example URLs:**

- `{{BASE}}/markdown/no-vary`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/markdown/no-vary` | header | `content-type (Accept: text/markdown)` | `text/markdown; charset=utf-8` |
| `{{BASE}}/markdown/no-vary` | header | `vary` | `(no Accept)` |

#### MARKDOWN_PARITY_GAP: Served Markdown leaves out content of the HTML page

- Severity: warning
- Counts toward: AI Readiness score, Content extractability
- Effort: medium; impact: medium
- URLs affected: 1
- Threshold (a configurable default): min\_coverage = 0.8 share of phrases

**What we found:** `The Markdown served for the page (negotiated) contains 0% of the main content's phrases and lacks the section(s) Details, Usage.`

**Why it matters:** The Markdown the site serves for this page (negotiated, declared or as a .md twin) lacks sections or much of the text of the HTML page's main content. RFC 9110 describes negotiated responses as representations of one resource, and llmstxt.org proposes the Markdown file as a clean version of the page; agents that read it see less than people do.

**Fix:** Generate the Markdown version from the same source as the HTML so both carry the same main content.

**How to confirm:** Re-crawl: the served Markdown covers the main content at or above the threshold and lacks no section.

**Based on:** [RFC 9110 HTTP Semantics, section 12 Content Negotiation](https://www.rfc-editor.org/rfc/rfc9110.html#section-12) [llmstxt.org: The /llms.txt file](https://llmstxt.org/)

**Example URLs:**

- `{{BASE}}/markdown/mismatch`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/markdown/mismatch` | response | `coverage` | `0.00` |
| `{{BASE}}/markdown/mismatch` | raw | `missing section` | `Details` |
| `{{BASE}}/markdown/mismatch` | raw | `missing section` | `Usage` |

#### USAGE_PREF_HEADER_UNRECOGNISED: Page sends usage-preference headers that are not recognised

- Severity: warning
- Counts toward: AI Readiness score, AI crawler access
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `2 usage-preference response header(s) have values that are not recognised.`

**Why it matters:** The Content-Usage response header is not a valid Structured Fields dictionary or gives one of the labels train-ai, ai-use and search a value other than y or n, or a Content-Signal header (a Cloudflare convention) uses keys or values other than search, ai-input, ai-train and yes or no. The AI Preferences vocabulary treats such preferences as unknown; labels outside the vocabulary are ignored and not reported.

**Fix:** Send a valid value, for example "Content-Usage: train-ai=n", or remove the header.

**How to confirm:** Re-crawl: the page's usage-preference headers are recognised.

**Based on:** [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt) [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/)

**Example URLs:**

- `{{BASE}}/ai/content-usage-invalid`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/ai/content-usage-invalid` | header | `content-usage` | `train-ai=maybe (train-ai=maybe: the value must be the token y or n; the preference is unknown)` |
| `{{BASE}}/ai/content-usage-invalid` | header | `content-signal` | `ai-train=perhaps (ai-train=perhaps: the value must be yes or no)` |

#### USAGE_PREF_UNRECOGNISED: robots.txt has usage preferences that are not recognised

- Severity: warning
- Counts toward: AI Readiness score, AI crawler access
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `robots.txt has 1 usage-preference line(s) with values that are not recognised.`

**Why it matters:** A Content-Signal line uses a key other than search, ai-input or ai-train, or a value other than yes or no, or a Content-Usage line is not a valid Structured Fields dictionary or gives one of the vocabulary's labels (train-ai, ai-use, search) a value other than y or n, or the line sits outside any user-agent group. Such a preference is absent or unknown to a crawler that reads these lines, so it expresses nothing. Labels outside the vocabulary are ignored, as the draft asks, and not reported.

**Fix:** Correct the line, for example "Content-Signal: search=yes, ai-train=no" or "Content-Usage: train-ai=n", inside the user-agent group it is meant for.

**How to confirm:** Re-crawl: every usage-preference line in robots.txt is recognised.

**Based on:** [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/) [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | robots | `{{BASE}}/robots.txt` | `line 50: content-signal: ai-train=maybe (ai-train=maybe: the value must be yes or no)` |

#### LLMS_TXT_LINK_ERROR: llms.txt lists a URL that does not answer 200

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 2

**What we found:** `llms.txt lists a URL that does not answer 200 (2 URLs)`

**Why it matters:** An agent following llms.txt reaches an error, a redirect or nothing at this URL. Evidence that llms.txt affects how any system uses a site is weak, so this is a notice.

**Fix:** List the final URL of each page, restore missing pages, or remove the entry.

**How to confirm:** Re-crawl: every URL listed in llms.txt answers 200.

**Based on:** [llmstxt.org: The /llms.txt file](https://llmstxt.org/) [Google Crawling Infrastructure: How HTTP status codes, and network and DNS errors affect Google Search](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)

**Example URLs:**

- `{{BASE}}/redirect/301`
- `{{BASE}}/status/404`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/redirect/301` | response | `status` | `301` |
| `{{BASE}}/redirect/301` | response | `{{BASE}}/llms.txt` | `listed as [Redirected page]({{BASE}}/redirect/301)` |
| `{{BASE}}/status/404` | response | `status` | `404` |
| `{{BASE}}/status/404` | response | `{{BASE}}/llms.txt` | `listed as [Missing page]({{BASE}}/status/404)` |

**URLs by path pattern**: `{{BASE}}/redirect/*` (1), `{{BASE}}/status/*` (1).

#### LLMS_TXT_LINK_NOT_INDEXABLE: llms.txt lists a URL that is not indexable

- Severity: notice
- Counts toward: technical finding (not in the score)
- Effort: low; impact: low
- URLs affected: 1

**What we found:** `The URL listed in llms.txt answers 200 but is not indexable (noindex).`

**Why it matters:** The listed page answers 200 but has a noindex rule or names another URL as canonical, so the file points agents at a page the site itself keeps out of search or treats as a duplicate.

**Fix:** List the canonical, indexable version of the page, or remove the entry.

**How to confirm:** Re-crawl: every URL listed in llms.txt answers 200 and is indexable.

**Based on:** [llmstxt.org: The /llms.txt file](https://llmstxt.org/) [Google Search Central: Block search indexing with noindex](https://developers.google.com/search/docs/crawling-indexing/block-indexing) [Google Search Central: How to specify a canonical URL with rel="canonical" and other methods](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)

**Example URLs:**

- `{{BASE}}/noindex/meta`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/noindex/meta` | response | `indexability` | `noindex` |
| `{{BASE}}/noindex/meta` | response | `{{BASE}}/llms.txt` | `listed as [Noindex page]({{BASE}}/noindex/meta)` |

#### USAGE_PREF_CONFLICT: robots.txt usage preferences contradict each other or have no effect

- Severity: notice
- Counts toward: AI Readiness score, AI crawler access
- Effort: low; impact: medium
- URLs affected: 1

**What we found:** `robots.txt has 1 contradictory or ineffective usage preference(s).`

**Why it matters:** One group gives the same preference two different values, or a preference applies only to paths the same group disallows. The AI Preferences attachment draft says usage preferences apply only to what may be crawled, so a preference on a disallowed path has no effect, and conflicting Content-Usage values combine as disallowed.

**Fix:** Keep one value per preference in each group and attach preferences only to paths the group allows.

**How to confirm:** Re-crawl: the usage-preference lines of each group agree and apply to crawlable paths.

**Based on:** [IETF Internet-Draft draft-ietf-aipref-attach-05: Associating AI Usage Preferences with Content in HTTP](https://www.ietf.org/archive/id/draft-ietf-aipref-attach-05.txt) [IETF Internet-Draft draft-ietf-aipref-vocab-08: A Vocabulary For Expressing AI Usage Preferences](https://www.ietf.org/archive/id/draft-ietf-aipref-vocab-08.txt) [Cloudflare: Giving users choice with Cloudflare's new Content Signals Policy](https://blog.cloudflare.com/content-signals-policy/)

**Example URLs:**

- `{{BASE}}/`

| URL | Source | Field | Value |
| --- | --- | --- | --- |
| `{{BASE}}/` | robots | `{{BASE}}/robots.txt lines 45, 46` | `line 46 gives a usage preference for the whole site, but the same group disallows it (line 45: Disallow: /); usage preferences apply only to what may be crawled, so this line has no effect` |

## 6. Inferred assessments

Not enabled. Inferred (LLM) assessments are optional, off by default and need the operator's own API key; none was configured for this report, so no page content was sent to any LLM provider. They never change the score.

## 7. Prioritised action list

| # | Priority | Finding | URLs | Estimated score gain | Effort | Impact |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | blocker | SERVER_ERROR_5XX: Internal URL answers with a 5xx server error or 429 | 4 | about +0.1 points | high | high |
| 2 | blocker | BROKEN_INTERNAL_LINK: Page links to an internal URL that answers with an error | 2 | about +0.1 points | low | high |
| 3 | blocker | REDIRECT_TO_ERROR: Internal URL redirects to a URL that does not answer 2xx | 4 | about +0.1 points | low | high |
| 4 | blocker | REDIRECT_LOOP: Internal URL is caught in a redirect loop | 3 | about +0.1 points | low | high |
| 5 | blocker | CLIENT_ERROR_4XX: Internal URL answers with a 4xx client error | 3 | about +0.1 points | medium | high |
| 6 | quick win | AI_SEARCH_BLOCKED_TRAINING_ALLOWED: robots.txt blocks a vendor's AI search crawler but allows its training crawler | 1 | about +7.1 points | low | high |
| 7 | quick win | TITLE_MISSING: Page has no title or an empty title | 4 | about +0.2 points | low | high |
| 8 | other | STRUCTURED_DATA_MISSING: Indexable page has no structured data | 114 | about +7.1 points | medium | medium |
| 9 | other | USAGE_PREF_UNRECOGNISED: robots.txt has usage preferences that are not recognised | 1 | about +2.9 points | low | medium |
| 10 | other | MARKDOWN_PARITY_GAP: Served Markdown leaves out content of the HTML page | 1 | about +2.5 points | medium | medium |
| 11 | other | USAGE_PREF_CONFLICT: robots.txt usage preferences contradict each other or have no effect | 1 | about +1.4 points | low | medium |
| 12 | other | MARKDOWN_NO_VARY: Markdown served by content negotiation without Vary: Accept | 1 | about +1.3 points | low | medium |
| 13 | other | NOT_IN_SITEMAP: Indexable page is missing from the sitemaps | 105 | about +1.2 points | low | medium |
| 14 | other | HTML_LANG_MISSING: Page does not declare its language | 11 | about +0.3 points | low | medium |
| 15 | other | H1_MISSING: Page has no H1 heading | 6 | about +0.2 points | low | medium |
| 16 | other | ORPHAN_PAGE: Page is not linked from any crawled page | 3 | about +0.1 points | medium | high |
| 17 | other | STRUCTURED_DATA_PARSE_ERROR: Structured data block cannot be parsed | 1 | about +0.1 points | low | medium |
| 18 | other | REDIRECT_CHAIN: Internal URL redirects through a chain of redirects | 5 | under 0.1 points | low | medium |
| 19 | other | CANONICAL_TO_NON_200: Canonical URL does not answer 200 | 2 | under 0.1 points | low | medium |
| 20 | other | SITEMAP_NON_200: Sitemap lists a URL that does not answer 200 | 2 | under 0.1 points | low | medium |
| 21 | other | SITEMAP_NON_INDEXABLE: Sitemap lists a URL that is noindex or canonicalised | 2 | under 0.1 points | low | medium |
| 22 | other | USAGE_PREF_HEADER_UNRECOGNISED: Page sends usage-preference headers that are not recognised | 1 | under 0.1 points | low | medium |
| 23 | other | CANONICAL_CHAIN: Canonical URL names yet another canonical URL | 1 | under 0.1 points | low | medium |
| 24 | other | CONFLICTING_CANONICALS: Page names more than one canonical URL | 2 | technical (not in the score) | low | medium |
| 25 | other | CANONICAL_OUTSIDE_HEAD: Canonical link is in the &lt;body&gt; | 1 | technical (not in the score) | low | medium |
| 26 | other | CANONICAL_TO_NONINDEXABLE: Canonical URL is noindex or blocked by robots.txt | 1 | technical (not in the score) | low | medium |
| 27 | other | HREFLANG_INVALID_LANG: hreflang value is not a language code Google supports | 1 | technical (not in the score) | low | medium |
| 28 | other | META_REFRESH_REDIRECT: Page redirects with a meta refresh | 1 | technical (not in the score) | low | medium |
| 29 | other | ROBOTS_TXT_SYNTAX: robots.txt has lines that may be ignored | 1 | technical (not in the score) | low | medium |
| 30 | other | SITEMAP_EMPTY: Sitemap lists no URLs | 1 | technical (not in the score) | low | medium |
| 31 | other | SITEMAP_INVALID: Sitemap cannot be read | 1 | technical (not in the score) | low | medium |
| 32 | other | SITEMAP_TOO_MANY_URLS: Sitemap has more than 50,000 URLs | 1 | technical (not in the score) | low | medium |
| 33 | other | SOFT_404: Page answers 2xx but reads as a "not found" error page | 1 | technical (not in the score) | low | medium |
| 34 | other | CANONICAL_MISSING: Indexable page has no canonical URL | 115 | technical (not in the score) | low | medium |
| 35 | other | CANONICALISED: Page names another URL as canonical | 9 | technical (not in the score) | low | medium |
| 36 | other | NOINDEX: Page has a noindex rule | 9 | technical (not in the score) | low | medium |
| 37 | other | BLOCKED_BY_ROBOTS: Internal URL is disallowed by robots.txt | 6 | technical (not in the score) | low | medium |
| 38 | other | NOFOLLOW: Page has a nofollow robots rule | 3 | technical (not in the score) | low | medium |
| 39 | other | CONTENT_DUPLICATE: Several indexable pages have exactly the same content | 12 | technical (not in the score) | medium | medium |
| 40 | other | TITLE_DUPLICATE: Several indexable pages share the same title | 11 | technical (not in the score) | medium | medium |
| 41 | other | HREFLANG_NO_RETURN: hreflang annotation has no return link | 3 | technical (not in the score) | medium | medium |
| 42 | other | IMAGE_MISSING_ALT: Image has no alt attribute | 1 | technical (not in the score) | medium | medium |
| 43 | other | NEAR_DUPLICATE: Several pages have nearly the same content | 4 | technical (not in the score) | medium | medium |
| 44 | other | LOW_WORD_COUNT: Page has fewer words than the configured minimum | 97 | technical (not in the score) | high | medium |
| 45 | other | BROKEN_EXTERNAL_LINK: Page links to an external URL that answers with an error | 1 | technical (not in the score) | low | low |
| 46 | other | DESCRIPTION_MULTIPLE: Page has more than one meta description | 1 | technical (not in the score) | low | low |
| 47 | other | TITLE_MULTIPLE: Page has more than one &lt;title&gt; element | 1 | technical (not in the score) | low | low |
| 48 | other | DESCRIPTION_MISSING: Page has no meta description | 14 | technical (not in the score) | low | low |
| 49 | other | TITLE_TOO_SHORT: Title is shorter than the configured minimum | 14 | technical (not in the score) | low | low |
| 50 | other | HREFLANG_NO_XDEFAULT: hreflang annotations have no x-default | 5 | technical (not in the score) | low | low |
| 51 | other | LLMS_TXT_LINK_ERROR: llms.txt lists a URL that does not answer 200 | 2 | technical (not in the score) | low | low |
| 52 | other | DESCRIPTION_TOO_LONG: Meta description is longer than the configured maximum | 1 | technical (not in the score) | low | low |
| 53 | other | H1_MULTIPLE: Page has more than one H1 heading | 1 | technical (not in the score) | low | low |
| 54 | other | HEADING_LEVEL_SKIPPED: Heading level skips a rank | 1 | technical (not in the score) | low | low |
| 55 | other | HREFLANG_MISSING_SELF: hreflang annotations do not include the page itself | 1 | technical (not in the score) | low | low |
| 56 | other | INTERNAL_LINK_TO_REDIRECT: Page links to an internal URL that redirects | 1 | technical (not in the score) | low | low |
| 57 | other | LLMS_TXT_LINK_NOT_INDEXABLE: llms.txt lists a URL that is not indexable | 1 | technical (not in the score) | low | low |
| 58 | other | NOIMAGEINDEX: Page has a noimageindex rule | 1 | technical (not in the score) | low | low |
| 59 | other | NOTRANSLATE: Page has a notranslate rule | 1 | technical (not in the score) | low | low |
| 60 | other | PAGE_EXPIRY: Page has an unavailable\_after rule | 1 | technical (not in the score) | low | low |
| 61 | other | SITEMAP_LASTMOD_INVALID: Sitemap has an invalid lastmod date | 1 | technical (not in the score) | low | low |
| 62 | other | SNIPPET_RESTRICTED: Page restricts its snippet | 1 | technical (not in the score) | low | low |
| 63 | other | TITLE_TOO_LONG: Title is longer than the configured maximum | 1 | technical (not in the score) | low | low |
| 64 | other | DESCRIPTION_DUPLICATE: Several indexable pages share the same meta description | 9 | technical (not in the score) | medium | low |

## 8. Methodology and limitations

### How the score works

- The AI Readiness score is this tool's own diagnostic framework. It summarises deterministic checks of the crawl; it does not predict search rankings, AI citations or how any AI system will use the site, and no robots.txt setting guarantees inclusion, exclusion, training behaviour or citation.
- Only deterministic findings count. Inferred (LLM) assessments, when enabled, are reported separately and never change the score.
- Each rubric check is one rule. A site check earns all its points when its rule has no finding and none when it has one. A share check earns its points times the share of its page population that the rule's finding does not name (for example 10 points, 3 of 30 HTML pages affected: 9 points).
- A check that could not run is not assessed, never failed: for example rendering was off, robots.txt was unreachable, no sitemap was read, the site serves no Markdown, the crawl did not finish, or the rule was turned off. Not-assessed checks are listed with the reason and left out of both the earned and the possible points.
- A category's score is 100 times its earned points divided by its assessed points, rounded to a whole number. It is shown only when at least 20% of the category's points could be assessed.
- The overall score is the weighted mean of the shown categories' scores, rounded to a whole number. It is shown only when at least 50% of all rubric points, weighted by category, could be assessed (the coverage), and never when the stored findings are incomplete.
- Findings of rules outside the rubric (titles, descriptions, images, hreflang, duplicates and other technical checks) are counted beside the score, not in it. Rules whose finding may well be intended (NOINDEX, BLOCKED\_BY\_ROBOTS, CANONICALISED) and the llms.txt notices (evidence that llms.txt affects any system is weak) are technical findings.
- The same crawl file and rubric always give the same score: nothing depends on the clock, the network or the order of storage.

### Rubric and results for this crawl

#### AI crawler access (weight 30): 61

Access is the precondition for everything else: content an AI crawler is not allowed to fetch, or that answers with a server error, cannot be extracted or discovered. It shares the highest weight with extractability. A deliberate block lowers this category by design: the score measures readiness for AI crawlers, not whether the site owner's choice is right, and no robots.txt setting guarantees inclusion, exclusion, training behaviour or citation.

| Check | Points | Earned | Result | Note |
| --- | --- | --- | --- | --- |
| AI_BOT_BLOCKED_BY_WILDCARD | 25 | 25 | passed | no finding |
| AI_SEARCH_BLOCKED_TRAINING_ALLOWED | 25 | 0 | failed | 1 URL affected |
| AI_SEARCH_BLOCKED_SEARCH_ALLOWED | 15 | 15 | passed | no finding |
| SERVER_ERROR_5XX | 20 | 19.52 | partly passed | 4 of 166 pages affected |
| USAGE_PREF_UNRECOGNISED | 10 | 0 | failed | 1 URL affected |
| USAGE_PREF_CONFLICT | 5 | 0 | failed | 1 URL affected |
| USAGE_PREF_HEADER_UNRECOGNISED | 5 | 4.96 | partly passed | 1 of 138 pages affected |

#### Content extractability (weight 30): 85

Once a page is fetched, what an agent can use is what it can extract; many AI fetchers do not run JavaScript, and agents that browse act through the accessibility tree. Equal to access because an accessible page that yields no usable text is worth as little to an agent as a blocked one.

| Check | Points | Earned | Result | Note |
| --- | --- | --- | --- | --- |
| TITLE_MISSING | 10 | 9.71 | partly passed | 4 of 138 pages affected |
| H1_MISSING | 5 | 4.78 | partly passed | 6 of 138 pages affected |
| HTML_LANG_MISSING | 5 | 4.6 | partly passed | 11 of 138 pages affected |
| MIXED_CONTENT | 5 | 0 | not assessed | no HTML page was fetched over https (mixed content applies to https pages only) |
| BLOCKED_RESOURCES | 10 | 0 | not assessed | no page was rendered (rendering off or failed) |
| TITLE_CHANGED_BY_JS | 5 | 0 | not assessed | no page was rendered (rendering off or failed) |
| H1_CHANGED_BY_JS | 5 | 0 | not assessed | no page was rendered (rendering off or failed) |
| CANONICAL_CHANGED_BY_JS | 5 | 0 | not assessed | no page was rendered (rendering off or failed) |
| ROBOTS_CHANGED_BY_JS | 5 | 0 | not assessed | no page was rendered (rendering off or failed) |
| MARKDOWN_PARITY_GAP | 10 | 6.67 | partly passed | 1 of 3 pages affected |
| MARKDOWN_ALTERNATE_BROKEN | 5 | 5 | passed | 0 of 3 pages affected |
| MARKDOWN_NO_VARY | 5 | 3.33 | partly passed | 1 of 3 pages affected |
| AX_UNNAMED_CONTROL | 5 | 0 | not assessed | no accessibility tree was checked (needs rendering) |
| AX_UNLABELLED_FIELD | 5 | 0 | not assessed | no accessibility tree was checked (needs rendering) |
| AX_CLICK_NON_INTERACTIVE | 3 | 0 | not assessed | no accessibility tree was checked (needs rendering) |

#### Structured data (weight 15): 52

Structured data gives machines an explicit description of a page, but it is optional (Google uses it to understand content and for rich results; nothing requires it) and v1 checks only presence and parsing, not schema validity. The lowest weight reflects that thinner, optional signal.

| Check | Points | Earned | Result | Note |
| --- | --- | --- | --- | --- |
| STRUCTURED_DATA_PARSE_ERROR | 50 | 49.64 | partly passed | 1 of 138 pages affected |
| STRUCTURED_DATA_MISSING | 50 | 2.5 | partly passed | 114 of 120 pages affected |

#### Internal discoverability (weight 25): 93

Pages a crawler cannot reach through links or sitemaps are rarely fetched at all. Slightly below access and extractability because search engines and agents also find URLs from outside the site (external links, user prompts), but broken internal paths and orphans still hide content from every crawler.

| Check | Points | Earned | Result | Note |
| --- | --- | --- | --- | --- |
| BROKEN_INTERNAL_LINK | 20 | 19.71 | partly passed | 2 of 138 pages affected |
| CLIENT_ERROR_4XX | 10 | 9.82 | partly passed | 3 of 166 pages affected |
| REDIRECT_LOOP | 10 | 9.82 | partly passed | 3 of 166 pages affected |
| REDIRECT_TO_ERROR | 10 | 9.76 | partly passed | 4 of 166 pages affected |
| REDIRECT_CHAIN | 5 | 4.85 | partly passed | 5 of 166 pages affected |
| ORPHAN_PAGE | 10 | 9.78 | partly passed | 3 of 138 pages affected |
| LINKS_ONLY_AFTER_JS | 10 | 0 | not assessed | no page was rendered (rendering off or failed) |
| CANONICAL_TO_NON_200 | 5 | 4.93 | partly passed | 2 of 138 pages affected |
| CANONICAL_CHAIN | 3 | 2.98 | partly passed | 1 of 138 pages affected |
| NOT_IN_SITEMAP | 5 | 0.63 | partly passed | 105 of 120 pages affected |
| SITEMAP_NON_200 | 5 | 4.94 | partly passed | 2 of 166 pages affected |
| SITEMAP_NON_INDEXABLE | 5 | 4.94 | partly passed | 2 of 166 pages affected |

### Prioritisation

- Blockers are findings of severity error: they keep the URLs they name from being crawled, indexed or extracted (broken internal links, 4xx and 5xx answers, redirect loops and redirects to errors).
- Quick wins are the other findings whose rule is graded low effort and high impact in the rule catalogue (docs/RULES.md). The grades are this tool's editorial judgement, not facts.
- The prioritised action list orders every deterministic finding by tier (blockers, then quick wins, then the rest), then by the estimated score points a fix would regain, then by impact (higher first), effort (lower first), severity (higher first), number of URLs (more first) and rule id. The order is deterministic.
- The estimated gain of a score check is its lost points divided by its category's assessed points, times 100, times the category's share of the shown weights. It is an estimate: fixing several findings, or checks becoming assessable, moves the score differently.
- A finding's URLs are grouped by shared path pattern, a stand-in for the page template: the host and the first path segment, with any deeper path shown as /\*, a numeric segment as {n}, a single slug-like segment (words joined by hyphens or underscores, any digit, as in /item42 or /12.html, or encoded characters, such as /my-first-post) as /\* and a query as ?\*. Groups are listed largest first; at most 5000 URLs of a finding, in URL order, are read for grouping, and the report says when a finding has more.

### Crawl configuration

| Setting | Value |
| --- | --- |
| Start URL | `{{BASE}}/` |
| Mode | `spider` |
| Scope | `host` |
| Crawl state | `complete` |
| robots.txt | `respected` |
| robots.txt of the start site | `available` |
| JavaScript rendering | `off` |
| User agent | `default preset` |
| Network policy | `local` |
| URL limit | `none` |
| Depth limit | `3` |
| Markdown negotiation probe | `on` |
| llms.txt check | `on` |
| Image checks | `off` |
| External link checks | `on` |
| Sitemap URLs read | `50039` |
| Pages fetched | `166` |
| HTML pages (2xx) | `138` |
| Pages rendered | `0` |
| URLs failed | `0` |
| URLs skipped | `16` |
| Rules turned off | `(none)` |
| Threshold overrides | `(none)` |

### Tool version and timestamps

| Item | Value |
| --- | --- |
| Report generated by | `PeakFocal Crawler dev` |
| Report generated at | `{{TIME}}` |
| Crawled by | `PeakFocal Crawler dev` |
| Crawl file created | `{{TIME}}` |
| Crawl started | `{{TIME}}` |
| Crawl ended | `{{TIME}}` |
| Rubric | `rubric version 1 (embedded)` |

### robots.txt

robots.txt was respected: the crawler did not fetch URLs that robots.txt disallows for its user agent.

### LLM use

No page content was sent to any LLM provider: inferred assessments were not enabled for this report, and no part of it comes from an LLM.

### Limitations

- The audit is this tool's own diagnostic framework. It reports what a crawl observed and does not predict search rankings, AI citations or how any AI system will use the site.
- No robots.txt setting or usage-preference signal guarantees inclusion, exclusion, training behaviour or citation; whether a crawler honours them is up to its operator.
- Findings describe what this crawler received from the site at crawl time. Sites can answer automated clients differently from browsers, and pages change.
- Thresholds (title length, word count and others) are configurable defaults, not facts. Effort and impact grades are editorial judgements.
- Structured data is checked for presence and parsing only, not against schema.org types or search-feature requirements.
- JavaScript rendering was off: checks of rendered content, the accessibility tree and links added by JavaScript were not assessed.
- Image files were not requested (image checks off), so image size and broken image checks did not run.
