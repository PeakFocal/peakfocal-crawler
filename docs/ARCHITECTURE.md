# Architecture: PeakFocal Crawler

Written 22 Nov 2026 from `docs/HANDOFF.md` sections 5, 8 and 12 (copied below, so check them against the handoff if either changes) and finalised in Phase 0: the dependency rules, the service surface and the crawl-file schema below are now implemented as contracts in code. Decisions in `docs/adr/` are settled and not reopened without a concrete blocker.

## Dependency rules (enforced by `internal/archtest`)

- `cmd/peakfocal`, `internal/mcp`, `internal/desktop` and the root `main.go` import `internal/service` and, from this module, only the leaf packages `internal/brand`, `internal/config` and `internal/query`, plus two wiring edges: `cmd/peakfocal` may import `internal/mcp` (for `peakfocal mcp`) and the root `main.go` may import `internal/desktop`; a package inside an interface (such as `internal/desktop/brandgen`) may import that interface. `internal/query` and `internal/brand` import only the standard library. Types they need from lower packages reach them as aliases in `internal/service` (`service.Finding`, `service.PageData`, ...). Test files of interface packages may also import `internal/fixturesite` (ADR 0020) and `internal/llm/llmtest`, the fake LLM API (Phase 4b).
- Core packages never import `internal/service` or an interface package.
- Only `internal/store` imports `database/sql` or an SQLite driver, so only it contains SQL. Its writer operations implement an interface with an unexported method, so no other package can hand it SQL.
- Only `internal/desktop` and the root `main.go` import Wails.
- Everything else builds with `CGO_ENABLED=0`; CI cross-compiles `cmd/peakfocal` and every package (`go build ./...`) for all six targets.
- Every Go file starts with `// SPDX-License-Identifier: Apache-2.0`, and the product name appears in string literals only in `internal/brand`.

`go test ./internal/archtest` checks all of these on every run.

## Packages

| Package | Phase 0 contents |
| --- | --- |
| `internal/brand` | Product name, binary, file extension, bot URL, user agent, version set by ldflags |
| `internal/urlx` | URL normalisation (thirteen documented rules), scope (host, subdomains, folder; a non-default port is part of a site), hashing (Phase 1) |
| `internal/netpolicy` | `local` and `strict` presets; strict resolves names itself, checks every address against the IANA special-purpose ranges (IPv4-mapped, NAT64 and 6to4 embeddings included), dials the checked literal and re-checks the socket address (Phase 1) |
| `internal/robots` | RFC 9309 matcher with the deciding line for every verdict, availability from the status code, per-origin cache (Phase 1) |
| `internal/fetch` | HTTP client: manual redirects with every hop recorded and re-checked by the policy, loop and hop-limit detection, gzip, deflate, Brotli and zstd, charset decoding, size and time limits, Retry-After, credentials and custom headers only for private hosts (Phase 1) |
| `internal/sitemap` | Sitemap and sitemap-index reader, gzip by magic bytes, hreflang alternates, protocol limits, partial results on error (Phase 1) |
| `internal/crawl` | The engine: seeding, level-synchronous breadth-first scheduler, workers, per-host slots, rate cap, back-off, indexability, inline page stage, pause, stop, cancel, analysis stage (Phase 1) |
| `internal/export` | Streaming CSV and NDJSON exports of any view (Phase 1); streaming XLSX with excelize (Phase 2) |
| `internal/query` | Leaf contract for windowed queries: views, per-view field catalogue, operators, compact filter and sort syntax, `Result`, `Window[T]` |
| `internal/store` | Schema v1, migration runner, Create/Open/OpenReadOnly, single `Writer`, row types, `Query` and streaming `QueryEach` over every view, crawl operations and typed reads (Phase 1) |
| `internal/parse` | `PageData` and `Parse` (title, description, canonicals, robots, headings, links, images, hreflang, pagination, structured data, word count, content hash), `ApplyHeaders` (Link-header canonical and hreflang, X-Robots-Tag) and `Directives` |
| `internal/rules` | Twelve-field `Finding`, severities, kinds, categories, `Meta`, `PageRule`/`SiteRule`, the catalogue of 86 rules (61 in v0.1.0, SOFT_404, pending owner review, 24 more in `catalogue_v02.go`, `pagechecks_v02.go` and `sitechecks_v02.go`; 43 in Phase 2, 15 AI access rules in Phase 3, MIXED_CONTENT, HTML_LANG_MISSING and STRUCTURED_DATA_MISSING in Phase 4) with an effort and impact grade each (`catalogue.go`; checks in `pagechecks.go` and `sitechecks.go`), the `Runner` (rule settings, inline page findings, site findings, re-runs) and `docs/RULES.md` generation (Phase 2). Rule inputs are the store's row types, so a re-run reads exactly what the crawl file keeps |
| `internal/config` | `CrawlConfig` (TOML), defaults, MCP defaults, validation, secret-free persistence, profiles |
| `internal/service` | The `Service` interface, its types, the lifecycle state machine, `Unimplemented`, and `Local`, the in-process implementation (Phase 1: lifecycle, Rows, Links, Page metadata/links/raw, CSV and NDJSON exports, profiles) |
| `internal/render` | Browser provisioning (configured path, installed Chrome/Chromium/Edge, managed chrome-headless-shell, consented Chrome for Testing download), the `Renderer` interface and its chromedp `Pool`: request interception, strict-policy proxy, wait strategy, capture of DOM, console, requests, timings, accessibility tree and screenshot (Phase 2) |
| `internal/analyze` | The analysis pass: duplicates, near duplicates, chains, rendered inlinks and orphans, hreflang return links, summary (Phase 2) |
| `internal/markdown` | Readability extraction and HTML-to-Markdown conversion, low-confidence reasons, visible text, where the main content starts, the characters/4 token estimate and the parity of served Markdown with the main content (Phase 3) |
| `internal/aiaccess` | The AI user-agent data file (embedded `agents.json`, user and environment overrides), the robots.txt access matrix and its "may be unintended" flags, Content-Signal and Content-Usage parsing (RFC 9651 dictionaries) with conflicts, llms.txt parsing and the draft generator, and the accessibility-tree checks. Pure functions over stored data; nothing here fetches (Phase 3) |
| `internal/score` | The AI Readiness score (Phase 4): the rubric as data (`rubric.json`, embedded; an operator may pass another file), validation against the catalogue, `Compute` over stored facts and deterministic finding counts (share and site checks, not-assessed reasons, coverage minimums, technical count), `Prioritise` (blockers, quick wins, action order) and the generated `docs/RUBRIC.md` |
| `internal/report` | The AI Readiness Audit report (Phase 4): `Build` from a pure input (crawl facts, score, findings with example URLs and path groups) and the Markdown and self-contained HTML writers (`html/template`, embedded CSS, no script or external asset; crawled text as code spans or escaped text, never links); the Markdown escapers the service reuses |
| `internal/mcp` | The MCP server (Phase 3b): six tools on the official SDK, typed input schemas with enums, one JSON text answer per call capped at `--max-response-bytes` with truncation flags and next offsets, crawl IDs and export names resolved inside the operator's directories (symbolic links refused), exports as cancellable jobs, shutdown that closes every crawl. See `docs/MCP.md` |
| `internal/fixturesite`, `cmd/fixture` | The fixture site (handoff section 14) as a library and a standalone command |
| `internal/archtest` | The import guard |
| `internal/llm` | The optional LLM provider interface (Phase 4b): `Provider` (Name, Model, Complete with a system prompt, one user message and a JSON schema), the Anthropic Messages API adapter over plain `net/http` (anthropic-version 2026-10-21, `output_config.format` json_schema, no sampling parameters, redirects refused, https or loopback http only), shared retry policy (429, 5xx and 529, Retry-After honoured up to a cap, bounded count), request and response size caps, `Secret` (prints, logs and marshals as `[redacted]`) and `KeyLookup` (environment, then `secret-tool` on Linux or `security` on macOS; Windows environment only). `llmtest` is a fake of the Messages API for tests. Adding OpenAI, Gemini or Ollama is one more type implementing `Provider` (package documentation) |
| `internal/assess` | The inferred assessments (Phase 4b): versioned prompt files and output schema (`prompts/v1`), `Selector` and `NewPlan` (sampling in URL order within pages, characters per page and a token budget over conservative estimates, holding only the pages that can be sent; exact requests and SHA-256 input hashes, so a dry run shows what would be sent), page text delimited by a boundary derived from its own hash, `Validate` (strict decoding, local schema checks, every quote a verbatim substring of the text sent), `Run` (one call per page, bounded asks for malformed answers, the budget also caps retries, errors that would fail every page end the run) and the mapping of an assessment to an inferred finding |

Every package of the layout below now exists; `internal/desktop` and `frontend/` arrived in Phase 5a.

## Crawl engine (Phase 1)

How the pipeline of handoff section 5 is built:

- **Seeding.** Spider mode queues the start URL and reads the sitemaps named in the start host's robots.txt into `sitemaps` and `sitemap_entries` (recorded for comparison, not crawled). List mode queues the list; sitemap mode reads the sitemap (through indexes) and queues its entries. List and sitemap modes follow no links; their seed hosts are internal. Seeding is idempotent and sets `crawl_meta.seeded` when complete, so an interrupted seed runs again on resume.
- **Frontier and claims.** The scheduler claims queued URLs through the writer (`ClaimURLs`, one `UPDATE ... RETURNING`), up to twice the worker count at a time, ordered by depth then id. It claims only the lowest queued depth and nothing deeper than the shallowest depth still in flight, so depth d+1 starts after depth d drains: every URL gets its shortest click depth whatever order workers finish in, which makes depth, `max_depth` and the golden output deterministic. URLs waiting out a back-off (`not_before`) hold their level.
- **Discovery.** A page's links, its first redirect hop (also for an external URL, which is otherwise checked with HEAD only; the target of a URL found by a link, a sitemap or another source has that URL's depth, and a hop found by a redirect adds one), head and header canonicals, hreflang targets and pagination links are inserted with `ON CONFLICT DO NOTHING` in the same operation as the page. A URL outside the scope is external: it is queued for a status check (HEAD, GET on 405 or 501) unless external checks are off, and its own links are never read. Internal URLs beyond `max_depth` or failing the include and exclude expressions are inserted as `skipped` with a reason, so each is listed once.
- **Workers.** Each claimed URL goes through robots.txt (per-origin cache; RFC 9309 semantics; a robots.txt that cannot be fetched at all fails the URL, one answering 5xx or 429 skips it), a per-host slot (`per_host`, default 5), the optional URLs-per-second cap, the host's back-off, then the fetch. A 429 or 503 is retried up to `max_retries` times after `Retry-After` (or 1, 2, 4 s), capped at `max_backoff`, and holds the whole host meanwhile. Redirect hops pass robots.txt and the rate cap before the fetcher requests them (`fetch.Request.BeforeHop`). Credentials and custom headers go to internal URLs only, and over http only when the crawl started on http.
- **Inline stage.** HTML bodies (of any status) are parsed; headers add Link canonicals, hreflang and X-Robots-Tag; indexability is decided (blocked by robots, fetch error, redirect, 4xx, 5xx, other non-200, noindex for all crawlers or Googlebot, canonicalised); links are only followed from 2xx pages. Raw HTML is stored zstd-compressed when `store.raw_html` is on.
- **Single writer.** Every page is one `Result` operation (URL row with the grid copies, page fields, headings, links, images, hreflang, structured data, hops, body, discovered URLs), submitted asynchronously and committed in batches of 200 or every 500 ms. Claims use `Exec`, which commits what was submitted before them.
- **Lifecycle.** Pause stops claiming and lets in-flight URLs (and their renders) finish. Stop and cancellation cancel in-flight requests and renders and return those URLs to the queue (`Requeue`). Completion and stop run the analysis pass (`internal/analyze`, state `analysing`; see below); `Service.Stop` on a paused or interrupted crawl runs it too. `crawl_meta.state` records running, paused, interrupted or complete. A killed process leaves `fetching` rows, which `Open` resets to `queued`.
- **Counters.** Atomic counters in the engine (including rendered pages and render failures); `Service.Watch` samples them every 250 ms.

## Rendering (Phase 2)

- **When.** Render mode `off` (default), `all` (every internal HTML page answering 2xx) or `auto` (R10: pages whose raw HTML has a framework mount point such as `#root` or `#__next` with no content, fewer than 50 words and a script, or inline scripts more than three times the size of the text on a page under 300 words; these thresholds are this tool's defaults).
- **Where in the pipeline.** A worker fetches and parses the raw page, releases its host slot, then asks the pool for a tab; waiting for a tab is the back-pressure on workers. Raw and rendered observations of a page are written in one `Result`. A render cut short by stop or cancel returns the URL to the queue.
- **Browser.** `render.Pool`: one browser started with each run and stopped when it ends (any outcome), M tabs (default 4), a fresh browser context per page, a throwaway profile `<binary>-render-<pid>-*` in the temp directory. The page's own document is served to the browser from the raw response bytes (decoded to UTF-8, `charset=utf-8`), so rendering does not request the page twice and grows from the same bytes as the raw observation; subresources are requested by the browser.
- **Wait strategy.** Load event, then network idle (at most two requests in flight for `idle_wait`, 500 ms), capped at `wait_cap` (5 s) after load; hard `timeout` 30 s. Mobile viewport 412x732 (device scale 2.625, touch) or desktop 1366x768; the crawl's user agent.
- **Interception.** Every request the page makes is paused (CDP Fetch domain): images, fonts and media are skipped by default; the network policy's URL check and robots.txt (crawl's token, when respected) can block it. The browser reaches the network only through a local proxy that dials through `netpolicy` (`--proxy-server`, loopback not bypassed, WebRTC limited to the proxy) and accepts only hosts of requests interception let through, so the browser makes no connection of its own (no calls home) and, under `strict`, a name resolving to a private address is refused at connection time. Site isolation is turned off so cross-site frames stay in the intercepted page.
- **Captured.** Rendered DOM (parsed by the same parser, stored as `source = rendered` rows beside the raw ones), final URL, console messages and uncaught exceptions, failed requests (network errors and status 400+) and blocked requests with reasons, load and total time, a compact accessibility tree with the DOM nodes that have click listeners (zstd JSON), optional viewport PNG (R11), optional rendered HTML (`store.rendered_html`), and the per-field diff (`render_diff`: title, description, canonical, meta robots, H1, links, word count, each with `changed` and `only_rendered`). Links found only in the rendered DOM are queued with `discovered_via = rendered_link`. A failed render stores `render_state = failed` and the reason, never a rendered page.
- **No browser outlives the crawler.** The browser is driven over its DevTools pipe, which closes when the crawler exits for any reason; Chromium then exits (observed on Linux with and without Pdeathsig). On Linux chromedp also sets `PR_SET_PDEATHSIG`. `Close` kills leftovers using the profile (Linux) and removes it; profiles left by a killed crawler are removed at the next start.
- **Provisioning.** `render.Provisioner`: configured path or `PEAKFOCAL_BROWSER` (via `brand.EnvPrefix`), installed Chrome, Chromium or Edge, the managed `chrome-headless-shell` in `<user cache>/<binary>/browser`, then (only with consent) the Stable download from the Chrome for Testing JSON endpoint over HTTPS, checked by length, size floor and cap, zip CRC-32 and the binary's presence, its SHA-256 recorded in `manifest.json`.

## Analysis pass (Phase 2)

`analyze.Run` runs when the frontier empties or a crawl is stopped; each step rebuilds what it wrote:

1. `Finalize` (Phase 1): sitemap entries and link and image targets resolved, `in_sitemap`, redirect targets, inlinks and outlinks.
2. A1 exact duplicates: groups of indexable 2xx internal pages sharing a non-empty title, description, first H1 or content hash.
3. A6 near duplicates: SimHash of the visible words (weighted by frequency), pairs within `analysis.near_duplicate_distance` bits (default 3) found through four 16-bit bands, union-find into `near_content` groups (exact duplicates of each other are left to A1).
4. A2 redirect chains (two hops or more, or loops, with the whole path) and canonical chains (two steps or more, or loops, walked to 10 steps).
5. A3 and G3: rendered inlinks, `linked_only_after_js`, and `orphan` (an internal page no crawled page links to, raw or rendered, other than the start URL, redirect targets and image checks; not computed in list mode).
6. D5 and A5: sitemap `xhtml:link` alternates of crawled entries become hreflang rows of source `sitemap`; `has_return` is 1 when the target annotates the page back by any method, 0 when not, NULL when the target was not crawled.
7. A4 and a summary: counts (duplicate groups, chains, loops, orphans, sitemap URLs not crawled, indexable URLs not in a sitemap, hreflang without return, pages linked only after JavaScript, fields changed by or only after JavaScript, render failures) stored as JSON in `crawl_meta.analysis`.
8. Site rules (Phase 2b): the findings of every site rule are replaced from what steps 1 to 7 computed, written in batches of 500 URLs, and every finding's evidence sample is refreshed in URL order.

Page rules run earlier, inline: the crawl engine runs them on each `store.Result` just before submitting it, and the hits are written in the same transaction (one `findings` row per rule, one `finding_urls` row per URL with that URL's observation, evidence and source flag). `rules.Runner.Rerun` (service `RerunRules`, CLI `findings --rerun`, complete crawls only) empties the deterministic findings and runs both kinds again on an existing file, marking `crawl_meta.rules_state` while it runs; findings keep their ids when their rule fires again, and running it twice gives the same findings.

## CLI (Phase 1)

`crawl`, `resume`, `query`, `export` (CSV, NDJSON, XLSX), `findings` (filters, windowing, `--urls <finding id>`, `--format md`, `--rerun` with `--threshold`, `--disable`, `--enable`; Phase 2b), `browser` (`detect`, `install --yes`, `remove`), `ai-access` and `llms-txt` (Phase 3) and `version`; `export` also writes `--format markdown` (corpus directory) and `pages-ndjson`. Every crawl setting has a flag, rendering included (`--render`, `--render-tabs`, `--viewport`, `--browser`, `--render-timeout`, `--render-wait-cap`, `--render-idle`, `--load-media`, `--store-rendered-html`, `--screenshots`, `--check-images`, and `--no-sandbox`, which is never stored); `--config` reads a TOML profile file and `--profile` a saved profile, and flags the user sets override them. Secrets come from `PEAKFOCAL_BASIC_AUTH_PASSWORD`, `PEAKFOCAL_PROXY_USER` and `PEAKFOCAL_PROXY_PASSWORD` (the prefix is `brand.EnvPrefix`) and are given again on resume. Progress goes to stderr once a second; `--json` prints only the final status, rows or export result on stdout. Exit codes: 0, 1 runtime error or interrupted, 2 usage error (including invalid configuration and unknown files), 3 findings at or above `--fail-on` (deterministic findings only). Phase 4 adds `report`, `assess` (`--llm`, `--dry-run`, `--show-prompts`, `--model`, `--max-pages`, `--max-chars`, `--min-chars`, `--token-budget`, `--max-output-tokens`, `--max-attempts`) and `diff` (Proposed). Ctrl-C or SIGTERM closes the crawl resumable. The default crawl file is `<host>-<UTC timestamp>.peakfocal` in the current directory.

## Agent-native checks (Phase 3)

- **In the engine** (`internal/crawl/agent.go`), for each internal HTML page answering 2xx: token estimates and usage-preference and `Vary` headers; the main-content Markdown (`store.markdown`, on by default) with its extraction record; the Markdown probe (`agent.markdown_probe`, on): `Accept: text/markdown`, the declared alternate, else the `.md` twin (given up per host after ten misses), then parity with the extracted main content. Every extra request is to the page's own host, passes robots.txt, the rate cap and the network policy, runs in the page's host slot, follows at most one redirect (requested again under the same checks), backs the host off on 429 or 503, and is neither counted toward `max_urls` nor stored as a URL. Rendered pages add the rendered-text estimate and the accessibility checks. robots.txt of internal origins is stored when fetched; the start origin's llms.txt is fetched at seeding (`agent.llms_txt`, on) and the URLs it lists are queued only when the frontier is exhausted.
- **On read** (`internal/aiaccess` through the service): the bot matrix and flags, usage-preference parsing and conflicts, the llms.txt check and the draft are computed from what the crawl file stores, with the user-agent list resolved at that time.
- **Rules**: 15 AI access rules (site rules over stored robots.txt and llms.txt; page rules over the probe, headers and accessibility rows that `store.Result` carries and `EachStoredPage` rebuilds).

## AI Readiness Audit (Phase 4a)

- **Score** (`internal/score`, `docs/RUBRIC.md`). Four categories with proposed weights (AI crawler access 30, content extractability 30, internal discoverability 25, structured data 15), each rule in at most one, per-check points in `rubric.json`. Only deterministic findings count. A check is not assessed, never failed, when a stored fact says it could not run: the rule was turned off, the analysis pass did not run, robots.txt was unreachable, no sitemap URL was read, the crawl did not follow links, or its page population is empty (no rendered page, no accessibility tree, no served Markdown, no https page). The service reads these facts (`store.PageCounts`, `SitemapURLCount`, `RobotsFiles`, `crawl_meta`) from the file, never from the configuration alone. Category scores need 20% of their points assessed; the overall score needs 50% weighted coverage and complete findings.
- **Report** (`internal/report`). Seven sections from the crawl file: summary and score with the category table, the not-assessed list and the technical count; quick wins; blockers; findings by rule category with evidence, example URLs (first five in URL order) and path groups (first 5,000 URLs); the inferred assessments (Phase 4b: only with `IncludeAssessments`, from the run stored in the file, with the table of content sent to which provider; without it the section says none was sent, or that stored ones were left out); the prioritised action list; methodology (method text, rubric results for this crawl, prioritisation, configuration, versions and timestamps, the robots.txt record, LLM use, limitations).
- **Determinism.** Everything comes from the file and the rubric; the generated-at header is the only clock input, fixed by `ReportOptions.GeneratedAt`, `--generated-at` or `SOURCE_DATE_EPOCH`. `service.TestReportDeterministic` compares two reports byte for byte; `TestReportGolden` compares a fresh fixture crawl's report with `internal/service/testdata/golden_report.md` and `.html` after replacing ports and crawl times.
- **Interfaces.** CLI `peakfocal report <file>` (`--format md|html|both`, `--out`, `--json`, `--generated-at`, `--rubric`, `--overwrite`); MCP `export_report` formats `report_markdown` and `report_html`, answering with a compact score (still six tools; the rubric file is operator-only).

## Inferred assessments and the findings diff (Phase 4b)

- **Inferred assessments** (`internal/assess`, `internal/llm`, `service.Assess`). Off by default: a run needs `AssessRequest.Enable` (CLI `peakfocal assess <file> --llm`) and a key; a dry run needs neither and sends nothing. Candidates are internal, indexable pages that answered 200 with stored main-content Markdown, in URL order. One request per page asks for the three assessments (entity clarity, citation and evidence readiness, content usefulness) with rating, summary, one to three verbatim passages, suggestion and confidence. They are stored as findings of kind `inferred` (one per assessment and URL, with a provenance JSON naming provider, model, prompt version, input hash and time), beside `llm_runs` and `llm_inputs` (schema 6), an append-only log of every run and every page sent; a run that kept assessments replaces the stored inferred findings in the same transaction, a run that kept none leaves them. Rule re-runs never touch them; finding listings, status counts, `--fail-on` and the diff use deterministic findings only unless the kind is asked for; the score reads deterministic findings only (ADR 0014). MCP is unchanged: `get_findings` lists them only with `kind: inferred` and `export_report` never includes them.
- **Findings diff** (`service.Diff`, Proposed). Opens both files read-only and privately, reads every (rule, URL) pair of their deterministic findings and sorts them into new, resolved, unchanged and not rechecked (the after crawl could not have run the rule on the URL: not fetched, rule or probe off, not rendered for a rendering check, no 2xx HTML answer for a page check, not indexable for an indexable-only check, an incomplete crawl for a site check). CLI `peakfocal diff <before> <after>` (`--format md|json`, `--fail-on-new <severity>` exits 3).

## Desktop app (Phase 5a)

- **Build.** The root `main.go` and `internal/desktop/wails.go` carry the `desktop` build tag; they are the only files that import Wails. Everything else in `internal/desktop` is plain Go, so `go build ./...`, `go vet ./...`, the linter and `go test ./...` run with `CGO_ENABLED=0` as before and never compile Wails. `wails3 build` (Taskfile from `wails3 init`, `EXTRA_TAGS` defaults to `desktop`) builds `frontend/`, regenerates the bindings and links `bin/peakfocal-desktop`; on Linux without WebKitGTK 6.0 add `gtk3` (`make desktop DESKTOP_TAGS=desktop,gtk3`).
- **Services.** Four bound services wrap `internal/service`: `CrawlAPI` (start, open with a read-only fallback, pause, resume, stop as a background analysis job, close, status), `DataAPI` (navigation sections, windows of rows, section counts, field catalogue, the inspector's details, links and stored documents), `SettingsAPI` (app information, defaults, validation, profiles, the active profile, user agents, browser status and download, recent crawls) and `ExportAPI` (exports and reports as background jobs). `internal/desktop/brandgen` writes `frontend/src/generated/brand.ts` from `internal/brand` (`go generate ./internal/desktop`).
- **Events.** `crawl:stats` (status, run time, process memory) at most once per 250 ms per crawl and only when something changed (a timer waits out the rest of the interval, so a busy crawl gets close to four a second; run time is the time the pump saw the crawl running); `crawl:state` on every state change; `crawl:changed` (throttled like the stats) tells the grid to re-query; `job:progress` for exports, the analysis pass after Stop and the browser download. The payloads are registered with Wails, so the generated TypeScript listeners are typed.
- **Grid.** A navigation section is a view plus a fixed filter (presentation only); the interface adds a type chip, a URL filter, a sort and its columns, and Go runs the query. The grid asks for blocks of 100 rows around the visible range, keeps at most six blocks, counts once per query change, and re-queries the visible blocks and the counts at most once a second (counts every two seconds) on data-changed events and on state changes (the analysis pass fills inlinks and duplicates without new pages). Cells arrive as display text (numbers, RFC 3339 times, `true`/`false`), so no untyped value crosses into TypeScript. The scroll area is capped at 32,000,000 pixels (about 1,066,000 rows at 30 px); longer lists say so and are reached by filtering or sorting.
- **State.** Recent crawls (at most 20) and the active profile live in `<user config dir>/peakfocal/desktop.json` (owner-only); profiles are the TOML files of `internal/config`, saved without the crawl target. New crawl files go to `~/Documents/<product>` (or `~/<product>` without a Documents folder). Nothing is sent anywhere.
- **Security.** The window loads only the embedded `frontend/dist`; production builds carry a Content Security Policy (`default-src 'self'`, no inline or remote script, no remote fonts). Crawled HTML and every crawled value are React text nodes; Biome forbids `dangerouslySetInnerHTML` and a test scans the sources for HTML sinks, remote assets and the product name.

## Desktop app (Phase 5b)

- **Services.** A fifth bound service, `AnalysisAPI`, serves the analysis screens through the service in windows: findings with severity counts and shares, a finding's detail (with its URLs grouped by path pattern, `service.FindingGroups`) and URLs, the raw-versus-rendered comparison (stored per-field diff, `RenderInfo`, and a bounded Myers line diff of up to 512 KB of each document for the side-by-side view, `linediff.go`), saving both documents, the agent record, the AI access audit, the llms.txt draft and its saving (generated again in Go from a chosen path), the report preview (written to a temporary folder and read back), the folder tree and depths, and duplicate groups and their URLs. `CrawlAPI` gains `StartWith` and `ResumeWith` (credentials in memory, `SetSecrets`) and `PendingOpens`; `SettingsAPI` gains the update-check setting and check, `RenameProfile`, and build details in `AppInfo`; `ExportAPI` gains `StartFindingURLs` and report exports with stored assessments.
- **Navigation.** A section names its screen (`grid` or findings, structure, duplicates, compare, agent, ai_access, report); screen-only sections have no view and no count. "Selected page" screens work on the URL selected in any list, or a typed one.
- **Events.** `app:open-file` when the operating system asks to open a crawl file (command line, file association, a second launch forwarded by the single-instance lock) and `app:menu` for the application menu's commands and shortcuts.
- **Security.** The HTML report is shown only in an `iframe` with `sandbox=""` and `srcdoc` carrying its own Content Security Policy; the app's policy keeps `frame-src 'none'`. Everything else crawled stays text. Secrets live in the front end's store in memory and reach Go only when a crawl starts or resumes.
- **Update check.** `service.CheckUpdate` reads GitHub's latest-release document (or a small `{version, url, notes}` document) from `brand.UpdateEndpoint()`: `brand.UpdateURL` when a release build sets it, else the placeholder repository `brand.ReleaseRepo` only once `brand.ReleaseRepoConfirmed` is true; an empty address counts as not configured and contacts nothing; the desktop layer never calls it when the user's switch is off. The CLI never checks.

## Service layer surface

`internal/service.Service` is the only API. It embeds its groups; see `internal/service/service.go` for signatures and doc comments.

| Group | Operations |
| --- | --- |
| `Lifecycle` | `Start`, `Open` (read-write or read-only), `Resume`, `Pause`, `Stop`, `Close`, `Status`, `Watch` (at most 4 updates per second), `List`, `SetSecrets` (credentials for a reopened crawl, Phase 5b) |
| `Queries` | `Rows(id, query.Request)`, `Page(id, PageRequest)` in one of seven representations, `Links(id, LinksRequest)`; Phase 5b: `Counts(id, view, filters)` (several counts in one pass), `RenderInfo(id, url)` (timing, console, requests, screenshot), `Structure(id, StructureRequest)` (one level of the folder tree) |
| `FindingQueries` | `Findings(id, FindingFilter)` returning `StoredFinding` (the twelve fields plus the numeric `finding_id` and the rule title), `Finding(id, findingID)`, `FindingURLs(id, findingID, offset, limit)`, `FindingURLEvidence` (the same window with each URL's observation and evidence), `RerunRules(id, RulesRequest)` |
| `Exports` | `Export(id, ExportRequest)`: CSV, NDJSON, XLSX, Markdown corpus, page-record NDJSON (Phase 3), findings Markdown, Markdown and HTML reports (Phase 4, with the score in `ExportResult.Score`) |
| `Reports` | `Report(id, ReportRequest)`: the AI Readiness score and, for the paths named, the Markdown and HTML reports (Phase 4); `ReportOptions.IncludeAssessments` adds section 5 (Phase 4b) |
| `Assessments` | `Assess(id, AssessRequest)`: plan, dry run or run of the inferred assessments; every run is added to the send log, and a run that kept assessments replaces the stored ones (Phase 4b); `AssessmentStatus(id)`: whether a key is present (never the key) and what is stored (Phase 5b) |
| `Updates` | `CheckUpdate(UpdateRequest)`: the desktop app's update check; a placeholder endpoint contacts nothing (Phase 5b) |
| `Diffs` | `Diff(DiffRequest)`: the findings-only diff of two crawl files by path (Phase 4b, Proposed) |
| `AgentQueries` | `AIAccess(id, AIAccessRequest)`: bot matrix per crawled origin, flags, usage preferences and conflicts, llms.txt check, pages with usage headers, caveats; `DraftLLMsTxt(id, LLMsTxtRequest)` (Phase 3) |
| `Browsers` | `DetectBrowser`, `InstallBrowser` (requires consent), `RemoveBrowser` |
| `Profiles` | `DefaultConfig`, `ValidateConfig`, `ListProfiles`, `LoadProfile`, `SaveProfile`, `DeleteProfile` |

Crawl ids are the crawl file's base name. Lifecycle states and allowed transitions are `service.CanTransition`: idle to running or analysing; running to pausing, stopping or analysing; pausing to paused or stopping; paused to running or stopping; stopping to analysing; analysing to complete; complete to running (resume with raised limits).

Every list paginates with an offset and a limit capped at `query.MaxLimit` (1000); page content is capped at `PageRequest.MaxBytes` (default 256 KB) and paged with `PageRequest.Offset` (bytes, Phase 3b). Errors wrap `ErrNotFound`, `ErrInvalid`, `ErrState`, `ErrConsent` or `ErrNotImplemented`. MCP tools map onto these: `crawl_start` and `crawl_status` to Lifecycle, `query` to `Rows`, `get_page` to `Page`, `get_findings` to FindingQueries, `export_report` to `Export`.

## Windowed queries

A `query.Request` names a view, conditions (`eq`, `ne`, `lt`, `le`, `gt`, `ge`, `contains`, `not_contains`, `prefix`, `in`, `is_null`, `not_null`), up to four sort keys, the fields to return, an offset and a limit. `Request.Validate` checks every name against the view's field catalogue (`query.Fields`) before `store.Query` builds SQL; field names map to fixed column expressions inside the store, every value is a bound parameter, `LIKE` wildcards in user text are escaped, and the row id is always the last sort key so windows are stable. `CountTotal` adds a `COUNT(*)` only when asked. The CLI and MCP accept the compact syntax `status_code>=400`, `title~widget`, `url^=https://a/`, `canonical:null`, `content_type:in:text/html,application/pdf` and `-status_code` for sorting.

Large files (Phase 5b, docs/BENCHMARKS.md): `Query` remembers the sort keys of the first and last rows of recent windows and reads a following window with a seek condition from the nearest one instead of skipping rows by offset (dropped when the file changes); a window past the middle of an exactly counted result is read from the end; a filtered window sorted by another indexed field walks the sort index or sorts the matches, whichever reads fewer rows (`store/plan.go`). `CountMany` counts several filters of one view in one pass.

Views: `urls`, `links`, `images`, `redirects`, `headings`, `hreflang`, `structured_data`, `sitemap`, `duplicates`, `duplicate_groups` (Phase 5b), `findings`, `finding_urls`, `render`, `render_diff`, `chains` (the last two from Phase 2), `agent` and `llms_links` (Phase 3b, over the Phase 3a tables; their fields filter but do not sort, except `url` and `id`, because no index backs them and they hold at most one row per page). MCP `query` adds `ai_access`, served from the computed AI access audit rather than a table.

## Crawl file schema (v7)

One SQLite file per crawl (extension `.peakfocal`), WAL mode, `PRAGMA application_id = 0x53574346`, schema version in `PRAGMA user_version` (ADR 0021). One writer goroutine owns a single write connection and commits in batches (200 operations or 500 ms); queries use a separate pool opened with `mode=ro` and `query_only`. On close the WAL is checkpointed so the crawl is one file again. Times are Unix milliseconds; booleans are 0 or 1; `source` columns hold `raw` or `rendered` (hreflang also `header` and `sitemap`). The authoritative DDL is `internal/store/schema.go`.

| Table | Holds | Indexed for sort and filter |
| --- | --- | --- |
| `crawl_meta` | Key-value metadata: tool name and version, created, started and ended times, state, start URL, persisted config (JSON, secrets removed), environment, robots mode, network policy | key |
| `urls` | Frontier and results in one table: URL, `url_hash` (xxhash64, unique: the dedupe key), host, internal flag, state (`queued`, `fetching`, `done`, `failed`, `skipped`), skip reason, how and from where it was discovered, depth, attempts, `not_before` (back-off), status, content type, size, transfer size, response time, fetch time, final URL, redirect count and target, robots verdict and matched line, indexability and reason, error, in-sitemap flag, inlinks, unique inlinks, outlinks, render state, and copies of the raw page fields the grid sorts on (title and length, description and length, H1 and count, canonical, header canonical, meta robots, X-Robots-Tag, word count, content hash, lang), written in the same transaction as `page_fields` | frontier `(state, depth, id)` plus every exposed column |
| `page_fields` | One row per URL and source: title (length, count), description (length, count), first H1 and H1/H2 counts, canonical (HTML and header, count), meta robots, X-Robots-Tag, noindex and nofollow flags, lang, charset, word count, content hash, rel next and prev, meta refresh, link, image and structured-data counts; schema 5 adds the http subresources of a raw https page (`insecure_subresources`, JSON, blockable first, at most 50; `[]` when none, NULL for http pages) | `(source, column)` for every grid column |
| `headings` | URL, source, level, ordinal, text | url, level, ordinal, text, source |
| `links` | Source URL id, target URL id (when in the frontier), resolved target URL, source, element, anchor, image alt, rel, nofollow, position, internal flag, ordinal | source page, target, target URL, anchor, rel, nofollow, position, internal, element, source |
| `redirect_hops` | URL id, hop number, from, to, status | status, from, to, hop |
| `images` | Page URL id, image URL id, src, source, alt, has-alt, alt length, width, height, in-link, loading, ordinal | page, image, src, alt, has-alt, alt length, width, height, in-link, source |
| `hreflang` | URL id, source, language, href, target URL id, valid flag, has-return flag | url, target, lang, href, valid, has-return, source |
| `structured_data` | URL id, source, format (`json-ld`, `microdata`, `rdfa`), types, parse status and error, raw JSON-LD | url, format, types, parse status and error, source |
| `sitemaps` | Sitemap URL (unique), kind (`index`, `urlset`), parent, status, error, entry count | url |
| `sitemap_entries` | Sitemap id, loc, URL id, lastmod, changefreq, priority | sitemap, url, loc, lastmod, changefreq, priority |
| `bodies` | Raw HTML, rendered HTML, extracted Markdown, site-served Markdown; zstd or identity encoding; optional | `(url_id, kind)` unique |
| `extractions` | Markdown extraction method, version, low-confidence flag, warnings (JSON); schema 4 adds the source document (raw) and the main content's word count | url |
| `agent_pages` (4) | Per page: token estimates (raw HTML, raw text, rendered text, Markdown), main-content start (bytes, tokens, ratio), `Content-Usage`, `Content-Signal` and `Vary` headers, a Link-header Markdown alternate, accessibility checks (checked flag, unnamed controls, unlabelled fields, click handlers on non-interactive elements, issues JSON) | url |
| `markdown_probes` (4) | Per page: the `Accept: text/markdown` answer (status, type, Markdown or not, `Vary: Accept`, token-count header), the declared alternate and the `.md` twin with their answers, where the served Markdown came from and its size, parity coverage, missing sections (JSON), note, errors | url |
| `robots_files` (4) | robots.txt of each crawled origin: URL, status, availability, body, error, fetch time | origin (unique) |
| `llms_txt`, `llms_links` (4) | /llms.txt of the start origin (status, type, body, error) and the links it lists (section, title, normalised URL and its hash, Optional flag) | origin (unique); link hash |
| `render_diag` | Render status (`ok`, `failed`, `timeout`), error, final URL, timings, console, failed and blocked request counts and details, accessibility tree (zstd JSON); schema 2 adds viewport, browser version and screenshot (PNG) | status, error, final URL, timings, counts |
| `render_diff` (2) | Per URL and field (title, description, canonical, meta robots, H1, links, word count): raw value, rendered value, changed, only after JavaScript, detail (JSON: links added and removed) | field, raw, rendered, changed, only_rendered |
| `chains` (2) | Redirect and canonical chains: kind, starting URL, length, final URL and id and status, loop flag, path (JSON) | kind, url, length, final URL, final status, loop |
| `sitemap_alternates` (2) | `xhtml:link` hreflang alternates of a sitemap entry | entry |
| `duplicate_groups`, `duplicate_members` | Groups of URLs sharing a title, description, H1 or content hash, and near-duplicate content (`near_content`) | `(kind, value_hash)` unique, size, value; member url |
| `findings` | Rule id, rule title, category, severity, severity rank (virtual: error 3, warning 2, notice 1), kind, observed, evidence (JSON sample of the first 20 URLs in URL order), threshold, rationale (JSON), why, fix, validate, confidence (inferred only, enforced by a CHECK), URL count, created time; one deterministic finding per rule (partial unique index); the view hides findings with no URLs (emptied by an analysis pass or re-run in progress) | rule, title, category, severity, severity rank, kind, URL count, confidence |
| `finding_urls` | Finding id, URL id, evidence source, per-URL evidence (JSON) | url, source |

`store.TestSortableColumnsAreIndexed` fails if a sortable field of any view lacks an index, and `store.TestSortUsesIndex` checks with `EXPLAIN QUERY PLAN` that sorting any view by a column of its base table (including every raw field of the URL grid) needs no temporary sort. Sorting by a joined column (rendered values in the URL grid, the page URL in the links, images or headings views) may still sort in a temporary B-tree; those views are normally filtered to one page, and the Phase 1 scale benchmark decides whether they need copies too.

Opening a crawl file read-write takes an exclusive OS lock on `<file>.lock` (`flock` or `LockFileEx`), so two processes never write one crawl; the OS releases it if the process dies. Read-only opens take no lock. Migration 2 (Phase 2) added `render_diff`, `chains`, `sitemap_alternates`, `urls.rendered_inlinks`, `urls.linked_only_after_js`, `urls.orphan`, `page_fields.simhash` and three `render_diag` columns. Migration 3 (Phase 2b) added `page_fields.canonicals` (every distinct canonical target, JSON), `findings.title`, the virtual `findings.severity_rank` and a unique index on the rule id of deterministic findings. Migration 4 (Phase 3) added `agent_pages`, `markdown_probes`, `robots_files`, `llms_txt`, `llms_links` and two `extractions` columns; the bot matrix and usage preferences are computed from the stored robots.txt on read, so editing the user-agent list needs no re-crawl. Migration 5 (Phase 4) added `page_fields.insecure_subresources` for the mixed-content rule; files from before it count mixed content as not assessed. Migration 6 (Phase 4b) added `llm_runs` and `llm_inputs` (the append-only send log of the inferred assessments) and `findings.provenance`.

Schema 7 (v0.2.0) adds `page_fields.body_canonicals` (JSON array of `rel=canonical` links found in `<body>`, `[]` for a raw page with none) and `sitemaps.truncated` (`entries` or `bytes` when a sitemap file exceeded the protocol's 50,000-URL or 50 MB limit, `fetch_limit` when the crawl's response size limit cut it before the parser saw all of it, the empty string when read whole). Both are NULL in files written before schema 7, and the rules that read them (`CANONICAL_OUTSIDE_HEAD`, `SITEMAP_TOO_MANY_URLS`) treat NULL as not recorded and report nothing. `robots.File.Problems` lists the robots.txt lines the parser ignored; `ROBOTS_TXT_SYNTAX` re-parses the stored `robots_files.body` to read it, so it needs no column.

On opening a file read-write, any URL in state `fetching` is reset to `queued`; that is how a killed crawl resumes.

## Concurrency, pipeline and layout (from handoff section 5)

The system is one modular Go application: a pure-Go core, a shared service layer, and three thin interfaces on top. No microservices.

```text
Interfaces      cmd/peakfocal (CLI + `mcp` subcommand)      main.go (desktop, Wails)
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
├── cmd/peakfocal/             # CLI entry point, including the `mcp` subcommand. No Wails, no CGO.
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