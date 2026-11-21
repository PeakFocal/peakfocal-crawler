# ADR 0017: HTML-to-Markdown converter

Status: Accepted (Phase 0, 22 Nov 2026)

## Context

Handoff section 9 asks for clean Markdown of each page's main content, keeping headings, lists, tables, links and emphasis. Section 6 leaves the converter unpinned.

## Options considered

| Option | Notes |
| --- | --- |
| `github.com/JohannesKaufmann/html-to-markdown/v2` | The most used Go converter; v2 is a rewrite with a plugin system (base, CommonMark, table, strikethrough). v2.5.2 published 7 Jun 2026. MIT. Parses with `golang.org/x/net/html`, which we already use. |
| Writing our own converter | More control, but tables, nested lists and escaping are a known source of bugs; not worth it for v1. |
| Converters bundled inside extraction libraries (trafilatura's Markdown output) | Ties conversion to one extractor; see ADR 0018. |

## Decision

Use `github.com/JohannesKaufmann/html-to-markdown/v2` **v2.5.2**, the latest tag on 22 Nov 2026.

## Consequences

- `internal/markdown.Convert` wraps `htmltomarkdown.ConvertString`; the extraction record stores the method and versions (`markdown.ExtractorVersion`).
- It requires `golang.org/x/net` v0.55.0 or later; we pin v0.63.0 (handoff section 6), so no version conflict.
- Verified locally: builds with `CGO_ENABLED=0` for all six targets; `internal/markdown/markdown_test.go` checks headings, lists, links and emphasis survive.
