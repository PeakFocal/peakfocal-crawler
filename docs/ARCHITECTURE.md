# Architecture: Sitewise Crawler

Draft written 22 Nov 2026 from `docs/HANDOFF.md` sections 5, 8 and 12 (copied below, so check them against the handoff if either changes). Sections marked **Proposed** are first drafts that Phase 0 must review and turn into ADRs or a final schema. Decisions in `docs/adr/` are settled and not reopened without a concrete blocker.

## Dependency rules (Proposed, derived from handoff section 16)

- `cmd/sitewise`, `internal/mcp` and `internal/desktop` import `internal/service` and nothing below it.
- Only `internal/store` contains SQL. Only `internal/desktop` and the root `main.go` import Wails.
- Everything else builds with `CGO_ENABLED=0`. Enforce with a CI job that cross-compiles `cmd/sitewise` for all six targets.
- The product name lives in one constants file; it stays out of package paths where practical.

## Service layer surface (Proposed)

`internal/service` is the only API. First sketch; refine in Phase 1:

| Group | Operations |
| --- | --- |
| Crawl lifecycle | Start, Pause, Resume, Stop, Status (atomic counters, sampled at most 4 per second), Open(file) |
| Queries | Rows(view, filter, sort, fields, offset, limit), Page(url, representation), Links(url) |
| Findings | List(severity, category, offset, limit), Detail(id), URLs(findingID, offset, limit) |
| Exports | CSV, NDJSON, XLSX, Markdown corpus, report (Markdown or HTML) |
| Browser | Detect, Install (consented), Remove |
| Config | Load and validate TOML profiles, defaults |

Every list operation paginates and caps its response size. MCP tools map onto these: `crawl_start` and `crawl_status` to Crawl lifecycle, `query` to Rows, `get_page` to Page, `get_findings` to Findings, `export_report` to Exports.

## Crawl file schema (Proposed first draft)

One SQLite file per crawl, WAL mode, one writer goroutine, a separate read-only pool. Index every column the grid can sort or filter on. Extension: `.sitewise` (the mockups show the earlier placeholder extension `.silanthi`; see `docs/mockups/README.md`).

| Table | Holds |
| --- | --- |
| `crawl_meta` | Settings, tool version, start and end time, environment, schema version |
| `urls` | Frontier and results in one table: normalised URL, hash (unique), state (`queued`, `fetching`, `done`, `failed`), depth, status, content type, size, timings, final URL, indexability and reason |
| `links` | Source, target, anchor text, rel, position, internal or external |
| `redirect_hops` | URL, hop index, from, to, status |
| `page_fields` | URL, source (`raw` or `rendered`), title, description, canonical (HTML and header), meta robots, X-Robots-Tag, word count, content hash |
| `headings`, `images`, `hreflang` | Per-URL rows with a source flag where raw and rendered both exist |
| `structured_data` | Blocks by type with parse status |
| `sitemap_entries` | Sitemap URL, entry URL, lastmod |
| `bodies` | Raw HTML, rendered HTML, Markdown; zstd-compressed, optional |
| `render_diag` | Console errors, failed and blocked requests, timing, accessibility tree |
| `findings`, `finding_urls` | The twelve-field finding schema; one finding can name many URLs |

On opening a file, any URL in state `fetching` is reset to `queued`; that is how a killed crawl resumes.

## Concurrency, pipeline and layout (from handoff section 5)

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


## JavaScript rendering (from handoff section 8)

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

## Safety and network policy (from handoff section 12)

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
