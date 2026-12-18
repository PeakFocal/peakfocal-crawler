# Minor releases after v0.1.0

**Proposed, except v0.2.0.** The owner decided on 15 December 2026 that the rule releases come first, and approved v0.2.0 on 18 December 2026 (see the status note under its heading). The contents of v0.3.0 and v0.4.0 still need approval. Draft written 15 December 2026 from [SF_COVERAGE.md](SF_COVERAGE.md), [PRD.md](PRD.md) section 10 and [ROADMAP.md](ROADMAP.md). Nothing for v0.3.0 and v0.4.0 is approved. The owner approves each release before work starts, as with the phases in ROADMAP.md.

No dates or hour estimates are set, as in ROADMAP.md. Order is by value and by how much new work each item needs. Version numbers follow Semantic Versioning: minor releases below 1.0 may change scores and finding ids, and the CHANGELOG says so.

## Goal

Raise coverage of the in-scope classic SEO checks from 39 of 219 Screaming Frog issues (18%, plus 16 partial) to about 89 (41%) by v0.4.0, counting the Proposed rows, without breaking the positioning in [COMPETITORS.md](COMPETITORS.md): lead with what AI agents see, treat classic SEO as table stakes, do not chase breadth. The 219 is the 348 issues on the page minus the 129 that are v1 non-goals.

## Rules for every new rule

A rule is done only when all of these hold. They come from `CLAUDE.md` and apply to every release below.

1. **A published source.** The sources named in the tables below are leads from memory, not checked links. The rule author reads each one before writing the rule, and drops the rule if the source does not support it. The catalogue entry links a search engine document or a published standard (W3C, WHATWG, IETF, sitemaps.org, ogp.me). If none exists, the rule is not built. A threshold with no source is a labelled review default, as `LOW_WORD_COUNT` does today.
2. **Deterministic.** The finding comes from crawl facts. Heuristics (for example soft 404) say so in the rule text.
3. **Positive and negative tests** in the same change, and a fixture site case.
4. **Generated docs.** `docs/RULES.md` is regenerated from the catalogue.
5. **Priority and threshold entries** in `rulePriorities()` and the config documentation.
6. **Score impact reviewed.** New deterministic findings change the 0 to 100 score. Each release re-runs the golden files, and the owner re-approves category weights in [RUBRIC.md](RUBRIC.md) if any category moves by more than the owner's tolerance (open question below). The CHANGELOG states that scores are not comparable across minor releases.
7. **No claim about guarantees.** No finding says a setting guarantees inclusion, exclusion, training behaviour or AI citation.

## v0.2.0: complete the checks the data already supports

**Approved 18 December 2026, built as 24 rules; tagged 20 December 2026.** Differences from the draft below, decided with the owner:
- **Score.** The rubric stays at version 1 and no v0.2.0 rule joins it, so scores stay comparable with v0.1.0 (rules outside the rubric are counted beside the score, RUBRIC.md). Rule 6 above and the exit criterion "scores change" do not apply to this release.
- **Capture.** The "no new capture" claim was checked against `internal/parse`, but rules read the crawl file. Schema 7 adds `page_fields.body_canonicals` and `sitemaps.truncated`, and `robots.File.Problems` lists ignored robots.txt lines.
- **Nine rules dropped** because the source check on 18 Dec 2026 found nothing that supports them: `H1_DUPLICATE`, `DESCRIPTION_TOO_SHORT`, `CANONICAL_AND_NOINDEX`, `SITEMAP_URL_BLOCKED`, `HREFLANG_NON_200`, `HREFLANG_NONCANONICAL`, `HREFLANG_NOINDEX_RETURN`, `HREFLANG_DUPLICATE_ENTRY`, `HREFLANG_LANG_MISMATCH`. They stay on the backlog until a source is found.
- **Renamed.** `CANONICAL_SCHEME_MISMATCH` is `CANONICAL_HTTPS_TO_HTTP` and fires only for an https page naming an http canonical on the same host.
- Details: DECISIONS.md, "v0.2.0 rules (18 Dec 2026)".

About 26 Screaming Frog issues and 12 more checks that other tools report ([COMPETITOR_COVERAGE.md](COMPETITOR_COVERAGE.md)), about 33 rules. These need rules and no new capture, checked against `internal/parse` on 15 Dec 2026: titles, descriptions, headings, the canonical list and body canonicals, robots meta and `X-Robots-Tag`, hreflang language and URL, meta refresh, links with status, the stored SimHash, and the `robots_files`, `sitemaps` and `sitemap_entries` tables. The hreflang target checks (non-200, noindex, non-canonical) rely on target pages being crawled. Confirm that at the start of the release, and move those rows to v0.3.0 if the store does not hold the data.

| Area | Proposed rules | Screaming Frog issues covered | Source to link |
| --- | --- | --- | --- |
| Titles and descriptions | `TITLE_MULTIPLE`, `DESCRIPTION_MULTIPLE`, `DESCRIPTION_TOO_SHORT` | Multiple (2), Below 70 Characters | Google: title links, snippets |
| Headings | `H1_DUPLICATE`, `HEADING_LEVEL_SKIPPED` | H1 Duplicate, H1 and H2 Non-sequential | W3C WAI headings tutorial |
| Canonicals | `CANONICAL_MISSING`, `CANONICAL_OUTSIDE_HEAD` | Missing, Outside `<head>` | Google: canonicalization |
| Canonical targets (**added by the owner on 15 Dec 2026**) | `CANONICAL_SCHEME_MISMATCH`, `CANONICAL_TO_NONINDEXABLE`, `CANONICAL_AND_NOINDEX` | Non-Indexable Canonical (partial today: `CANONICAL_TO_NON_200` covers only non-200 targets). The rest are not on the Screaming Frog page: Ahrefs, Sitebulb and Lumar report them. | Google: canonicalization |
| Duplicates | `NEAR_DUPLICATE` (uses the SimHash already stored) | Near Duplicates | Google: canonicalization |
| Directives | `NOFOLLOW`, `SNIPPET_RESTRICTED`, `PAGE_EXPIRY`, `NOIMAGEINDEX`, `NOTRANSLATE` | Nofollow, None, NoSnippet, Unavailable_After, NoImageIndex, NoTranslate | Google: robots meta tag specifications |
| Hreflang | `HREFLANG_NON_200`, `HREFLANG_NONCANONICAL`, `HREFLANG_NOINDEX_RETURN`, `HREFLANG_NO_XDEFAULT`, `HREFLANG_LANG_MISMATCH`, `HREFLANG_DUPLICATE_ENTRY` | Non-200, Not Using Canonical, Non-Canonical Return Links, Noindex Returns Links, Missing X-Default, Mismatch with HTML Lang, Multiple Entries | Google: localized versions |
| Redirects | `META_REFRESH_REDIRECT`, `INTERNAL_LINK_TO_REDIRECT` | Internal Redirection (Meta Refresh), Internal Redirection (3XX) | Google: redirects |
| robots.txt file (**added by the owner on 15 Dec 2026**) | `ROBOTS_TXT_UNREACHABLE`, `ROBOTS_TXT_SYNTAX` | None on the Screaming Frog page. Semrush and Scrawly report both. | Google: robots.txt specification; RFC 9309 |
| Sitemap files (**added by the owner on 15 Dec 2026**) | `SITEMAP_INVALID`, `SITEMAP_EMPTY`, `SITEMAP_NOT_IN_ROBOTS`, `SITEMAP_HTTP_URLS`, `SITEMAP_URL_BLOCKED`, `SITEMAP_LASTMOD_INVALID`, `SITEMAP_TOO_MANY_URLS` | Over 50k URLs. The rest are not on the Screaming Frog page: Semrush, Ahrefs, Sitebulb, Lumar and Scrawly report them. | sitemaps.org protocol; Google: sitemaps |

Notes on the canonical target rows:
- **`CANONICAL_SCHEME_MISMATCH`** fires when the canonical URL uses the other scheme (HTTP or HTTPS) than the page. **`CANONICAL_TO_NONINDEXABLE`** fires when the target is noindex or blocked by robots.txt. The target must be a crawled page, so its indexability is in the `urls` table. **`CANONICAL_AND_NOINDEX`** fires when a page names another canonical URL and is also noindex, which gives search engines two conflicting signals.
- **Not built here:** "canonical to the homepage" (Sitebulb) and "parameter URL not canonicalised" (Scrawly) have no source that I know of.

Notes on the robots.txt and sitemap rows:
- **Data.** `robots_files` stores status, availability and body. `sitemaps` stores status, error, kind and URL count. `sitemap_entries` stores `loc` and `lastmod`. `ROBOTS_TXT_SYNTAX` needs the robots.txt parser to report syntax errors. That is not verified. If it cannot, move that rule to v0.3.0.
- **A missing robots.txt is not a finding.** Google treats a 4xx answer as no restrictions. `ROBOTS_TXT_UNREACHABLE` covers 5xx and 429, where Google's specification says crawling may stop. The AI access audit already shows availability.
- **Severity.** `SITEMAP_NOT_IN_ROBOTS` and `SITEMAP_LASTMOD_INVALID` are notices. The sitemap protocol makes the robots.txt line and `lastmod` optional. A missing `lastmod` is not a finding, only an invalid one.
- **Source check.** `SITEMAP_URL_BLOCKED` and `SITEMAP_HTTP_URLS` have the weakest source leads. Read the Google and sitemaps.org text first, and drop a rule that the text does not support.

Not in this release, on purpose:
- **Pagination (7 issues).** The parser stores only `rel=next` and `rel=prev` from `<head>`, so most checks also need new capture. Check Google's current statement on those attributes before any work. If Google does not use them, no rule can cite a search engine source.
- **NoODP and NoYDIR.** These directives look obsolete. Confirm before dropping them.
- **H2 missing, multiple, duplicate.** Google says heading structure does not matter to Search, and multiple H2s are normal. Revisit only with a source.

Exit criteria:
- [ ] Each rule meets "Rules for every new rule".
- [ ] Fixture site has a positive and a negative case for each.
- [ ] `docs/RULES.md` regenerated; golden files updated and reviewed by the owner.
- [ ] RUBRIC.md reviewed; the owner approved any weight change. *(v0.2.0: rubric and `rubric.json` unchanged, score identical to v0.1.0.)*
- [ ] CHANGELOG says scores change from v0.1.0. *(v0.2.0: the CHANGELOG says they do not.)*

## v0.3.0: URLs, links and fetch limits

About 20 issues and 2 more checks. New logic, plus capture for five of them.

| Area | Proposed rules | Screaming Frog issues covered | Source to link |
| --- | --- | --- | --- |
| URL hygiene | `URL_UNDERSCORE`, `URL_UPPERCASE`, `URL_NON_ASCII`, `URL_CONTAINS_SPACE`, `URL_PARAMETERS` | Underscores, Uppercase, Non ASCII Characters, Contains A Space, Parameters | Google: URL structure; RFC 3986 |
| Links | `LINK_EMPTY_ANCHOR`, `LINK_NOT_CRAWLABLE`, `LINK_GENERIC_ANCHOR`, `LINK_INTERNAL_NOFOLLOW` | Empty Anchor Tags, No Anchor Text, Uncrawlable Internal Outlinks, Non-Descriptive Anchor Text, Internal Nofollow Outlinks | Google: link best practices |
| Fetch limits | `HTML_OVER_2MB`, `RESOURCE_OVER_2MB` | HTML Document Over 2MB, Resource Over 2MB | Google: Googlebot file size limit |
| Capture first | `CANONICAL_RELATIVE`, `CANONICAL_HAS_FRAGMENT`, `CANONICAL_MALFORMED`, `HREFLANG_RELATIVE_URL`, `SITEMAP_TOO_LARGE_BYTES` | Canonical Is Relative, Contains Fragment URL, Over 50mb. Malformed or empty canonical and relative hreflang URLs come from Sitebulb. | Google: canonicalization; sitemaps.org. The parser keeps only the resolved canonical URL. The store keeps each sitemap's URL count but not its size in bytes, so only the 50 MB check needs new capture (the 50,000-URL check is in v0.2.0). Add the capture in this release. |
| HTTPS | `HTTP_URL`, `FORM_ON_HTTP`, `FORM_ACTION_INSECURE` | HTTP URLs, Form On HTTP URL, Form URL Insecure | Google: HTTPS; **Proposed** (touches the security non-goal) |
| Mobile | `VIEWPORT_MISSING` | Viewport Not Set | Google: mobile-first indexing; **Proposed** |
| Rendered redirects | `JS_REDIRECT` | Internal Redirection (JavaScript) | Google: redirects; needs rendering |

Skipped because no source came to mind (from memory, not checked; search before dropping any): Repetitive Path, Internal Search, GA Tracking Parameters, Over 115 Characters, Outlinks To Localhost, High Crawl Depth. Click depth stays an overview figure, not a finding. Unsafe Cross Origin Links and Protocol-Relative Resource Links describe practices browsers now handle.

Exit criteria: same as v0.2.0, plus the Proposed rows have owner approval or move to the backlog.

## v0.4.0: content, images and share tags

About 4 issues from content and images, and up to 20 from share tags if the owner approves them.

| Area | Proposed rules | Notes |
| --- | --- | --- |
| Soft 404 | `SOFT_404` | A heuristic (status 200, no content or "not found" text). Google documents soft 404s. The rule text states it is a heuristic. Built ahead of this release on branch `up-1-second-signal` (19 Dec 2026), pending owner review: see [DECISIONS.md](DECISIONS.md). |
| Images | `IMAGE_CSS_BACKGROUND`, `IMAGE_MISSING_DIMENSIONS`, `IMAGE_INCORRECTLY_SIZED` | Google's image guidance says CSS images are not indexed. The last two are layout checks and need rendering; **Proposed**. |
| Share tags | `OG_*` and `X_CARD_*` rules (about 12 each in Screaming Frog) | **Proposed.** Sources are ogp.me and the X Cards docs, which are not search engine docs. Value for the AI readiness positioning is low. Build only if the owner asks. |

Exit criteria: same as v0.2.0.

## Decisions for the owner

1. **Server log analysis first?** *Decided 15 Dec 2026: no.* [ROADMAP.md](ROADMAP.md) and PRD section 10 name log analysis as the first module after v1, but the owner chose to build the rule releases first. Log analysis stays a post-v1 module and is not scheduled here.
2. **Score tolerance.** How far may the score of an unchanged site move between minor releases before the rubric weights must be re-approved? Recommended: any category weight change needs approval; a score shift alone does not, if the CHANGELOG states it.
3. **Reopen non-goals?** `CLAUDE.md` says do not reopen a settled decision without a concrete blocker. These need a yes or no: HTTPS checks and viewport (v0.3.0), share tags (v0.4.0), structured data validation, security headers, accessibility beyond the agent checks, PageSpeed, Search Console, AMP. Recommended: yes for HTTPS and viewport only; keep the rest as non-goals.
4. **Release order.** *Decided 15 Dec 2026: rules first.* Recommended order inside that: v0.2.0 first, because it needs no new capture and fills the largest gap.
5. **Threshold defaults.** Should the three defaults that differ from Screaming Frog's (title minimum, description maximum, image size) change? Recommended: no. They are review defaults with stated reasons.

## Not planned

The reasons below are from memory, not checked against live documents. Search before treating any row as final.

| Screaming Frog issue or group | Reason |
| --- | --- |
| Pixel width of titles and descriptions | No search engine publishes pixel limits. Google says it truncates by device width. |
| Readability, spelling, grammar, semantic similarity, low relevance | No search engine rule ties to these. Spelling and grammar tools exist but depend on language and dictionary, so results vary by site. Semantic similarity and low relevance need models, which crawl facts may not use. |
| Over 70 character H1 or H2, alt text over 100 characters, Same as H1 | No published source. |
| Lorem Ipsum Placeholder | No published source. Revisit if one is found. |
| AMP (16) | Low value for the positioning. Google publishes AMP guidance, so check it before reconsidering. |
| Broken bookmarks, old AJAX crawling scheme | Obsolete or needs a different crawl model. |
| High Carbon Rating | Not a search engine or standards matter. |
| The 129 v1 non-goal issues in SF_COVERAGE.md | PRD section 10. |

## Risks

- **Score churn.** More rules lower the score of most sites. Users who compare scores across versions see a drop that is not a regression. The CHANGELOG and the report footer must say which rule set produced the score.
- **Rule count is not quality.** Scrawly claims 250 or more checks ([COMPETITORS.md](COMPETITORS.md)). Adding rules without a source breaks "no invented rules". Stop at the sourced list.
- **Source drift.** Google changes its docs. Each rationale link needs a checked date, as the AI user-agent list has.
