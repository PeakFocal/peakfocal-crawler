# Claude Code handoff: agent-native SEO crawler and toolkit

Nov 20, 2026 · @Srinivasan Rangarajan

This is the single source of truth for building an open-source, agent-native SEO crawler in Go, with a CLI, an MCP server and a desktop app on one shared engine. It merges the earlier strategy brief, the technical build pack and the review of both. Where they disagreed, this document is the resolution.

## 1. How to use this handoff

Claude Code: read this whole document, then produce the planning documents below and stop for review before writing application code.

1. Save this document in the repository as `docs/HANDOFF.md`. Treat it as read-only context.
2. Write `docs/PRD.md`: users, v1 scope, feature list with priorities, quality bars and non-goals, all derived from sections 2, 7 to 11 and 15.
3. Write `docs/ARCHITECTURE.md` from sections 5, 8 and 12, and one architecture decision record per row of section 3 under `docs/adr/`.
4. Write `docs/ROADMAP.md` from section 13, with an acceptance checklist per phase.
5. Write `CLAUDE.md` at the repository root from section 16.
6. Stop. Present the four documents and a list of anything in this handoff that is unclear or contradictory.
7. After approval, begin Phase 0. Work one phase at a time. At the end of each phase, print its checklist with pass or fail and wait.

Section 3 lists decisions that are settled. Do not reopen them. Section 4 lists what is still open; ask before assuming an answer there.

The product is named **Sitewise** (decided 21 Nov 2026; see `docs/SITEWISE_MODELS.md` for the single-brand decision and the three-tier comparison). In this document `sitewise` is the binary name and `Sitewise Crawler` is the name of this open-source tool. It is still kept in one constants file so a rename stays one change.

## 2. Product summary and principles

The product is an open-source website crawler and SEO/AEO intelligence toolkit that people and AI agents can both operate. It combines traditional technical SEO crawling with JavaScript rendering, structured extraction, and checks for how AI crawlers and browsing agents see a site.

One engine serves three interfaces: a CLI, an MCP server and a desktop app. CLI and MCP ship first. The desktop app is an important interface but does not define the product.

**Users**

- Developers and technical users who automate with a CLI and coding agents.
- SEO professionals who want a capable crawler with a familiar grid, filters and exports.
- Agencies that need repeatable audits across many client sites.

**Principles**

1. **Reliable data before AI interpretation.** Crawl results are deterministic, inspectable and reproducible. An LLM may interpret findings but never produces crawl facts.
2. **Agent-native.** CLI and MCP are first-class interfaces with machine-readable output.
3. **One engine, several interfaces.** No interface reimplements crawl logic.
4. **Useful open source.** Core crawling and audit findings work with no account, no paid service and no LLM.
5. **Provider-neutral AI.** Any LLM analysis is optional and bring-your-own-key.
6. **Evidence-backed findings.** Every issue links to the affected URL, the evidence, the detection rule and a suggested fix.
7. **Safe and polite by default.** Explicit scope, rate limits and robots.txt compliance.
8. **No false promises.** Measurable technical signals are kept separate from inferred assessments, and neither is presented as predicting rankings or AI citations.
9. **Local first.** All data stays on the user's machine. No telemetry.

## 3. Decisions already made

These choices are settled. Record each as an ADR and do not reopen them without a concrete blocker.

| Area | Decision | Reason |
| --- | --- | --- |
| Language | Go for the whole engine, CLI and MCP server | Owner knows Go; goroutines suit a crawler; single static binaries |
| Desktop framework | Wails v3 (stable since 26 Oct 2026) with a React and TypeScript front end | Go equivalent of Tauri: Go back end, OS webview, small installers, built-in packaging |
| Browser control | chromedp, driving headless Chromium over the DevTools Protocol | Pure Go, actively maintained. Not Playwright (the Go port needs a bundled Node.js driver) and not Rod (no tagged release since v0.116.2). |
| Browser binary | Use the installed Chrome, Chromium or Edge; otherwise download `chrome-headless-shell` from Chrome for Testing on first use | Keeps installers small; never bundle Chromium |
| Persistence | One SQLite file per crawl, WAL mode, pure-Go driver (`modernc.org/sqlite`) | The file is the crawl: portable, resumable, queryable, no CGO for the CLI |
| Crawl queue | The frontier lives in the database from day one, not in memory | Gives pause, resume, crash recovery and million-URL crawls |
| Grid data flow | The UI and agents request windows of rows (filter, sort, offset, limit); nothing loads a whole crawl into memory | Scale |
| Core isolation | Everything except the desktop package builds with `CGO_ENABLED=0` and imports no Wails code | CLI and MCP must cross-compile trivially |
| Platforms | macOS (universal), Windows (x64, arm64), Linux (x64, arm64) | Stated requirement |
| Installers | `.dmg`, NSIS `.exe`, AppImage, `.deb`, `.rpm`, built by GitHub Actions on a version tag | Stated requirement |
| Licence | Apache-2.0 | Owner's choice; maximises adoption. Protect the name with a trademark, not the licence. |
| Interface order | Engine and CLI, then rendering, then MCP, then the audit report, then desktop | Agent-native thesis; the desktop app is not on the critical path |
| LLM use | Optional, bring-your-own-key, never required for any deterministic output | Principle 1 |
| Scoring | One reproducible score from deterministic checks only; LLM-inferred assessments are reported separately and never rolled into it | Avoids fake precision |
| MCP surface | Six tools, not eighteen (section 11) | Agents perform better with few, general tools |

## 4. Open decisions

Ask the owner before assuming an answer to any of these.

| Decision | Status | Default until decided |
| --- | --- | --- |
| Product name, binary name, domain | **Decided 21 Nov 2026:** Sitewise (binary `sitewise`, product "Sitewise Crawler", domain sitewise.tools). Registration of the domain and trademark checks are still open. See `docs/SITEWISE_MODELS.md`. | The name is settled and stays in this table only until domain registration and trademark checks finish. Keep it in one constants file so a rename is one change |
| Go module path | Follows the name | `github.com/cnu/sitewise` |
| First LLM provider adapter | Open | Define the provider interface in Phase 4; implement one adapter the owner picks |
| Scoring rubric weights | Open | Propose weights in Phase 4 with a documented rationale; owner approves |
| List of AI user agents | Needs verifying against each vendor's current documentation at build time | Ship as an editable data file, not code |
| Code signing | Certificates not yet purchased | Build unsigned; keep signing steps in CI behind secrets so they switch on later |
| Hosted audit service | Planned, boundaries not defined | Out of scope for this repository's v1; only the network safety policy in section 12 is built now |

## 5. Architecture

The system is one modular Go application: a pure-Go core, a shared service layer, and three thin interfaces on top. No microservices.

```text
Interfaces      cmd/sitewise (CLI + `mcp` subcommand)      main.go (desktop, Wails)
                          \                                   /
Service layer             internal/service  (the only API interfaces call)
                                        |
Core            crawl -> fetch -> parse -> store <- analyze -> report/export
                           \-> render (chromedp) -/
                                        |
External        headless Chromium (separate OS process, only when rendering)
```

Three rules shape everything else:

1. **The desktop webview is not the renderer.** It is WebKit on macOS and Linux and belongs to the UI. Pages are rendered in a separate headless Chromium, because that matches how search engines render.
2. **The database is the source of truth.** Frontier, results, settings and findings live in the crawl file. Memory holds only caches and in-flight work.
3. **No consumer holds the dataset.** The grid, the CLI and MCP tools all ask the service layer for a window of rows.

### Repository layout

```text
.
├── main.go                     # Desktop entry point (Wails). Added in Phase 5.
├── cmd/sitewise/             # CLI entry point, including the `mcp` subcommand. No Wails, no CGO.
├── internal/
│   ├── service/                # Shared application API: crawl lifecycle, queries, findings, exports
│   ├── config/                 # Crawl settings and profiles (TOML), validation, defaults
│   ├── urlx/                   # URL parsing, normalisation, scope tests, hashing
│   ├── netpolicy/              # Private-network blocking, redirect revalidation (section 12)
│   ├── robots/                 # robots.txt fetch, cache, match; usage-preference signals
│   ├── fetch/                  # HTTP client, redirects, decompression, charset, size limits
│   ├── parse/                  # HTML -> PageData (title, meta, links, headings, images, hreflang, JSON-LD)
│   ├── markdown/               # Main-content extraction and HTML -> Markdown
│   ├── render/                 # Renderer interface, chromedp implementation, browser provisioning
│   ├── sitemap/                # XML sitemap and sitemap-index reader
│   ├── crawl/                  # Engine: frontier, scheduler, workers, politeness, lifecycle, stats
│   ├── store/                  # SQLite: schema, migrations, single writer, windowed queries
│   ├── rules/                  # Finding catalogue and deterministic checks
│   ├── analyze/                # Post-crawl passes: duplicates, inlinks, chains, orphans
│   ├── aiaccess/               # AI bot matrix, markdown negotiation probe, llms.txt, agent view
│   ├── llm/                    # Optional provider interface and adapters (Phase 4)
│   ├── report/                 # Markdown and HTML audit reports
│   ├── export/                 # CSV, XLSX, NDJSON, Markdown corpus
│   ├── mcp/                    # MCP tool definitions; calls internal/service only
│   └── desktop/                # Wails services. The ONLY package that imports Wails.
├── frontend/                   # React + TypeScript + Vite (Phase 5)
├── testdata/                   # Fixture site and golden files
└── docs/                       # HANDOFF.md, PRD.md, ARCHITECTURE.md, ROADMAP.md, adr/
```

### Crawl pipeline

1. **Frontier.** A URL is discovered once. A unique index on the normalised URL hash plus `INSERT ... ON CONFLICT DO NOTHING` is the dedupe. The scheduler pulls queued rows ordered by depth then id, which gives breadth-first order.
2. **Fetch workers.** N goroutines (default 5) take URLs through a per-host rate limiter and concurrency slot, check robots.txt and the network policy, then fetch. Each redirect hop is recorded.
3. **Parse.** Raw HTML is parsed into structured page data.
4. **Render (optional).** HTML pages go to a pool of M Chromium tabs (default 4). The rendered DOM is parsed with the same parser. Raw and rendered observations are stored separately. The pool applies back-pressure to the fetch workers.
5. **Single writer.** One goroutine owns the write connection and commits results in batches (every 200 results or 500 ms). Readers use a separate read-only pool. WAL mode means readers never block the writer.
6. **Inline checks.** Per-URL rules run as results are written, so findings appear during the crawl.
7. **Analysis pass.** When the frontier empties or the user stops, cross-URL passes run: duplicates, inlink counts, redirect and canonical chains, orphans, hreflang reciprocity, sitemap comparison.

Lifecycle states: `idle`, `running`, `pausing`, `paused`, `stopping`, `analysing`, `complete`. On opening a crawl file, any URL left in state `fetching` is reset to `queued`, which is how a killed crawl resumes.

### Concurrency rules

- Every function that does I/O takes a `context.Context`. Cancelling the crawl context stops everything within 2 seconds.
- An error on one URL is recorded on that URL and never stops the crawl. Only store failures are fatal.
- Only the writer goroutine writes to SQLite.
- Progress is a set of atomic counters, sampled and emitted at most 4 times per second.

### Crawl file

A SQLite database with a product-specific extension. It stores: crawl metadata (settings, tool version, start and end times, environment), URLs (frontier and results in one table), links, redirect hops, page fields with raw and rendered variants, headings, images, hreflang, structured data blocks, sitemap entries, stored HTML and Markdown (zstd-compressed, optional), render diagnostics, and findings. Design the full schema in `ARCHITECTURE.md`; index every column the grid can sort or filter on.

## 6. Tech stack and versions

These were the latest stable versions on 19 November 2026, checked against the npm registry, upstream Git tags and pkg.go.dev. Start from them. Taking a newer patch or minor is fine; record the change. Never fall back to an older major because its API is more familiar.

Several of these changed after most training data: Wails v3, TanStack Table v9, Vite 8, TypeScript 7, Tailwind 4 and Vitest 5. Read current docs or the package's own types before writing code against them.

### Toolchain

| Tool | Version | Note |
| --- | --- | --- |
| Go | 1.27.4 | Wails v3 requires 1.26 or later |
| Node.js | 26.13.1 | Front-end build only (Phase 5) |
| pnpm | 12.21.0 | Pin with `packageManager` |
| Wails CLI (`wails3`) | v3.1.0 | `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` |
| golangci-lint | v2.15.0 |  |

### Go modules

| Module | Version | Used for |
| --- | --- | --- |
| `github.com/chromedp/chromedp` | v0.24.0 | Headless Chromium over CDP |
| `modernc.org/sqlite` | v1.62.0 | SQLite driver, pure Go |
| `github.com/PuerkitoBio/goquery` | v1.14.0 | HTML querying |
| `golang.org/x/net` | v0.63.0 | `html`, `html/charset`, `publicsuffix`, `idna` |
| `golang.org/x/sync` | v0.25.0 | `errgroup`, `semaphore` |
| `golang.org/x/time` | v0.16.0 | `rate.Limiter` |
| `golang.org/x/text` | v0.44.0 | Language tags for hreflang, encodings |
| `github.com/temoto/robotstxt` | v1.1.2 | robots.txt matching. Test wildcard and `$` behaviour against Google's documented rules; replace if it diverges. |
| `github.com/andybalholm/brotli` | v1.3.0 | Brotli responses |
| `github.com/klauspost/compress` | v1.20.4 | zstd for responses and stored HTML |
| `github.com/cespare/xxhash/v2` | v2.3.0 | URL and content hashing |
| `github.com/pelletier/go-toml/v2` | v2.4.3 | Profiles and preferences |
| `github.com/spf13/cobra` | v1.10.2 | CLI |
| `github.com/xuri/excelize/v2` | v2.11.1 | XLSX export, streaming writer |
| `github.com/stretchr/testify` | v1.12.1 | Tests |
| `github.com/wailsapp/wails/v3` | v3.1.0 | Desktop only (Phase 5) |

Three libraries were not version-checked and must be chosen in Phase 0 with an ADR: an MCP server SDK for Go (prefer the official one), an HTML-to-Markdown converter, and a main-content (readability-style) extractor. Pick maintained, permissively licensed options and pin their latest versions.

Not used on purpose: an ORM, a migration framework (a small runner on `PRAGMA user_version` is enough), or a crawling framework.

### Front end (Phase 5)

| Package | Version |
| --- | --- |
| `react`, `react-dom` | 19.3.1 |
| `typescript` | 7.0.2 |
| `vite` | 8.3.8 |
| `@vitejs/plugin-react` | 6.3.0 |
| `@wailsio/runtime` | 3.1.0 |
| `@tanstack/react-table` | 9.3.1 |
| `@tanstack/react-virtual` | 3.14.26 |
| `tailwindcss`, `@tailwindcss/vite` | 4.3.5 |
| `radix-ui` | 1.8.1 |
| `react-resizable-panels` | 4.24.1 |
| `zustand` | 5.1.0 |
| `lucide-react` | 1.76.0 |
| `@biomejs/biome` | 2.6.8 |
| `vitest` | 5.1.1 |
| `@testing-library/react` | 16.3.3 |

### GitHub Actions

`actions/checkout` v7, `actions/setup-go` v7, `actions/setup-node` v7, `pnpm/action-setup` v6, `actions/upload-artifact` v7, `actions/download-artifact` v8, `golangci/golangci-lint-action` v9, `softprops/action-gh-release` v3.

## 7. Crawl engine scope for v1

The goal is broad coverage of what a mature technical SEO crawler does, built in increments. Do not claim parity with any commercial tool without a tested feature matrix.

### Crawling

- Crawl from a start URL, breadth-first, following internal links.
- Scope: whole site including subdomains, this host only, or this folder only.
- List mode (a supplied list of URLs) and sitemap mode (URLs from an XML sitemap or sitemap index).
- robots.txt: respect by default, or ignore-but-report as an explicit setting.
- Limits: maximum URLs, maximum depth, include and exclude regex.
- Speed: parallel requests (default 5), optional URLs-per-second cap, automatic back-off on 429 and 503, honour `Retry-After`.
- User agent presets and a custom string; custom request headers.
- Redirects followed manually, each hop recorded, loops detected, maximum 10 hops.
- Pause, resume, stop, and resume after restart or crash.
- External links checked for status only, never crawled further.
- HTTP basic auth, proxy and cookies on or off (lower priority).

### URL normalisation

Lowercase scheme and host, remove default ports, remove fragments, resolve dot segments, normalise percent-encoding case, convert IDN hosts to punycode. Keep query strings as-is by default, with an option to strip named tracking parameters. Document every rule and test each one.

### Data captured per URL

- Status code, content type, response size, response time, crawl depth, final URL.
- Indexability and the reason (noindex, canonicalised, redirected, blocked by robots.txt, client or server error).
- Title, meta description, H1 to H6, canonical (HTML and HTTP header), meta robots, `X-Robots-Tag`.
- Hreflang from HTML, headers and sitemaps; pagination links.
- Internal and external links with anchor text, rel attributes and position.
- Images with alt text, dimensions and file size where available.
- Structured data blocks (JSON-LD, plus microdata and RDFa types) parsed and stored. Presence and parse errors in v1; schema validation later.
- Word count and a content hash.

### Analysis

- Exact duplicates of titles, descriptions, H1s and page content.
- Near-duplicate content by SimHash (lower priority).
- Redirect chains and canonical chains.
- Inlink counts and orphan URLs.
- Sitemap comparison: in the sitemap but not crawled, crawled but not in the sitemap.
- Hreflang reciprocity.

## 8. JavaScript rendering

Rendering is optional, runs in a separate headless Chromium process, and never replaces the raw observation.

### Modes

- **Off.** Raw HTML only. The default and the fastest.
- **All.** Render every HTML page.
- **Auto.** Render only pages whose raw HTML looks script-built: little visible text, a framework root element, a high script-to-text ratio. Lower priority.

### Browser provisioning

Resolve the browser in this order:

1. A path the user configured.
2. An installed Chrome, Chromium or Edge found in standard locations.
3. A managed `chrome-headless-shell` already downloaded to the cache directory.
4. Download `chrome-headless-shell` from the official Chrome for Testing JSON endpoint, with user consent and progress. HTTPS only.

Verify the Chrome for Testing endpoint and platform keys against live documentation. It may not publish Linux arm64 builds; on that platform fall back to the system Chromium and say so clearly.

### Render pool

- One browser process, M tabs (default 4), each page in a fresh browser context with a throwaway profile.
- Wait strategy: load event, then network idle (no more than 2 in-flight requests for 500 ms), capped at 5 seconds after load, with a hard timeout of 30 seconds.
- Viewport defaults to mobile (412 by 732); desktop is an option.
- Images, fonts and media are blocked by default to save time; CSS and scripts always load.
- Subresource requests respect robots.txt and pass through the network policy in section 12, using CDP request interception.
- The browser process is killed when the crawl context is cancelled. Test that no Chromium process is left behind after a crash or a stop.
- Never pass `--no-sandbox`, except behind an explicit flag for CI running as root.

### What is captured

- The rendered DOM, final URL, console errors, failed and blocked requests, and render timing.
- Rendered values of every field that the raw parse captures, stored beside the raw values with a source flag.
- A per-field diff: title, description, canonical, meta robots, H1, links and word count, raw versus rendered.
- The accessibility tree (section 9).
- A screenshot (optional, lower priority).

A render failure is recorded as a failure with its reason. It is never treated as an empty page.

## 9. Agent-native capabilities

These features answer one question a traditional crawler does not: what does this site look like to an AI crawler or a browsing agent? All of them are deterministic and need no LLM.

### Structured page representation

Each crawled page is available as one normalised record: requested and final URL, status and redirects, fetch time and crawl run ID, raw metadata, rendered metadata, extracted Markdown, links, images, structured data blocks, extraction warnings, and the provenance of each field (raw HTML or rendered DOM). Raw HTML, rendered DOM, Markdown and structured fields are kept distinct.

### Markdown extraction

Produce clean Markdown of the main content of each page.

- Remove navigation and repeated boilerplate; keep headings, lists, tables, links and emphasis.
- Record the extraction method, its version, and a low-confidence flag when extraction looks unreliable.
- Always keep the path back to the original evidence.

### How a page looks to an agent (per URL)

| Check | What it does |
| --- | --- |
| Non-rendering view | Shows the page as a fetcher without JavaScript receives it, and flags content, links, titles or canonicals that exist only after rendering. Most AI crawlers do not execute JavaScript. |
| Markdown negotiation probe | Re-requests the URL with `Accept: text/markdown`. Records the response content type, whether `Vary: Accept` is set, and any token-count header. Also checks for a `.md` twin and a `<link rel="alternate" type="text/markdown">`. |
| Markdown parity | Compares a site-served Markdown version with the HTML main content and flags missing sections or materially different content. |
| Token weight | Estimated token counts for raw HTML, rendered text and Markdown, and how far into the page the main content starts. Label counts as estimates. |
| Accessibility-tree view | Captures the tree through CDP when rendering is on. Flags interactive elements without accessible names, unlabelled form fields and click handlers on non-interactive elements. Browsing agents navigate by this tree. |

### Site-level AI access audit

| Check | What it does |
| --- | --- |
| AI bot access matrix | Evaluates robots.txt for each user agent in an editable list, grouped by purpose: model training, AI search indexing, and user-triggered fetching. Flags blocks that look accidental, such as allowing a search bot while blocking the same vendor's AI search bot. |
| Usage-preference signals | Parses `Content-Signal` (`search`, `ai-input`, `ai-train`) and the IETF AI Preferences `Content-Usage` form, in robots.txt and HTTP headers. Flags syntax errors and contradictions, such as a preference attached to a path the same bot is disallowed from. |
| llms.txt | Checks whether `/llms.txt` exists and is well formed, and that every linked URL resolves with a 200 and is indexable. Can generate a draft file from the crawl. Severity is notice only: evidence that it affects anything is weak. |
| Crawl as an AI bot | Fetches a sample of URLs with AI user agents and compares status and content against a browser user agent, to reveal CDN or firewall blocks. Label results as indicative: bot protection may treat a spoofed agent differently from the real one. Lower priority. |

The user-agent list ships as a data file with a source URL and a checked date per entry. Never state that a robots.txt setting guarantees inclusion, exclusion, training behaviour or citation by any AI provider.

### Exports for agents

- A Markdown corpus: one clean Markdown file per page, with front matter for URL, title and crawl date.
- NDJSON of the structured page records.

## 10. Findings model and the AI Readiness Audit

Every issue the product reports is a finding with evidence, and the audit is a report built from findings.

### Finding schema

| Field | Meaning |
| --- | --- |
| `id` | Stable rule ID, for example `TITLE_MISSING` or `CANONICAL_CHANGED_BY_JS` |
| `category` | Group it belongs to (see below) |
| `severity` | `error`, `warning` or `notice` |
| `kind` | `deterministic` or `inferred` (LLM) |
| `urls` | Affected URLs, queryable with the same windowing as the grid |
| `observed` | What was found, in one sentence |
| `evidence` | The extracted value, header, robots line or DOM snippet, and whether it came from raw HTML or the rendered DOM |
| `rule` | The detection rule, with its threshold and a link to its rationale |
| `why` | Why it matters |
| `fix` | Recommended action |
| `validate` | How to confirm the fix, usually a re-crawl condition |
| `confidence` | Only for inferred findings |

Do not invent SEO rules. Each rule links to a rationale (a search engine's documentation or a published standard) and has test cases. Thresholds such as title length are configurable defaults, not facts.

### Rule categories

- **Response and links:** broken internal and external links, server errors, redirect chains and loops, mixed content.
- **Indexability:** noindex, blocked by robots.txt, canonicalised, canonical to a non-200 URL, conflicting directives.
- **On-page:** missing, duplicate, too long or too short titles and descriptions; missing or multiple H1s; low word count.
- **Canonicals and international:** canonical chains, hreflang without return links, invalid language codes.
- **Images:** missing alt text, oversized files.
- **Sitemaps:** non-200 URLs in the sitemap, orphans, indexable pages missing from the sitemap.
- **JavaScript:** content, links, title, canonical or directives that differ between raw and rendered; console errors; blocked resources.
- **Structured data:** blocks that fail to parse, pages of a common type with none.
- **AI access:** every check in section 9.

Aim for about 60 deterministic rules by the end of Phase 4. Maintain the list in a single catalogue file that also generates the documentation.

### AI Readiness Audit

The audit is the product's own diagnostic framework, and the report must say so. It does not predict rankings or citations.

**Score.** One score from 0 to 100, computed only from deterministic findings in four categories: AI crawler access, content extractability, structured data, and internal discoverability. Publish the rubric. A check that could not run counts as not assessed, never as failed.

**Inferred assessments.** Optional, off by default, bring-your-own-key. They cover entity clarity, citation and evidence readiness, and content usefulness. Each one cites the page and passage it used, returns schema-validated output, records provider, model and prompt version, and appears in its own section of the report with no effect on the score.

**Report structure.** Markdown and self-contained HTML, generated from the crawl file:

1. Summary and score with category breakdown.
2. Quick wins.
3. Blockers.
4. Findings by category, each with evidence and example URLs.
5. Inferred assessments, if enabled.
6. Prioritised action list.
7. Methodology, limitations, crawl configuration, tool version and timestamps.

## 11. Interfaces

All three interfaces call `internal/service` and nothing below it.

### CLI

One binary. Command names are proposals; confirm them in the PRD.

| Command | Purpose |
| --- | --- |
| `sitewise crawl <url>` | Run a crawl. Flags for scope, limits, speed, render mode, user agent, config file and output path. |
| `sitewise resume <file>` | Resume a paused or interrupted crawl |
| `sitewise query <file>` | Print rows from a view with filter, sort, fields, offset and limit |
| `sitewise findings <file>` | List findings, filterable by severity and category |
| `sitewise report <file>` | Generate the Markdown or HTML audit report |
| `sitewise export <file>` | Export CSV, XLSX, NDJSON or the Markdown corpus |
| `sitewise browser` | Detect, install or remove the managed Chromium |
| `sitewise mcp` | Start the MCP server on stdio |
| `sitewise version` | Version and build info |

- `--json` gives machine-readable output with no progress noise. Progress goes to stderr.
- Exit codes: 0 success, 1 runtime error, 2 usage error, 3 findings at or above `--fail-on <severity>`. This makes the tool usable as a CI gate.
- The CLI reads the same TOML profiles and writes the same crawl files as the desktop app.

### MCP server

Six tools, local stdio transport first. Every tool has a JSON schema, paginates, and caps its response size so it cannot flood an agent's context.

| Tool | Purpose |
| --- | --- |
| `crawl_start` | Start a crawl with an explicit target, scope and limits. Returns a crawl ID immediately. |
| `crawl_status` | State, counts and progress for a crawl ID |
| `query` | Rows from a named view (URLs, links, images, redirects, duplicates and so on) with filters, sort, selected fields, offset and limit |
| `get_page` | One page in a chosen representation: `metadata`, `markdown`, `raw`, `rendered`, `diff`, `accessibility_tree` or `links` |
| `get_findings` | Findings with evidence, filterable by severity, category and URL |
| `export_report` | Write a report or export to a path and return its location |

Safety rules for MCP: crawls need an explicit target and are bounded by default limits; the network policy in section 12 applies; long jobs are asynchronous; there is no shell or arbitrary code execution; all tools are read-only with respect to the audited website. Any future tool that changes a customer's site is a separate, explicitly approved surface.

### Desktop app (Phase 5)

A Wails v3 app with a React front end, calling generated bindings to `internal/desktop`, which wraps the service layer.

- **Screens:** start screen with recent crawls; new-crawl settings with saved profiles; main workspace with section navigation, a data grid and a URL inspector; findings view; raw-versus-rendered comparison; agent view; AI access audit; report preview.
- **Grid:** TanStack Table with virtualised rows. Sorting, filtering and paging are done in Go. The UI holds only the visible window and re-queries when Go emits a throttled change event.
- **Events:** crawl stats at most 4 times per second; state changes; job progress for exports, analysis and browser download.
- **Design:** five static mockups exist for the start screen, settings, main workspace, findings and render comparison ([design canvas](https://claude.ai/artifact/8MJwZBX1uDBVNumJb8wwdC), under an earlier placeholder name). Dark theme by default; Inter for UI, Space Grotesk for headings, JetBrains Mono for URLs and code, bundled locally. The layout is original: do not copy the layout, icons or wording of any commercial crawler.
- **Security:** the webview loads only bundled assets. Crawled HTML is shown as escaped text, never rendered as HTML.

## 12. Safety and network policy

The crawler is polite by default, and the network policy is built into the engine from Phase 1 so a hosted service can reuse it later.

### Politeness defaults

- Respect robots.txt. Overriding it is an explicit, documented setting and the report records that it was used.
- Identify with the product's own user agent, including a URL that explains the crawler.
- Five parallel requests per host, with back-off on 429 and 503.
- Maximum response size (default 20 MB) and request timeouts (default 30 seconds).
- Integration tests never crawl third-party sites; they use the local fixture server.

### Network policy (`internal/netpolicy`)

A policy object consulted by both the HTTP fetcher and the renderer.

- Two presets: `local` (default for CLI and desktop: private addresses allowed, since users crawl staging and localhost) and `strict` (for any hosted or multi-tenant use).
- In `strict` mode: block loopback, private, link-local, carrier-grade NAT and cloud metadata addresses, for IPv4 and IPv6. Resolve DNS, check the resolved IP, and connect to that IP to prevent rebinding. Revalidate on every redirect hop.
- The renderer applies the same policy to every subresource request through CDP interception. A rendered page must not be able to make Chromium reach an internal address.
- MCP `crawl_start` accepts the preset as configuration set by the operator, not as a tool argument an agent can change.

### Data handling

- No telemetry and no calls home. Outbound traffic is the crawl, the optional Chromium download and an optional update check.
- Basic-auth and proxy credentials stay in memory and are never written to the crawl file.
- LLM API keys are read from the environment or the OS keychain, never stored in a crawl file or committed.
- When LLM analysis is enabled, the report states which page content was sent to which provider.

## 13. Roadmap

Seven phases, numbered 0 to 6, each ending in something runnable. Do not start a phase until the previous one meets its exit criteria.

| Phase | Builds | Exit criteria |
| --- | --- | --- |
| **0. Foundation** | Repository, Go module, CI on three operating systems, lint, the fixture site server, ADRs, choice of the three unpinned libraries. A spike that launches a browser with chromedp, renders one fixture page, and exits leaving no process behind. | CI is green on macOS, Windows and Linux. The spike passes on all three. |
| **1. Crawler and CLI** | URL normalisation, fetcher, robots.txt, network policy, frontier in SQLite, scheduler, workers, politeness, parser, sitemaps, redirects, pause and resume. CLI `crawl`, `resume`, `query`, `export` (CSV, NDJSON). | A bounded crawl of the fixture site produces deterministic JSON with URLs, status codes, titles, descriptions, headings, canonicals, indexability and links. Killing the process mid-crawl and resuming completes the crawl with no duplicates. At least 100 URLs per second against the fixture server with 10 workers. |
| **2. Rendering and analysis** | Browser provisioning, render pool, raw and rendered storage, per-field diff, console and network capture, accessibility tree, images, structured data parsing, duplicates, analysis pass, the finding schema and the first 40 rules. CLI `findings`, `browser`. | The fixture site's JavaScript-built pages produce correct rendered fields and diffs. Every rule has passing positive and negative tests. No Chromium process survives a stop or a crash. |
| **3. Agent-native interfaces** | Markdown extraction, structured page record, markdown negotiation probe, token weight, AI bot matrix, usage-preference signals, llms.txt check and generator, Markdown corpus export, the MCP server with its six tools. | An external agent, using only MCP, can start a crawl of the fixture site, inspect pages in every representation, retrieve findings and export results. MCP integration tests pass. |
| **4. AI Readiness Audit** | Scoring rubric, remaining rules to about 60, Markdown and HTML reports, the optional LLM provider interface with one adapter, inferred assessments. CLI `report`. | Two runs on the same crawl file produce the same score and the same deterministic report. With no API key, everything except the inferred section still works. The owner has approved the rubric. |
| **5. Desktop app** | Wails v3 shell, all screens in section 11, windowed grid, exports, profiles, file association. | A non-CLI user can configure, run, pause, save, reopen and export a crawl. Grid scrolling holds 60 frames per second on a 1,000,000-row crawl file. |
| **6. Packaging and release** | Installers for all platforms, signing steps behind secrets, tag-driven release workflow, update check, user documentation, the feature matrix. | Pushing a version tag publishes installers and CLI binaries for every platform to a GitHub release. Each installer has been installed and launched on a clean machine. |

After v1, in rough priority order: server log analysis for AI bot activity, crawl-to-crawl comparison, scheduled crawls, custom extraction, structured data validation, Search Console and analytics integrations, agent-discovery checks (WebMCP, MCP and agent cards), a hosted audit service.

## 14. Testing, quality bars and release

Tests ship with the code in the same change, and the fixture site is the main integration harness.

### Fixture site

A Go `httptest` server under `testdata/` that serves a known link graph. It must include: redirect chains and a loop, 404 and 500 pages, canonical and noindex variants, a robots.txt with wildcards and AI user-agent groups, sitemaps and a sitemap index, hreflang pairs with and without return links, duplicate titles and content, malformed HTML, non-UTF-8 pages, oversized responses, slow responses, 429 with `Retry-After`, pages built entirely by client-side JavaScript, pages whose canonical and title change after rendering, a page that serves Markdown for `Accept: text/markdown`, an `llms.txt`, and pages with JSON-LD.

### Test layers

- **Unit:** URL normalisation, robots matching, parsing, each rule (positive and negative cases), network policy.
- **Integration:** full crawls of the fixture site compared with golden files; pause, kill and resume; MCP tool calls end to end.
- **Rendering:** behind a `chrome` build tag so the default test run needs no browser. CI runs them on all three operating systems.
- **Front end:** component tests with Vitest; an optional end-to-end pass.
- **Scale:** a generated 1,000,000-URL crawl file for query and memory benchmarks, run on demand, with results recorded in the repository.

### Quality bars

| Area | Target |
| --- | --- |
| Raw crawl throughput | At least 100 URLs per second on the fixture server with 10 workers |
| Memory | Crawler process under 1 GB at 1,000,000 URLs, excluding Chromium |
| Windowed query | Under 300 ms for a sort or filter on an indexed column at 1,000,000 rows |
| Open a crawl file | Under 1 second to first results at any size |
| Crash safety | At most 2 seconds of results lost when the process is killed |
| Desktop cold start | Window visible in under 1.5 seconds |
| Installer size | Under 40 MB per platform |
| Determinism | Two crawls of the fixture site produce identical exports apart from timestamps |

### Packaging and release

- **CLI:** plain `go build` with `CGO_ENABLED=0` for macOS, Windows and Linux on amd64 and arm64, published as archives with checksums.
- **Desktop:** `wails3 package` on a runner per operating system. macOS universal `.app` in a `.dmg`; Windows NSIS installer with the WebView2 bootstrapper; Linux AppImage, `.deb` and `.rpm`.
- **DMG:** two versions of the Wails docs disagree on whether the template ships a DMG task. Check the generated `build/darwin/Taskfile.yml`; if there is none, build the disk image with `create-dmg` v1.3.0 in CI.
- **Signing:** macOS signing and notarisation need a macOS runner and an Apple Developer ID. Windows needs a code-signing certificate. Wire both into the workflow behind secrets so unsigned builds work until certificates exist.
- **Trigger:** pushing a `v*` tag builds everything and attaches it to a GitHub release.
- **Updates:** use the Wails v3 updater for the desktop app, with a user setting to turn the check off.
- Run `wails3 doctor` on each runner first; it lists the exact Linux packages needed.

## 15. Out of scope for v1

Do not build these yet, even where they look easy.

- Custom extraction (CSS, XPath or regex scraping into columns).
- Structured data validation against schema.org or search-engine requirements. Parsing and presence only.
- Server log file analysis.
- Integrations: Search Console, Analytics, PageSpeed Insights, CMS platforms, issue trackers, rank trackers.
- Scheduled crawls and crawl-to-crawl comparison.
- Internal link scoring and crawl visualisations.
- General accessibility, security-header or performance audits beyond the agent-facing checks in section 9.
- Measuring actual AI-search visibility or citations. Crawl data cannot show this.
- Any tool that writes to or changes a customer's website.
- The hosted audit service, team workspaces, billing, hosted MCP or API.
- Forms-based authentication, cloud storage, mobile apps.

## 16. Working rules for Claude Code

Put these in `CLAUDE.md`.

- **One phase at a time.** Finish a phase's exit criteria before starting the next. End each phase with its checklist and stop.
- **Core isolation.** Only `internal/desktop` and the root `main.go` import Wails. Everything else builds with `CGO_ENABLED=0`.
- **SQL lives in `internal/store` only.**
- **Interfaces stay thin.** CLI, MCP and desktop call `internal/service`. None of them contains crawl or analysis logic.
- **Pinned versions.** Use section 6. Do not downgrade to a familiar older major. Record any upgrade with its date and reason.
- **Check current APIs.** For Wails v3, chromedp, TanStack Table v9, Vite 8, TypeScript 7, Tailwind 4 and the MCP SDK, read the current docs or the package's types before coding. Treat API sketches in this handoff as intent, not exact signatures.
- **Scaffold with official tools.** Create the desktop project with `wails3 init` and adapt it; do not hand-write Wails build files.
- **Tests with the code.** Every package ships tests in the same change. Every rule has positive and negative cases.
- **Determinism.** Crawl facts never come from an LLM. Deterministic findings and inferred assessments are stored and reported separately.
- **No invented rules.** Each SEO rule has a linked rationale.
- **Polite and local.** Respect robots.txt by default, never test against third-party sites, no telemetry.
- **Secrets.** Nothing sensitive in source control or in crawl files.
- **Go conventions.** `gofmt`, `golangci-lint` clean, `context.Context` first, errors wrapped with `%w`, `log/slog`, no global mutable state.
- **Front-end conventions.** TypeScript strict, no `any`, Biome for lint and format.
- **Commits.** Conventional Commits, one logical change each. Start every source file with `// SPDX-License-Identifier: Apache-2.0`.
- **When unsure, ask.** If this handoff is wrong, unclear or contradicts itself, stop and ask with a specific question and a recommended answer. Small gaps (a missing column, an unnamed flag) are yours to fill; list them in the phase summary.

## 17. Business context

This section explains why the product is shaped the way it is. Nothing here is to be implemented in this repository.

The open-source toolkit builds adoption, trust and demonstrated expertise. Revenue comes from a productized SEO and AEO service built on the same engine, aimed first at B2B SaaS companies. The service sells diagnosis, implementation and accountability. It does not depend on withholding audit findings, so the open-source tool must stay useful on its own.

What this means for the product:

- **The report is a sales asset.** The audit report in section 10 must be detailed, evidence-backed and readable by a non-specialist. Quality here matters more than breadth of features.
- **Findings should be fixable as code.** The service is planned to deliver fixes as pull requests in fixed-scope sprints. Evidence, fix and validation fields should be precise enough to become a ticket or a commit.
- **Before and after must be provable.** Deterministic, reproducible crawls let a re-crawl demonstrate that work was done. This is why determinism is a quality bar.
- **A hosted audit comes later.** A public page where a visitor enters a domain and gets a bounded audit will reuse this engine. That is why the strict network policy exists from Phase 1.
- **AI-bot evidence is the next module.** Server log analysis of AI bot activity is the first post-v1 priority, because it is the measurable outcome the service can report on.
- **Trademark over licence.** The code is Apache-2.0. The product name will be the protected asset, so keep it in one constants file and out of package paths where practical.

Pricing, service packages and go-to-market are tracked outside this repository.
