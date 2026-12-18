# Changelog

All notable changes to this project are recorded here. The format follows [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- The findings-only `diff` of two crawl files is complete and no longer a preview. A finding is resolved only when the later crawl checked the same rule on the same URL the same way. More cases are now reported as not rechecked, with the reason: an interrupted re-run of the rules, a changed threshold, a page that no longer answers 200 or with HTML, robots.txt ignored or unreadable, no sitemap read, list mode for orphan pages, and llms.txt without an answer.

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