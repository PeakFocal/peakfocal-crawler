# Feature matrix

This matrix maps every feature ID in [PRD section 5](PRD.md#5-features-and-priorities) and every service requirement in [PRD section 8](PRD.md#8-requirements-that-come-from-the-service) to the code that implements it, the tests that prove it and how it was verified. It was generated and cross-checked on 22 Nov 2026 against the code (`internal/`, `cmd/`, `frontend/src/`) and the evidence recorded in [PHASES.md](PHASES.md); decisions and known gaps come from [DECISIONS.md](DECISIONS.md) and phase placement from [ROADMAP.md](ROADMAP.md).

## Legend

- **Priority** is the PRD's: P0 is required for v1, P1 is in v1 but may slip, Proposed is not in the handoff and waits for the owner's approval. The service requirements S1 to S5 carry no priority in the PRD and are shown with a dash.
- **Status**: built; partly built (what is missing is stated); not built; proposed and built (implemented, but still awaiting owner approval); proposed and not built.
- **Where implemented** names the main packages and files; paths are relative to the repository root.
- **Proving tests** are Go test functions written as package and function name, for example `crawl.TestFixtureCrawl` (the `cmd/peakfocal` tests are in package `main` and are written with the path, for example `cmd/peakfocal.TestKillAndResume`, as in PHASES.md) or Vitest files under `frontend/src`. "(chrome tag)" marks a test that builds only with `-tags chrome` and needs a Chromium-based browser.
- **Verification**: "verified locally (Phase N checklist)" means the phase checklist in PHASES.md records the test passing on the development machine (Linux x86_64); "chrome tag, run locally with Chromium" means the proof needs a real browser and was run locally; "not verifiable here" gives the reason. CI has never run (no remote exists), so macOS and Windows behaviour is compiled and vetted but not run anywhere. The chrome-tagged tests were last run in the phase their row names; Phase 4b did not re-run them because no rendering code changed.

## 5.1 Crawling

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| C1 | Breadth-first crawl from a start URL | P0 | built | `internal/crawl/engine.go`, `internal/crawl/seed.go`, `internal/store/crawlops.go` | `crawl.TestFixtureCrawl`, `store.TestClaimBreadthFirstWithLevelBarrier` | verified locally (Phase 1 checklist) |
| C2 | Scope: subdomains, host, folder | P0 | built | `internal/urlx/scope.go` | `urlx.TestScope` | verified locally (Phase 1 checklist) |
| C3 | List mode and sitemap mode (sitemap index, gzip) | P0 | built | `internal/crawl/seed.go`, `internal/sitemap/sitemap.go` | `crawl.TestModes`, `sitemap.TestFixtureSitemaps` | verified locally (Phase 1 checklist) |
| C4 | robots.txt respected; ignore-but-report recorded | P0 | built | `internal/robots/robots.go`, `internal/robots/cache.go`, `internal/crawl/process.go` | `crawl.TestRobotsIgnoreReport`, `robots.TestGooglePrecedence`, `report.TestRobotsIgnoredAndInferred` | verified locally (Phase 1 checklist); the report records the setting (Phase 4a) |
| C5 | Max URLs, max depth, include and exclude regex | P0 | built | `internal/config/config.go`, `internal/crawl/engine.go` | `crawl.TestLimitsAndFilters`, `crawl.TestMaxURLsCountsFetchesOnly` | verified locally (Phase 1 checklist) |
| C6 | 5 parallel requests, URLs/s cap, back-off on 429/503, Retry-After | P0 | built | `internal/config/config.go`, `internal/fetch/fetch.go`, `internal/crawl/engine.go` | `fetch.TestRetryAfter`, `config.TestDefaultsMatchHandoff`, `crawl.TestFixtureCrawl` | verified locally (Phase 1 checklist); the URLs/s cap does not apply to renderer subresources (recorded in PHASES.md, Phase 2a) |
| C7 | User-agent presets, custom string, custom headers | P0 | built | `internal/config/config.go`, `internal/brand/brand.go`, `internal/fetch/fetch.go` | `config.TestUserAgentPresets`, `fetch.TestCredentialsStayOnPrivateHosts` | verified locally (Phase 1 checklist) |
| C8 | Manual redirects, hops recorded, loops, 10 hops at most | P0 | built | `internal/fetch/fetch.go`, `internal/crawl/process.go` | `fetch.TestRedirects`, `crawl.TestFixtureCrawl` | verified locally (Phase 1 checklist) |
| C9 | Pause, resume, stop; resume after restart or crash | P0 | built | `internal/crawl/engine.go`, `internal/service/state.go`, `cmd/peakfocal/crawl.go` | `crawl.TestPauseResumeAndStop`, `service.TestLifecycle`, `cmd/peakfocal.TestKillAndResume` | verified locally (Phase 1 checklist) |
| C10 | External links checked for status only | P0 | built | `internal/crawl/process.go` | `crawl.TestFixtureCrawl` | verified locally (Phase 1 checklist) |
| C11 | URL normalisation, documented rules; tracking-parameter stripping | P0 | built | `internal/urlx/urlx.go` (rules in the package comment) | `urlx.TestNormalizeRules`, `urlx.FuzzNormalize` | verified locally (Phase 1 checklist) (fuzzing ran 20 s) |
| C12 | Network policy `local` and `strict`, fetcher and renderer | P0 | built | `internal/netpolicy/netpolicy.go`, `internal/fetch/fetch.go`, `internal/render/proxy.go` | `netpolicy.TestStrictDialPinsResolvedAddress`, `fetch.TestStrictPolicyRevalidatesRedirects`, `crawl.TestStrictPolicy`; `render.TestStrictPolicyKeepsTheBrowserOffInternalAddresses` (chrome tag) | fetcher verified locally (Phase 1 checklist); renderer chrome tag, run locally with Chromium (Phase 2a) |
| C13 | 20 MB response limit, 30 s request timeout | P0 | built | `internal/config/config.go`, `internal/fetch/fetch.go` | `fetch.TestSizeLimit`, `fetch.TestTimeoutAndCancel`, `crawl.TestPerURLErrors` | verified locally (Phase 1 checklist) |
| C14 | HTTP basic auth, proxy, cookies on or off | P1 | partly built: the proxy is wired for the fetcher but untested, and a configured proxy is not passed to the browser when rendering | `internal/fetch/fetch.go`, `internal/config/config.go` | `fetch.TestCredentialsStayOnPrivateHosts`, `fetch.TestHEADAndCookies`, `config.TestStrictPolicyRefusesProxy` (the strict refusal only) | basic auth and cookies verified locally (Phase 1 checklist); proxy not verifiable here: no proxy was available |

## 5.2 Data captured per URL

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| D1 | Status, content type, size, response time, depth, final URL | P0 | built | `internal/crawl/process.go`, `internal/store/schema.go` | `service.TestGoldenCrawl`, `crawl.TestFixtureCrawl` | verified locally (Phase 1 checklist) (golden file) |
| D2 | Indexability and its reason | P0 | built | `internal/crawl/indexability.go` | `crawl.TestIndexability` | verified locally (Phase 1 checklist) |
| D3 | Title, description, H1-H6, canonical (HTML and header), meta robots, X-Robots-Tag | P0 | built | `internal/parse/parse.go`, `internal/parse/headers.go` | `parse.TestParseFields`, `parse.TestDirectives`, `parse.TestApplyHeadersOnFixture` | verified locally (Phase 1 checklist) |
| D4 | Links with anchor text, rel and position | P0 | built | `internal/parse/parse.go` | `parse.TestParseLinks`, `crawl.TestFixtureCrawl` | verified locally (Phase 1 checklist) |
| D5 | Hreflang (HTML, headers, sitemaps); pagination | P0 | built | `internal/parse/parse.go`, `internal/parse/headers.go`, `internal/sitemap/sitemap.go`, `internal/analyze/analyze.go` | `parse.TestParseFields`, `parse.TestParseLinkHeader`, `analyze.TestSitemapHreflangLanguages` | verified locally (Phase 2 checklist) |
| D6 | Images with alt, dimensions, file size where available | P0 | built | `internal/parse/parse.go`, `internal/crawl/process.go` | `parse.TestParseImagesAndText`, `crawl.TestImageChecks` | verified locally (Phase 2 checklist) (file size only with `check_images`) |
| D7 | Structured data presence and parse errors | P0 | built | `internal/parse/parse.go` | `parse.TestParseStructuredData`; `crawl.TestRenderedFixtureCrawl` (chrome tag) | verified locally (Phase 2 checklist); rendered case chrome tag, run locally with Chromium |
| D8 | Word count and content hash | P0 | built | `internal/parse/parse.go` | `parse.TestContentHashIgnoresWhitespaceOnly`, `service.TestGoldenCrawl` | verified locally (Phase 1 checklist) (golden file) |

## 5.3 Analysis

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| A1 | Exact duplicates: titles, descriptions, H1s, content | P0 | built | `internal/analyze/analyze.go`, `internal/store/analysis.go` | `analyze.TestFixtureAnalysis` | verified locally (Phase 2 checklist) |
| A2 | Redirect chains and canonical chains | P0 | built | `internal/analyze/analyze.go`, `internal/store/analysis.go` | `analyze.TestWalkChains`, `analyze.TestFixtureAnalysis` | verified locally (Phase 2 checklist) |
| A3 | Inlink counts and orphan URLs | P0 | built | `internal/analyze/analyze.go`, `internal/store/analysis.go` | `analyze.TestFixtureAnalysis`, `analyze.TestListModeHasNoOrphans` | verified locally (Phase 2 checklist) |
| A4 | Sitemap comparison both ways | P0 | built | `internal/analyze/analyze.go`, `internal/sitemap/sitemap.go` | `analyze.TestFixtureAnalysis` | verified locally (Phase 2 checklist) |
| A5 | Hreflang reciprocity | P0 | built | `internal/analyze/analyze.go` | `analyze.TestFixtureAnalysis`, `analyze.TestSitemapHreflangLanguages` | verified locally (Phase 2 checklist) |
| A6 | Near-duplicate content by SimHash | P1 | built | `internal/parse/parse.go`, `internal/analyze/analyze.go` | `analyze.TestGroupNear`, `parse.TestSimHash` | verified locally (Phase 2 checklist) |

## 5.4 JavaScript rendering

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| R1 | Render modes Off (default) and All | P0 | built | `internal/crawl/render.go`, `internal/render/render.go` | `crawl.TestRenderOffAndAuto`, `crawl.TestRenderedPagesStoredBesideRaw`; `crawl.TestRenderedFixtureCrawl` (chrome tag) | verified locally (Phase 2 checklist); real browser chrome tag, run locally with Chromium |
| R2 | Browser provisioning in four steps; HTTPS download with consent | P0 | built | `internal/render/provision.go`, `internal/render/browser.go`, `cmd/peakfocal/browser.go` | `render.TestInstallDetectRemove`, `render.TestInstallRefusals`, `render.TestDownloadRefusesPlainHTTPRedirects` | verified locally (Phase 2 checklist) against a fake endpoint; a real download was never made and the Linux arm64 path was not run on that platform |
| R3 | One browser, 4 tabs, fresh context, wait strategy | P0 | built | `internal/render/pool.go`, `internal/render/idle.go` | `render.TestIdleWaiter`; `render.TestPoolRendersFixturePages` (chrome tag), `render.TestPoolTimeoutIsAFailure` (chrome tag) | chrome tag, run locally with Chromium (Phase 2 checklist) |
| R3a | Mobile viewport, media blocked, policy and robots.txt on subresources, sandbox flag | P0 | built | `internal/render/render.go`, `internal/render/browser.go`, `internal/render/proxy.go`, `internal/render/pool.go` | `render.TestDecide`, `render.TestPolicyProxy`; `render.TestStrictPolicyKeepsTheBrowserOffInternalAddresses` (chrome tag), `crawl.TestRenderedStrictPolicy` (chrome tag) | chrome tag, run locally with Chromium (Phase 2 checklist) |
| R4 | Rendered values beside raw, with a source flag | P0 | built | `internal/crawl/render.go`, `internal/store/crawlops.go` | `store.TestRenderedResult`, `crawl.TestRenderedPagesStoredBesideRaw`, `service.TestRenderedRepresentations` | verified locally (Phase 2 checklist) |
| R5 | Per-field raw versus rendered diff | P0 | built | `internal/crawl/render.go`, `internal/store/schema.go` (`render_diff` view) | `crawl.TestRenderedFixtureCrawl` (chrome tag) | chrome tag, run locally with Chromium (Phase 2 checklist) |
| R6 | Console errors, failed and blocked requests, timing | P0 | built | `internal/render/pool.go`, `internal/crawl/render.go` | `render.TestPoolRendersFixturePages` (chrome tag), `crawl.TestRenderedFixtureCrawl` (chrome tag) | chrome tag, run locally with Chromium (Phase 2 checklist) |
| R7 | Accessibility tree capture | P0 | built | `internal/render/axtree.go` | `render.TestCompactAXTree`, `service.TestRenderedRepresentations` | verified locally (Phase 2 checklist) |
| R8 | Render failure recorded with a reason, never an empty page | P0 | built | `internal/render/pool.go`, `internal/crawl/render.go` | `crawl.TestRenderedPagesStoredBesideRaw`; `render.TestPoolTimeoutIsAFailure` (chrome tag) | verified locally (Phase 2 checklist); timeout case chrome tag, run locally with Chromium |
| R9 | No Chromium process left after stop or crash | P0 | built | `internal/render/proc_linux.go`, `internal/render/proc_unix.go`, `internal/render/proc_windows.go`, `internal/render/profile.go` | `render.TestPoolLeavesNoProcess` (chrome tag), `cmd/peakfocal.TestNoBrowserSurvivesTheCLI` (chrome tag) | chrome tag, run locally with Chromium on Linux; not verifiable here on macOS and Windows: no such machine and CI has never run |
| R10 | Auto mode: render only script-built pages | P1 | built | `internal/crawl/render.go`, `internal/parse/parse.go` | `crawl.TestRenderOffAndAuto`, `crawl.TestLooksScriptBuilt`, `parse.TestScriptsAndAppRoot` | verified locally (Phase 2 checklist) |
| R11 | Screenshot | P1 | built | `internal/render/pool.go`, `internal/crawl/render.go` | `crawl.TestRenderedPagesStoredBesideRaw`; `render.TestPoolRendersFixturePages` (chrome tag) | verified locally (Phase 2 checklist); real capture chrome tag, run locally with Chromium |

## 5.5 Agent-native capabilities

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| G1 | Structured page record with per-field provenance | P0 | built | `internal/service/agent.go`, `internal/service/types.go` | `service.TestAgentNative`, `service.TestRenderedAgentRecord`, `service.TestProvenance` | verified locally (Phase 3 checklist) |
| G2 | Main-content Markdown with method, version, low-confidence flag | P0 | built | `internal/markdown/markdown.go`, `internal/crawl/agent.go` | `markdown.TestLowConfidenceReasons`, `markdown.TestExtractKeepsMainContent`, `crawl.TestAgentFactsOnFixture` | verified locally (Phase 3 checklist) |
| G3 | Non-rendering view: what exists only after JavaScript | P0 | built | `internal/service/agent.go`, `internal/crawl/render.go` | `service.TestRenderedAgentRecord`, `crawl.TestRenderedPagesStoredBesideRaw` | data verified locally (Phase 2 checklist); view verified locally (Phase 3 checklist) |
| G4 | Markdown negotiation probe | P0 | built | `internal/crawl/agent.go` | `crawl.TestAgentFactsOnFixture`, `crawl.TestProbeBacksOffAndFollowsOneRedirect`, `crawl.TestAgentChecksOff` | verified locally (Phase 3 checklist) |
| G5 | Markdown parity, site-served versus HTML main content | P0 | built | `internal/markdown/parity.go` | `markdown.TestParity` | verified locally (Phase 3 checklist) |
| G6 | Token weight estimates, labelled as estimates | P0 | built | `internal/markdown/tokens.go` | `markdown.TestEstimateTokens`, `crawl.TestAgentFactsOnFixture` | verified locally (Phase 3 checklist) |
| G7 | Accessibility-tree checks | P0 | built | `internal/aiaccess/axcheck.go` | `aiaccess.TestCheckAXTree`, `crawl.TestRenderedAgentFacts`; `crawl.TestRenderedAccessibilityChecks` (chrome tag) | verified locally (Phase 3 checklist); real-browser case chrome tag, run locally with Chromium |
| G8 | AI bot access matrix from an editable data file | P0 | built | `internal/aiaccess/agents.json`, `internal/aiaccess/agents.go`, `internal/aiaccess/matrix.go` | `aiaccess.TestDefaultListIsValid`, `aiaccess.TestParseListRejectsBadEntries`, `aiaccess.TestEvaluateMatrixAndVendorFlag` | verified locally (Phase 3 checklist) (24 entries checked against vendor pages on 22 Nov 2026) |
| G9 | Usage-preference signals: Content-Signal, Content-Usage | P0 | built | `internal/aiaccess/signals.go`, `internal/aiaccess/sfdict.go` | `aiaccess.TestParseContentSignal`, `aiaccess.TestParseContentUsage`, `aiaccess.TestHeaderSignals` | verified locally (Phase 3 checklist) |
| G10 | llms.txt check (notice only) and draft generator | P0 | built | `internal/aiaccess/llmstxt.go` | `aiaccess.TestParseLLMsTxt`, `aiaccess.TestGenerateLLMsTxt`, `cmd/peakfocal.TestAgentCommands` | verified locally (Phase 3 checklist) |
| G11 | Markdown corpus export and NDJSON page records | P0 | built | `internal/export/corpus.go`, `internal/service/agent.go` | `service.TestAgentNative`, `cmd/peakfocal.TestAgentCommands`, `export.TestCorpusFileName` (file naming) | verified locally (Phase 3 checklist) |
| G12 | Crawl as an AI bot, sampled, indicative | P1 | not built | none | none | not verifiable here: not built (it would send real AI vendors' user agents, which conflicts with the politeness default; see DECISIONS.md, Phase 3) |

## 5.6 Findings, score and report

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| F1 | Finding schema with twelve fields | P0 | built | `internal/rules/finding.go` | `rules.TestFindingCheck`, `rules.TestFindingJSONHasTwelveFields`, `service.TestFindings` | verified locally (Phase 2 checklist) |
| F2 | First 40 deterministic rules with rationale and tests | P0 | built | `internal/rules/catalogue.go`, `internal/rules/pagechecks.go`, `internal/rules/sitechecks.go` | `rules.TestEveryRuleHasCases`, `rules.TestPageRules`, `rules.TestSiteRules` | verified locally (Phase 2 checklist) (43 rules at the end of Phase 2) |
| F3 | About 85 rules in one catalogue that generates the rule docs | P0 | built | `internal/rules/catalogue.go`, `internal/rules/aichecks.go`, [RULES.md](RULES.md) | `rules.TestCatalogueSize`, `rules.TestRulesDoc`, `rules.TestRationaleLinksVerified` | verified locally (Phase 4 checklist) (85 rules: 61 in v0.1.0 and 24 added for v0.2.0; rationale links checked on 18 Dec 2026) |
| F4 | Configurable thresholds, presented as defaults | P0 | built | `internal/rules/runner.go`, `internal/config/config.go` | `rules.TestRulesConfigValidation`, `rules.TestRunnerAppliesSettings`, `service.TestInvalidRuleSettings` | verified locally (Phase 2 checklist) |
| F5 | Reproducible 0 to 100 score, four categories, published rubric | P0 | built | `internal/score/score.go`, `internal/score/rubric.json`, [RUBRIC.md](RUBRIC.md) | `score.TestComputeAllPassed`, `score.TestDefaultRubric`, `service.TestReportDeterministic` | verified locally (Phase 4 checklist); rubric approved by the owner 22 Nov 2026 |
| F6 | A check that could not run counts as not assessed | P0 | built | `internal/score/score.go`, `internal/report/markdown.go` | `score.TestNotAssessed`, `score.TestWithheld`, `service.TestReportNotAssessed` | verified locally (Phase 4 checklist) |
| F7 | Report in Markdown and self-contained HTML, eight sections, opening with the crawl overview | P0 | built | `internal/report/report.go`, `internal/report/markdown.go`, `internal/report/html.go`, `internal/report/overview.go`, `internal/service/overview.go`, `frontend/src/analysis/ReportScreen.tsx`, `frontend/src/analysis/OverviewScreen.tsx` | `service.TestReportGolden`, `service.TestOverviewAgreesWithTheLists`, `service.TestReportOpensWithTheOverview`, `report.TestHTMLIsSelfContainedAndEscaped`, `report.TestMarkdownEscapesCrawledText`; `frontend/src/analysis/analysis.test.tsx` | verified locally (Phase 4 checklist); not checked with assistive technology |
| F8 | Inferred assessments: off by default, own key, cited, schema-validated, not scored | P0 | built | `internal/assess/`, `internal/service/assess.go`, `cmd/peakfocal/assess.go` | `service.TestAssessEndToEnd`, `assess.TestValidate`, `cmd/peakfocal.TestAssessCommand` | verified locally (Phase 4 checklist) against a fake Messages API; no real provider call was made: no API key or paid account here |
| F9 | One LLM provider adapter behind an interface | P0 | built | `internal/llm/llm.go`, `internal/llm/anthropic.go`, `internal/llm/key.go` | `llm.TestRequestShape`, `llm.TestRetries`, `llm.TestKeyNeverLeaks` | verified locally (Phase 4 checklist) against a fake only; the real API and the OS keychain tools were not exercised |
| F10 | Markdown output from `findings` | Proposed | proposed and built | `internal/service/findings_md.go`, `cmd/peakfocal/findings.go` | `cmd/peakfocal.TestFindingsCommand` | verified locally (Phase 2 checklist); awaits owner approval |
| F11 | Findings-only diff of two crawl files | Proposed | proposed and built | `internal/service/diff.go`, `cmd/peakfocal/diff.go` | `service.TestDiff`, `service.TestDiffRuleConditions`, `cmd/peakfocal.TestDiffCommand` | verified locally (Phase 4 checklist); awaits owner approval |
| F12 | Finding URLs grouped by path pattern | Proposed | proposed and built | `internal/report/group.go`, `internal/service/findings.go` (`FindingGroups`), `frontend/src/analysis/FindingsScreen.tsx` | `report.TestGroupURLs`, `report.TestPathPattern`, `service.TestFindings`, `desktop.TestAnalysisScreensOnTheFixtureSite`; `frontend/src/analysis/analysis.test.tsx` | verified locally (Phase 4 checklist; Issues screen on branch `up-2-group-by-pattern`, 19 Dec 2026); awaits owner approval |

## 5.7 Exports

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| E1 | CSV and NDJSON | P0 | built | `internal/export/export.go` | `export.TestCSV`, `export.TestNDJSON`, `cmd/peakfocal.TestCrawlQueryExport` | verified locally (Phase 1 checklist) |
| E2 | XLSX with a streaming writer | P0 | built | `internal/export/xlsx.go` | `export.TestXLSX`, `export.TestXLSXSplitsSheets` | verified locally (Phase 2 checklist); XLSX memory at 1,000,000 rows not measured |
| E3 | Markdown corpus | P0 | built | `internal/export/corpus.go` | `service.TestAgentNative`, `export.TestCorpusFileName` (file naming) | verified locally (Phase 3 checklist) |

## 8 Service requirements

| ID | Feature (short) | Priority (P0/P1/Proposed) | Status | Where implemented | Proving tests | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| S1 | Report readable by a non-specialist: summary first, plain why, examples, evidence (lands in F7) | - | built | `internal/report/markdown.go`, `internal/report/html.go` | `service.TestReportGolden`, `report.TestBuild` | verified locally (Phase 4 checklist); readability itself is judged by review of the golden report, not by a test |
| S2 | `fix` and `validate` precise enough for a ticket; validate checkable by a re-crawl (lands in F1, F2) | - | built | `internal/rules/finding.go`, `internal/rules/catalogue.go`, `internal/service/diff.go` | `rules.TestFindingCheck`, `rules.TestCatalogueValidation`, `service.TestDiff` | verified locally (Phase 4 checklist); tests require non-empty fix and validate text, and the diff re-checks findings across crawls; precision of the wording is by review |
| S3 | Two crawls of an unchanged site give identical exports apart from timestamps | - | built | `internal/service/`, `internal/export/export.go` | `service.TestGoldenCrawl`, `service.TestReportDeterministic` | verified locally (Phase 1 checklist): the test compares the NDJSON exports of URLs, headings, links and redirects from two depth-3 crawls with each other and with a golden file; report determinism (Phase 4 checklist) |
| S4 | `strict` network policy exists and is tested from Phase 1 (lands in C12) | - | built | `internal/netpolicy/netpolicy.go` | `netpolicy.TestCheckAddrStrict`, `crawl.TestStrictPolicy`, `mcp.TestStrictPolicy` | verified locally (Phase 1 checklist); MCP default (Phase 3 checklist) |
| S5 | Product name in one constants file, out of package paths | - | built | `internal/brand/brand.go`, `internal/archtest/rules.go` | `archtest.TestCheckRules`, `archtest.TestRepository`; `frontend/src/security.test.tsx` | verified locally (Phase 0 checklist) |

## Packaging and release (Phase 6)

PRD section 6.4 and ROADMAP Phase 6. Sizes were measured on the development machine (Linux x86_64) on 22 Nov 2026; the installer-size bar is 40 MB per platform.

| Item | Status | Where implemented | Proving tests or evidence | Verification |
| --- | --- | --- | --- | --- |
| CLI archives for macOS, Windows and Linux on amd64 and arm64, with SHA-256 checksums | built | `scripts/release-cli.sh`, `make release-cli`, `.github/workflows/release.yml` (job `cli`), `.github/workflows/ci.yml` (job `release-archives`) | Local run: six archives of 9.1 to 10.2 MB (binaries 23 to 25 MB), `sha256sum -c` passes, two runs give identical checksums, the extracted linux-amd64 binary reports the injected version | verified locally; the workflow jobs have never run (no remote) |
| Linux `.deb` and `.rpm` | built | `build/linux/Taskfile.yml` (`wails3 task linux:package`), `build/linux/nfpm/nfpm.yaml`, `make package-desktop` | Local build (amd64, GTK 3 tag): `.deb` 11.3 MB, `.rpm` 11.5 MB; contents and control fields inspected | verified locally for amd64 with the GTK 3 build; the release's GTK 4 packages and arm64 are CI only, not verifiable here; installing on a clean machine not verified |
| Linux AppImage | built (size bar does not apply, owner decision 22 Nov 2026) | `wails3 generate appimage` through `build/linux/Taskfile.yml` | Local build: 112.7 MB (it bundles GTK and WebKitGTK); launched here and served its front end | size bar waived for the AppImage by the owner; launch verified only on the development machine, which has the libraries installed |
| macOS universal `.app` in a `.dmg` | built in the workflow only | `build/darwin/Taskfile.yml` (`package:universal`, `create:dmg`), release job `macos` | none run | not verifiable here (needs a macOS runner) |
| Windows NSIS installers (x64, arm64) with the WebView2 bootstrapper | built in the workflow only | `build/windows/nsis/`, release job `windows` | none run | not verifiable here (needs a Windows runner) |
| Pushing a `v*` tag publishes everything to a GitHub release | built | `.github/workflows/release.yml` | YAML parsed, every `run` block passes `bash -n`, the version step run locally for `v0.1.0`, `v0.1.0-rc1` and a mismatching `v0.2.0` | not verifiable here (no remote; actionlint could not be downloaded) |
| Unsigned builds; signing and notarisation behind secrets | built | release jobs `macos` and `windows` | steps gated on secrets mapped to job environment variables | not verifiable here (no certificates, no runners) |
| Update check: desktop only, visible off switch, GitHub Releases API | built | `internal/service/update.go`, `internal/brand/brand.go`, `internal/desktop/update.go`, `frontend/src/components/Dialogs.tsx` | `service.TestCheckUpdate`, `service.TestCheckUpdateGitHub`, `brand.TestUpdateEndpoint`, `desktop.TestUpdateCheckSetting`, `frontend/src/store/app5b.test.tsx` | verified locally against a test server; the real repository does not exist yet, so it was never run against GitHub |
| User documentation and configuration reference | built | `docs/user/`, `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md` | `config.TestConfigDoc`, `config.TestConfigReferenceCoversEveryKey` (the reference is generated from the struct) | verified locally |
| Each installer installed and launched on a clean machine | not done | | | not verifiable here (no clean machines or VMs) |

## No parity claim

This matrix lists what PeakFocal itself does and is tested to do. It makes no claim of parity with, or superiority over, any commercial crawler, and none should be inferred.