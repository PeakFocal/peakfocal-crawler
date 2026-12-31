# Changelog

All notable changes to this project are recorded here. The format follows [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `SOFT_404` (response and links, warning): an indexable page answers 2xx, but its title or H1 reads as a "not found" message and its main content is short (`max_main_words`, 100 by default). It is a heuristic with English phrases only. When the main content was not measured, the URL is still reported on the message alone. Its evidence then carries a `confidence` item labelled "one signal", with the reason. The rule is not in the score, so scores do not change, but the finding count of a crawl can.
- The Issues screen lists the selected finding's URLs by path pattern, as the report does: the ten largest patterns with their counts.
- A redirect shows where it leads. The Details tab gives the final URL with its status and title, or says that the target was not fetched in this crawl, and the Redirects (3xx) view has target status and target title columns. The `urls` view gains three fields to filter on: `redirect_target_status`, `redirect_target_title` and `redirect_target_indexable`.

### Changed

- Path patterns: a one-segment path that reads as a slug (words joined by hyphens or underscores, any digit, or encoded characters) now groups as `/*`, so posts at the site root share a pattern; a plain page name such as `/about` keeps its own.
- The target of a redirect from a linked URL now has that URL's depth, so a trailing-slash redirect no longer uses up `max_depth`. Each further hop adds one. The target of an external URL that redirects is now checked for its status. A crawl of a site with redirects can fetch more URLs than before.
- `REDIRECT_TO_ERROR` reports a chain that stops at the hop limit as "too many redirects", not as the status of its last hop.

### Fixed

- A link is no longer reported as broken when its server answers 404 to HEAD but serves the page to GET (support.google.com does this). The status check is repeated with GET, as it already was for 403, 405 and 501.

## [0.2.0] - 2026-12-20

The first minor release after 0.1.0 ([docs/MINOR_RELEASES.md](docs/MINOR_RELEASES.md)).

### Added

- 24 rules, taking the catalogue from 61 to 85. Titles and descriptions: `TITLE_MULTIPLE`, `DESCRIPTION_MULTIPLE`. Headings: `HEADING_LEVEL_SKIPPED`. Canonicals: `CANONICAL_MISSING`, `CANONICAL_OUTSIDE_HEAD`, `CANONICAL_HTTPS_TO_HTTP`, `CANONICAL_TO_NONINDEXABLE`. Duplicates: `NEAR_DUPLICATE` (the near-duplicate groups the analysis already built). Robots rules: `NOFOLLOW`, `SNIPPET_RESTRICTED`, `PAGE_EXPIRY`, `NOIMAGEINDEX`, `NOTRANSLATE`. Redirects: `META_REFRESH_REDIRECT`, `INTERNAL_LINK_TO_REDIRECT`. Hreflang: `HREFLANG_NO_XDEFAULT`. robots.txt: `ROBOTS_TXT_UNREACHABLE`, `ROBOTS_TXT_SYNTAX`. Sitemap files: `SITEMAP_INVALID`, `SITEMAP_EMPTY`, `SITEMAP_NOT_IN_ROBOTS`, `SITEMAP_HTTP_URLS`, `SITEMAP_LASTMOD_INVALID`, `SITEMAP_TOO_MANY_URLS`. Each links the document it rests on ([docs/RULES.md](docs/RULES.md)).
- The fixture site has cases for 20 of them. The other four (`CANONICAL_HTTPS_TO_HTTP`, `SITEMAP_HTTP_URLS`, `SITEMAP_NOT_IN_ROBOTS`, `ROBOTS_TXT_UNREACHABLE`) are covered by unit tests, and the last also by an end-to-end test: they need an https site or a sitemap that robots.txt does not name.

### Changed

- **New shell: a rail of areas and a collapsible second column** ([docs/adr/0022-shell-rail-and-panel.md](docs/adr/0022-shell-rail-and-panel.md)). The left panel of views is now a second column next to a narrow rail of areas. The rail holds the Crawler and a locked Pro item that opens a static page about the paid edition (the page makes no network request and stores nothing; its Get Pro link opens the system browser). The column can be collapsed (Ctrl/Cmd+B), shown over the page by pointing at or focusing the rail, and the rail hidden too (Ctrl/Cmd+Shift+B) with a tab on the left edge to bring it back; a breadcrumb names the page while the column is hidden. The column is not kept open below 1100 px. The choice is saved on this computer (`localStorage`, key `peakfocal.shell.v1`). Views, counts, shortcuts and the Back button are unchanged; the three new shortcuts are in Help, Keyboard shortcuts. A build that wraps this front end can register more areas before the first render. The logo in the top bar now takes you back to the start screen, as the Close button does.
- **Crawl-file schema 7.** Two new columns: `page_fields.body_canonicals` and `sitemaps.truncated`. A 0.1.0 crawl file is upgraded when opened read-write; read-only opens report that an upgrade is needed, as for earlier schemas. Pages and sitemaps stored before schema 7 have NULL there, and the two rules that read them (`CANONICAL_OUTSIDE_HEAD`, `SITEMAP_TOO_MANY_URLS`) give no finding for them: not recorded is not the same as none found.
- The robots.txt parser lists the lines it ignores (`File.Problems`). Matching is unchanged.
- The rationale links were fetched again on 18 Dec 2026 and all returned 200.

### Scores

- **The AI Readiness score does not change.** None of the new rules is in the rubric, so their findings are counted beside the score (docs/RUBRIC.md). Rubric version 1 stays. The finding counts of a report do grow.

### Not built

Nine rules proposed in docs/MINOR_RELEASES.md were dropped because no search engine or standard document read for this release supports them: `H1_DUPLICATE`, `DESCRIPTION_TOO_SHORT`, `CANONICAL_AND_NOINDEX`, `SITEMAP_URL_BLOCKED`, `HREFLANG_NON_200`, `HREFLANG_NONCANONICAL`, `HREFLANG_NOINDEX_RETURN`, `HREFLANG_DUPLICATE_ENTRY`, `HREFLANG_LANG_MISMATCH`. `CANONICAL_SCHEME_MISMATCH` became `CANONICAL_HTTPS_TO_HTTP`: Google prefers https as canonical, so an http page naming its https address is not reported.

## [0.1.0] - 2026-12-15

The first release. Its scope and the tests behind each feature are in [docs/FEATURE_MATRIX.md](docs/FEATURE_MATRIX.md).

### Added

- The product is PeakFocal Crawler: the CLI is `peakfocal`, crawl files end in `.peakfocal`, environment variables start with `PEAKFOCAL_`, and the crawler identifies itself as `PeakFocal` with a page at https://peakfocal.com/bot. Nothing was released under the earlier name, Sitewise.
- The desktop app follows the PeakFocal brand guideline: new colours and type, the chameleon mascot, a splash screen, and empty states that say what starts the next crawl.

- Crawl engine: breadth-first spider, list and sitemap modes; scope by subdomains, host or folder; robots.txt respected by default, with an explicit "ignore and report" setting; limits on URLs, depth, response size (20 MB) and request time (30 s); 5 parallel requests by default with back-off on 429 and 503 and `Retry-After` honoured; manual redirects with every hop recorded and loops detected; external links checked for status only; documented URL normalisation; `local` and `strict` network policies applied to the fetcher and every renderer subrequest; HTTP basic auth, proxy and custom headers with secrets kept in memory only.
- One SQLite crawl file per crawl (`.peakfocal`) holding the frontier, so a crawl pauses, resumes and survives a crash or kill.
- Data per URL: status, content type, size, timing, depth, indexability and its reason, title, description, headings, canonicals, meta robots and `X-Robots-Tag`, links with anchors and rel, hreflang, pagination, images, structured-data presence and parse errors, word count and content hash.
- Analysis: exact and near duplicates, redirect and canonical chains, inlinks and orphans, sitemap comparison both ways, hreflang reciprocity.
- JavaScript rendering with an installed Chrome, Chromium or Edge, or a downloaded `chrome-headless-shell` after consent (`peakfocal browser`); off by default; per-field raw versus rendered diff, console errors, failed and blocked requests, timing, accessibility tree and screenshot.
- Agent-native features: page records with per-field provenance, main-content Markdown, the non-rendering view, Markdown negotiation probe and parity, token estimates (labelled as estimates), accessibility-tree checks, the AI bot access matrix from an editable data file, usage-preference signals, the llms.txt check and draft generator, the Markdown corpus and NDJSON exports.
- Findings: a catalogue of deterministic rules, each linked to published documentation, with configurable thresholds; generated rule documentation (docs/RULES.md).
- The AI Readiness Audit: a 0 to 100 score from deterministic findings in four categories, checks that could not run reported as not assessed, and a Markdown and self-contained HTML report.
- The crawl overview: the desktop app opens a crawl on an Overview (score, pages crawled, broken URLs, indexable share, the issues to fix first, site health, score by category, click depth), and the same overview opens the exported Markdown and HTML report ("Crawl report", eight sections).
- Copy AI prompt: a button on the Overview and Report screens copies a prompt to paste into Claude Code or ChatGPT together with the exported report, so the assistant can work through the findings.
- Optional inferred assessments (off by default, bring your own Anthropic API key), stored apart from findings and never part of the score.
- Preview features (the decision on them is planned for 0.1.1): Markdown output from `findings`, the findings-only `diff` of two crawl files, URLs grouped by path pattern, and `--fail-on` on `crawl` and `findings`.
- CLI (`peakfocal`): `crawl`, `resume`, `query`, `export` (CSV, XLSX, NDJSON, Markdown corpus), `findings`, `browser`, `mcp`, `report`, `assess`, `diff` and `version`; `--json` output and exit codes 0 to 3.
- MCP server (`peakfocal mcp`) on stdio with six tools: `crawl_start`, `crawl_status`, `query`, `get_page`, `get_findings`, `export_report`; network policy `strict` by default.
- Desktop app (Wails v3, React): start screen, new-crawl settings with profiles, workspace with a virtualised grid, URL inspector, issues, raw versus rendered, agent view, AI access audit, report preview, site structure and duplicates; file association for crawl files; an update check that can be turned off.
- Packaging: CLI archives with SHA-256 checksums for macOS, Windows and Linux on amd64 and arm64 (`make release-cli`); desktop installers (macOS universal `.dmg`, Windows NSIS installers for x64 and arm64 with the WebView2 bootstrapper, Linux AppImage, `.deb` and `.rpm`) built by a release workflow when a `v*` tag is pushed; signing and notarisation steps that switch on when their secrets exist.
- Documentation: user guide (docs/user/), MCP setup, rules reference, AI Readiness rubric, feature matrix, contributing and security policies.