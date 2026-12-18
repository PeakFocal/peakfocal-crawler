# Roadmap and milestones

Draft written 22 Nov 2026 from `docs/HANDOFF.md` section 13 and the phase and priority columns in `docs/PRD.md` section 5. Phase numbers match both. Feature IDs (C1, D1, R1, G1, F1, E1 ...) are the PRD's.

**Rules.** One phase at a time. Do not start a phase before the previous one meets its exit criteria. At the end of each phase print this checklist with pass or fail and stop for review. P1 items may slip to the end of v1 and never block a phase. Items marked **Proposed** need the owner's approval first (PRD section 12).

No hours or dates are set: the handoff gives exit criteria, not estimates (PRD section 12, question 11). The owner decides the weekly hour cap. Per the independent review, Phases 0 to 4 can run beside the first customer work; Phases 5 and 6 wait for the day-150 gate in `04_independent_review.md` (that file is not in this pack; ask the owner).

## Phase 0: Foundation

Builds: repository, Go module, CI on macOS, Windows and Linux, lint, the fixture site server, ADRs, the three unpinned library choices (MCP SDK, HTML-to-Markdown converter, main-content extractor, each with an ADR), and a chromedp spike.

- [ ] Repository created and `docs/` copied in; owner answered PRD question 3 (where the repository lives), the Go module path and the GitHub org
- [ ] Product name in one constants file
- [ ] CI green on macOS, Windows and Linux, including a `CGO_ENABLED=0` cross-compile of `cmd/sitewise`
- [ ] Lint clean (`golangci-lint`)
- [ ] Fixture site in `testdata/` with every case in handoff section 14
- [ ] Three library ADRs written
- [ ] chromedp spike renders one fixture page on all three operating systems and leaves no process behind

## Phase 1: Crawler and CLI

Builds: URL normalisation, fetcher, robots.txt, network policy, frontier in SQLite, scheduler, workers, politeness, parser, sitemaps, redirects, pause and resume. CLI `crawl`, `resume`, `query`, `export` (CSV, NDJSON), `version`.

- [ ] C1 to C13 working (C12 for the fetcher; renderer part in Phase 2); C14 is P1
- [ ] D1 to D4 and D8 captured
- [ ] E1 CSV and NDJSON export
- [ ] `--json` machine output, exit codes 0, 1, 2, 3, `--fail-on` (Proposed placement: `crawl` and `findings`)
- [ ] Bounded crawl of the fixture site gives deterministic JSON (URLs, status, titles, descriptions, headings, canonicals, indexability, links)
- [ ] Kill mid-crawl, resume, finish with no duplicate URLs
- [ ] At least 100 URLs per second on the fixture server with 10 workers
- [ ] `strict` network policy exists and is tested from this phase

## Phase 2: Rendering and analysis

Builds: browser provisioning, render pool, raw and rendered storage, per-field diff, console and network capture, accessibility tree, images, structured data parsing, duplicates, analysis pass, finding schema and the first 40 rules. CLI `findings`, `browser`.

- [ ] R1 to R9 (R10 auto mode and R11 screenshot are P1)
- [ ] D5 to D7 (hreflang, images, structured data presence and parse errors)
- [ ] A1 to A5 (A6 SimHash is P1); G3 data (what exists only after JavaScript)
- [ ] F1 finding schema (twelve fields), F2 first 40 rules each with a linked rationale and positive and negative tests, F4 configurable thresholds
- [ ] E2 XLSX with a streaming writer
- [ ] F10 Markdown output from `findings` (**Proposed**)
- [ ] Fixture JavaScript pages produce correct rendered fields and diffs
- [ ] No Chromium process survives a stop or a crash (rendering tests behind the `chrome` build tag)

## Phase 3: Agent-native interfaces

Builds: Markdown extraction, structured page record, Markdown negotiation probe, token weights, AI bot matrix, usage-preference signals, llms.txt check and generator, Markdown corpus export, and the MCP server with six tools.

- [ ] G1 to G11 (G12 crawl as an AI bot is P1)
- [ ] E3 Markdown corpus
- [ ] AI user-agent list shipped as an editable data file, verified against vendor docs with source URL and checked date per entry
- [ ] MCP tools `crawl_start`, `crawl_status`, `query`, `get_page`, `get_findings`, `export_report`: JSON schemas, pagination, response caps, async `crawl_start`, operator-set network policy
- [ ] An external agent using only MCP can start a crawl of the fixture site, inspect a page in every representation, get findings and export results; MCP integration tests pass

## Phase 4: AI Readiness Audit

Builds: scoring rubric, rules to about 60, Markdown and HTML reports, the optional LLM provider interface with one adapter, inferred assessments. CLI `report`.

- [ ] F3 about 60 rules in one catalogue file that also generates rule docs
- [ ] F5 reproducible 0 to 100 score in four categories with a published rubric; owner approved the rubric and weights
- [ ] F6 checks that could not run count as not assessed
- [ ] F7 report (Markdown and self-contained HTML, seven sections, readable by a non-specialist)
- [ ] F8 and F9 inferred assessments: off by default, bring-your-own-key, one provider adapter chosen by the owner, never in the score
- [ ] F11 findings-only diff and `sitewise diff` (built, pending the owner's review of branch `up-3-diff`); F12 grouping by path pattern (**Proposed**)
- [ ] Two runs on one crawl file give the same score and report; with no API key everything except the inferred section works

## Phase 5: Desktop app

Builds: Wails v3 shell and React front end, all screens, windowed grid, exports, profiles, file association. Scaffold with `wails3 init`.

- [ ] Screens: start, new-crawl settings with profiles, workspace, findings, raw versus rendered comparison, agent view, AI access audit, report preview (the last three have no mockup yet; show designs for review first)
- [ ] Grid holds only the visible window; sorting, filtering and paging in Go; stats events at most 4 per second
- [ ] Webview loads only bundled assets; crawled HTML shown as escaped text
- [ ] A non-CLI user can configure, run, pause, save, reopen and export a crawl
- [ ] 60 frames per second scrolling on a 1,000,000-row crawl file; window visible in under 1.5 seconds

## Phase 6: Packaging and release

Builds: installers for all platforms, signing steps behind secrets, tag-driven release workflow, update check, documentation, the feature matrix.

- [ ] `.dmg`, NSIS `.exe`, AppImage, `.deb`, `.rpm`, each under 40 MB; CLI archives with checksums for macOS, Windows and Linux on amd64 and arm64
- [ ] Pushing a `v*` tag publishes everything to a GitHub release
- [ ] Unsigned builds work; signing steps present behind secrets
- [ ] Update check in the desktop app only, with a visible setting to turn it off
- [ ] Each installer installed and launched on a clean machine
- [ ] User documentation and the tested feature matrix; no parity claim against a commercial crawler without the matrix

## After v1 (not part of this build)

Server log analysis for AI bot activity, crawl-to-crawl comparison, scheduled crawls, custom extraction, structured data validation, Search Console and analytics integrations, agent-discovery checks, a hosted audit service. See `docs/SITEWISE_MODELS.md` for how the free crawler, the Chrome extension and a later hosted service fit together.
