# ADR 0006: Crawl queue

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

The frontier lives in the database from day one, not in memory

## Reason

Gives pause, resume, crash recovery and million-URL crawls

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.
