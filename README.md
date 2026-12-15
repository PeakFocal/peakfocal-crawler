# PeakFocal Crawler

PeakFocal Crawler is an open-source (Apache-2.0) SEO and AI-readiness crawler. It crawls a website, keeps everything in one crawl file on your computer, reports deterministic findings with evidence and a link to the documentation behind each rule, and writes an AI Readiness Audit: a reproducible 0 to 100 score and a report on how well AI agents and AI search can reach, read and understand the site. One Go engine runs behind three interfaces: a command-line tool (`peakfocal`), an MCP server for AI agents (`peakfocal mcp`) and a desktop app for macOS, Windows and Linux.

- **Crawling:** spider, list and sitemap modes; scope by host, subdomains or folder; robots.txt respected by default; polite defaults (5 requests at a time, back-off on 429 and 503); pause, resume and crash recovery; optional JavaScript rendering with an installed Chrome, Chromium or Edge.
- **Analysis:** status codes, redirects, indexability, titles, descriptions, headings, canonicals, hreflang, images, structured data, duplicates and near duplicates, orphans, sitemap comparison, raw versus rendered differences.
- **Agent readiness:** main-content Markdown, what exists only after JavaScript, Markdown negotiation, token estimates, accessibility-tree checks, the AI bot access matrix, usage-preference signals and llms.txt.
- **Findings and score:** a rule catalogue tied to published documentation ([docs/RULES.md](docs/RULES.md)), configurable thresholds, and the AI Readiness score from deterministic findings only ([docs/RUBRIC.md](docs/RUBRIC.md); weights proposed, pending the owner's approval). The score is this tool's own diagnostic framework and predicts neither rankings nor AI citations.
- **Local and private:** no telemetry, no calls home, no account. The only connections besides your crawls are an optional browser download, optional LLM assessments with your own key, and the desktop app's update check, which you can turn off ([docs/user/faq.md](docs/user/faq.md)).

What is built and how each feature is tested: [docs/FEATURE_MATRIX.md](docs/FEATURE_MATRIX.md). It makes no claim of parity with any commercial crawler.

## Install

Download the CLI archive or the desktop installer for your system from the project's GitHub Releases page and check it against the release's checksums file. Full instructions, including unsigned-build warnings on macOS and Windows and the Linux WebKitGTK dependency: [docs/user/install.md](docs/user/install.md).

| System | CLI | Desktop app |
| --- | --- | --- |
| macOS 12+ (Apple silicon, Intel) | `peakfocal_<version>_darwin_<arch>.tar.gz` | `PeakFocal-Crawler_<version>_macos_universal.dmg` |
| Windows (x64, Arm) | `peakfocal_<version>_windows_<arch>.zip` | `PeakFocal-Crawler_<version>_windows_<arch>_setup.exe` (installs WebView2 if missing) |
| Linux (x86-64, Arm64) | `peakfocal_<version>_linux_<arch>.tar.gz` | `.deb` or `.rpm` (need GTK 4 and WebKitGTK 6.0 from your distribution), or the self-contained `.AppImage` |

Or build from source with Go 1.27: `make build` writes `bin/peakfocal`.

## Quick start

```sh
peakfocal crawl https://example.com -o example.peakfocal   # crawl (Ctrl-C stops; peakfocal resume continues)
peakfocal findings example.peakfocal                       # findings, most severe first
peakfocal report example.peakfocal                         # the AI Readiness Audit as Markdown and HTML
peakfocal export example.peakfocal --view urls -o urls.csv # CSV, NDJSON, XLSX or the Markdown corpus
claude mcp add peakfocal -- peakfocal mcp --data-dir ~/Crawls   # let an AI agent use it
```

## Documentation

| Document | For |
| --- | --- |
| [User guide](docs/user/README.md) | Install, CLI quick start, desktop walkthrough, MCP setup, configuration reference, rules and score, FAQ and privacy |
| [docs/MCP.md](docs/MCP.md) | The MCP server's flags, client configuration, tools and limits |
| [docs/RULES.md](docs/RULES.md), [docs/RUBRIC.md](docs/RUBRIC.md) | The rule catalogue and the AI Readiness rubric (generated from the code) |
| [docs/FEATURE_MATRIX.md](docs/FEATURE_MATRIX.md) | Every PRD feature with its status and the tests that prove it |
| [docs/SF_COVERAGE.md](docs/SF_COVERAGE.md) | Which Screaming Frog issues the rule catalogue covers and which it does not. A gap list, not a parity claim. |
| [docs/COMPETITOR_COVERAGE.md](docs/COMPETITOR_COVERAGE.md) | Issue lists of eight other tools compared with our rules, and the themes they agree on. A gap list, not a parity claim. |
| [docs/MINOR_RELEASES.md](docs/MINOR_RELEASES.md) | **Proposed** plan for v0.2.0 to v0.4.0, built from the gap list. Waits for the owner. |
| [CHANGELOG.md](CHANGELOG.md), [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md) | Changes, how to build and release, how to report a vulnerability |

## Project documents

The repository started as a documents pack for Claude Code; code was added phase by phase (`docs/PHASES.md` has each phase's checklist and `docs/DECISIONS.md` the decisions taken along the way).

| Path | What it is |
| --- | --- |
| `CLAUDE.md` | Working rules for Claude Code. Copy to the repository root. |
| `docs/HANDOFF.md` | Source of truth: decisions, architecture, stack versions, scope, rendering, agent features, findings, interfaces, safety, roadmap, tests, rules. Read-only. |
| `docs/PRD.md` | v1 scope: users, feature IDs with priority and phase, CLI and MCP surface, quality bars, non-goals, open questions with recommended answers. |
| `docs/ARCHITECTURE.md` | Architecture: layers, dependency rules, service surface, windowed queries, crawl-file schema (final for Phase 0), pipeline, rendering, network policy. |
| `docs/ROADMAP.md` | Phases 0 to 6 with an acceptance checklist each. |
| `docs/PHASES.md` | Each finished phase's checklist with pass, fail or not verifiable, and evidence. |
| `docs/DECISIONS.md` | Running log of decisions taken while building. |
| `docs/RULES.md` | Rule documentation generated from the rule catalogue. |
| `docs/RUBRIC.md` | The AI Readiness score rubric (approved by the owner, 22 Nov 2026), generated from `internal/score/rubric.json`. |
| `docs/MCP.md` | The MCP server: flags, client configuration, the six tools, limits and safety. |
| `docs/adr/` | Architecture decision records: 15 from the settled decisions, 6 added in Phase 0. |
| `docs/mockups/` | Five desktop-app mockups and a README describing them and what is missing. |
| `docs/SITEWISE_MODELS.md` | Context (written under the earlier name Sitewise): how the crawler relates to the Chrome extension and a later hosted service. Not build scope. |
| `docs/COMPETITORS.md` | Comparison with Scrawly, CrawlObserver and SiteOne; use it to keep positioning sharp. Not build scope. |

## Building and testing

Requires Go 1.27 (pinned 1.27.4, handoff section 6) and, for linting, golangci-lint v2.15.0. Everything except the desktop app builds with `CGO_ENABLED=0`. The desktop app also needs Node 26 with pnpm 12.21.0, the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`; on Linux with only GTK 3 add `-tags gtk3`) and the webview's development files (`wails3 doctor` lists them).

| Task | Command |
| --- | --- |
| Build the CLI | `make build` (writes `bin/peakfocal`) |
| Unit and integration tests | `make test` (`CGO_ENABLED=0 go test ./...`) |
| Rendering tests | `make test-chrome` (needs Chrome, Chromium or Edge; set `PEAKFOCAL_BROWSER` to a binary path to override discovery) |
| Lint | `make lint` |
| Vet | `make vet` |
| Import and licence-header guard | `make archtest` |
| Regenerate rule and rubric docs | `make rules-doc`, `make rubric-doc` |
| Cross-compile all six targets | `make cross` |
| Front end: type-check, lint, test, build | `make frontend` |
| Desktop app | `make desktop` (writes `bin/peakfocal-desktop`; on Linux without WebKitGTK 6.0: `make desktop DESKTOP_TAGS=desktop,gtk3`) |
| Regenerate the front end's bindings or brand module | `make bindings`, `make brand-ts` |
| Run the fixture site | `make fixture` (main host on 127.0.0.1:8080, "external" host on 127.0.0.1:8081) |
| CLI release archives and checksums | `make release-cli` (writes `dist/release`) |
| Desktop installers for this system | `make package-desktop` (Linux: AppImage, `.deb`, `.rpm` in `bin/`) |

Releases: pushing a `v*` tag runs `.github/workflows/release.yml`, which builds every archive and installer and publishes them with one checksums file; signing steps switch on when their secrets exist (CONTRIBUTING.md).

On a small machine keep `GOFLAGS=-p=4` (the Makefile sets it). Tests never contact third-party sites; integration tests use the fixture server in `internal/fixturesite`.

## Read order

1. `CLAUDE.md`, then `docs/HANDOFF.md` in full.
2. `docs/PRD.md`, `docs/ARCHITECTURE.md`, `docs/ROADMAP.md`, `docs/adr/`.
3. `docs/mockups/README.md` before Phase 5.
4. `docs/SITEWISE_MODELS.md` and `docs/COMPETITORS.md` only for context.

## How this pack changes the handoff's step list

Handoff section 1 tells Claude Code to write the PRD, `ARCHITECTURE.md`, ADRs, `ROADMAP.md` and `CLAUDE.md` itself. They are supplied here as drafts. So instead: read them, fix anything that contradicts the handoff, extend `ARCHITECTURE.md` (the crawl-file schema is a first draft to finalise in Phase 0), and then stop for review as step 6 says. Where this pack and the handoff disagree, the handoff wins; say which file says what.

## Open before Phase 0 (owner decisions)

- Decided 14 Dec 2026: the repository is `PeakFocal/peakfocal-crawler`, the Go module path is `github.com/PeakFocal/peakfocal-crawler` and the domain is `peakfocal.com` (docs/DECISIONS.md).
- Approve or reject the PRD's three **Proposed** features (F10, F11, F12), the `diff` command and `--fail-on` placement.
- Answers to the other PRD section 12 questions can wait for the phase they affect.

## Suggested first message to Claude Code

> Read README.md, CLAUDE.md and docs/HANDOFF.md in full, then docs/PRD.md, docs/ARCHITECTURE.md, docs/ROADMAP.md and docs/adr/. Do not write application code. Review the drafted documents against the handoff, fix contradictions, finish the crawl-file schema in ARCHITECTURE.md, and list anything unclear with a recommended answer for each. Stop for my review. After I approve, start Phase 0 only, and stop at its checklist.
