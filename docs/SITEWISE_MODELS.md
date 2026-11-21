# Sitewise: one brand, three products

21 November 2026 · decision record for the product name and the three ways Sitewise is delivered

This file records one decision and compares the three products under it. It does not replace `docs/HANDOFF.md` (the source of truth for the crawler) or `docs/PRD.md` (v1 scope of the crawler). Where the two disagree with this file on naming, this file is newer.

## 1. Decision

**One brand: Sitewise, at sitewise.tools.** It covers three products that use the same engine and sell to the same people:

1. **Sitewise Crawler**: the open-source Go engine with a CLI, an MCP server and a desktop app. Free.
2. **Sitewise for Chrome**: a browser extension with page-level checks and a site-level view that talks to the local crawler. One-time Pro unlock, in the Pagewise style.
3. **Sitewise Cloud**: a hosted service for scheduled crawls, history and alerts. Subscription. Later, and only if demand shows up.

### What this replaces

| Earlier plan | Now |
| --- | --- |
| `siteintel` placeholder for the crawler (HANDOFF §4) | `sitewise` (binary), "Sitewise Crawler" (product) |
| Seowise as a page-level extension (PAGEWISE_HANDOFF Part 2) | Dropped. Its tool list moves into the Page tab of Sitewise for Chrome |
| Sitewise as a SaaS with an extension companion panel (PAGEWISE_HANDOFF Part 2) | Sitewise Cloud is the hosted tier; the extension is a full product, not a panel |
| `8kal` as a crawler name (PAGEWISE_HANDOFF) | Ruled out already by HANDOFF §4 (leading digit) |
| Suite order Pagewise, then Seowise, then Sitewise | Pagewise, then Sitewise (extension plus crawler), then Cloud |

### Why one name, not two

- The extension's main extra feature is "Crawl this site" through the local crawler, so people use the two together.
- A free crawler that earns stars, mentions and agent usage feeds the paid extension. Two names would split that.
- One solo founder runs one domain, one GitHub org, one docs site and one trademark.
- Free versus paid stays clear through product labels, the way open-core tools handle it.

### Why not "SEO" in the name

Search engines are one audience. The crawler also checks how AI crawlers and browsing agents see a site (HANDOFF §9), so "SEO" in the name undersells it.

### Names considered and rejected

| Name | Result |
| --- | --- |
| SEOwise | A same-category product already uses it, per the research agent's web search on 21 Nov 2026: seowise.dev (an AI SEO audit and content tool; one listing shows it offline) and a Chrome extension called SEOWiser (seen only in search results). Also reads as search-only. |
| Crawlwise (as a separate name for the crawler) | RDAP on 21 Nov 2026: `crawlwise.tools` and `.io` free; a web search found no product with the name (weak evidence). A one-name brand is simpler. Kept as a fallback if the AWS noise below hurts discovery. |
| siterover, crawlscope, others | `siterover` and `crawlscope` have free `.dev` and `.io`; not needed with a single brand. |

## 2. Three products compared

| | **Sitewise Crawler** | **Sitewise for Chrome** | **Sitewise Cloud** |
| --- | --- | --- | --- |
| What it is | Open-source site crawler and AEO/agent-readiness checker | Extension: page checks plus a Site tab | Hosted crawls on a schedule, with history and alerts |
| Main question | What does my whole site look like, to search engines and AI agents? | What is wrong with this page, and what is wrong with the site around it? | Is my site still healthy, and what changed since last week? |
| Unit of work | A site crawl (up to very large) | The page in front of you; the whole site through the local crawler | Every page of a domain, over time |
| Where it runs | The user's machine (CLI, MCP, desktop app) | The user's browser | Your servers |
| Who uses it | Developers, coding agents, technical SEOs, agencies | SEO and growth people, agencies, content teams, developers | Site owners, in-house teams, agencies who want monitoring |
| Licence | Apache-2.0 | Proprietary, shipped as a package with no remote code | Proprietary service built on the crawler |
| Price model | Free | One-time Pro unlock (free tools plus Pro tools, as in Pagewise). Amount undecided. | Subscription. Plans and prices undecided. |
| Account needed | No | No | Yes (sign-in; PAGEWISE_HANDOFF.md suggests passwordless) |
| Where data lives | Local SQLite file per crawl; no telemetry | Local; optional opt-in telemetry on the Pagewise pattern | Your servers; needs retention rules |
| Depends on | Nothing | Optional: a local Sitewise Crawler for site-wide features | Sitewise Crawler as the crawl worker |
| Revenue role | Adoption, trust, the diagnosis engine for the service | Direct one-time revenue and the funnel into the crawler and Cloud | Recurring revenue |
| Biggest build risk | A very full v1 scope; competitors already exist | Chrome Web Store review of permissions and the local bridge | Multi-tenant storage, abuse handling, billing; not designed yet |
| Status | Planned and documented (HANDOFF, PRD) | Not started; waits on crawler Phase 3 for the bridge | Idea only; out of v1 scope |

### How they connect

```text
Sitewise for Chrome  --Native Messaging-->  sitewise native-host  -->  internal/service  <--  CLI / MCP / desktop
                                                                              ^
Sitewise Cloud (later)  ------------------------------- same engine as crawl worker
```

- Every interface is a thin client of `internal/service`. No interface reimplements crawl logic (HANDOFF §3, principle 3).
- The extension talks to the engine through Chrome Native Messaging, with the Go binary as the native host. This opens no network port. A loopback HTTP listener is a fallback with more attack surface; see section 4.

## 3. What each product includes

### Sitewise Crawler (free, open source)

Everything in `docs/PRD.md`: crawling, JavaScript rendering, raw versus rendered comparison, findings with evidence, AI access checks, the six MCP tools, the AI Readiness report, the desktop app. Nothing is withheld to push people to a paid tier (HANDOFF §17).

### Sitewise for Chrome (one-time Pro)

Page tab, carried over from the dropped Seowise plan (tool list is a proposal to refine):

| Tool | Tier |
| --- | --- |
| Meta and indexability verdict, SERP snippet preview, social preview, heading outline, hreflang checker | Free |
| On-page checklist, structured data and rich results, links and redirects, AI crawler access, llms.txt checker, agent view, answer readiness (labelled as a heuristic), page report | Pro |

Site tab: "Crawl this site locally" starts a crawl in the local Sitewise Crawler and shows findings for the page you are viewing. Site-wide features need the crawler installed; the page checks work without it.

Pagewise keeps its raw-fact SEO tools and stays a separate extension. Sitewise goes deeper: scores, explains, recommends. A shared TypeScript package and the Go engine extract the same facts twice, so they must share test fixtures to avoid disagreeing.

### Sitewise Cloud (later)

Scheduled crawls, first-seen and fixed dates per issue, change alerts, shareable reports, several sites per account. Scheduled crawls need an ownership check of the domain. The network safety policy in HANDOFF §12 is built in v1 so the hosted version can reuse it.

## 4. Extension to crawler bridge

A research agent (a Fable-model subagent, run 21 Nov 2026) recommended Native Messaging after reading Chrome's documentation. The `native-host` and `browser-bridge install` subcommands below are **Proposed**: they are not in the HANDOFF or PRD command tables and are post-v1. What was verified from Chrome documentation and what was not:

- **Native Messaging** (recommended): add a `sitewise native-host` subcommand over the same handlers as the stdio MCP server. No listening port. `allowed_origins` takes exact extension IDs. The extension needs the `nativeMessaging` permission. One host process lives as long as the connection; crawls must run detached or resume from the SQLite file. Messages from the host are capped at 1 MB, so results are paged. AppImage and .dmg need a `sitewise browser-bridge install` command to register the host manifest.
- **Loopback HTTP or WebSocket** (fallback): needs a bound 127.0.0.1 listener, Origin and Host checks, and a per-install token. Per Chrome's own posts, Local Network Access prompts began in version 142 and the permission split in 145 (not independently re-checked); whether extensions are exempt in late 2026 was not verified, so test before relying on it.
- **Custom URL scheme**: one-way, no results back; defer until the desktop app exists.
- **MCP over local HTTP**: adds network exposure and HANDOFF §11 is stdio-only; do not add it only for the extension.
- **Not in Pagewise**: it launches 2026-11-24 and adding a required permission to a shipped extension can disable it for existing users. Put the bridge in Sitewise for Chrome as an optional permission.
- **Minimal first slice** (after crawler Phase 3): `crawl_start`, `crawl_status`, `get_findings`, the manifest-install command, and one "Crawl this site locally" button.
- **Skipped for now**: session-cookie export for authenticated crawls (extra permission, credential risk, forms-based auth is out of v1).

## 5. Risks and open items

### Name

- **AWS noise.** A GitHub name search on 21 Nov 2026 showed 121 repositories with "sitewise" in the name, mostly AWS IoT SiteWise. It is a different market but will dominate a bare search. Mitigation: always use "Sitewise Crawler" and "Sitewise for Chrome", and a tagline such as "website audits for humans and AI agents".
- **Domains.** RDAP lookups on 21 Nov 2026 showed `sitewise.tools` and `sitewise.io` free and `sitewise.com` and `sitewise.dev` taken (availability can change; recheck before registering). Register soon.
- **Not checked:** trademark registers, the exact Chrome Web Store listing name, who holds the taken domains.
- **Module path.** `github.com/cnu/sitewise` (HANDOFF §4) puts the name in the import path and sits under a personal account, while HANDOFF §17 prefers keeping the name out of package paths where practical. A GitHub org named for the project would make a later rename easier; decide before Phase 0.
- **Fintech confusion** with Wise, noted in the Pagewise material: always write "Sitewise".

### Competition

A web search on 21 Nov 2026 found free open-source crawlers already close to the Crawler plan: Scrawly (local-first desktop SEO and generative-engine crawler with an MCP server), CrawlObserver (Go) and SiteOne Crawler (Rust). Compare their features with `docs/PRD.md` before committing months of build time. This search was not a full market review.

### Licence and storage

- Apache-2.0 lets anyone host the crawler. HANDOFF §3 chooses to protect the name by trademark. Revisit before outside contributors arrive if competing hosts become a worry.
- A multi-tenant cloud needs a storage layer with tenant isolation; the one-SQLite-file-per-crawl model is local. Not designed; out of v1.

### Disagreements between source files

- PAGEWISE_HANDOFF.md (Part 2) orders the suite Pagewise, Seowise, Sitewise; the Brain notes list Sitewise before Seowise. Both are superseded by this decision.
- PAGEWISE_HANDOFF.md says the Pagewise server is FastAPI and Postgres; the Brain note for Pagewise says Hono on Cloudflare Workers with D1. Not affected by this decision; one of them is stale.
- Seowise and Sitewise stubs in the Brain say "same licensing and theme as Pagewise". The free Apache-2.0 crawler does not fit that, which is why the three tiers are separated above.

## 6. Build order

1. Crawler Phases 0 to 4 (HANDOFF §13): engine, CLI, rendering, MCP, report.
2. Sitewise for Chrome: page tab first (no dependency on the crawler), then the Site tab and native-host bridge once crawler Phase 3 exists.
3. Sitewise Cloud: only after the extension or crawler shows real usage.

Pagewise launches first (public launch 2026-11-24, per the Brain note) and is the funnel into all of it.

## 7. Next decisions for the owner

- Register `sitewise.tools` (and optionally `.io`).
- Check the exact name in the Chrome Web Store and in trademark searches.
- Decide whether to keep the Seowise tool list as the Page tab, and the free versus Pro split.
- ~~Compare the Crawler PRD with Scrawly, CrawlObserver and SiteOne Crawler~~ Done 22 Nov 2026: see `docs/COMPETITORS.md`.
- ~~Update PAGEWISE_HANDOFF.md Part 2~~ Done 22 Nov 2026 (the copy in Downloads; the pagewise repo copy, if any, still needs the same edit).
