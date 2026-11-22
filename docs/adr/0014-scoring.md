# ADR 0014: Scoring

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

One reproducible score from deterministic checks only; LLM-inferred assessments are reported separately and never rolled into it

## Reason

Avoids fake precision

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.

Applied in Phases 4a and 4b: `internal/score` counts deterministic findings only; inferred findings are stored with kind `inferred`, kept out of listings and `--fail-on` unless asked for, and `service.TestAssessEndToEnd` shows storing them leaves the score unchanged.
