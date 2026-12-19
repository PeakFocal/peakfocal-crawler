# Phase checklists

Each phase ends with its checklist from `docs/ROADMAP.md`, marked pass, fail or not verifiable here, with the evidence. Decisions taken during the phase are in `docs/DECISIONS.md`.

## Phase 0: Foundation (22 Nov 2026)

Verification run on the development machine (Linux x86_64, Go 1.27.3, golangci-lint 2.15.0, Chromium and Google Chrome installed):
`gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 14 packages pass; `go test -tags chrome ./internal/render` passes with Chrome and with Chromium (`SITEWISE_BROWSER=/usr/bin/chromium`); `make cross` builds `cmd/sitewise` and `go build ./...` with `CGO_ENABLED=0` for darwin, linux and windows on amd64 and arm64; `GOOS=darwin` and `GOOS=windows` `go vet -tags chrome ./...` clean; `go test -race` clean for the store, fixture site, fixture command and MCP packages. A separate review (checker agent) was run before closing the phase; its findings were fixed or logged in `docs/DECISIONS.md`.

| Item | Result | Evidence |
| --- | --- | --- |
| Repository created and `docs/` copied in; repository location, module path and org answered | Pass (defaults) | Git repository in this folder; module `github.com/cnu/sitewise` (ADR 0019); no remote created, as instructed. The GitHub org is not chosen; nothing is pushed. |
| Product name in one constants file | Pass | `internal/brand`; `internal/archtest` fails on the name in any other non-test string literal. |
| CI green on macOS, Windows and Linux, including a `CGO_ENABLED=0` cross-compile of `cmd/sitewise` | Not verifiable here | `.github/workflows/ci.yml` has lint, import-guard, test (3 OS), rendering (3 OS) and six-target cross-compile jobs. It has never run: no remote exists and nothing may be pushed. Every command it runs passes locally on Linux, and the six-target cross-compile passes locally. |
| Lint clean (`golangci-lint`) | Pass | v2.15.0, configuration `.golangci.yml`, 0 issues, including `chrome`-tagged files. |
| Fixture site in `testdata/` with every case in handoff section 14 | Pass (location changed) | `internal/fixturesite` and `cmd/fixture` (ADR 0020 explains why not `testdata/`). `fixturesite.Cases()` lists the 22 cases; `TestEveryCaseHasRoutes` and `TestRoutesAnswerWithExpectedStatus` check every route, and per-case tests check content (redirect hops, robots groups, sitemaps, hreflang return links, encodings, sizes, delays, 429, JavaScript pages, Markdown negotiation, llms.txt, JSON-LD, images, external host). |
| Three library ADRs written | Pass | ADRs 0016 (MCP SDK), 0017 (HTML to Markdown), 0018 (main-content extractor), each with a compiling smoke test. ADRs 0019 to 0021 record the other defaults. |
| chromedp spike renders one fixture page on all three operating systems and leaves no process behind | Pass on Linux; macOS and Windows not verifiable here | `internal/render/spike_chrome_test.go` renders `/js/app` (content exists only after JavaScript), then closes the browser gracefully and by cancelling the allocator, and finds no surviving process with its profile directory and a dead root process. Process scans for macOS (`ps`) and Windows (CIM) are written but have only been compiled. |

Shared contracts delivered for later phases (beyond the roadmap checklist): `internal/query` (windowed-query contract), `internal/store` (schema v1, migrations, writer, `Query` over 12 views with injection tests and an index check), `internal/parse` (`PageData`, first `Parse`), `internal/rules` (finding model, catalogue, `docs/RULES.md` generation), `internal/config` (`CrawlConfig`, profiles), `internal/service` (interface, types, state machine, `Unimplemented`), `internal/archtest` (import guard). `docs/ARCHITECTURE.md` now holds the final schema and service surface.

Gaps and follow-ups: mixed-content fixture needs a TLS host (later phase); user-agent presets other than the crawler's own arrive in Phase 1; AI-access tables arrive as migration 2 in Phase 3; the CI workflow needs one real run once a remote exists.

## Phase 1: Crawler and CLI (22 Nov 2026)

Verification run on the development machine (Linux x86_64, go1.27.3-X:nodwarf5 linux/amd64, golangci-lint 2.15.0): `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=windows` and `GOOS=darwin`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 21 packages pass; `go test -race` clean for crawl, fetch, robots, netpolicy, service, store, export and (with `-short`) the CLI; `cmd/sitewise` cross-builds with `CGO_ENABLED=0` for windows/amd64, windows/arm64, darwin/amd64, darwin/arm64 and linux/arm64.

| Item | Result | Evidence |
| --- | --- | --- |
| C1 breadth-first crawl from a start URL | Pass | `crawl.TestFixtureCrawl`; claims are ordered by depth then id, one level at a time (`store.TestClaimBreadthFirstWithLevelBarrier`). |
| C2 scope: subdomains, host, folder | Pass | `urlx.TestScope` (public-suffix domains, ports, IP and single-label fallbacks, folder prefixes). |
| C3 list mode and sitemap mode (sitemap index, gzip) | Pass | `crawl.TestModes`, `sitemap.TestFixtureSitemaps`. |
| C4 robots.txt respected; ignore-but-report setting | Pass | `crawl.TestFixtureCrawl` (wildcard, `# Phase checklists

Each phase ends with its checklist from `docs/ROADMAP.md`, marked pass, fail or not verifiable here, with the evidence. Decisions taken during the phase are in `docs/DECISIONS.md`.

## Phase 0: Foundation (22 Nov 2026)

Verification run on the development machine (Linux x86_64, Go 1.27.3, golangci-lint 2.15.0, Chromium and Google Chrome installed):
`gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 14 packages pass; `go test -tags chrome ./internal/render` passes with Chrome and with Chromium (`SITEWISE_BROWSER=/usr/bin/chromium`); `make cross` builds `cmd/sitewise` and `go build ./...` with `CGO_ENABLED=0` for darwin, linux and windows on amd64 and arm64; `GOOS=darwin` and `GOOS=windows` `go vet -tags chrome ./...` clean; `go test -race` clean for the store, fixture site, fixture command and MCP packages. A separate review (checker agent) was run before closing the phase; its findings were fixed or logged in `docs/DECISIONS.md`.

| Item | Result | Evidence |
| --- | --- | --- |
| Repository created and `docs/` copied in; repository location, module path and org answered | Pass (defaults) | Git repository in this folder; module `github.com/cnu/sitewise` (ADR 0019); no remote created, as instructed. The GitHub org is not chosen; nothing is pushed. |
| Product name in one constants file | Pass | `internal/brand`; `internal/archtest` fails on the name in any other non-test string literal. |
| CI green on macOS, Windows and Linux, including a `CGO_ENABLED=0` cross-compile of `cmd/sitewise` | Not verifiable here | `.github/workflows/ci.yml` has lint, import-guard, test (3 OS), rendering (3 OS) and six-target cross-compile jobs. It has never run: no remote exists and nothing may be pushed. Every command it runs passes locally on Linux, and the six-target cross-compile passes locally. |
| Lint clean (`golangci-lint`) | Pass | v2.15.0, configuration `.golangci.yml`, 0 issues, including `chrome`-tagged files. |
| Fixture site in `testdata/` with every case in handoff section 14 | Pass (location changed) | `internal/fixturesite` and `cmd/fixture` (ADR 0020 explains why not `testdata/`). `fixturesite.Cases()` lists the 22 cases; `TestEveryCaseHasRoutes` and `TestRoutesAnswerWithExpectedStatus` check every route, and per-case tests check content (redirect hops, robots groups, sitemaps, hreflang return links, encodings, sizes, delays, 429, JavaScript pages, Markdown negotiation, llms.txt, JSON-LD, images, external host). |
| Three library ADRs written | Pass | ADRs 0016 (MCP SDK), 0017 (HTML to Markdown), 0018 (main-content extractor), each with a compiling smoke test. ADRs 0019 to 0021 record the other defaults. |
| chromedp spike renders one fixture page on all three operating systems and leaves no process behind | Pass on Linux; macOS and Windows not verifiable here | `internal/render/spike_chrome_test.go` renders `/js/app` (content exists only after JavaScript), then closes the browser gracefully and by cancelling the allocator, and finds no surviving process with its profile directory and a dead root process. Process scans for macOS (`ps`) and Windows (CIM) are written but have only been compiled. |

Shared contracts delivered for later phases (beyond the roadmap checklist): `internal/query` (windowed-query contract), `internal/store` (schema v1, migrations, writer, `Query` over 12 views with injection tests and an index check), `internal/parse` (`PageData`, first `Parse`), `internal/rules` (finding model, catalogue, `docs/RULES.md` generation), `internal/config` (`CrawlConfig`, profiles), `internal/service` (interface, types, state machine, `Unimplemented`), `internal/archtest` (import guard). `docs/ARCHITECTURE.md` now holds the final schema and service surface.

Gaps and follow-ups: mixed-content fixture needs a TLS host (later phase); user-agent presets other than the crawler's own arrive in Phase 1; AI-access tables arrive as migration 2 in Phase 3; the CI workflow needs one real run once a remote exists.

## Phase 1: Crawler and CLI (22 Nov 2026)

Verification run on the development machine (Linux x86_64, go1.27.3-X:nodwarf5 linux/amd64, golangci-lint 2.15.0): `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=windows` and `GOOS=darwin`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 21 packages pass; `go test -race` clean for crawl, fetch, robots, netpolicy, service, store, export and (with `-short`) the CLI; `cmd/sitewise` cross-builds with `CGO_ENABLED=0` for windows/amd64, windows/arm64, darwin/amd64, darwin/arm64 and linux/arm64.

| Item | Result | Evidence |
| --- | --- | --- |
| C1 breadth-first crawl from a start URL | Pass | `crawl.TestFixtureCrawl`; claims are ordered by depth then id, one level at a time (`store.TestClaimBreadthFirstWithLevelBarrier`). |
| C2 scope: subdomains, host, folder | Pass | `urlx.TestScope` (public-suffix domains, ports, IP and single-label fallbacks, folder prefixes). |
| C3 list mode and sitemap mode (sitemap index, gzip) | Pass | `crawl.TestModes`, `sitemap.TestFixtureSitemaps`. |
, longest match, own group), `crawl.TestRobotsIgnoreReport` and `crawl.TestRedirectHopsRespectRobots` (a redirect into a disallowed path is never requested); `robots.TestGooglePathMatching` and `TestGooglePrecedence` check Google's documented examples; the crawl file records `robots_mode`. |
| C5 max URLs, max depth, include and exclude | Pass | `crawl.TestLimitsAndFilters`, `crawl.TestMaxURLsCountsFetchesOnly` (exact cap on the full fixture, nothing more on resume). |
| C6 5 workers default, URLs/s cap, back-off on 429/503 with Retry-After | Pass | Defaults in `config.Default`; `/ratelimit/once` succeeds on attempt 2 and `/ratelimit/always` stops after 3 retries (`TestFixtureCrawl`); `fetch.TestRetryAfter`; the rate cap paces `TestPauseResumeAndStop` and the kill test. |
| C7 user-agent presets, custom string, custom headers | Pass | `config.TestUserAgentPresets`; `fetch.TestCredentialsStayOnPrivateHosts`; the CLI test crawls with `googlebot-smartphone` and obeys the Googlebot group. |
| C8 manual redirects, hops recorded, loops detected, at most 10 hops | Pass | `fetch.TestRedirects`, `crawl.TestFixtureCrawl` (3-hop chain, loop, self loop, 11-hop chain, missing Location). |
| C9 pause, resume, stop, resume after restart or crash | Pass | `crawl.TestPauseResumeAndStop`, `crawl.TestPauseBeforeRunAndReseed`, `crawl.TestSingleWorker`, `service.TestLifecycle` (pause, close, reopen, resume), `cmd/sitewise.TestKillAndResume` (below). |
| C10 external links checked for status only | Pass | `TestFixtureCrawl`: external URLs have a status, no parsed fields, and the external host's `/deeper` is never requested. |
| C11 URL normalisation, every rule documented and tested; tracking-parameter stripping | Pass | Thirteen rules in the `urlx` package comment, each in `TestNormalizeRules` with negative cases; `FuzzNormalize` (idempotence) ran 20 s without a failure. |
| C12 network policy `local` and `strict` for the fetcher | Pass | `netpolicy` tests (IPv4 and IPv6 ranges, mapped, NAT64 and 6to4 embeddings, reserved names, pinned dial, DNS rebinding, socket re-check); `fetch.TestStrictPolicyRevalidatesRedirects`; `crawl.TestStrictPolicy`. The renderer part is Phase 2. |
| C13 20 MB response limit, 30 s timeout | Pass | Defaults in `config.Default`; `fetch.TestSizeLimit` (also a 50 MB gzip bomb), `fetch.TestTimeoutAndCancel`, `crawl.TestPerURLErrors`. |
| C14 basic auth, proxy, cookies (P1) | Pass except proxy untested | Basic auth and headers only to internal URLs and cookies on/off are tested in `fetch`; the proxy is wired (`--proxy`, credentials from the environment) but no proxy was available to test it. |
| D1 status, content type, size, response time, depth, final URL | Pass | `urls` columns; golden file. |
| D2 indexability and reason | Pass | `crawl.TestIndexability` (positive and negative cases) and the fixture cases in `TestFixtureCrawl`. |
| D3 title, description, H1 to H6, canonical (HTML and header), meta robots, X-Robots-Tag | Pass | `parse` tests, `parse.TestApplyHeadersOnFixture`, golden file. |
| D4 links with anchor, rel and position | Pass | `TestFixtureCrawl`, golden file (links section). |
| D8 word count and content hash | Pass | Golden file. |
| E1 CSV and NDJSON export | Pass | `export` tests (streaming, formula guard, atomic write), `cmd/sitewise.TestCrawlQueryExport`. |
| `--json`, exit codes 0/1/2/3, `--fail-on` on crawl (and resume) | Pass (exit 3 not reachable yet) | `TestCrawlQueryExport` parses stdout as JSON while progress is on stderr; `TestCrawlUsageErrors` (13 usage errors exit 2). `--fail-on` is validated and counts the findings view, which stays empty until Phase 2, so exit code 3 cannot occur yet. |
| Bounded crawl of the fixture gives deterministic JSON | Pass | `service.TestGoldenCrawl`: a crawl bounded at depth 3 is run twice on fresh fixture servers; the NDJSON exports of URLs (30 fields), headings, links and redirects (1,419 lines) are identical to each other and to `internal/service/testdata/golden_crawl.ndjson`; passed 4 of 4 repeated runs. |
| Kill mid-crawl, resume, no duplicate URLs | Pass | `cmd/sitewise.TestKillAndResume` builds both binaries, runs `cmd/fixture` with 3,000 pages and `sitewise crawl` with 10 workers at 300 URLs/s, kills the CLI (`Process.Kill`, SIGKILL) after 666 reported pages, finds 655 committed (at most 0.04 s of results lost, bar 2 s), resumes with `sitewise resume`, and checks 3,000 pages done, 3,000 rows (no duplicates) and nothing queued or failed. |
| At least 100 URLs/s on the fixture with 10 workers | Pass | `crawl.TestThroughput`: 3,000 `/gen` pages in 1.8 s, about 1,650 URLs/s (two runs: 1,652 and 1,669). Through the CLI binary: 75,000 pages in about 55 s, about 1,400 URLs/s. Before a query-plan fix the same test measured 106 URLs/s (see the decisions log). |
| `strict` network policy exists and is tested | Pass | See C12. |
| Cancellation stops everything within 2 s (handoff section 5) | Pass | `crawl.TestCancelStopsWithinTwoSeconds`: with a request hanging, cancel returned in under 1 ms and the URL went back to the queue. |
| Memory stays bounded | Pass at this scale | Peak RSS of the CLI (VmHWM): 57 MB for a 15,000-page crawl and 55 MB for 60,000 pages; Go heap in use after 3,000 pages 7 to 8 MB. The 1 GB at 1,000,000 URLs bar was not run end to end. |
| Scale benchmark (deferred from Phase 0) | Pass for first windows; deep offsets are slow | `store.TestScale` with `SITEWISE_SCALE=1000000`, run twice on disk (the second run adds 2,000,000 links and times the analysis stage; file 1.2 GB). Open to first results 4 and 21 ms. First windows sorted by url, title, word_count or response_ms: 0.5 to 51 ms. Filters status_code=404, indexable=false and URL prefix: 1.4 to 7 ms; count of a filter 3 to 11 ms. Analysis stage (`Finalize`, inlinks and outlinks over 2,000,000 links): 24 s. Go heap 2.4 MB. Slow cases: a filter on one column sorted by another 176 to 769 ms; a window at offset 500,000 137 ms to 1.3 s (offset paging walks the skipped rows); a non-indexed contains filter 137 to 785 ms. Logged for Phase 5 (keyset paging, composite indexes or `ANALYZE`). |

Two checker reviews (the second on the fixes from the first) and an advisor review were run before closing the phase; the bugs they found were fixed with tests and are listed at the end of the Phase 1 section of `docs/DECISIONS.md`.

Gaps and follow-ups: findings (and so `--fail-on` exit 3), duplicates, chains and the other analysis passes arrive in Phase 2; sitemap hreflang, image file sizes and rendered fields too. The proxy path and a 1,000,000-URL engine crawl are untested. CI has still never run (no remote).

## Phase 2a: Rendering and analysis, part 1 of 2 (22 Nov 2026)

Part 2 (finding schema in use, the first 40 rules, F4 thresholds in use, `findings`, F10, `--fail-on` exit 3) is built separately; its items are not marked here.

Verification run on the development machine (Linux x86_64, go1.27.3, golangci-lint 2.15.0, Google Chrome 158.0.8127.36 and Chromium 155.0.8059.84): `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=darwin` and `GOOS=windows`; `golangci-lint run ./...` 0 issues (its configuration includes the `chrome` tag); `CGO_ENABLED=0 go test ./...` all 22 packages with tests pass; the `chrome`-tagged tests of `internal/render`, `internal/crawl` and `cmd/sitewise` pass with Chrome (default discovery) and with Chromium (`SITEWISE_BROWSER=/usr/bin/chromium`); `go test -race` clean for render, crawl, analyze, store, service, export, parse and config, and for the chrome-tagged render package and the rendered-crawl tests. All of this (gofmt, the four vet runs, lint, the default suite, the chrome-tagged packages with Chrome and with Chromium, the race runs) was re-run on the final code commit. Two checker reviews (the second on the fixes) and an advisor review were run before closing; their findings were fixed or logged (see the decisions log).

| Item | Result | Evidence |
| --- | --- | --- |
| R1 render modes Off (default) and All | Pass | `crawl.TestRenderOffAndAuto` (off starts no browser), `crawl.TestRenderedPagesStoredBesideRaw`, `crawl.TestRenderedFixtureCrawl` (real browser). |
| R2 provisioning in four steps, HTTPS, consent; Linux arm64 fallback | Pass (no real download) | `render.TestInstallDetectRemove` (none, consent refused, download with progress, managed found, installed beats managed, configured beats both, missing configured path is an error, remove), `render.TestInstallRefusals` (no build for the platform, windows/arm64, http endpoint, truncated, too small, no binary, zip slip, corrupt CRC), `TestDownloadRefusesPlainHTTPRedirects`, `TestExtractBudget`; endpoint and keys checked live (decisions log). Linux arm64 now has a build; the fallback note covers platforms without one. A real download was never made. |
| R3 one browser, 4 tabs, fresh context, wait strategy | Pass | `render.TestPoolRendersFixturePages` (JS-built page, fetched content, late content beyond the idle period not waited for), `render.TestIdleWaiter`, `render.TestPoolTimeoutIsAFailure`. |
| R3a mobile viewport, media blocked, robots.txt and network policy on subresources, sandbox only with the flag | Pass | `render.TestDecide`; `render.TestStrictPolicyKeepsTheBrowserOffInternalAddresses` and `crawl.TestRenderedStrictPolicy`: loopback literal, localhost, a name resolving to loopback, a redirect to loopback and fetch() are all blocked and the fixture's hit counter for the probe stays 0 (positive control under local); robots.txt keeps the browser off `/private/tracker.js` (0 hits); the lifetime test checks the browser command line has no `--no-sandbox`; `render.TestPolicyProxy`. |
| R4 rendered values beside raw, with a source flag | Pass | `store.TestRenderedResult`, `crawl.TestRenderedPagesStoredBesideRaw`, `service.TestRenderedRepresentations` (metadata record has raw and rendered). |
| R5 per-field diff | Pass | `crawl.TestRenderedFixtureCrawl` in a real browser: `/js/app` (title, H1, links only after JS), `/js/canonical-change` (title, description, canonical, H1), `/js/noindex-injected` and `/js/noindex-removed` (meta robots), `/js/links-only-rendered` (3 links added), static and Latin-1 pages unchanged; `render_diff` view. |
| R6 console errors, failed and blocked requests, timing | Pass | `render.TestPoolRendersFixturePages` (2 console errors on `/js/console-error`, robots block, skipped images), `crawl.TestRenderedFixtureCrawl` (stored in `render_diag`). |
| R7 accessibility tree | Pass | `render.TestCompactAXTree`; the pool test finds the rendered heading in the tree; `service.TestRenderedRepresentations` serves it. |
| R8 render failure recorded with its reason, never an empty page | Pass | `render.TestPoolTimeoutIsAFailure`, `crawl.TestRenderedPagesStoredBesideRaw` (timeout stored, no rendered fields), `service.TestRenderedRepresentations`. |
| R9 no Chromium survives a stop or a crash | Pass on Linux; macOS and Windows not verifiable here | `render.TestPoolLeavesNoProcess` (close, context cancelled mid-render), `cmd/sitewise.TestNoBrowserSurvivesTheCLI`: the built CLI renders, is killed with SIGKILL (18 browser processes seen before), none survives within 5 s, a resume sweeps the dead run's profile; an interrupt exits cleanly with no process and no profile left. Mechanism per OS in `internal/render/doc.go`. |
| R10 auto mode (P1) | Pass | `crawl.TestRenderOffAndAuto` (renders `/js/app` and `/js/framework-root` only), `crawl.TestLooksScriptBuilt`, `parse.TestScriptsAndAppRoot`. |
| R11 screenshot (P1) | Pass | `render.TestPoolRendersFixturePages`, `crawl.TestRenderedPagesStoredBesideRaw`. |
| C12 network policy for the renderer | Pass | See R3a. |
| HTTPS rendering and workers through the proxy | Pass | `render.TestHTTPSThroughTheProxy` (https page, same-host and second-host scripts, no failed or blocked requests), `render.TestProxyTunnelsHTTPS`, `render.TestWorkerRequestsObeyRobots` (a dedicated worker's request is intercepted and robots.txt blocks it). |
| No calls home by the browser (handoff section 12) | Pass for page rendering on Linux | `render.TestStrictPolicyKeepsTheBrowserOffInternalAddresses` asserts that the only names resolved for the browser are the page's own (before the fix, Chrome and Chromium contacted five Google hosts); the proxy refuses unapproved hosts before resolving them (`render.TestPolicyProxy`). |
| D5 hreflang from HTML, headers and sitemaps; pagination | Pass | Phase 1 (HTML, headers, pagination); `analyze.TestFixtureAnalysis` (sitemap alternates become hreflang rows), `analyze.TestSitemapHreflangLanguages`, `store.TestSaveSitemapAndFinalize`. |
| D6 images with alt, dimensions and file size | Pass (size optional) | `crawl.TestImageChecks` (sizes and statuses with `check_images`, none requested without it, image checks do not count toward `max_urls`). |
| D7 structured data presence and parse errors | Pass | Phase 1 parse tests; `crawl.TestRenderedFixtureCrawl` (JSON-LD injected by JavaScript found only in the rendered DOM). |
| A1 exact duplicates | Pass | `analyze.TestFixtureAnalysis` (title, description, H1, content groups; canonicalised and unique pages excluded). |
| A2 redirect and canonical chains | Pass | `analyze.TestFixtureAnalysis` (3-hop chain with full path, loop, single hop excluded, canonical chain of 2), `analyze.TestWalkChains`. |
| A3 inlinks and orphans | Pass | `analyze.TestFixtureAnalysis` (orphans: canonical-only targets; start and redirect targets excluded), `TestListModeHasNoOrphans`. |
| A4 sitemap comparison both ways | Pass | `analyze.TestFixtureAnalysis` (`/orphan/in-sitemap-only` listed and never crawled; summary counts both directions). |
| A5 hreflang reciprocity | Pass | `analyze.TestFixtureAnalysis` (en/fr returned, de/en not), `analyze.TestSitemapHreflangLanguages`. |
| A6 near duplicates (P1) | Pass | `analyze.TestGroupNear`, `analyze.TestFixtureAnalysis` (`/dup/near` joins the exact duplicates, unrelated pages do not), `parse.TestSimHash`. |
| G3 data: what exists only after JavaScript | Pass | `render_diff.only_rendered`, `urls.linked_only_after_js` (`crawl.TestRenderedPagesStoredBesideRaw`), analysis summary counts. |
| E2 XLSX with a streaming writer | Pass | `export.TestXLSX` (text never a formula, numbers stay numbers), `TestXLSXSplitsSheets`, `cmd/sitewise.TestCrawlQueryExport`. |
| Fixture JavaScript pages produce correct rendered fields and diffs | Pass | See R5. |
| `sitewise browser` (detect, install, remove) | Pass | `cmd/sitewise.TestBrowserCommands` (no download without `--yes`), `service.TestBrowsers` (fake endpoint). |
| Bounded crawl stays deterministic | Pass | `service.TestGoldenCrawl` unchanged (no golden regeneration). |

Gaps and follow-ups: a configured proxy is not passed to the browser; the URLs-per-second cap does not apply to subresources; rendering on macOS and Windows and the CLI kill test on Windows are not verified; Linux arm64 download path untested on that platform; the G3 view itself, the accessibility-tree checks and MCP representations are Phase 3; findings and rules are part 2.

## Phase 2b: Findings and the first rules, part 2 of 2 (22 Nov 2026)

Verification run on the development machine (Linux x86_64, go1.27.3, golangci-lint 2.15.0, Chromium 155.0.8059.84 at /usr/bin/chromium): `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=darwin` and `GOOS=windows`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 22 packages with tests pass; the `chrome`-tagged tests of `internal/render`, `internal/crawl` and `cmd/sitewise` pass with Chromium (`SITEWISE_BROWSER=/usr/bin/chromium`); `go test -race` clean for rules, store, analyze, service, crawl and cmd/sitewise. Two checker reviews (the second on the fixes) and an advisor review were run before closing; their findings were fixed with tests or logged (decisions log). All of this (gofmt, the four vet runs, lint, the default suite, the chrome-tagged packages with Chromium, the race runs, the throughput test) was run again on the final code commit.

| Item | Result | Evidence |
| --- | --- | --- |
| F1 finding schema, twelve fields | Pass | `rules.Finding` with `Check` (`TestFindingCheck`, `TestFindingJSONHasTwelveFields`); every stored finding of the fixture crawl rebuilds into a valid twelve-field finding (`analyze.TestFixtureFindings`, `service.TestFindings`). Evidence carries a raw, rendered, header, robots, sitemap or response source per item and per URL. |
| One finding per rule per crawl, naming many URLs; URLs windowed like the grid | Pass | `store.TestPageFindingsInlineAndReplaced`, `store.TestSiteFindingsAndRefresh` (counts, wording, sample in URL order, windowed URLs), `service.TestFindings` (offset and limit, `FindingURLs`, `FindingURLEvidence`), `cmd/sitewise.TestFindingsCommand` (`--urls`). |
| F2 first 40 rules, each with a rationale link and positive and negative tests | Pass (43 rules) | Catalogue in `internal/rules/catalogue.go`; `rules.TestEveryRuleHasCases` fails if a rule lacks a positive or a negative case; `TestPageRules` and `TestSiteRules` (table-driven, hand-built stored data) plus `TestCleanPageFiresNoPageRule`; end to end, `analyze.TestFixtureFindings` checks where 35 rules fire and where 23 stay quiet on the fixture site, and the JavaScript rules are checked with a fake renderer (`crawl.TestRenderedPagesStoredBesideRaw`) and a real browser (`crawl.TestRenderedFixtureCrawl`, chrome tag). Every rationale link answered 200 on 22 Nov 2026 (one-off curl check; `TestRationaleLinksVerified` ties citations to that list). |
| No invented rules; no robots.txt guarantee claims | Pass (by review) | Wording checked against the cited pages (decisions log); thresholds documented as defaults; `rules.TestNoRobotsGuarantees`. |
| F4 configurable thresholds, defaults not facts | Pass | `rules.thresholds` and `rules.disabled` in the crawl configuration; `rules.TestRulesConfigValidation`, `TestRunnerAppliesSettings`, `service.TestInvalidRuleSettings`; a re-run with a changed threshold and a disabled rule (`analyze.TestFixtureFindings`, `service.TestFindings`, `cmd/sitewise.TestFindingsCommand`). |
| Inline page rules during the crawl; cross-URL rules in the analysis pass | Pass | Page findings are written with each result (`store.TestPageFindingsInlineAndReplaced`; `crawl.TestCancelStopsWithinTwoSeconds`: a crawl cancelled before its analysis pass has the page findings of the URLs it finished and no site findings); site rules are the analysis pass's last step (`analyze.TestFixtureFindings`). |
| Idempotent re-run on an existing crawl file | Pass | `analyze.TestFixtureFindings`: two re-runs give the same rule-to-URL map, per-URL evidence and finding rows as the inline run; `service.TestFindings` (`RerunRules` twice gives the same findings with the same ids; an interrupted re-run is reported); `crawl.TestRenderedPagesStoredBesideRaw` (rendered data). |
| `docs/RULES.md` generated; stale doc fails a test | Pass | `go generate ./internal/rules` or `make rules-doc`; `rules.TestRulesDoc`. |
| CLI `findings`: severity, category, rule, URL filters, offset and limit, `--json` | Pass | `cmd/sitewise.TestFindingsCommand`. |
| `findings --urls <finding id>` with the grid's windowing | Pass | `cmd/sitewise.TestFindingsCommand` (JSON, text and Markdown). |
| F10 Markdown output (**Proposed**) | Pass (implemented as Proposed) | `findings --format md`; `cmd/sitewise.TestFindingsCommand`. |
| Exit code 3 with `--fail-on` on `crawl`, `resume` and `findings` | Pass | `cmd/sitewise.TestCrawlQueryExport` (crawl `--fail-on warning` now exits 3), `TestFindingsCommand` (crawl `--fail-on error` and findings `--fail-on` exit 3), `TestResumeFailOn` (resume exits 3; a page with only notices passes `--fail-on error`), `TestFailOnRefusesIncompleteFindings` (partial findings fail the check instead of passing). |
| `query` has a findings view | Pass | `findings` and `finding_urls` views (with `severity_rank`, `title`, `observed`); `cmd/sitewise.TestFindingsCommand`. |
| Mixed content with an HTTPS fixture | Deferred | Not built; reasons in the decisions log (subresource capture needed, images auto-upgraded by browsers). Phase 4. |
| Throughput with inline rules | Pass | `crawl.TestThroughput`: about 1,270 URLs/s on the final code (bar 100). |

Gaps and follow-ups: MIXED_CONTENT and the structured-data "common type with none" rule (Phase 4); the AI access rules (Phase 3); the rendered-HTML-only fixes noted in Phase 2a remain.

## Phase 2 exit checklist (whole phase, 2a and 2b)

| Exit criterion (ROADMAP Phase 2) | Result | Evidence |
| --- | --- | --- |
| R1 to R9 (R10 and R11 are P1) | Pass on Linux (R9 not verifiable on macOS and Windows) | Phase 2a table; R10 and R11 also done. |
| D5 to D7 | Pass | Phase 2a table. |
| A1 to A5 (A6 is P1); G3 data | Pass | Phase 2a table; A6 also done. |
| F1 finding schema, F2 first 40 rules with rationale links and positive and negative tests, F4 configurable thresholds | Pass | Phase 2b table: 43 rules. |
| E2 XLSX with a streaming writer | Pass | Phase 2a table. |
| F10 Markdown output from `findings` (Proposed) | Pass, as Proposed | Phase 2b table. |
| Fixture JavaScript pages produce correct rendered fields and diffs | Pass | `crawl.TestRenderedFixtureCrawl` (real browser) and the JavaScript rules on its output. |
| Every rule has passing positive and negative tests | Pass | `rules.TestEveryRuleHasCases`, `TestPageRules`, `TestSiteRules`, `analyze.TestFixtureFindings`. |
| No Chromium process survives a stop or a crash | Pass on Linux; not verifiable on macOS and Windows here | `render.TestPoolLeavesNoProcess`, `cmd/sitewise.TestNoBrowserSurvivesTheCLI` (chrome tag, re-run in this phase with Chromium). |
| CLI `findings`, `browser` | Pass | `cmd/sitewise.TestFindingsCommand`, `TestBrowserCommands`. |

## Phase 3a: Agent-native capabilities, part 1 of 2 (22 Nov 2026)

Part 2 (the MCP server with its six tools and its integration tests) is built separately; the MCP items of the roadmap checklist are not marked here.

Verification run on the development machine (Linux x86_64, go1.27.3, golangci-lint 2.15.0, Chromium 155 at /usr/bin/chromium), on the final code: `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=darwin` and `GOOS=windows`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 23 packages with tests pass; the `chrome`-tagged tests of `internal/render`, `internal/crawl` and `cmd/sitewise` pass with Chromium; `go test -race` clean for aiaccess, markdown, store, crawl, rules, service, export and cmd/sitewise; `cmd/sitewise` cross-builds with `CGO_ENABLED=0` for windows/amd64, windows/arm64, darwin/amd64, darwin/arm64 and linux/arm64. A checker review was run before closing; its findings were fixed with tests or logged (decisions log, Phase 3a).

| Item | Result | Evidence |
| --- | --- | --- |
| G1 structured page record with per-field provenance | Pass | `service.TestAgentNative/representations` (fields with provenance, extraction, agent view, images, structured data, size cap with `truncated`), `service.TestRenderedAgentRecord` (`changed_by_js`, `raw_and_rendered`), `service.TestProvenance`; page-record NDJSON in `TestAgentNative/exports`. |
| G2 main-content Markdown with method, version and low-confidence flag | Pass | `markdown.TestLowConfidenceReasons`, `TestExtractKeepsMainContent`; stored per page with source and words (`crawl.TestAgentFactsOnFixture`: `/js/app` raw HTML is low confidence); served by `Page(markdown)` with the extraction record. |
| G3 non-rendering view | Pass | `non_rendering` in the record (`service.TestRenderedAgentRecord`; note when rendering was off); data from Phase 2 (`render_diff`, `linked_only_after_js`). |
| G4 Markdown negotiation probe | Pass | `crawl.TestAgentFactsOnFixture` (negotiated Markdown with `Vary: Accept` and `x-markdown-tokens`, declared alternate, no-Vary page, HTML-only page, twin probes stop after ten misses, robots.txt obeyed), `crawl.TestProbeBacksOffAndFollowsOneRedirect` (429 backs off and stops; a redirected alternate is judged at its target), `crawl.TestAgentChecksOff`. |
| G5 Markdown parity | Pass | `markdown.TestParity` (identical, fragment, links and emphasis, empty, short); fixture: coverage 1.0 on `/markdown/negotiated`, under 0.2 with sections Details and Usage missing on `/markdown/mismatch`. |
| G6 token estimates labelled as estimates | Pass | `markdown.TestEstimateTokens`, `TestMainStart`, `TestVisibleText` (omitted end tags too); raw HTML, raw text, rendered text and Markdown estimates and the main-content start in `crawl.TestAgentFactsOnFixture` and `TestRenderedAgentFacts`; the record carries the heuristic text. |
| G7 accessibility-tree checks | Pass on Linux | `aiaccess.TestCheckAXTree` (unnamed control, unlabelled field, click on non-interactive element, delegation on document and body skipped, cap); `crawl.TestRenderedAgentFacts` (fake renderer); `crawl.TestRenderedAccessibilityChecks` (chrome tag, real Chromium: 1, 1 and 1 on `/a11y/controls`). Limitation (delegated handlers) documented. |
| G8 AI bot access matrix from an editable data file | Pass | `aiaccess.TestDefaultListIsValid`, `TestParseListRejectsBadEntries`, `TestResolveList`, `TestEvaluateMatrixAndVendorFlag`, `TestWildcardFlag`, `TestEvaluateUnavailableAndUnreachable`; `service.TestAgentNative/ai_access`; `cmd/sitewise.TestAgentCommands` (text, JSON, `--agents`). |
| AI user-agent list verified against vendor docs, source URL and checked date per entry | Pass | `internal/aiaccess/agents.json`: 24 agents from 10 vendors; descriptions and purposes also matched against a phrase of each page, each page fetched on 22 Nov 2026 with the token and quoted robots.txt sentence found on it; left out and why in the decisions log. |
| G9 usage-preference signals | Pass | `aiaccess.TestParseContentSignal`, `TestParseContentUsage` (RFC 9651 items, ignored labels, invalid members), `TestParseDictionaryItems`, `TestRobotsSignalsAndConflicts`, `TestConflictsNegative`, `TestHeaderSignals`; drafts implemented: draft-ietf-aipref-vocab-08 and draft-ietf-aipref-attach-05. |
| G10 llms.txt check (notice only) and draft generator | Pass | `aiaccess.TestParseLLMsTxt`, `TestGenerateLLMsTxt` (deterministic, cap, round trip through the parser); fixture: 404, redirect and noindex links found (`analyze.TestFixtureFindings`); `service.TestAgentNative/llms.txt_draft`; `cmd/sitewise.TestAgentCommands` (`llms-txt`). |
| G11 Markdown corpus export and NDJSON of page records | Pass | `export.TestCorpusFileName`, `service.TestAgentNative/exports` (front matter, safe names, deterministic re-export, overwrite rules, NDJSON records), `cmd/sitewise.TestAgentCommands` (`export --format markdown` and `pages-ndjson`). |
| E3 Markdown corpus | Pass | As G11. |
| G12 crawl as an AI bot (P1) | Not built | Needs spoofed vendor user agents; deferred (decisions log). |
| AI access rules, positive and negative cases, verified rationale links | Pass | 15 rules (58 in total); `rules.TestEveryRuleHasCases`, `TestPageRules`, `TestSiteRules` (evidence names the hit's URL), `TestRationaleLinksVerified`, `TestNoRobotsGuarantees`; end to end in `analyze.TestFixtureFindings` (8 AI rules fire where planted, look-alikes quiet, re-runs identical); `docs/RULES.md` regenerated. |
| Schema migration 4 | Pass | `store.TestAgentRowsRoundTrip`, `TestAgentResultValidation`, `TestRobotsAndLLMsFiles`, `TestEachMarkdownPageInURLOrder`, `TestRowTypesMatchTables`, `TestMigrationRunner`. |
| Bounded crawl stays deterministic | Pass | `service.TestGoldenCrawl`; golden file regenerated once for the new fixture pages and the llms.txt-only Markdown twin (decisions log). |
| Throughput with extraction and probes | Pass | `crawl.TestThroughput`: 3,000 pages at about 930 to 970 URLs/s (bar 100; about 1,270 before Phase 3a). |
| MCP tools and MCP integration tests | Part 2 | Not in this part. |

Gaps and follow-ups: G12; an `agent` query view over the new tables for MCP `query`; storing the AI user-agent list used in the crawl file so re-runs elsewhere match; header-versus-robots.txt usage-preference comparison; the MCP server must not accept `agents_file` from a client.

## Phase 3b: MCP server, part 2 of 2 (22 Nov 2026)

Verification run on the development machine (Linux x86_64, go1.27.3, golangci-lint 2.15.0, Chromium 155 at /usr/bin/chromium), on the final code: `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, also with `GOOS=windows` and `GOOS=darwin`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 23 packages with tests pass; the `chrome`-tagged MCP test of `cmd/sitewise` passes with Chromium (`SITEWISE_BROWSER=/usr/bin/chromium`); `go test -race` clean for mcp, service, query, store and (with `-short`) cmd/sitewise; `cmd/sitewise` cross-builds with `CGO_ENABLED=0` for windows/amd64, windows/arm64, darwin/amd64, darwin/arm64 and linux/arm64. A checker review was run before closing; its findings were fixed with tests or logged (decisions log, Phase 3b).

| Item | Result | Evidence |
| --- | --- | --- |
| Six tools on the official SDK over stdio, started by `sitewise mcp` | Pass | `mcp.TestSixTools` (exactly the six names, descriptions written for agents, object schemas refusing unknown properties, no policy, path, proxy, header or agents-file argument); `cmd/sitewise.TestMCPOverStdio` lists six tools from the real binary through `sdk.CommandTransport`. |
| JSON schema per tool | Pass | Inferred from typed input structs with enums and bounds; unknown arguments refused by the SDK (`mcp.TestPathsStayInside`: `network_policy`, `agents_file`, `path`). |
| Pagination | Pass | `query` offset and limit with `next_offset`; `get_page` content by byte offset (`service.TestPageOffsetAndFindingsMarkdown`, `mcp.TestAgentWorkflow`: raw HTML in 1 KB pieces joins into the whole document) and links by offset, limit and direction; `get_findings` and finding URLs; the crawl listing. |
| Response caps | Pass | `mcp.TestResponseCap` (cap 4 KiB: every tool's answer at most the cap, `truncated`, `has_more`, `next_offset`, the next window continues); `mcp.TestReviewFixes` (200 KB arguments give errors under the cap; `describe` fits the smallest cap). |
| `crawl_start`: explicit target, ID at once, async, default limits | Pass | `mcp.TestCrawlStartArguments` (missing or non-HTTP target refused; 0 gives the default; above the ceiling lowered with a note; fetched pages within `max_urls`; unique IDs in the same second; running cap), `mcp.TestReviewFixes` (long hosts give valid IDs; the cap holds under six concurrent calls). |
| Crawl ID = file base name in the operator's data directory; CLI crawls readable | Pass | `cmd/sitewise.TestMCPOverStdio` (the ID names the file), `mcp.TestReadsCLICrawls` (a file written by another service, read by eight concurrent first calls, read-only, `stop` refused). |
| Network policy is operator configuration, strict by default | Pass | `mcp.TestStrictPolicy` (loopback fixture, `localhost`, metadata address and a private list URL refused; no file created), `cmd/sitewise.TestMCPStrictByDefault` (real binary without `--network-policy`), `service.TestStrictRefusesTargets`; the fixture is crawled via 127.0.0.1 only with `--network-policy local`. |
| No path outside the data or export directory | Pass | `mcp.TestPathsStayInside` (traversal, absolute, separators, hidden names, symbolic links to crawl files and export targets, directories; nothing written outside), `mcp.TestReviewFixes` (crawl-file-like and Windows device names), `TestNewValidatesOptions` (export directory equal to the data directory refused). |
| No shell, no code, nothing written to the audited site | Pass (by construction) | No tool runs a process or evaluates input; crawls use the engine's GET and HEAD requests only. |
| Clean tool errors, never panics | Pass | Every negative case above asserts `isError` with no protocol error; handler panics are recovered into tool errors; error texts are cut to the cap. |
| Crawl and export as cancellable jobs; status shows state, counts, progress | Pass | `mcp.TestStopAndShutdown` (`action: stop` ends a crawl early); exports run under the call's context and the server's; `crawl_status` returns state, counters, progress, start URL status and error. |
| Concurrency-safe | Pass | `go test -race ./internal/mcp` with concurrent first opens and concurrent `crawl_start` calls. |
| Clean shutdown on stdin close, no Chromium left | Pass on Linux | `mcp.TestStopAndShutdown` (every crawl closed, the interrupted one resumable), `cmd/sitewise.TestMCPOverStdio` (exit 0 when stdin closes), `cmd/sitewise.TestMCPRenderedRepresentations` (chrome tag: a rendering crawl running when the client leaves, and an interrupt with stdin still open; no browser process remains and the server exits). |
| `query` views including the AI-access views | Pass | New store views `agent` and `llms_links` (`service.TestAgentViews`), MCP view `ai_access`; `mcp.TestAgentWorkflow` queries every view. |
| `export_report` formats; report format reserved | Pass | csv, ndjson, xlsx, markdown_corpus, page_records_ndjson, findings_markdown in `mcp.TestAgentWorkflow` and `TestMCPOverStdio`; `report_markdown` and `report_html` are named in `service.ExportFormat` for Phase 4 and refused until then. |
| `sitewise mcp` flags and docs with a client configuration | Pass | `--data-dir`, `--export-dir`, `--network-policy`, `--max-response-bytes`, `--max-urls`, `--max-depth`, `--max-running`, `--log-level` and environment variables (`cmd/sitewise.TestMCPUsageErrors`, `TestMCPStrictByDefault`); `docs/MCP.md` with Claude Code `.mcp.json` and Claude Desktop examples. |
| G12 crawl as an AI bot (P1) | Not built | Logged (decisions log, Phase 3b). |

Gaps and follow-ups: no output schemas (answers are one JSON text block, by design); TOML configuration of the server; pause and resume over MCP (stop only); the MCP clients themselves (Claude Desktop, Claude Code) were not run here; macOS and Windows runs.

## Phase 3 exit checklist (whole phase, 3a and 3b)

| Exit criterion (ROADMAP Phase 3) | Result | Evidence |
| --- | --- | --- |
| G1 to G11 (G12 is P1) | Pass; G12 not built | Phase 3a table. |
| E3 Markdown corpus | Pass | Phase 3a table; also exported over MCP. |
| AI user-agent list as an editable data file, verified with source URL and checked date per entry | Pass | Phase 3a table. |
| MCP tools with JSON schemas, pagination, response caps, async `crawl_start`, operator-set network policy | Pass | Phase 3b table. |
| An external agent using only MCP can start a crawl of the fixture site, inspect a page in every representation, get findings and export results; MCP integration tests pass | Pass on Linux | `cmd/sitewise.TestMCPOverStdio` (real binary over stdio: start, poll, every representation, findings, views, five export formats), `cmd/sitewise.TestMCPRenderedRepresentations` (rendered, diff and accessibility tree with content from a real browser), `mcp.TestAgentWorkflow` (in-memory transport, every representation, view and export format). |

## Phase 4a checklist (AI Readiness Audit, part 1 of Phase 4)

| Exit criterion (ROADMAP Phase 4; part 1) | Result | Evidence |
| --- | --- | --- |
| F3 about 60 rules in one catalogue file that also generates the rule docs | Pass | 61 rules in `internal/rules/catalogue.go` (MIXED_CONTENT, HTML_LANG_MISSING, STRUCTURED_DATA_MISSING added), each with effort and impact; `docs/RULES.md` generated, `rules.TestRulesDoc`; positive and negative cases for the new rules in `rules.TestPageRules` cases; `rules.TestRulePriorities`; `rules.TestRationaleLinksVerified` covers the three new links (fetched 22 Nov 2026). |
| Mixed-content rule with subresource capture and an https fixture host | Pass | `parse.TestSubresources`, `store.TestResultWritesPageAndIsIdempotent` (schema 5 column), `analyze.TestMixedContent` (fires on the blockable page only, same findings after a re-run), `analyze.TestMixedContentNeedsTrust` (refused without the Go-only certificate pool). |
| F5 reproducible 0 to 100 score in four categories with a published rubric | Pass (rubric Proposed) | `internal/score` with `rubric.json`; `docs/RUBRIC.md` generated (`score.TestRubricDoc`) and embedded in every report's methodology; `score.TestComputeAllPassed`, `TestComputeFailures`, `TestDefaultRubric` (each rule in at most one category, weights sum to 100), `TestRubricValidation`. |
| Owner approved the rubric and weights | Pass (updated 22 Nov 2026) | The owner approved the rubric as proposed; the rubric file, RUBRIC.md, every report and the decisions log now say so. |
| F6 checks that could not run count as not assessed | Pass | `score.TestNotAssessed`, `TestWithheld` (minimum coverage), `service.TestReportNotAssessed` (rendering off, Markdown probe off, rule turned off, robots.txt ignored), `TestReportRendered` (rendered population), `TestReportHTTPS` (https population, normalised start origin). |
| Separate count of technical findings beside the score (PRD Q7) | Pass | `score.TestComputeFailures` (technical count), report summary and JSON. |
| F7 report in Markdown and self-contained HTML with the seven sections, readable by a non-specialist | Pass | `service.TestReportGolden` (fixture crawl; `testdata/golden_report.md` and `.html`), `report.TestHTMLIsSelfContainedAndEscaped` (no script, no src, no external stylesheet, only rationale links, hostile crawled text escaped), `report.TestMarkdownEscapesCrawledText`, `TestEmptyReport`, `TestRobotsIgnoredAndInferred` (C4 record). |
| Two runs on one crawl file give the same score and report | Pass | `service.TestReportDeterministic` (byte-identical Markdown and HTML, equal score), `cmd/sitewise.TestReportCommand` (CLI twice), `report.TestDeterministicOutput`, `score.TestPrioritise` (order independent of input order). |
| With no API key everything except the inferred section works | Pass | `service.TestReportWithoutAPIKey` (no key in the environment; section 5 "Not enabled"; methodology says no content was sent). |
| Prioritisation (quick wins, blockers, action list) deterministic and documented | Pass | `score.TestPrioritise`, `report.TestBuild`; RUBRIC.md "Prioritisation". |
| F12 grouping by path pattern (Proposed) | Pass (Proposed) | `report.TestGroupURLs`; shown per finding in the report. |
| CLI `sitewise report` | Pass | `cmd/sitewise.TestReportCommand` (both formats, `--json`, `--overwrite`, usage errors exit 2). |
| MCP `export_report` report formats; six tools | Pass | `mcp.TestAgentWorkflow` (report_markdown and report_html with the score; rubric argument refused), `mcp.TestSixTools`. |
| F8 and F9 inferred assessments, F11 diff | Not in part 1 | Phase 4b. The report's inferred section is a hook that says "not enabled". |

Gaps and follow-ups: "pages of a common type with none" (needs page-type inference); a store operation for inferred findings and a test that a stored inferred finding leaves the score unchanged end to end (Phase 4b); the HTML report has not been checked with assistive technology.

## Phase 4b: Inferred assessments and the findings diff (part 2 of Phase 4, 22 Nov 2026)

Verification run on the development machine (Linux x86_64, go1.27.3, golangci-lint 2.15.0), on the final code: `gofmt -l .` empty; `go vet ./...` and `go vet -tags chrome ./...` clean, the latter also with `GOOS=darwin` and `GOOS=windows`; `golangci-lint run ./...` 0 issues; `CGO_ENABLED=0 go test ./...` all 27 packages with tests pass (the `chrome`-tagged tests were not re-run: no rendering code changed); `go test -race` clean for llm, assess, store and report (whole packages) and the service's assess and diff tests; `cmd/sitewise` cross-builds with `CGO_ENABLED=0` for windows/amd64, windows/arm64, darwin/amd64, darwin/arm64 and linux/arm64. A checker review was run before closing; its findings were fixed with tests or logged (decisions log, Phase 4b). No real LLM provider was called: there is no API key or paid account here, so the adapter and every end-to-end test run against `internal/llm/llmtest`, an httptest fake of the Messages API.

| Item | Result | Evidence |
| --- | --- | --- |
| F9 provider interface and one adapter (Anthropic Messages API, plain `net/http`) | Pass, against a fake only | `llm.TestRequestShape` (POST `/v1/messages`; `x-api-key`, `anthropic-version: 2026-10-21`, `content-type`; body exactly `model`, `max_tokens`, `system`, `messages`, `output_config.format` json_schema; no `temperature`, `top_p`, `top_k` or `thinking`; thinking blocks ignored), `TestDefaultsAndModel`, `TestStopReasons` (refusal, max_tokens, context window, pause, tool use), `TestRetries` (529 and 429 then success, Retry-After honoured and capped, bounded count, exponential back-off, no retry on 400 to 413, cancellation), `TestSizeCaps`, `TestBadResponses` (redirects not followed), `TestNewAnthropicValidation` (https or loopback http only). Request shape checked against the official documentation on 22 Nov 2026 (decisions log). |
| Keys from the environment or the OS keychain, never stored, logged or printed | Pass (keychain tools mocked) | `llm.TestKeyLookup` (environment first; `secret-tool` and `security` command lines; Windows environment only; tool errors never passed on), `llm.TestKeyNeverLeaks` (key echoed by the server redacted in the error; `Secret` redacted in `%v`, `%+v`, `%#v`, JSON and slog), `service.TestAssessEndToEnd` (key absent from the crawl file and its WAL, reports), `service.TestAssessNeedsKeyAndWritableFile` (401 echoing the key: error redacted, no finding stored, the page sent still disclosed in both report variants), `cmd/sitewise.TestAssessCommand` (key absent from output and crawl file). The real `secret-tool` and `security` lookups were not exercised. |
| F8 three inferred assessments, off by default, explicit flag and key | Pass | `service.TestAssessEndToEnd` (no request without `Enable`; nine assessments for three pages), `cmd/sitewise.TestAssessCommand` (`assess` without `--llm` or `--dry-run` exits 2 and sends nothing; no key exits 2 naming `ANTHROPIC_API_KEY`; `--llm` with a key sends one request per page). |
| Each assessment cites the page and a verbatim passage | Pass | `assess.TestValidate` (non-verbatim, metadata-only and over-long quotes dropped; an assessment with none rejected), `assess.TestShortAndRepeatedQuotes`, `service.TestAssessRejectsInventedQuotes` (rejected assessments counted, not stored), evidence items name the URL and the passage. |
| Schema-validated output, strict, bounded retries | Pass | `assess.TestValidate` (14 malformed cases: not JSON, trailing text, unknown fields, missing fields, wrong count, duplicate or unknown kind, bad rating, confidence out of range, empty summary, too many passages, null), `assess.TestRun` (malformed then valid; always malformed stops at the attempt limit), `assess.TestPromptsAndSchema` (schema within the API's structured-output limits). |
| Provider, model, prompt version, input hash, timestamp and confidence recorded | Pass | `store.TestAssessmentsRoundTripAndReplace` (schema 6: run, inputs, provenance, confidence), `service.TestAssessEndToEnd` (dry-run hashes equal the hashes of the requests sent). |
| Sampling bounds, cost cap and dry run | Pass (the cap is on estimated tokens) | `assess.TestPlan` (page limit, minimum size, cut at a line break, token budget, ceilings), `assess.TestSelector` (only sendable pages held; skips counted, at most 100 listed), `assess.TestEstimateIsConservative`, `assess.TestRun` (the budget stops a run early when real usage exceeds the estimate; an interrupted run keeps what was answered), `service.TestAssessKeepsEarlierRun` (a run that keeps nothing never replaces the stored one; an empty plan sends nothing), `service.TestAssessEndToEnd` and `cmd/sitewise.TestAssessCommand` (dry run needs no key, sends nothing, shows the exact request). |
| Prompt templates versioned in files; prompt-injection hardening | Pass | `internal/assess/prompts/v1`; `assess.TestUntrustedContentIsDelimited` (fake boundary lines and instructions stay inside the real boundary; content cannot contain its boundary; metadata flattened; page text never in the system prompt); report tests show model text escaped (`report.TestInferredSection`: no script, no `javascript:` link, only in-page and documentation links). |
| Inferred findings stored apart and never counted in the score (end to end) | Pass | `service.TestAssessEndToEnd`: the score before and after storing inferred findings is equal, with and without `--include-assessments`; status counters and default listings unchanged; every report section except 5 and the LLM record is identical; rule re-runs keep inferred findings; a second run replaces the first. `cmd/sitewise.TestAssessCommand`: `findings --fail-on warning` gives the same exit code and message before and after; the score JSON is unchanged. |
| Report section 5 with the disclosure of content sent to which provider | Pass | Append-only send log (`store.TestAssessmentsRoundTripAndReplace`: every run kept, failed runs included, clearing findings keeps the log); `report.TestInferredSection` (intro, limits, assessments, table of every page sent with run, provider and SHA-256, determinism), `report.TestInferredStoredButLeftOut`, `service.TestAssessNeedsKeyAndWritableFile` (a failed run on a fresh file is disclosed; no report says nothing was sent), `service.TestAssessEndToEnd` (every page URL and hash sent appears in section 5; methodology names the provider). Golden report unchanged (`service.TestReportGolden`). |
| Everything except the inferred section works with no key | Pass | `service.TestReportWithoutAPIKey` (Phase 4a, still passing), `cmd/sitewise.TestAssessCommand` (dry run with no key), the whole suite runs with no key in the environment. |
| Concurrency and state | Pass | `service.TestAssessHoldsTheFile` (a second run, Resume and rule re-runs refused while assessing; dry runs allowed; Close cancels the run; the request in flight is recorded as interrupted and the report discloses it), `go test -race` on the service's assess and diff tests. |
| MCP unchanged (six tools) | Pass | `mcp.TestSixTools`; only `get_findings`' `kind` description changed; `export_report` never includes inferred assessments. |
| F11 findings-only diff (Proposed) | Pass, as Proposed | `service.TestDiff` (two crawls of one fixture site with `/onpage/no-title` fixed, `/onpage/long-title` answering 500 and `H1_MISSING` turned off: resolved, new, unchanged and not-rechecked pairs, a page check on a page now answering 500 not rechecked; order; counts; deterministic; a file against itself has no change; reversed), `service.TestDiffRuleConditions`, `service.TestDiffErrors`, `cmd/sitewise.TestDiffCommand` (Markdown, JSON, deterministic output, `--fail-on-new error` exits 3, usage errors exit 2). |

Gaps and follow-ups: a run against the real API with the owner's key (request shape verified against the documentation only); whether `max_tokens` bounds thinking tokens on Claude Sonnet 5.5 and real prices (the cost cap is in tokens); the real keychain tools on Linux and macOS, and Windows Credential Manager (environment variable only for now); owner approval of F11 and the `diff` command (Proposed); MCP access to the diff (not added: still six tools).

## Phase 4 exit checklist (whole phase, 4a and 4b)

| Exit criterion (ROADMAP Phase 4) | Result | Evidence |
| --- | --- | --- |
| F3 about 60 rules in one catalogue file that also generates rule docs | Pass | Phase 4a table: 61 rules, `docs/RULES.md` generated. |
| F5 reproducible 0 to 100 score in four categories with a published rubric | Pass (rubric Proposed) | Phase 4a table; `docs/RUBRIC.md`. |
| Owner approved the rubric and weights | Pass (updated 22 Nov 2026) | Approved by the owner as proposed, including the 20% category minimum; recorded in the rubric file, `docs/RUBRIC.md`, every report and the decisions log. |
| F6 checks that could not run count as not assessed | Pass | Phase 4a table. |
| F7 report (Markdown and self-contained HTML, seven sections, readable by a non-specialist) | Pass | Phase 4a table; section 5 filled in Phase 4b. |
| F8 and F9 inferred assessments: off by default, bring-your-own-key, one provider adapter, never in the score | Pass, with the adapter tested against a fake only | Phase 4b table. The owner did not choose a provider; Anthropic was chosen and logged. No real API call was made (no key or paid account). |
| F11 findings-only diff and F12 grouping by path pattern (Proposed); `sitewise diff` (Proposed) | Pass, as Proposed (pending owner approval) | F11 and `diff`: Phase 4b table. F12: Phase 4a table. |
| Two runs on one crawl file give the same score and report | Pass | Phase 4a table (`service.TestReportDeterministic`, `cmd/sitewise.TestReportCommand`); with inferred assessments the section is deterministic for a stored run (`report.TestInferredSection`). |
| With no API key everything except the inferred section works | Pass | `service.TestReportWithoutAPIKey`, `cmd/sitewise.TestAssessCommand` (dry run without a key); the full suite runs with no key. |

## Phase 5a: Desktop app, part 1 of 2 (22 Nov 2026)

Part 2 (findings, raw-versus-rendered, agent view, AI access audit, report preview and site-structure screens; file association; the 1,000,000-row frame-rate and start-up measurements) is built separately; its items are marked "not in part 1".

Verification run on the development machine (Linux x86_64 under a Wayland session, go1.27.3, golangci-lint 2.15.0, Node 26.12.0, pnpm 12.21.0, Wails CLI v3.1.0 built with `-tags gtk3` against WebKitGTK 4.1 2.54.1): `gofmt -l` empty; `go vet ./...` clean with `CGO_ENABLED=0`, also with `-tags chrome` and for `GOOS=windows` and `GOOS=darwin`; `golangci-lint run ./...` 0 issues, and 0 issues with `--build-tags desktop,gtk3` on `internal/desktop` and the root package; `CGO_ENABLED=0 go test ./...` all 28 packages with tests pass; `go test -race` clean for `internal/desktop` and `internal/archtest`; `make cross` builds the CLI and `go build ./...` with `CGO_ENABLED=0` for all six targets; front end: `pnpm install --frozen-lockfile`, `tsc` (strict) clean, `biome ci` clean, Vitest 44 tests in 8 files pass, `pnpm build` succeeds; `wails3 build EXTRA_TAGS=desktop,gtk3` builds `bin/sitewise-desktop` (production tag), and `go build -tags desktop,gtk3,production` links the same.

| Item | Result | Evidence |
| --- | --- | --- |
| Scaffold with `wails3 init` and adapt; check current APIs | Pass | Decisions log (Phase 5a, Scaffold): `wails3 init -t react` output copied and adapted, iOS, Android and server parts dropped, build assets regenerated with `wails3 task common:update:build-assets`. Wails, TanStack Table v9, react-resizable-panels v4, Radix and the Wails runtime written against their installed type declarations; bindings generated by `wails3 generate bindings`. |
| Core isolation: only `internal/desktop` and root `main.go` import Wails; CLI and MCP build with `CGO_ENABLED=0` and cross-compile | Pass | Wails imports only in `main.go` and `internal/desktop/wails.go`, both `//go:build desktop`; `archtest.TestRepository` and `TestCheckRules` (new cases for a tool inside an interface); `make cross` (six targets); `CGO_ENABLED=0 go test ./...`. |
| Desktop services wrap `internal/service` only | Pass | `internal/desktop` imports service, config, query and brand only (import guard); `TestCrawlThroughTheDesktopServices` runs start, events, windows, counts, details, links, source, export, close, recent list and reopen against the real service and the fixture site without a display; fake-service tests for every other path (`desktop_test.go`). |
| Events: crawl stats at most 4 per second; state changes; job progress | Pass | `TestStatsAreThrottled` (a flood of statuses: no two stats events less than one interval apart, every state change, the final status), `TestStatsKeepPaceWithABusyCrawl` (a steadily changing crawl gets about one event per interval, not fewer), `TestStatsNotRepeatedWhenNothingChanges`, `TestElapsedTimeCountsRunningOnly`, the integration test (no two stats events less than 250 ms apart against the real service), `TestExportJob`, `TestJobsCanBeCancelledAndFail`, `TestStopOnlyOnce`, `TestNoWorkAfterShutdown`. |
| Grid holds only the visible window; sorting, filtering and paging in Go; re-query on throttled change events | Pass | `windowing.test.ts` (block claims, at most 6 blocks held, stale answers dropped, rows kept across refreshes, throttle), `grid.test.ts` (first block with one count; scrolling far fetches only viewed blocks and holds at most 6; query changes re-count; late answers to an old query dropped; 50 change events in a second give at most 2 re-queries; the requested range is capped), `DataGrid.test.tsx` and `stress.test.tsx` (only the visible rows are in the DOM; rows stay through refreshes with slow answers); Go: `TestGridRequest`, `TestRowsAsText`, `TestCounts`, `TestSectionsAreValidQueries` (every section and chip is a valid query). |
| Start screen (URL, Start crawl, Configure, active profile line, recent crawls, Open crawl file, footer) | Pass | `StartScreen.tsx`; `app.test.ts` (start with the active profile, in spider mode even when the profile was saved in list mode, empty and invalid URLs); `TestRecentCrawls`, `TestRecentListIsCapped`, `TestProfiles`, `TestFailedOpenLeavesNothingOpen`; seen in the real window. |
| New crawl settings: every mockup-02 field mapped to `config.CrawlConfig`; profiles saved as TOML through `internal/config` | Pass, with three fixed behaviours stated | `SettingsScreen.tsx`; decisions log lists the mapping and the three mockup switches the engine has no setting for (nofollow followed, robots.txt sitemaps read, canonical targets crawled), shown as text. `TestProfiles` (saved without the target), integration test (TOML round trip), `app.test.ts` (applying a profile keeps the typed URL). |
| Main workspace: top bar, left navigation with counts, windowed grid with type chips, URL filter and column chooser, URL inspector (Details, Inlinks, Outlinks, Headers, Source), status bar | Pass | `workspace/`; seen in the real window: a 3,177-URL crawl of the fixture site, live progress and counts, rows after completion, keyboard selection opening the inspector with details and findings. The URL filter is "contains" on the URL (no OR or regex in the query layer; decisions log). Headers shows the stored response fields only (full header lines are not in the crawl file). |
| Webview loads only bundled assets; crawled HTML shown as escaped text; no `dangerouslySetInnerHTML` (lint and test guard) | Pass | Assets embedded from `frontend/dist`; CSP meta in the built `index.html`; fonts bundled (no remote URL in `dist` other than XML namespace strings and documentation text); Biome `noDangerouslySetInnerHtml` as error; `security.test.tsx` (hostile HTML in the Source tab, grid cells and code blocks stays text; no HTML sinks, remote assets or CDNs in the sources; CSP has no inline or remote script). |
| Dark theme with the lime accent from the mockups in a tokens file; fonts bundled locally (OFL); original layout | Pass | `theme/tokens.ts` (colours sampled from the PNGs) and `styles.css` (`tokens.test.ts` keeps them equal); Fontsource variable packages, OFL 1.1. |
| Product name from the Go brand constants | Pass | `frontend/src/generated/brand.ts` from `go generate ./internal/desktop` (`TestBrandModuleIsCurrent`); `security.test.tsx` fails on the name or the old placeholder elsewhere in the front end. |
| Front end builds; Biome and Vitest pass | Pass | Commands above. |
| Desktop build with the desktop tag; the window starts | Pass on Linux with GTK 3; GTK 4, macOS and Windows not verifiable here | `wails3 build EXTRA_TAGS=desktop,gtk3`; launched in the Wayland session with a separate home and configuration folder, screenshots of the start screen and the workspace (not committed). The CI desktop job (GTK 4, WebKitGTK 6.0) has never run (no remote). |
| A non-CLI user can configure, run, pause, save, reopen and export a crawl | Pass, with the file dialogs not exercised | Real window, driven by keyboard: New crawl screen (URL-per-second cap set and crawl started from it), Pause, Stop (analysis job to complete), a type chip, the column chooser and the export dialog opened; a crawl closed and reopened from the recent list. Resume in the window was not exercised; `desktop.TestPauseResumeStop` drives pause, resume and stop (with its analysis job) against the real service, and the integration test exports a filtered view to CSV end to end. The native open and save dialogs (Open crawl file, export destination) were not driven: no pointer automation worked in this session. Saving a profile is tested in Go (`TestProfiles`, integration test) and the store, not in the window. |
| 60 frames per second on a 1,000,000-row crawl file; window visible in under 1.5 s | Not in part 1 | The grid keeps at most 600 rows and caps the scroll area (about 1,066,000 rows); measuring frame rate and start-up, and keyset paging for deep offsets, are Phase 5b. |
| Findings, raw-versus-rendered, agent view, AI access audit, report preview screens; file association | Not in part 1 | Phase 5b; Issues and Site structure show a placeholder that points to the exports and the CLI. |

A checker review and an advisor review were run before closing; their findings were fixed with tests or logged (decisions log, Phase 5a). The fixes after the checker review were checked by the full suite, a cold clone (build, tests, `pnpm install --frozen-lockfile`, type-check, lint, Vitest, build) and a run of the rebuilt app, but not reviewed again by the checker. A defect found while running the app was also fixed with a test: the panels gave the grid no height, so the virtualiser asked for every row and the cache, holding six blocks, showed placeholders after a crawl finished (decisions log).

Gaps and follow-ups: the GTK 4 build, macOS and Windows desktop builds (CI only); the CI front-end and desktop jobs have never run; basic-auth, proxy, custom-header, include-pattern and network-policy settings, and the `SITEWISE_BROWSER` and `SITEWISE_NO_SANDBOX` variables, in the desktop app; export progress beyond start and end; storing full response headers; the window's minimum size is ignored by tiling window managers.

## Phase 5b: Desktop app, part 2 of 2 (22 Nov 2026)

Verification run on the development machine (Linux x86_64 under Wayland, go1.27.3, golangci-lint 2.15.0, Node 26.12.0, pnpm 12.21.0, Wails CLI v3.1.0 with `-tags gtk3`, WebKitGTK 4.1 2.54.1, Chromium 155): `gofmt -l` empty; `go vet ./...` and `go vet -tags chrome ./...` clean with `CGO_ENABLED=0`; `golangci-lint run ./...` 0 issues and 0 issues with `--build-tags desktop,gtk3` on `internal/desktop` and the root package; `CGO_ENABLED=0 go test ./...` passes in every package with tests; `go test -race` clean for `internal/store`, `internal/desktop` and `internal/crawl` on the final code; a fresh clone builds, vets and tests (Go) and installs, type-checks, lints, tests and builds (front end); the chrome-tagged `desktop.TestGridFrameRate` passes with Chromium; front end: `tsc` clean, `biome ci` clean, Vitest 69 tests in 10 files pass, `pnpm build` succeeds; `wails3 build EXTRA_TAGS=desktop,gtk3` builds `bin/sitewise-desktop`, which was run in the real window. Measurements are in docs/BENCHMARKS.md.

| Item | Result | Evidence |
| --- | --- | --- |
| Issues screen (mockup 04): issue types with severity, URL count and share; severity chips; what was found, why, how to fix, how to check, examples with raw and rendered values; View URLs (windowed); Export CSV | Pass | `analysis/FindingsScreen.tsx`; Go `desktop.TestAnalysisScreensOnTheFixtureSite` (order, counts per severity, share, detail, examples, URL window); Vitest `analysis.test.tsx` (severity filter, detail, CSV export to the chosen file, URL window, hostile evidence as text); seen in the real window with 53 findings. |
| Raw versus rendered (mockup 05): per-field table with flags; raw HTML and rendered DOM side by side as escaped text with changed lines marked; render timing, console errors, failed and blocked requests, screenshot, accessibility tree; Changes only and Full source; Save both | Pass | `analysis/CompareScreen.tsx`, `desktop/linediff.go` (`TestCompareDocs`, minified documents, very different documents, caps), `service.RenderInfo` (`TestRenderedRepresentations` with console, requests and screenshot; render off); Vitest (flags, context rows, text only, marked lines, PNG-only screenshot, Save both); seen in the real window on a Chromium-rendered fixture page with its screenshot. Save both's folder dialog was not driven in the window. |
| Agent view (no mockup; for owner review) | Pass | `analysis/AgentScreen.tsx`; Go integration test (record with token heuristic and the non-rendering view); Vitest (estimates labelled, content as text); seen in the real window. |
| AI access audit (no mockup; for owner review): matrix by purpose, flags worded "may be unintended", usage preferences, llms.txt check, draft and save | Pass | `analysis/AIAccessScreen.tsx`; Go integration test (origins, agents, draft, save, refusal of an empty path); Vitest (purposes, flag, caveat that robots.txt guarantees nothing, draft and save); seen in the real window. |
| Report preview (no mockup; for owner review): score and rubric status shown; HTML report sandboxed; Markdown and source as text; export both; inferred-assessments switch off without a key, with the disclosure | Pass | `analysis/ReportScreen.tsx`; Vitest (frame with `sandbox=""`, policy first in the head, nothing of the report in the app's page, switch disabled without a key and its disclosure, stored assessments and export with a key); source guard (`security.test.tsx`: no other frame, no loosened sandbox); seen in the real window: the report renders in the frame with its styles. A link click inside the frame was not exercised. |
| Site structure and Duplicates (no mockup; for owner review) | Pass | `store.TestFolders`, Go integration test (children add up to the parent, depths, groups largest first, members, kind filter); Vitest; seen in the real window. |
| Settings deferred from 5a: include patterns, network policy, basic auth, proxy, custom headers; secrets in memory only | Pass | `screens/AccessSection.tsx`; `desktop.TestSecretsStayInMemory`, Go integration test (password, proxy password and Authorization header absent from the crawl file, its WAL, the profile and the state file); Vitest (header split, secrets to `startWith` and `resumeWith`, never in a saved profile); seen in the real window. |
| Update check: desktop only, visible switch, on by default; placeholder endpoint never contacted; off asks nothing | Pass | `service.TestCheckUpdate` (placeholder and empty endpoints contact nothing, a fake endpoint, version comparison, refusals), `desktop.TestUpdateCheckSetting`; Vitest (no check when off or not configured); Settings dialog seen in the real window. |
| Profiles management | Pass | Profiles dialog (use, rename, delete); `desktop.TestRenameProfile`. |
| File association for crawl files | Pass on Linux (argument path); macOS and Windows not verifiable here | `build/config.yml` and regenerated Info.plist and NSIS macros, Linux desktop entry and MIME definition; `desktop.TestOpenRequests`; Vitest (pending file opened at start, refused while a crawl runs); in the real window the app opened a crawl file passed as its argument, and a second launch handed its file (a relative path) to the running window. The macOS open event was not exercised. |
| Application menu, shortcuts, about box with the licence | Pass | `desktop.Menu`, `TestMenuActionsAreDistinct`, `TestBrandModuleIsCurrent` (licence module); Vitest (menu commands); in the real window the accelerators (Ctrl+1 to 8, Ctrl+N, Ctrl+, , Ctrl+Q) and Help, About through F10 worked. |
| Windowed queries at 1,000,000 rows: sort or filter on an indexed column under 300 ms; open under 1 s | Pass for a sort or a filter; one combined case over | docs/BENCHMARKS.md: sorts 14 to 33 ms at any position, filters 62 ms at the end, open to first window 0.6 s, navigation counts 2.8 s to 0.64 s; a jump to the middle of a list that keeps almost every row sorted by another column 0.55 to 0.7 s (was 1.2 to 4.2 s). `store.TestWalkSortSameRows`, `TestAnchorsSameRows`, `TestAnchorsDroppedOnWrite`, `TestChooseWalk`, `TestCountMany`. |
| Crawl memory under 1 GB at 1,000,000 URLs | Pass by measurement and extrapolation (not run at 1,000,000) | docs/BENCHMARKS.md: whole fixture 707 MB before, about 410 MB after; `/gen` 85, 81 and 94 MB at 10,000, 50,000 and 200,000 URLs. `crawl.TestExtractSizeLimits`, `TestLargeDocumentsTakeTurns`. |
| 60 frames per second scrolling at 1,000,000 rows | Pass in headless Chromium for ordinary fast scrolling with fast windows; not measurable in WebKitGTK here | docs/BENCHMARKS.md: 60.0 fps at 20 rows a frame (1 ms windows), 55 fps with 30 ms windows, 35 to 55 fps for a 6,000 rows/s fling; jumps 60 fps. |
| Window visible in under 1.5 s | Pass (warm start) | docs/BENCHMARKS.md: 92 to 121 ms to the compositor's openwindow event, 335 to 372 ms to the start screen drawn. |

A checker review was run before closing; its findings were fixed with tests (decisions log, Phase 5b), and the suite, the linters and the front-end checks were run again on the final code. Screens without a mockup (agent view, AI access audit, report preview, site structure, duplicates) await the owner's review of their layout and wording (decisions log, Phase 5b).

Gaps and follow-ups: native file dialogs, pointer clicks and a link click inside the report frame were not exercised in the window; frame rate in the real webviews; GTK 4, macOS and Windows desktop builds (CI only, never run); a 1,000,000-URL crawl end to end; scrolling up a section sorted by a nullable column reads more rows than needed (25 to 45 ms a block).

## Phase 5 exit checklist (whole phase, 5a and 5b)

| Exit criterion (ROADMAP Phase 5) | Result | Evidence |
| --- | --- | --- |
| Screens: start, new-crawl settings with profiles, workspace, findings, raw versus rendered, agent view, AI access audit, report preview | Pass; the three screens without a mockup (and site structure, duplicates) await the owner's review | Phase 5a and 5b tables. The roadmap asks to show designs for review first: they were built and are flagged for review instead (autonomous run). |
| Grid holds only the visible window; sorting, filtering and paging in Go; stats events at most 4 per second | Pass | Phase 5a table; 5b keeps the window (memoised rows) and moves deep windows to seeks. |
| Webview loads only bundled assets; crawled HTML shown as escaped text | Pass | Phase 5a table; 5b: documents, console messages, evidence and drafts are text, the HTML report only in a sandboxed frame (source guards). |
| A non-CLI user can configure, run, pause, save, reopen and export a crawl | Pass, with the native file dialogs not exercised | Phase 5a table; 5b adds the screens and exports above. |
| 60 frames per second scrolling on a 1,000,000-row crawl file | Pass in headless Chromium for ordinary fast scrolling; not verifiable in the desktop webviews here | docs/BENCHMARKS.md. |
| Window visible in under 1.5 seconds | Pass on Linux (warm start); macOS and Windows not verifiable here | docs/BENCHMARKS.md. |
| Exports, profiles and a file association (PRD 6.3) | Pass on Linux; installers are Phase 6 | Phase 5a and 5b tables. |

## Phase 6: Packaging and release (22 Nov 2026)

Verification run on the development machine (Linux x86_64 under Wayland, go1.27.3, golangci-lint 2.15.0, Node 26, pnpm 12.21.0, Wails CLI v3.1.0 with `-tags gtk3`, WebKitGTK 4.1, Chromium 155): `gofmt -l` empty; `go vet ./...`, `-tags chrome`, and `GOOS=windows` and `GOOS=darwin` with `-tags chrome` clean with `CGO_ENABLED=0`; `go vet -tags desktop,gtk3,production` of the root package and `internal/desktop` clean; `golangci-lint run ./...` 0 issues and 0 issues with `--build-tags desktop,gtk3` on `internal/desktop` and the root package; `CGO_ENABLED=0 go test ./...` passes in all 28 packages with tests (`archtest` included: dependency rules and licence headers); the chrome-tagged tests pass with Chromium (`internal/render`, `internal/crawl`, `cmd/sitewise`); `go test -race` clean for `internal/service`, `internal/desktop`, `internal/store`, `internal/crawl`, `internal/config` and `internal/brand`; front end: `tsc` clean, `biome ci` clean, Vitest 70 tests in 10 files pass, `pnpm build` succeeds; a fresh clone builds, vets and tests (Go), installs, type-checks, lints, tests and builds (front end) and runs the archive script; a secrets scan of the tracked files (AWS, Anthropic, GitHub, Slack and Google key patterns, private keys, key and certificate files) found only the three fake keys in tests, a scan of the whole history for AWS, GitHub and private-key patterns found nothing, and `.claude/settings.local.json` is ignored and untracked.

| Exit criterion (ROADMAP Phase 6) | Result | Evidence |
| --- | --- | --- |
| CLI archives with checksums for macOS, Windows and Linux on amd64 and arm64 | Pass | `scripts/release-cli.sh` (`make release-cli`): six archives and `sitewise_<version>_checksums.txt`; `sha256sum -c` passes; a second run gives identical checksums; the extracted linux-amd64 binary prints `Sitewise Crawler v0.1.0-test (... linux/amd64) commit ... built ...`. Sizes in docs/BENCHMARKS.md. Release job `cli` and CI job `release-archives` run the same script (never run: no remote). |
| `.deb` and `.rpm` under 40 MB | Pass on Linux amd64 (local GTK 3 build); arm64 and the GTK 4 release build not verifiable here | `wails3 task linux:package EXTRA_TAGS=desktop,gtk3` and again with `make package-desktop DESKTOP_TAGS=desktop,gtk3 VERSION=v0.1.0` after the review fixes (Architecture amd64, Version 0.1.0-1, the binary carries v0.1.0): `.deb` 11.3 MB, `.rpm` 11.5 MB; contents (`/usr/bin/sitewise-desktop`, desktop entry, icon, MIME type) and control fields inspected; the binary carries the injected version. |
| AppImage under 40 MB | Not applicable (owner decision, 22 Nov 2026: the 40 MB bar applies to the `.deb`, `.rpm` and other non-self-contained packages only) | 112.7 MB: Wails' generator bundles GTK and WebKitGTK. It launched here and served its front end (this machine has the libraries, so that says nothing about a clean machine). Owner decision logged (DECISIONS.md, Phase 6). |
| `.dmg` (macOS universal) and NSIS `.exe` (x64, arm64, WebView2 bootstrapper) under 40 MB | Not verifiable here | Built only by the release workflow (jobs `macos` and `windows`); sizes are printed there with a warning above 40 MB. |
| Pushing a `v*` tag publishes everything to a GitHub release | Not verifiable here (CI runs) | `.github/workflows/release.yml`: version guard, CLI archives, Linux, macOS and Windows installers, one checksums file, `softprops/action-gh-release@v3`; `wails3 doctor` first on every desktop runner; actions pinned per handoff section 6. Validated by parsing (PyYAML), a check for secrets in `if:` and for expressions inside `run` blocks, `bash -n` on every `run` block and a local run of the version step (`v0.1.0` and `v0.1.0-rc1` accepted; a mismatching `v0.2.0` and a tag carrying `$(...)` refused). actionlint could not be downloaded (permission refused). No remote exists, so no workflow has ever run. |
| Unsigned builds work; signing steps present behind secrets | Steps present; signing not verifiable here | macOS sign, notarise and staple, and Windows sign steps run only when their secrets are set (mapped to job environment, tested with `env.X != ''`). Unsigned builds are the default path; whether they build on the macOS and Windows runners is not verifiable here. |
| Update check in the desktop app only, with a visible setting to turn it off | Pass | GitHub Releases API, repository a single placeholder constant in `internal/brand`; release builds set the address from their repository. `service.TestCheckUpdate`, `service.TestCheckUpdateGitHub` (realistic release document with 40 assets, 404, 403, 429, pre-release refused, notes cut, user agent), `brand.TestUpdateEndpoint` (placeholder contacts nothing), `desktop.TestUpdateCheckSetting` (off asks nothing), Vitest `app5b.test.tsx` (Settings names the server only when configured). The CLI has no update code. Never run against GitHub (the repository does not exist). |
| Each installer installed and launched on a clean machine | Not verifiable here | No clean machines, VMs, macOS or Windows here. Not done for any installer. |
| User documentation and the tested feature matrix; no parity claim | Pass | `docs/user/` (install per OS with the WebKitGTK dependency, CLI quick start, desktop walkthrough, MCP setup, generated configuration reference with `config.TestConfigDoc`, rules and score, FAQ with every outbound connection), `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md` (0.1.0), README overview and install. `docs/FEATURE_MATRIX.md`: 72 PRD rows plus the Phase 6 items; all 137 cited Go tests (131 in the PRD rows, the rest in the Phase 6 rows) checked to exist after the last change; explicit statement of no parity claim. Relative links in the new documents checked. |

A checker review was run before closing; its five findings (arm64 package architecture, tag text in shell steps, zip time zone, version guard coverage, 403 handling in the update check) were fixed and the affected checks run again (decisions log, Phase 6).

Not verifiable here, stated explicitly: CI runs (ci.yml and release.yml have never run); the macOS `.dmg` and the Windows installers (build, size, install); installing and launching any installer on a clean machine; macOS signing and notarisation and Windows signing; Linux arm64 (CLI archive built but not run; desktop packages CI only); the GTK 4 desktop build.

Gaps and follow-ups: the release repository (`brand.ReleaseRepo`, `ReleaseRepoConfirmed`); a package maintainer contact; signing certificates; the bot information page `https://sitewise.tools/bot` named in the user agent does not exist yet; C14's proxy is untested and not used by the browser, and G12 is not built (feature matrix).

## Shell redesign R1: area registry and shell store (19 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`. No visual change.

| Exit criterion (REDESIGN R1) | Result | Evidence |
| --- | --- | --- |
| The registry holds one area (Crawler) | Pass | `shell/areas.test.ts`: "holds the Crawler area and nothing else by default" |
| Registration order | Pass | `areas.test.ts`: main areas by `order`, then bottom areas, ties by registration order |
| Duplicate ids throw (including the built-in id); a bad batch adds nothing; labels of 1 to 10 characters, a finite order and a main or bottom position; no registration after `seal()` | Pass | `areas.test.ts` |
| The Crawler tree matches today's `Nav` | Pass | `shell/crawlerTree.test.tsx` renders `Nav` with a section list that has a section in each of the four groups, and counts of 1200, 0 and -1, and compares labels, counts and headings with `crawlerTree` |
| Shell store: state and moves only | Pass | `store/shell.test.ts` (peek only while the column is collapsed and the rail shown; a peek closes when the area, column or rail changes) |
| Existing screens and tests unchanged | Pass | `StoresProvider` makes its own shell store when none is given; the 91 earlier tests pass untouched |
| `tsc`, Biome and Vitest (`pnpm check`) | Pass: 109 tests, Biome clean | run in a worktree with the Pro repo's pinned Node; `pnpm` itself was not used (no `mise` config in this repository's worktree) |
| App looks and behaves as before | Not run in the app: no component renders the shell yet, and `main.tsx` only passes a store | |

Small gaps filled: `tree` takes `{ sections, counts }` so the Crawler area can read the grid state; the store lives in `store/shell.ts` beside the other two, and the target list in `docs/REDESIGN.md` says so; saving the state (R3) and calling `seal()` (R2) are not done here.

## Shell redesign R2: rail and second column (19 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`.

| Exit criterion (REDESIGN R2) | Result | Evidence |
| --- | --- | --- |
| The rail replaces the Nav panel; the column is resizable with the old limits; `Nav.tsx` deleted | Pass | `workspace/Workspace.tsx`, `shell/Shell.tsx`; no reference to `Nav` remains |
| Every View-menu action still selects the right section (and the Crawler area) | Pass | `shell/Shell.test.tsx` (four menu actions through `App`), `shell/ShellAreas.test.tsx` (from another area back to the Crawler) |
| Keyboard order is rail, then column, then page | Pass | DOM-order test in `shell/ShellAreas.test.tsx` |
| `aria-current="page"` on the open item; the rail is a nav "Areas", the column a nav named after its area | Pass | `shell/Shell.test.tsx`, `shell/ShellAreas.test.tsx` |
| With one area: no rail, the column at the left edge with Collapse at its top (looks as today) | Pass in tests; looked at in a browser with the fake API | `shell/Shell.test.tsx`; screenshot at 1440 px |
| With a second area registered: rail (main areas by order, bottom areas, Collapse), its own column, crawl controls only in the Crawler area; looks like the mockup `1-rail-and-column.html` (git history, `04dd020`) | Pass in tests; looked at in a browser with the fake API. Not pixel-compared with the mockup | `shell/ShellAreas.test.tsx` |
| The registry is closed after the first render | Pass | `shell/ShellAreas.test.tsx` |
| `tsc`, Biome and Vitest | Pass: 121 tests, Biome clean | run with the Pro repo's pinned Node (`pnpm` not used, see R1) |
| In the real desktop app (Wails window) | **Not run.** Looked at through Vite with the test fake API only | |

Small gaps filled: a thin "Expand" strip when the only area's column is collapsed (so it can never be lost before R3); `Area.select` for the columns of other areas. Not done in R2: breadcrumb, peek, shortcuts, saving, the 1100 px rule (R3); what the page shows for another area (R4); the locked Pro item (R5).

## Shell redesign R3: collapse levels (20 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`.

| Exit criterion (REDESIGN R3) | Result | Evidence |
| --- | --- | --- |
| Column hidden by the button and Ctrl/Cmd+B; breadcrumb shown while hidden | Pass | `shell/ShellCollapse.test.tsx`, `shell/Shell.test.tsx` |
| Peek on hover or focus of a rail item; closes on page press, Esc and after leaving; the page does not move; no focus trap | Pass | `shell/ShellCollapse.test.tsx` (timers with fake clocks) |
| Rail hidden by Ctrl/Cmd+Shift+B; left-edge tab restores it; the tab also shows with one area when Collapse was used | Pass | `shell/ShellCollapse.test.tsx`, `shell/Shell.test.tsx` |
| Column not pinned below 1100 px; choice kept; back when the window widens | Pass | `shell/ShellCollapse.test.tsx`, `store/shell.test.ts` |
| Saved and restored; bad data and missing storage fall back to the defaults | Pass | `store/shellStorage.test.ts`; reload checked in a browser |
| Shortcuts work from a focused row and with a dialog open; do not fire in a text field; listed in the shortcuts dialog | Pass | `shell/ShellCollapse.test.tsx`, `components/Dialogs.tsx` |
| Peek slides only when motion is allowed | Pass | existing CSS guard test in `components/mascot.test.tsx` |
| Looks like `2-`, `3-`, `4-` | Looked at, not compared pixel by pixel | browser at 1440 px and 1000 px with the test fake API |
| `tsc`, Biome, Vitest | Pass: 144 tests, Biome clean | |
| Peek reachable by keyboard; focus kept when a control goes away | Pass | `shell/ShellCollapse.test.tsx` |
| Saved column width after leaving and returning; `localStorage` in the Wails webview | **Not tested** (browser only / not run) | |
| In the real desktop app (Wails window) | **Not run** | |

## Shell redesign R4: registering areas (20 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`.

| Exit criterion (REDESIGN R4) | Result | Evidence |
| --- | --- | --- |
| `registerAreas` works before the first render and throws after it | Pass | `shell/areas.test.ts` (R1), `shell/ShellAreas.test.tsx` (R2) |
| Rail shows the extra area in `order`, then bottom areas, then Collapse | Pass | `shell/ShellAreas.test.tsx` |
| An area's page renders in the page area with its open item; its top-bar slot renders at the right of the top bar while it is open | Pass | `shell/ShellWalk.test.tsx` |
| Fake-area walkthrough: select, choose items, collapse, peek | Pass | `shell/ShellWalk.test.tsx` |
| With no registered area the app is identical to R3 (rail hidden) | Pass | R3 tests unchanged and passing |
| `tsc`, Biome, Vitest | Pass: 151 tests, Biome clean | |
| Unregistered area id, Alt+Left only in the Crawler, no section marked by a Crawler peek while another area is open | Pass | `shell/ShellWalk.test.tsx` |
| Looked at in a browser / Wails window | **Not done in R4** (no visual change without a registered area; the page of a fake area is a test stub) | |

## Shell redesign R5: the locked Pro item (20 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`.

| Exit criterion (REDESIGN R5) | Result | Evidence |
| --- | --- | --- |
| The item shows with one area and not with two; it is not an area of the registry | Pass | `shell/ProTeaser.test.tsx`, `shell/ProTeaserHidden.test.tsx` |
| Its accessible name is "Pro, not part of this app"; label "Pro" with a lock symbol (13 px) | Pass | `shell/ProTeaser.test.tsx`; looked at in a browser |
| Selecting it opens the static page: title, sentence, three cards; no column, Collapse dimmed, logo-only top bar | Pass | `shell/ProTeaser.test.tsx` |
| No `Api` method is called while it is open; nothing is stored | Pass | `shell/ProTeaser.test.tsx` |
| All strings in one file; nothing else names the edition | Pass | guard test in `shell/ProTeaser.test.tsx` |
| "Learn more" button | Replaced by a "Get Pro" link after R6 (owner request): opens the system browser through `@wailsio/runtime` `Browser.OpenURL`; component test checks the call and that the click is cancelled; **not tried in the Wails window** | `shell/ProTeaser.test.tsx` |
| `tsc`, Biome, Vitest | Pass: 159 tests, Biome clean | |
| In the real desktop app (Wails window) | **Not run** | |

## Shell redesign R6: finish (20 Dec 2026)

Work order `docs/REDESIGN.md`, ADR 0022. Branch `redesign/rail-shell`.

| Exit criterion (REDESIGN R6) | Result | Evidence |
| --- | --- | --- |
| Checklist in `docs/PHASES.md` for each step | Pass | sections R1 to R5 above, this one |
| CHANGELOG entry | Pass | `CHANGELOG.md`, Unreleased, Changed |
| Real screenshots in `docs/mockups/redesign/` | Pass, with fake data, not from the Wails window | five PNGs and `README.md` there |
| `pnpm check` | Pass in its three parts: `tsc`, `biome check .`, `vitest run` (160 tests); `pnpm` itself does not start in the worktree | run with the Node of the Pro repo's mise install |
| Front-end production build | Pass | `vite build --mode production` |
| Go side | Pass: `go build ./...`, `go vet ./...`, `go test ./internal/desktop ./internal/archtest`; no Go file changed on this branch | |
| Desktop build | **Not run**: `webkitgtk-6.0` development files missing, no `wails3` or `task` here | needs the owner's machine |
| 1280, 1440, 1100 px | Pass, looked at | headless Chrome screenshots; column pinned at 1100, not at 1099 |
| Reduced motion | Pass | peek animation is `none` with `--force-prefers-reduced-motion`, `peek-in` without; CSS guard test |
| Running in the Wails window; light theme | **Not run** | |

Small gaps filled in R6: focus was moved to the Crawler rail item at start-up in a window under 1100 px (fixed; tested with a start-up in a narrow window). Left open: the View-menu entries for the three collapse levels (Go change, recommended later).
