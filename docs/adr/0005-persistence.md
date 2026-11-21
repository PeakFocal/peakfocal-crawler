# ADR 0005: Persistence

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

One SQLite file per crawl, WAL mode, pure-Go driver (`modernc.org/sqlite`)

## Reason

The file is the crawl: portable, resumable, queryable, no CGO for the CLI

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.
