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

## Phase 0: Foundation

- **Commit trailer.** Commits use the co-author line from the session's attribution instructions (Claude Opus 5.5). The two documentation commits made before Phase 0 carry a Claude Sonnet 5.5 line; they were left as they are (no history rewrite).
- **Fixture site location.** `internal/fixturesite` plus `cmd/fixture`, not a package under `testdata/`, because the go tool skips `testdata` in `./...` (ADR 0020). Fixture extras beyond section 14: an "on-page" case group, a generated `/gen/N` tree (default 200 pages, tunable) for throughput and kill-and-resume tests, a gzip sitemap, a malformed and a missing child sitemap, a Shift_JIS page, a trickled response and a hanging one.
- **Fixture determinism.** `/ratelimit/once` answers 429 to the first request per server instance, so two crawls of two fresh instances see the same thing. The 503 `Retry-After` uses a fixed date in the past.
- **robots.txt test data.** The fixture's AI user-agent groups and `Content-Signal` and `Content-Usage` lines are test inputs, including one deliberately invalid value (`ai-train=maybe`). They are not the verified AI user-agent list, which Phase 3 ships as a data file checked against vendor documentation. The `Content-Usage` syntax follows the IETF AI Preferences drafts as understood today and must be re-checked in Phase 3.
- **Mixed content** (handoff section 10, response and links) needs an HTTPS page; the fixture is HTTP only. A TLS host will be added when the mixed-content rule is built (Phase 2 or 4).
- **Library choices.** MCP: official `github.com/modelcontextprotocol/go-sdk` v1.8.0 (latest stable; v1.9.0-pre.1 skipped). HTML to Markdown: `github.com/JohannesKaufmann/html-to-markdown/v2` v2.5.2. Main content: `codeberg.org/readeck/go-readability/v2` v2.1.3, chosen over go-trafilatura (last tag October 2024, heavy WebAssembly dependency tree) and the untagged go-shiori original. ADRs 0016 to 0018. All transitive licences are MIT, BSD or Apache-2.0.
- **Version pins.** chromedp v0.24.0, modernc.org/sqlite v1.62.0, cobra v1.10.2, testify v1.12.1, go-toml v2.4.3, xxhash v2.3.0, x/net v0.63.0, x/text v0.44.0, x/sync v0.25.0, x/time v0.16.0, as in handoff section 6. Indirect versions pulled by these modules (for example x/sys v0.50.0, cdproto v0.160.1) are whatever they require; none is a downgrade of a pinned module. goquery, brotli, klauspost/compress, robotstxt and excelize are not imported yet, so `go mod tidy` keeps them out of `go.mod` until their phase.
- **Makefile over Taskfile**, golangci-lint v2 configuration and `brand` contents: ADR 0019.
- **Shared contracts.** Leaf `internal/query`; interfaces import only `service`, `brand`, `config` and `query` and get other types through aliases in `service`; store operations are package-private (ADR 0020). Schema, migrations and writer: ADR 0021.
- **Query API shape.** The task sketch `Query(ctx, View, Filter, Sort, fields, offset, limit)` is implemented as `store.Query(ctx, query.Request)`, where `Request` carries exactly those parameters plus `CountTotal`. A struct keeps the MCP and CLI JSON form identical to the Go form.
- **Store details filled in.** Extra tables beyond the architecture draft: `sitemaps` (sitemap files, parent index), `extractions` (Markdown method and version), `duplicate_groups` and `duplicate_members` (backing the duplicates view). Extra `urls` columns: `skip_reason`, `discovered_via`, `discovered_from`, `attempts`, `not_before` (back-off), `transfer_size`, `redirect_target_id`, `robots_line`, `render_state`. The `ne` operator keeps NULL rows (`IS NOT`), and `not_contains` keeps NULL values, which matches what a user filtering a grid expects.
- **Writer failure policy.** Any failed write operation stops the writer (store failures are fatal, handoff section 5); Phase 1's operations must therefore validate their input before submitting.
- **Config gaps filled.** `max_redirects` is capped at 10 (the handoff maximum). Retries after 429 and 503 default to 3 with a 60 s back-off cap. Only the crawler's own user agent ships as a preset; presets that imitate browsers or search-engine crawlers are deferred to Phase 1 with their documented strings. Sensitive headers dropped on persistence: Authorization, Proxy-Authorization, Cookie, X-Api-Key, X-Auth-Token. MCP defaults: 500 URLs, depth 10, strict policy.
- **Lifecycle transitions.** `idle` covers a crawl file that is open but not crawling (new or interrupted). A complete crawl may move back to running so a resume with raised limits works.
- **Sample rule.** `TITLE_MISSING` (rationale: Google Search Central, "Influencing title links in Google Search", URL fetched and returned 200 on 22 Nov 2026) is the only rule; it proves the catalogue, finding validation and `docs/RULES.md` generation end to end.
- **Chrome sandbox in CI.** No `--no-sandbox` locally. The CI Linux job lifts Ubuntu's AppArmor restriction on unprivileged user namespaces instead; `SITEWISE_CHROME_NO_SANDBOX=1` exists only as an escape hatch for runners that cannot.
- **Spike leak check.** Each spike run uses its own throwaway profile directory and checks that no process whose command line contains it survives (`/proc` on Linux, `ps` on macOS, CIM on Windows), and that the root process has exited. It does not check "no Chromium on the machine", since the owner's own browser may be running.
- **Not verifiable here.** CI on GitHub (macOS, Windows, Linux), the spike on macOS and Windows, and the workflow syntax beyond a YAML parse (actionlint could not be run).

