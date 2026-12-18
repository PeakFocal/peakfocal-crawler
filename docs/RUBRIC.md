# AI Readiness rubric

Generated from internal/score/rubric.json by `go generate ./internal/score` (or `make rubric-doc`). Do not edit by hand.

Rubric version 1 (2026-11-22). The weights and points below have a rationale for each category. They live in a data file, so they can change without a code change; every report records the rubric version it used.

## How the score works

- The AI Readiness score is this tool's own diagnostic framework. It summarises deterministic checks of the crawl; it does not predict search rankings, AI citations or how any AI system will use the site, and no robots.txt setting guarantees inclusion, exclusion, training behaviour or citation.
- Only deterministic findings count. Inferred (LLM) assessments, when enabled, are reported separately and never change the score.
- Each rubric check is one rule. A site check earns all its points when its rule has no finding and none when it has one. A share check earns its points times the share of its page population that the rule's finding does not name (for example 10 points, 3 of 30 HTML pages affected: 9 points).
- A check that could not run is not assessed, never failed: for example rendering was off, robots.txt was unreachable, no sitemap was read, the site serves no Markdown, the crawl did not finish, or the rule was turned off. Not-assessed checks are listed with the reason and left out of both the earned and the possible points.
- A category's score is 100 times its earned points divided by its assessed points, rounded to a whole number. It is shown only when at least 20% of the category's points could be assessed.
- The overall score is the weighted mean of the shown categories' scores, rounded to a whole number. It is shown only when at least 50% of all rubric points, weighted by category, could be assessed (the coverage), and never when the stored findings are incomplete.
- Findings of rules outside the rubric (titles, descriptions, images, hreflang, duplicates and other technical checks) are counted beside the score, not in it. Rules whose finding may well be intended (NOINDEX, BLOCKED_BY_ROBOTS, CANONICALISED) and the llms.txt notices (evidence that llms.txt affects any system is weak) are technical findings.
- The same crawl file and rubric always give the same score: nothing depends on the clock, the network or the order of storage.

## Categories and weights

| Category | Weight | What it measures |
| --- | --- | --- |
| AI crawler access | 30 | What robots.txt and response headers tell AI crawlers and agents, and whether pages answer at all. |
| Content extractability | 30 | Whether a crawler or agent that fetches a page gets its content, title and structure as text: without JavaScript, through the accessibility tree, and as served Markdown where the site offers it. |
| Structured data | 15 | Whether indexable pages carry JSON-LD, microdata or RDFa, and whether it parses. |
| Internal discoverability | 25 | Whether crawlers can find every page through working internal links, redirects, canonicals and sitemaps, without running JavaScript. |

### AI crawler access (weight 30)

What robots.txt and response headers tell AI crawlers and agents, and whether pages answer at all.

**Why this weight:** Access is the precondition for everything else: content an AI crawler is not allowed to fetch, or that answers with a server error, cannot be extracted or discovered. It shares the highest weight with extractability. A deliberate block lowers this category by design: the score measures readiness for AI crawlers, not whether the site owner's choice is right, and no robots.txt setting guarantees inclusion, exclusion, training behaviour or citation.

| Rule | Points | Measure | Not assessed when |
| --- | --- | --- | --- |
| AI_BOT_BLOCKED_BY_WILDCARD (site rule) | 25 | site: all or nothing | the analysis pass did not run (crawl not finished); robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated; the rule is turned off |
| AI_SEARCH_BLOCKED_TRAINING_ALLOWED (site rule) | 25 | site: all or nothing | the analysis pass did not run (crawl not finished); robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated; the rule is turned off |
| AI_SEARCH_BLOCKED_SEARCH_ALLOWED (site rule) | 15 | site: all or nothing | the analysis pass did not run (crawl not finished); robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated; the rule is turned off |
| SERVER_ERROR_5XX (page rule) | 20 | share of pages | no internal page was fetched; the rule is turned off |
| USAGE_PREF_UNRECOGNISED (site rule) | 10 | site: all or nothing | the analysis pass did not run (crawl not finished); robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated; the rule is turned off |
| USAGE_PREF_CONFLICT (site rule) | 5 | site: all or nothing | the analysis pass did not run (crawl not finished); robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated; the rule is turned off |
| USAGE_PREF_HEADER_UNRECOGNISED (page rule) | 5 | share of html pages | no internal HTML page answered 2xx; the rule is turned off |

### Content extractability (weight 30)

Whether a crawler or agent that fetches a page gets its content, title and structure as text: without JavaScript, through the accessibility tree, and as served Markdown where the site offers it.

**Why this weight:** Once a page is fetched, what an agent can use is what it can extract; many AI fetchers do not run JavaScript, and agents that browse act through the accessibility tree. Equal to access because an accessible page that yields no usable text is worth as little to an agent as a blocked one.

| Rule | Points | Measure | Not assessed when |
| --- | --- | --- | --- |
| TITLE_MISSING (page rule) | 10 | share of html pages | no internal HTML page answered 2xx; the rule is turned off |
| H1_MISSING (page rule) | 5 | share of html pages | no internal HTML page answered 2xx; the rule is turned off |
| HTML_LANG_MISSING (page rule) | 5 | share of html pages | no internal HTML page answered 2xx; the rule is turned off |
| MIXED_CONTENT (page rule) | 5 | share of https pages | no HTML page was fetched over https (mixed content applies to https pages only); the rule is turned off |
| BLOCKED_RESOURCES (page rule) | 10 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| TITLE_CHANGED_BY_JS (page rule) | 5 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| H1_CHANGED_BY_JS (page rule) | 5 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| CANONICAL_CHANGED_BY_JS (page rule) | 5 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| ROBOTS_CHANGED_BY_JS (page rule) | 5 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| MARKDOWN_PARITY_GAP (page rule) | 10 | share of markdown pages | the site serves or declares no Markdown version of any page, or the Markdown probe was off; the rule is turned off |
| MARKDOWN_ALTERNATE_BROKEN (page rule) | 5 | share of markdown pages | the site serves or declares no Markdown version of any page, or the Markdown probe was off; the rule is turned off |
| MARKDOWN_NO_VARY (page rule) | 5 | share of markdown pages | the site serves or declares no Markdown version of any page, or the Markdown probe was off; the rule is turned off |
| AX_UNNAMED_CONTROL (page rule) | 5 | share of accessibility pages | no accessibility tree was checked (needs rendering); the rule is turned off |
| AX_UNLABELLED_FIELD (page rule) | 5 | share of accessibility pages | no accessibility tree was checked (needs rendering); the rule is turned off |
| AX_CLICK_NON_INTERACTIVE (page rule) | 3 | share of accessibility pages | no accessibility tree was checked (needs rendering); the rule is turned off |

### Structured data (weight 15)

Whether indexable pages carry JSON-LD, microdata or RDFa, and whether it parses.

**Why this weight:** Structured data gives machines an explicit description of a page, but it is optional (Google uses it to understand content and for rich results; nothing requires it) and v1 checks only presence and parsing, not schema validity. The lowest weight reflects that thinner, optional signal.

| Rule | Points | Measure | Not assessed when |
| --- | --- | --- | --- |
| STRUCTURED_DATA_PARSE_ERROR (page rule) | 50 | share of html pages | no internal HTML page answered 2xx; the rule is turned off |
| STRUCTURED_DATA_MISSING (page rule) | 50 | share of indexable pages | no indexable HTML page answered 200; the rule is turned off |

### Internal discoverability (weight 25)

Whether crawlers can find every page through working internal links, redirects, canonicals and sitemaps, without running JavaScript.

**Why this weight:** Pages a crawler cannot reach through links or sitemaps are rarely fetched at all. Slightly below access and extractability because search engines and agents also find URLs from outside the site (external links, user prompts), but broken internal paths and orphans still hide content from every crawler.

| Rule | Points | Measure | Not assessed when |
| --- | --- | --- | --- |
| BROKEN_INTERNAL_LINK (site rule) | 20 | share of html pages | no internal HTML page answered 2xx; the analysis pass did not run (crawl not finished); the rule is turned off |
| CLIENT_ERROR_4XX (page rule) | 10 | share of pages | no internal page was fetched; the rule is turned off |
| REDIRECT_LOOP (site rule) | 10 | share of pages | no internal page was fetched; the analysis pass did not run (crawl not finished); the rule is turned off |
| REDIRECT_TO_ERROR (site rule) | 10 | share of pages | no internal page was fetched; the analysis pass did not run (crawl not finished); the rule is turned off |
| REDIRECT_CHAIN (site rule) | 5 | share of pages | no internal page was fetched; the analysis pass did not run (crawl not finished); the rule is turned off |
| ORPHAN_PAGE (site rule) | 10 | share of html pages | no internal HTML page answered 2xx; the analysis pass did not run (crawl not finished); the crawl did not follow links (list or sitemap mode); the rule is turned off |
| LINKS_ONLY_AFTER_JS (page rule) | 10 | share of rendered pages | no page was rendered (rendering off or failed); the rule is turned off |
| CANONICAL_TO_NON_200 (site rule) | 5 | share of html pages | no internal HTML page answered 2xx; the analysis pass did not run (crawl not finished); the rule is turned off |
| CANONICAL_CHAIN (site rule) | 3 | share of html pages | no internal HTML page answered 2xx; the analysis pass did not run (crawl not finished); the rule is turned off |
| NOT_IN_SITEMAP (site rule) | 5 | share of indexable pages | no indexable HTML page answered 200; the analysis pass did not run (crawl not finished); no sitemap URL was read; the rule is turned off |
| SITEMAP_NON_200 (site rule) | 5 | share of pages | no internal page was fetched; the analysis pass did not run (crawl not finished); no sitemap URL was read; the rule is turned off |
| SITEMAP_NON_INDEXABLE (site rule) | 5 | share of pages | no internal page was fetched; the analysis pass did not run (crawl not finished); no sitemap URL was read; the rule is turned off |

## Populations

- pages: internal URLs fetched, whatever their status (external link checks and image checks excluded).
- html_pages: internal HTML pages that answered 2xx.
- indexable_pages: internal HTML pages that answered 200 and are indexable.
- rendered_pages: pages the browser rendered successfully.
- accessibility_pages: rendered pages whose accessibility tree was checked.
- markdown_pages: pages for which the Markdown probe found a served or declared Markdown version.
- https_pages: HTML pages fetched over https and checked for mixed content (crawl files from before schema 5 have none).

## Prioritisation

- Blockers are findings of severity error: they keep the URLs they name from being crawled, indexed or extracted (broken internal links, 4xx and 5xx answers, redirect loops and redirects to errors).
- Quick wins are the other findings whose rule is graded low effort and high impact in the rule catalogue (docs/RULES.md). The grades are this tool's editorial judgement, not facts.
- The prioritised action list orders every deterministic finding by tier (blockers, then quick wins, then the rest), then by the estimated score points a fix would regain, then by impact (higher first), effort (lower first), severity (higher first), number of URLs (more first) and rule id. The order is deterministic.
- The estimated gain of a score check is its lost points divided by its category's assessed points, times 100, times the category's share of the shown weights. It is an estimate: fixing several findings, or checks becoming assessable, moves the score differently.
- A finding's URLs are grouped by shared path pattern, a stand-in for the page template: the host and the first path segment, with any deeper path shown as /*, a numeric segment as {n}, a single slug-like segment (words joined by hyphens or underscores, any digit, as in /item42 or /12.html, or encoded characters, such as /my-first-post) as /* and a query as ?*. Groups are listed largest first; at most 5000 URLs of a finding, in URL order, are read for grouping, and the report says when a finding has more.
