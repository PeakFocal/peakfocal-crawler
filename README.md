# Sitewise Crawler: build pack for Claude Code

Everything needed to build the open-source Sitewise Crawler: a Go engine with a CLI, an MCP server and a Wails v3 desktop app. Assembled 22 Nov 2026. This pack is documents only; no code exists yet.

## Contents

| Path | What it is |
| --- | --- |
| `CLAUDE.md` | Working rules for Claude Code. Copy to the repository root. |
| `docs/HANDOFF.md` | Source of truth: decisions, architecture, stack versions, scope, rendering, agent features, findings, interfaces, safety, roadmap, tests, rules. Read-only. |
| `docs/PRD.md` | v1 scope: users, feature IDs with priority and phase, CLI and MCP surface, quality bars, non-goals, open questions with recommended answers. |
| `docs/ARCHITECTURE.md` | Draft architecture: layers, repository layout, pipeline, concurrency, crawl-file schema (draft), rendering, network policy. |
| `docs/ROADMAP.md` | Phases 0 to 6 with an acceptance checklist each. |
| `docs/adr/` | 15 architecture decision records from the settled decisions. |
| `docs/mockups/` | Five desktop-app mockups and a README describing them and what is missing. |
| `docs/SITEWISE_MODELS.md` | Context: Sitewise brand, how the crawler relates to the Chrome extension and a later hosted service. Not build scope. |
| `docs/COMPETITORS.md` | Comparison with Scrawly, CrawlObserver and SiteOne; use it to keep positioning sharp. Not build scope. |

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
