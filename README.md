# Sitewise Crawler: build pack for Claude Code

Everything needed to build the open-source Sitewise Crawler: a Go engine with a CLI, an MCP server and a Wails v3 desktop app. Assembled 22 Nov 2026 as a documents pack; code is added phase by phase (see `docs/PHASES.md` for each phase's checklist and `docs/DECISIONS.md` for decisions taken along the way).

## Contents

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
| `docs/RUBRIC.md` | The AI Readiness score rubric (Proposed, pending owner approval), generated from `internal/score/rubric.json`. |
| `docs/MCP.md` | The MCP server: flags, client configuration, the six tools, limits and safety. |
| `docs/adr/` | Architecture decision records: 15 from the settled decisions, 6 added in Phase 0. |
| `docs/mockups/` | Five desktop-app mockups and a README describing them and what is missing. |
| `docs/SITEWISE_MODELS.md` | Context: Sitewise brand, how the crawler relates to the Chrome extension and a later hosted service. Not build scope. |
| `docs/COMPETITORS.md` | Comparison with Scrawly, CrawlObserver and SiteOne; use it to keep positioning sharp. Not build scope. |

## Building and testing

Requires Go 1.27 (pinned 1.27.4, handoff section 6) and, for linting, golangci-lint v2.15.0. Everything except the desktop app builds with `CGO_ENABLED=0`. The desktop app also needs Node 26 with pnpm 12.21.0, the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`; on Linux with only GTK 3 add `-tags gtk3`) and the webview's development files (`wails3 doctor` lists them).

| Task | Command |
| --- | --- |
| Build the CLI | `make build` (writes `bin/sitewise`) |
| Unit and integration tests | `make test` (`CGO_ENABLED=0 go test ./...`) |
| Rendering tests | `make test-chrome` (needs Chrome, Chromium or Edge; set `SITEWISE_BROWSER` to a binary path to override discovery) |
| Lint | `make lint` |
| Vet | `make vet` |
| Import and licence-header guard | `make archtest` |
| Regenerate rule and rubric docs | `make rules-doc`, `make rubric-doc` |
| Cross-compile all six targets | `make cross` |
| Front end: type-check, lint, test, build | `make frontend` |
| Desktop app | `make desktop` (writes `bin/sitewise-desktop`; on Linux without WebKitGTK 6.0: `make desktop DESKTOP_TAGS=desktop,gtk3`) |
| Regenerate the front end's bindings or brand module | `make bindings`, `make brand-ts` |
| Run the fixture site | `make fixture` (main host on 127.0.0.1:8080, "external" host on 127.0.0.1:8081) |

## The AI Readiness Audit

`sitewise report site.sitewise` writes `site-report.md` and a self-contained `site-report.html` from a crawl file: a 0 to 100 AI Readiness score in four categories (from deterministic findings only; checks that could not run are listed as not assessed), quick wins, blockers, findings with evidence, a prioritised action list and the methodology. `--json` prints the score summary; `--generated-at` or `SOURCE_DATE_EPOCH` makes the report byte-for-byte reproducible. The rubric's weights are proposed and wait for the owner's approval (`docs/RUBRIC.md`). The score is this tool's own diagnostic framework; it predicts neither rankings nor AI citations. No API key is needed.

Optional inferred assessments (bring your own key, off by default): `sitewise assess site.sitewise --dry-run` prints exactly which page content would be sent (no key needed, nothing sent); `sitewise assess site.sitewise --llm` sends the main-content Markdown of up to 10 sampled pages (`--max-pages`, `--max-chars`, `--token-budget`) to the Anthropic Messages API (model `claude-sonnet-5-5` unless `--model`), with the key from `ANTHROPIC_API_KEY` or the OS keychain (`secret-tool store --label=sitewise service sitewise account anthropic` on Linux, `security add-generic-password -s sitewise -a anthropic -w` on macOS; Windows reads the environment variable only). The key is never stored. Results are stored in the crawl file as inferred findings: they never change the score, are listed only with `findings --kind inferred`, never trip `--fail-on`, and appear in `sitewise report --include-assessments` with the record of what was sent to which provider. Each assessment quotes the page; quotes that are not part of the text sent are discarded.

`sitewise diff before.sitewise after.sitewise` (**Proposed**, PRD F11) lists findings that are new, resolved, unchanged and not rechecked between two crawls of a site, by rule and URL, as Markdown or `--json`; `--fail-on-new error` exits 3 when new findings at or above that severity exist, for CI.

## Using it with an AI agent (MCP)

`sitewise mcp` serves six tools (crawl_start, crawl_status, query, get_page, get_findings, export_report) over stdio. Add it to Claude Code with `claude mcp add sitewise -- sitewise mcp --data-dir ~/Crawls`, or see `docs/MCP.md` for Claude Desktop and the other settings. The network policy defaults to strict; pass `--network-policy local` to let the agent crawl localhost or staging hosts.

## The desktop app (Phase 5)

`bin/sitewise-desktop` (see the table above) opens a start screen (website field, Start crawl, Configure, recent crawls, Open crawl file), a New crawl screen with every crawl setting, saved profiles, include patterns, the network policy, basic auth, a proxy and custom headers, and a workspace: views of the crawl with counts, a virtualised grid that holds only the rows on screen while Go sorts, filters and pages, a URL inspector and a status bar. The analysis screens are Issues (findings with their explanation, examples and URLs), Site structure, Duplicates, the AI access audit (with a draft llms.txt), the Report preview, and for the selected URL a raw-versus-rendered comparison and the agent view. Passwords, proxy credentials and secret-looking headers stay in memory only. Crawl files (`.sitewise`) open from the file manager; the menu has keyboard shortcuts (Ctrl+1 to 8 for the views). Recent crawls, the active profile and the update-check switch are kept in `~/.config/sitewise/desktop.json` (the user configuration folder on each system); new crawl files go to `~/Documents/Sitewise`. The update check is on by default but this build has no update address, so it contacts nothing. Measured performance (windowed queries at 1,000,000 rows, grid frame rate, start-up time, crawl memory) is in `docs/BENCHMARKS.md`.

On a small machine keep `GOFLAGS=-p=4` (the Makefile sets it). Tests never contact third-party sites; integration tests use the fixture server in `internal/fixturesite`.

## Read order

1. `CLAUDE.md`, then `docs/HANDOFF.md` in full.
2. `docs/PRD.md`, `docs/ARCHITECTURE.md`, `docs/ROADMAP.md`, `docs/adr/`.
3. `docs/mockups/README.md` before Phase 5.
4. `docs/SITEWISE_MODELS.md` and `docs/COMPETITORS.md` only for context.

## How this pack changes the handoff's step list

Handoff section 1 tells Claude Code to write the PRD, `ARCHITECTURE.md`, ADRs, `ROADMAP.md` and `CLAUDE.md` itself. They are supplied here as drafts. So instead: read them, fix anything that contradicts the handoff, extend `ARCHITECTURE.md` (the crawl-file schema is a first draft to finalise in Phase 0), and then stop for review as step 6 says. Where this pack and the handoff disagree, the handoff wins; say which file says what.

## Open before Phase 0 (owner decisions)

- Where the repository lives and its GitHub org; the Go module path (default `github.com/cnu/sitewise`). PRD section 12 question 3 needs an answer first.
- Register `sitewise.tools`; trademark and name checks are still open.
- Approve or reject the PRD's three **Proposed** features (F10, F11, F12), the `diff` command and `--fail-on` placement.
- Answers to the other PRD section 12 questions can wait for the phase they affect.

## Suggested first message to Claude Code

> Read README.md, CLAUDE.md and docs/HANDOFF.md in full, then docs/PRD.md, docs/ARCHITECTURE.md, docs/ROADMAP.md and docs/adr/. Do not write application code. Review the drafted documents against the handoff, fix contradictions, finish the crawl-file schema in ARCHITECTURE.md, and list anything unclear with a recommended answer for each. Stop for my review. After I approve, start Phase 0 only, and stop at its checklist.