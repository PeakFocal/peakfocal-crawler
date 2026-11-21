# ADR 0018: Main-content extractor

Status: Accepted (Phase 0, 22 Nov 2026)

## Context

Markdown extraction (handoff section 9) must remove navigation and boilerplate before conversion. Section 6 leaves the extractor unpinned and asks for a maintained, permissively licensed option.

## Options considered

| Option | Notes |
| --- | --- |
| `codeberg.org/readeck/go-readability/v2` | Maintained fork of go-shiori/go-readability, a line-by-line port of Mozilla Readability.js, updated for Readability.js 0.6.0 and with performance fixes (see its `FORK.md`). v2.1.3 published 30 Sep 2026. MIT. Small dependency set (go-shiori/dom, cascadia, chardet, dateparse). Has `ParseDocument`, so we can feed it the DOM we already parsed. |
| `github.com/go-shiori/go-readability` | The original. No tagged releases, only pseudo-versions; the fork above carries its work forward. |
| `github.com/markusmobius/go-trafilatura` | Port of Python trafilatura with fallbacks to readability and DOM distiller; Apache-2.0. Last tag v1.12.2 on 31 Oct 2024, and it pulls in a large tree (wazero, go-re2 through WebAssembly, zerolog, a date parser with calendar packages). Heavier and less recently released. |

## Decision

Use `codeberg.org/readeck/go-readability/v2` **v2.1.3**, the latest tag on 22 Nov 2026.

## Consequences

- `internal/markdown.Extract` runs Readability, renders the article HTML and converts it with ADR 0017's converter. An empty article sets `LowConfidence`; Phase 3 adds more signals (very short output compared with the page text, extraction removing most headings).
- Readability is a heuristic; the extraction method and version are recorded with every result so a change in output can be traced.
- The module is hosted on Codeberg; the Go module proxy serves it, so builds do not need Codeberg to be up.
- Verified locally: builds with `CGO_ENABLED=0` for all six targets; the test checks the footer is dropped and the article kept.
- If extraction quality on real sites proves poor, go-trafilatura is the fallback to evaluate, behind the same `markdown.Extract` signature.
