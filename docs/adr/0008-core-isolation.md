# ADR 0008: Core isolation

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

Everything except the desktop package builds with `CGO_ENABLED=0` and imports no Wails code

## Reason

CLI and MCP must cross-compile trivially

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.
