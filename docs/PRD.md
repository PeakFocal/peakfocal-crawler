# PRD: agent-native SEO crawler and toolkit (v1)

20 November 2026 · derived from `docs/HANDOFF.md` sections 2, 7 to 11, 15 and 17

This document says what v1 of the open-source tool must do, for whom, and how well. `docs/HANDOFF.md` remains the source of truth; where this PRD adds something the handoff does not say, the addition is marked **Proposed** and repeated in section 12 as a question for the owner. The product is **Sitewise** (decided 21 Nov 2026); `sitewise` is the binary name and "Sitewise Crawler" is this open-source tool. The single-brand decision and the comparison of the free crawler, the Chrome extension and the later hosted service are in `docs/SITEWISE_MODELS.md`.

Pricing, service packages and go-to-market are not in this document.

## 1. Summary

The product is an open-source website crawler and SEO/AEO toolkit that people and AI agents both operate. One Go engine serves a CLI, an MCP server and a desktop app. It combines technical SEO crawling, JavaScript rendering and a set of deterministic checks for how AI crawlers and browsing agents see a site.

v1 is done when a user can crawl a site, read evidence-backed findings, get a reproducible AI Readiness score and report, and do all of it from a terminal, from an agent over MCP, or from a desktop app installed on macOS, Windows or Linux.

The tool has two jobs for its owner. It must be useful on its own to anyone who installs it, with no account, no paid service and no LLM. It is also the diagnosis and verification engine for a fixed-scope implementation service; section 8 lists what that requires of the product.

## 2. Users

| User | What they need | Primary interface |
| --- | --- | --- |
| Developer or technical marketer | Crawl a site from a script or CI, get machine-readable results, fail a build on regressions | CLI |
| Coding agent (Claude Code and similar) | Start a bounded crawl, read one page in several representations, pull findings with evidence, then act in a repository | MCP server |
| SEO professional | A capable crawler with a familiar grid, filters, exports and a raw-versus-rendered view | Desktop app |
| Agency or consultant | Repeatable audits across client sites, a report a non-specialist can read, proof that a fix landed | CLI and report; desktop later |

The agent is a first-class user, not an integration. Because CLI and MCP ship before the desktop app, every capability reaches them first.

## 3. Product principles

These are section 2 of the handoff, restated as tests a feature must pass.

1. Crawl facts are deterministic and reproducible. An LLM never produces one.
2. CLI and MCP output is machine-readable and bounded in size.
3. No interface contains crawl or analysis logic.
4. Everything except inferred assessments works with no account, no key and no paid service.
5. Any LLM use is optional and bring-your-own-key.
6. Every finding names the URL, the evidence, the rule and a fix.
7. Scope is explicit, rate limits are on, robots.txt is respected by default.
8. Measured signals and inferred assessments are never mixed, and neither is presented as predicting rankings or AI citations.
9. Data stays on the user's machine. No telemetry.

## 4. v1 scope by phase

Each phase ends in something runnable and has the exit criteria in section 13 of the handoff. Priorities in section 5 refer to these phases.

| Phase | What a user can do at the end |
| --- | --- |
| 0. Foundation | Nothing user-facing. CI is green on three operating systems and a chromedp spike renders one fixture page and leaves no process behind. |
| 1. Crawler and CLI | Crawl a site from the CLI, pause, kill and resume it, query rows and export CSV and NDJSON |
| 2. Rendering and analysis | Render JavaScript pages, compare raw with rendered, list findings from the first 40 rules, manage the browser |
| 3. Agent-native interfaces | Get Markdown per page, run the AI access checks, and drive everything from an agent over six MCP tools |
| 4. AI Readiness Audit | Get a 0 to 100 score and a Markdown or HTML report; optionally add LLM-inferred assessments |
| 5. Desktop app | Configure, run, pause, save, reopen and export a crawl without a terminal |
| 6. Packaging and release | Install from a signed-ready installer or download a CLI binary from a tagged GitHub release |

## 5. Features and priorities

**P0** is required for v1. **P1** is in v1 but is what the handoff calls lower priority; it may slip to the end of v1 and never blocks a phase. **Proposed** items are not in the handoff, carry no priority and gate no phase until the owner approves them.

The tables summarise. Where the handoff gives more detail for a feature (defaults, wait strategy, flags), the handoff's detail applies. Where the handoff's roadmap names no phase for a feature, the phase shown is this PRD's placement.

### 5.1 Crawling

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| C1 | Breadth-first crawl from a start URL, following internal links | P0 | 1 |
| C2 | Scope: whole site with subdomains, this host only, or this folder only | P0 | 1 |
| C3 | List mode and sitemap mode (XML sitemap or sitemap index) | P0 | 1 |
| C4 | robots.txt respected by default; ignore-but-report as an explicit setting that the report records | P0 | 1 |
| C5 | Limits: maximum URLs, maximum depth, include and exclude regex | P0 | 1 |
| C6 | Speed: 5 parallel requests by default, optional URLs-per-second cap, back-off on 429 and 503, `Retry-After` honoured | P0 | 1 |
| C7 | User agent presets, a custom string, custom request headers | P0 | 1 |
| C8 | Redirects followed manually, each hop recorded, loops detected, 10 hops at most | P0 | 1 |
| C9 | Pause, resume, stop, and resume after a restart or crash | P0 | 1 |
| C10 | External links checked for status only | P0 | 1 |
| C11 | URL normalisation with every rule documented and tested; query strings kept as-is by default, with optional stripping of named tracking parameters | P0 | 1 |
| C12 | Network policy with `local` and `strict` presets, applied to the fetcher and to every renderer subrequest | P0 | 1 (fetcher), 2 (renderer) |
| C13 | Limits on response size (20 MB) and request time (30 seconds) | P0 | 1 |
| C14 | HTTP basic auth, proxy, cookies on or off | P1 | 1 or later |

### 5.2 Data captured per URL

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| D1 | Status code, content type, size, response time, depth, final URL | P0 | 1 |
| D2 | Indexability and its reason | P0 | 1 |
| D3 | Title, meta description, H1 to H6, canonical (HTML and header), meta robots, `X-Robots-Tag` | P0 | 1 |
| D4 | Internal and external links with anchor text, rel attributes and position | P0 | 1 |
| D5 | Hreflang from HTML, headers and sitemaps; pagination links | P0 | 2 |
| D6 | Images with alt text, dimensions, and file size where available | P0 | 2 |
| D7 | Structured data blocks (JSON-LD, microdata and RDFa types): presence and parse errors only | P0 | 2 |
| D8 | Word count and content hash | P0 | 1 |

### 5.3 Analysis

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| A1 | Exact duplicates of titles, descriptions, H1s and content | P0 | 2 |
| A2 | Redirect chains and canonical chains | P0 | 2 |
| A3 | Inlink counts and orphan URLs | P0 | 2 |
| A4 | Sitemap comparison in both directions | P0 | 2 |
| A5 | Hreflang reciprocity | P0 | 2 |
| A6 | Near-duplicate content by SimHash | P1 | 2 or later |

### 5.4 JavaScript rendering

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| R1 | Render modes Off (default) and All | P0 | 2 |
| R2 | Browser provisioning in four steps: configured path, installed browser, cached `chrome-headless-shell`, consented download over HTTPS only. Where no Linux arm64 build is published, fall back to the system Chromium and say so. | P0 | 2 |
| R3 | Render pool: one browser, 4 tabs by default, a fresh context per page, the wait strategy in section 8 of the handoff | P0 | 2 |
| R3a | Render defaults: mobile viewport (412 by 732) with desktop as an option; images, fonts and media blocked; subresources respect robots.txt and the network policy; `--no-sandbox` only behind an explicit flag | P0 | 2 |
| R4 | Rendered values of every raw field, stored beside the raw values with a source flag | P0 | 2 |
| R5 | Per-field diff: title, description, canonical, meta robots, H1, links, word count | P0 | 2 |
| R6 | Console errors, failed and blocked requests, render timing | P0 | 2 |
| R7 | Accessibility tree capture | P0 | 2 |
| R8 | A render failure recorded as a failure with a reason, never as an empty page | P0 | 2 |
| R9 | No Chromium process left behind after a stop or a crash | P0 | 2 |
| R10 | Auto mode: render only pages that look script-built | P1 | 2 or later |
| R11 | Screenshot | P1 | 2 or later |

### 5.5 Agent-native capabilities

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| G1 | Structured page record with per-field provenance (raw HTML or rendered DOM) | P0 | 3 |
| G2 | Main-content Markdown extraction, recording method, version and a low-confidence flag | P0 | 3 |
| G3 | Non-rendering view: what exists only after JavaScript | P0 | 2 (data), 3 (view) |
| G4 | Markdown negotiation probe: `Accept: text/markdown`, `Vary: Accept`, `.md` twin, alternate link | P0 | 3 |
| G5 | Markdown parity between a site-served version and the HTML main content | P0 | 3 |
| G6 | Token weight estimates for raw HTML, rendered text and Markdown, labelled as estimates | P0 | 3 |
| G7 | Accessibility-tree checks: unnamed interactive elements, unlabelled fields, click handlers on non-interactive elements | P0 | 3 |
| G8 | AI bot access matrix from an editable user-agent data file with a source URL and checked date per entry | P0 | 3 |
| G9 | Usage-preference signals: `Content-Signal` and `Content-Usage`, in robots.txt and headers | P0 | 3 |
| G10 | llms.txt check (exists, well formed, every linked URL returns 200 and is indexable) and draft generator; severity is notice only | P0 | 3 |
| G11 | Markdown corpus export and NDJSON of page records | P0 | 3 |
| G12 | Crawl as an AI bot, sampled, labelled indicative | P1 | 3 or later |

### 5.6 Findings, score and report

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| F1 | Finding schema with the twelve fields in section 10 of the handoff | P0 | 2 |
| F2 | First 40 deterministic rules, each with a linked rationale and positive and negative tests | P0 | 2 |
| F3 | About 60 rules in one catalogue file that also generates the rule documentation | P0 | 4 |
| F4 | Configurable thresholds, presented as defaults and not as facts | P0 | 2 |
| F5 | One reproducible 0 to 100 score from deterministic findings in four categories, with a published rubric | P0 | 4 |
| F6 | A check that could not run counts as not assessed | P0 | 4 |
| F7 | Report in Markdown and self-contained HTML, with the seven sections in the handoff | P0 | 4 |
| F8 | Inferred assessments: off by default, bring-your-own-key, cited, schema-validated, recording provider, model and prompt version, shown in their own section, no effect on the score | P0 | 4 |
| F9 | One LLM provider adapter behind a provider interface | P0 | 4 |
| F10 | **Proposed.** Markdown output from the `findings` command | Proposed | 2 |
| F11 | Findings-only diff of two crawl files: resolved, new, unchanged and not rechecked. Built; pending the owner's review of branch `up-3-diff` (section 12, question 1, stays open until then) | Built, owner review pending | 4 |
| F12 | **Proposed.** A finding's URLs grouped by shared path pattern | Proposed | 4 |

### 5.7 Exports

| ID | Feature | Priority | Phase |
| --- | --- | --- | --- |
| E1 | CSV and NDJSON | P0 | 1 |
| E2 | XLSX with a streaming writer | P0 | 2 (the handoff assigns no phase) |
| E3 | Markdown corpus | P0 | 3 |

## 6. Interfaces

All three interfaces call `internal/service` and nothing below it.

### 6.1 CLI

The handoff asks the PRD to confirm the command names. They are confirmed as the handoff proposes them. One command, `diff`, is this PRD's addition (F11): built, and pending the owner's review.

| Command | Purpose | Phase |
| --- | --- | --- |
| `sitewise crawl <url>` | Run a crawl. Flags for scope, limits, speed, render mode, user agent, config file and output path. | 1 |
| `sitewise resume <file>` | Resume a paused or interrupted crawl | 1 |
| `sitewise query <file>` | Rows from a view with filter, sort, fields, offset and limit | 1 |
| `sitewise export <file>` | CSV, XLSX, NDJSON or the Markdown corpus | 1 |
| `sitewise findings <file>` | List findings by severity and category | 2 |
| `sitewise browser` | Detect, install or remove the managed Chromium | 2 |
| `sitewise mcp` | Start the MCP server on stdio | 3 |
| `sitewise report <file>` | Markdown or HTML audit report | 4 |
| `sitewise diff <before> <after>` | Findings resolved, new, unchanged and not rechecked between two crawl files (F11) | 4 |
| `sitewise version` | Version and build info | 1 |

Requirements for every command:

- `--json` prints machine-readable output only. Progress goes to stderr.
- Exit codes: 0 success, 1 runtime error, 2 usage error, 3 findings at or above `--fail-on <severity>`.
- `--fail-on` is accepted by `crawl` and `findings`. **Proposed**; the handoff does not say which commands take it.
- The CLI reads the same TOML profiles and writes the same crawl files as the desktop app.

### 6.2 MCP server

Six tools on local stdio: `crawl_start`, `crawl_status`, `query`, `get_page`, `get_findings`, `export_report`.

- Every tool has a JSON schema, paginates and caps its response size.
- `crawl_start` needs an explicit target, returns a crawl ID at once and is bounded by default limits. Long jobs are asynchronous.
- `get_page` returns one representation per call: `metadata`, `markdown`, `raw`, `rendered`, `diff`, `accessibility_tree` or `links`.
- The network policy preset is operator configuration, never a tool argument.
- No shell, no arbitrary code, and no tool that changes the audited site.

Acceptance: an external agent using only MCP can start a crawl of the fixture site, inspect a page in every representation, retrieve findings and export results.

### 6.3 Desktop app

A Wails v3 app with a React front end, built in Phase 5.

- Screens: start screen with recent crawls; new-crawl settings with saved profiles; workspace with section navigation, grid and URL inspector; findings; raw-versus-rendered comparison; agent view; AI access audit; report preview.
- The grid holds only the visible window. Sorting, filtering and paging happen in Go.
- Crawled HTML is shown as escaped text. The webview loads only bundled assets.
- Dark theme by default. The layout is original and copies no commercial crawler.
- Saved profiles, exports and a file association for crawl files.

### 6.4 Packaging and release

Phase 6 delivers installers for every platform (`.dmg`, NSIS `.exe`, AppImage, `.deb`, `.rpm`), CLI archives with checksums, a tag-driven release workflow, signing steps behind secrets, an update check for the desktop app that the user can turn off, user documentation and the tested feature matrix.

## 7. Findings model

A finding is the unit every interface reports. Its fields are `id`, `category`, `severity`, `kind`, `urls`, `observed`, `evidence`, `rule`, `why`, `fix`, `validate` and, for inferred findings only, `confidence`.

Rule categories: response and links; indexability; on-page; canonicals and international; images; sitemaps; JavaScript; structured data; AI access.

Rules for rules:

- No invented rules. Each links to a search engine's documentation or a published standard.
- Each has positive and negative test cases.
- Severity is `error`, `warning` or `notice`. llms.txt findings are notice only.
- No finding states that a robots.txt setting guarantees inclusion, exclusion, training behaviour or citation by any AI provider.

The score covers four categories only: AI crawler access, content extractability, structured data and internal discoverability. The report must say that the audit is the product's own diagnostic framework and predicts neither rankings nor citations.

## 8. Requirements that come from the service

Section 17 of the handoff explains that a fixed-scope implementation service runs on this engine. Nothing service-specific is built here, but five product requirements follow, and they are why some quality bars are strict.

| ID | Requirement | Why the service needs it | Where it lands |
| --- | --- | --- | --- |
| S1 | The report is readable by a non-specialist: a summary first, each finding with a plain-language `why`, example URLs and evidence | The report is sent to prospects and clients | F7 |
| S2 | `fix` and `validate` are precise enough to paste into a ticket or pull request. `validate` is a condition a re-crawl can check. | Fixes are delivered as pull requests | F1, F2 |
| S3 | Two crawls of an unchanged site give identical exports apart from timestamps | A re-crawl is the proof that work was done | Section 9 |
| S4 | The `strict` network policy exists and is tested from Phase 1 | A hosted audit page will reuse the engine | C12 |
| S5 | The product name lives in one constants file and stays out of package paths where practical | The name is the trademarked asset; the code is Apache-2.0 | Phase 0 |

One rule runs the other way. The handoff says the service does not depend on withholding audit findings, so the open tool must stay useful on its own. This PRD reads that as: no finding, rule or report section is held back for the service.

The three features this PRD adds (F10 and F12 **Proposed**, F11 built and pending review) exist for the same reason. A sprint needs a shareable findings list before Phase 4, a before-and-after list at its end, and a way to count one template fault as one fix.

## 9. Quality bars

| Area | Target |
| --- | --- |
| Raw crawl throughput | At least 100 URLs per second on the fixture server with 10 workers |
| Memory | Under 1 GB at 1,000,000 URLs, excluding Chromium |
| Windowed query | Under 300 ms for a sort or filter on an indexed column at 1,000,000 rows |
| Open a crawl file | Under 1 second to first results at any size |
| Crash safety | At most 2 seconds of results lost when the process is killed |
| Cancellation | Everything stops within 2 seconds of the crawl context being cancelled |
| Desktop cold start | Window visible in under 1.5 seconds |
| Grid scrolling | 60 frames per second on a 1,000,000-row crawl file |
| Installer size | Under 40 MB per platform |
| Determinism | Two crawls of the fixture site produce identical exports apart from timestamps; two reports from one crawl file produce the same score |
| Tests | Every package ships tests with its code; every rule has positive and negative cases; integration tests never touch a third-party site |

No claim of parity with a commercial crawler is made without the tested feature matrix that Phase 6 produces.

## 10. Non-goals for v1

- Custom extraction (CSS, XPath or regex into columns).
- Structured data validation against schema.org or search-engine requirements.
- Server log file analysis. This is the first module after v1.
- Integrations: Search Console, Analytics, PageSpeed Insights, CMS platforms, issue trackers, rank trackers.
- Scheduled crawls and crawl-to-crawl comparison. F11 is a narrow exception, if approved.
- Internal link scoring and crawl visualisations.
- General accessibility, security-header or performance audits beyond the agent-facing checks.
- Measuring actual AI-search visibility or citations.
- Any tool that writes to or changes a customer's website.
- The hosted audit service, team workspaces, billing, hosted MCP or API.
- Forms-based authentication, cloud storage, mobile apps.
- An ORM, a migration framework or a crawling framework.

## 11. Decisions

Settled, recorded as ADRs and not reopened: Go throughout; Wails v3 with React and TypeScript; chromedp; the installed browser or a downloaded `chrome-headless-shell`, never bundled; one SQLite file per crawl with `modernc.org/sqlite`; the frontier in the database; windowed queries only; core builds with `CGO_ENABLED=0`; macOS, Windows and Linux; the five installer formats; Apache-2.0; interface order; optional LLM use; one deterministic score; six MCP tools.

Open, with the default until the owner decides:

| Decision | Default |
| --- | --- |
| Product name, binary name, domain | Decided: Sitewise, binary `sitewise`, sitewise.tools. Domain registration and trademark checks still open; name kept in one constants file |
| Go module path | `github.com/cnu/sitewise` |
| First LLM provider adapter | Interface defined in Phase 4; owner picks one adapter |
| Scoring rubric weights | Proposed in Phase 4 with a rationale; owner approves |
| List of AI user agents | Verified against vendor documentation at build time; shipped as a data file |
| Code signing | Unsigned builds; signing steps in CI behind secrets |
| Hosted audit service | Out of scope; only the network policy is built |
| MCP SDK, HTML-to-Markdown converter, main-content extractor | Chosen in Phase 0, each with an ADR |

## 12. Questions on the handoff

These are the points in the handoff that are unclear or pull against each other. Each has a recommended answer. Question 3 needs an answer before Phase 0; the rest can wait for the phase they affect.

1. **Proof of work against the comparison non-goal.** Section 17 says before and after must be provable; section 15 excludes crawl-to-crawl comparison. Recommended: approve F11, a findings-only diff, and leave full comparison post-v1.
2. **The report is a sales asset but ships in Phase 4.** This is a tension with the service's timing, not a contradiction inside the handoff. The interface order in section 3 is settled. Recommended: keep the order and approve F10, Markdown output from `findings` in Phase 2.
3. **Where the repository lives.** Step 5 of section 1 says to write `CLAUDE.md` at the repository root. This folder already has a `CLAUDE.md` for the business-plan review and is not a Git repository. Recommended: create the tool in its own repository and copy `docs/` into it; do not overwrite the existing file.
4. **Global or per-host concurrency.** Section 7 says 5 parallel requests; section 12 says 5 per host; section 5 says 5 workers plus a per-host slot. Recommended: 5 workers in total and a per-host cap of 5, both configurable, so the 10-worker throughput bar is a setting, not the default.
5. **Network policy default for MCP.** Section 12 gives `local` as the default for CLI and desktop. MCP is a CLI subcommand, so `local` arguably already applies. An agent may take a crawl target from untrusted content. Recommended: MCP defaults to `strict`, and the operator switches to `local` in configuration.
6. **How a crawl ID maps to a crawl file.** `crawl_start` returns an ID; the CLI works on file paths. Recommended: the operator configures a data directory, the ID is the file's base name, and MCP tools can open any crawl file in that directory, including ones the CLI wrote.
7. **What the score leaves out.** The four score categories do not name response, on-page or image findings. Whether broken internal links count under "internal discoverability" is left to the rubric, which is open. Recommended: settle it in the rubric, name the score "AI Readiness" everywhere, and show a separate count of technical findings beside it.
8. **One finding, many URLs.** The schema gives a finding a `urls` list, so a rule that fires on 400 pages is one finding. Recommended: confirm that reading, and approve F12 so the list groups by path pattern.
9. **Which interfaces check for updates.** Section 12 allows an optional update check and section 14 describes one for the desktop app only. Recommended: the CLI never checks; the desktop app checks with a visible setting, and the documentation says so.
10. **XLSX has no phase.** Recommended: Phase 2, with the findings export.
11. **No hours or dates.** The handoff has exit criteria per phase but no estimate. The independent review (`04_independent_review.md`, sections 5.5 and 6) says not to start the plan's internal platform before its day-150 gate. Applying that to this tool is my reading; the review predates the handoff. Recommended: the owner sets a weekly hour cap, Phases 0 to 4 run beside the first sprints, and Phases 5 and 6 wait for that gate.
12. **Which commands take `--fail-on`.** Section 11 defines exit code 3 but names no command. Recommended: `crawl` and `findings`, as section 6.1 of this PRD assumes.
