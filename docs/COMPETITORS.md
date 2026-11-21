# Crawler PRD versus Scrawly, CrawlObserver and SiteOne

22 November 2026 · compares `docs/PRD.md` (Sitewise Crawler v1) with three open-source crawlers

**Method and limits.** Stars, licence, language and dates come from the GitHub API, checked 22 Nov 2026. Feature cells come from README and docs read by a research agent through a summariser, not verbatim. Nothing was run. "Not found" means not in the README, not proven absent. Scrawly's "250+ checks" and "no page limit" are the vendor's own claims, unverified. CrawlObserver's version disagrees between sources: GitHub shows v0.12.8, pkg.go.dev shows v0.7.1; GitHub is used here. Scrawly's own robots.txt compliance was not found in its docs.

## Comparison

| | Sitewise Crawler (PRD) | Scrawly | CrawlObserver | SiteOne |
| --- | --- | --- | --- | --- |
| Language and licence | Go, Apache-2.0 | Python, MIT | Go core with Svelte UI, AGPL-3.0 | Rust, MIT |
| Maturity | Not built | 24 stars, v1.0.0 on 6 Oct 2026, 9 commits | 22 stars, v0.12.8 | About 1k stars, v2.5.1, 776+ commits |
| Interfaces | CLI, MCP, desktop | Desktop GUI and MCP (no CLI found) | CLI, web UI, REST API, macOS app (no MCP found) | CLI and a separate GUI (no MCP found) |
| JS rendering | Yes, with per-field raw-versus-rendered diff | Two-pass (plain HTTP plus Chromium); no diff found | Not found | Optional `--browser` |
| Storage | SQLite per crawl, resumable | SQLite | ClickHouse (Windows needs Docker) | Memory or file |
| AI bot access matrix | Yes (G8) | Yes | Not found | Not found |
| llms.txt | Check and generator (G10) | Check | Not found | Generator |
| Markdown negotiation and parity | Yes (G4, G5) | Not found | Not found | Markdown export only |
| Accessibility-tree checks for agents | Yes (G7) | Not found | Not found | Accessibility audit (different kind) |
| Reproducible 0–100 score | Yes (F5) | Not found | Not found | Not found |
| Core SEO checks | Yes | Yes | Yes | Links and redirects; canonicals and hreflang not found |
| Duplicates | Exact and SimHash | Not found | Not found | Not found |
| Performance, security headers, TLS | Not in PRD | CWV and PageSpeed (needs key) | Not found | Yes |
| Reports | Markdown, HTML | HTML, PDF, Excel | CSV | HTML, JSON |
| Install | Planned installers and binaries | Curl installer; Python 3.11+ | Install script; macOS DMG | Homebrew, apt, dnf, apk; x64 and arm64 |

Repos: `IliasSami/scrawly-seo-crawler`, `SEObserver/crawlobserver`, `janreges/siteone-crawler` (all on GitHub; none archived).

## Reading

**Where the PRD is distinct**
- The agent view of a page: raw-versus-rendered diff, Markdown negotiation and parity, token weights, accessibility-tree checks. None of the three documents these.
- A reproducible score with a published rubric, and a clean split of measured versus LLM-inferred findings.
- One static Go binary, no Docker, ClickHouse or Python; resumable crawl in one SQLite file.
- Duplicate detection (none of the three documents it).

**Where the PRD is weaker or overlaps**
- Scrawly is the closest: local-first, MCP, SQLite, JS rendering, AI-crawler matrix, llms.txt. It is very new and has no CLI, so scripting and CI use is open.
- SiteOne is mature (about 1k stars, many package managers). A generic "good SEO crawler" pitch loses to it.
- Gaps in the PRD: performance and Core Web Vitals, security headers and TLS, full accessibility. Structured data is presence and parse errors only; Scrawly validates JSON-LD, microdata and RDFa.
- Rule count: Scrawly claims 250+ checks (unverified); the PRD has about 60 (F3).

**Suggested positioning (a proposal, not a decision)**
- Lead with "what AI agents actually see", plus CLI and CI fit.
- Treat classic SEO checks as table stakes.
- Defer performance, security headers and full accessibility; do not chase SiteOne's breadth.
- Try Scrawly's AI checks yourself before finalising the pitch.

## Sources

- https://github.com/IliasSami/scrawly-seo-crawler, its API and `docs/MCP.md`, and https://iliassami.github.io/scrawly-seo-crawler/
- https://github.com/SEObserver/crawlobserver, its API, and https://pkg.go.dev/github.com/SEObserver/crawlobserver
- https://github.com/janreges/siteone-crawler and its API
