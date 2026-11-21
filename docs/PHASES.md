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
