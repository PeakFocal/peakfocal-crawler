# Decisions log

Running log of decisions taken while implementing autonomously (owner instruction, 22 Nov 2026: execute all phases without waiting for review; use mocks where keys or paid services are missing). Handoff and ADRs stay authoritative; entries here fill gaps or resolve open questions with the PRD section 12 recommended answers.

## Standing decisions (before Phase 0)

- **Stop-and-wait rule overridden by owner.** Handoff section 1 and 16 say to stop after each phase. The owner explicitly asked for continuous execution, so each phase ends with its checklist written to docs/PHASES.md and a commit, then the next phase begins.
- **Repository location (PRD Q3).** The tool lives in this folder (now a git repo, branch main). Docs were committed first.
- **Module path:** github.com/cnu/sitewise (handoff default). No remote created; nothing pushed.
- **Concurrency (PRD Q4):** 5 workers total plus per-host cap 5, both configurable.
- **MCP network policy (PRD Q5):** MCP defaults to strict; operator switches via config/flag, never a tool argument.
- **Crawl ID (PRD Q6):** base name of the crawl file inside the operator's data directory.
- **--fail-on (PRD Q12):** accepted by crawl and findings.
- **XLSX (PRD Q10):** Phase 2.
- **Update check (PRD Q9):** desktop only, with a visible off switch; CLI never checks.
- **Proposed features F10-F12 and sitewise diff:** deferred to the end of Phase 4; implemented only if time allows, and logged as Proposed (not owner-approved).
- **Toolchain:** Go 1.27.3 installed (pin is 1.27.4; go.mod keeps 'go 1.27'); golangci-lint v2.15.0 installed; wails3 v3.1.0 could not be installed on this machine without webkitgtk-6.0 dev files (see Phase 5).
- **Cannot be verified locally:** CI on macOS and Windows, installers on clean machines, code signing, owner approval of scoring rubric.

