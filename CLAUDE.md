# CLAUDE.md: PeakFocal Crawler

Open-source, agent-native SEO and AI-readiness crawler in Go: one engine behind a CLI, an MCP server and a Wails v3 desktop app. Read `README.md` first for the order of documents. `docs/HANDOFF.md` is the source of truth and read-only context; where `docs/PRD.md` adds something, it is marked **Proposed** and waits for the owner.

## Working rules (handoff section 16)

- **One phase at a time.** Finish a phase's exit criteria (`docs/ROADMAP.md`) before starting the next. End each phase with its checklist, pass or fail, and stop for review.
- **Core isolation.** Only `internal/desktop` and the root `main.go` import Wails. Everything else builds with `CGO_ENABLED=0`.
- **SQL lives in `internal/store` only.**
- **Interfaces stay thin.** CLI, MCP and desktop call `internal/service` and nothing below it. None contains crawl or analysis logic.
- **Pinned versions.** Use handoff section 6. Do not downgrade to a familiar older major. Record any upgrade with date and reason.
- **Check current APIs.** For Wails v3, chromedp, TanStack Table v9, Vite 8, TypeScript 7, Tailwind 4 and the MCP SDK, read the current docs or package types before coding. API sketches in the handoff are intent, not exact signatures.
- **Scaffold with official tools.** Create the desktop project with `wails3 init` and adapt it; do not hand-write Wails build files.
- **Tests with the code.** Every package ships tests in the same change. Every rule has positive and negative cases. Rendering tests sit behind the `chrome` build tag. Never test against third-party sites.
- **Determinism.** Crawl facts never come from an LLM. Deterministic findings and inferred assessments are stored and reported separately; the score uses deterministic findings only.
- **No invented rules.** Each SEO rule links to a search engine's documentation or a published standard. No finding claims a robots.txt setting guarantees inclusion, exclusion, training behaviour or AI citation.
- **Polite and local.** Respect robots.txt by default, rate limits on, no telemetry, no calls home. Credentials stay in memory; API keys come from the environment or OS keychain and never enter a crawl file.
- **Secrets.** Nothing sensitive in source control or crawl files.
- **Go conventions.** `gofmt`, `golangci-lint` clean, `context.Context` first, errors wrapped with `%w`, `log/slog`, no global mutable state.
- **Front end.** TypeScript strict, no `any`, Biome for lint and format.
- **Commits.** Conventional Commits, one logical change each. Start every source file with `// SPDX-License-Identifier: Apache-2.0`.
- **Name.** The product is PeakFocal Crawler (binary `peakfocal`, domain peakfocal.com). It was called Sitewise until Amazon's registered SITEWISE trademark ended that name (dropped 2 Dec 2026; PeakFocal chosen 14 Dec 2026); older documents (handoff, PRD, phase and decision logs) still use it and stay as written. Keep the name in one constants file (`internal/brand`) and out of package paths where practical. The mockups show an older placeholder name; do not use it.
- **When unsure, ask.** If the handoff is wrong, unclear or contradicts itself, stop and ask with a specific question and a recommended answer. Small gaps (a missing column, an unnamed flag) are yours to fill; list them in the phase summary.

## Settled decisions

See `docs/adr/`. Do not reopen without a concrete blocker.

## Out of scope for v1

Custom extraction, schema validation, log analysis, Search Console and other integrations, scheduled crawls, general accessibility, security-header and performance audits, anything that writes to a customer's site, the hosted service. Full list: `docs/PRD.md` section 10.
