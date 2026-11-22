# ADR 0013: LLM use

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

Optional, bring-your-own-key, never required for any deterministic output

## Reason

Principle 1

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.

Applied in Phase 4b: `internal/llm` (provider interface, Anthropic adapter, keys from the environment or OS keychain only) and `internal/assess` (the three inferred assessments). Nothing runs without the explicit `--llm` opt-in and a key; `--dry-run` shows what would be sent. See `docs/DECISIONS.md`, Phase 4b.
