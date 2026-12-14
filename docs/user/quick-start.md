# Quick start: the command-line tool

Every command takes `--json` for machine-readable output on stdout; progress goes to stderr. `peakfocal <command> --help` lists every flag.

## Crawl a site

```sh
peakfocal crawl https://example.com -o example.peakfocal
```

This follows links breadth-first on the start host, 5 requests at a time, respecting robots.txt, and writes everything to `example.peakfocal` (one SQLite file). Ctrl-C stops the crawl resumably; `peakfocal resume example.peakfocal` continues it, also after a crash or a kill.

Useful flags:

| Flag | Effect |
| --- | --- |
| `--max-urls 500`, `--max-depth 5` | Bound the crawl |
| `--scope subdomains` or `folder` | Widen or narrow what counts as internal |
| `--list urls.txt`, `--sitemap URL` | Crawl a list of URLs or a sitemap instead of following links |
| `--include REGEX`, `--exclude REGEX` | Filter internal URLs |
| `--rate 2` | At most 2 URLs per second |
| `--render all` or `auto` | Render pages with a browser (see [install](install.md)) |
| `--network-policy strict` | Refuse private, loopback and cloud metadata addresses |
| `--profile NAME`, `--config FILE.toml` | Load saved settings ([configuration](configuration.md)); flags override them |
| `--fail-on error` | Exit with code 3 if findings at or above that severity exist (for CI; **Proposed**) |

Secrets are never written to the crawl file: a basic-auth password comes from `PEAKFOCAL_BASIC_AUTH_PASSWORD`, proxy credentials from `PEAKFOCAL_PROXY_USER` and `PEAKFOCAL_PROXY_PASSWORD`, and secret-looking headers given with `--header` are kept in memory only. Give them again when you resume.

## Read the results

```sh
peakfocal findings example.peakfocal                       # findings, most severe first
peakfocal findings example.peakfocal --severity warning --format md
peakfocal findings example.peakfocal --urls <finding id>   # a finding's URLs with evidence
peakfocal query example.peakfocal --view urls --filter 'status_code>=400' --sort -status_code
peakfocal ai-access example.peakfocal                      # AI bot access matrix, usage preferences, llms.txt
```

`query` and `export` work on views: `urls`, `links`, `images`, `redirects`, `headings`, `hreflang`, `structured_data`, `sitemap`, `duplicates`, `duplicate_groups`, `findings`, `finding_urls`, `render`, `render_diff`, `chains`, `agent` and `llms_links`.

## The AI Readiness Audit

```sh
peakfocal report example.peakfocal       # example-report.md and a self-contained example-report.html
```

The report opens with a crawl overview (what was crawled, how the site is working, the issues to fix first), then the AI Readiness Audit. The audit has a 0 to 100 score in four categories (AI crawler access, content extractability, structured data, internal discoverability) computed from deterministic findings only; checks that could not run are listed as not assessed. The score is this tool's own diagnostic framework and predicts neither rankings nor AI citations. Its weights are proposed and await the owner's approval ([rubric](../RUBRIC.md)).

## Export

```sh
peakfocal export example.peakfocal --view urls -o urls.xlsx          # CSV, NDJSON or XLSX by extension
peakfocal export example.peakfocal --format markdown -o corpus/      # Markdown corpus, one file per page
peakfocal export example.peakfocal --format pages-ndjson -o pages.ndjson
peakfocal llms-txt example.peakfocal                                  # a draft llms.txt
```

## Optional inferred assessments

`peakfocal assess example.peakfocal --dry-run` prints exactly what would be sent to a language model and sends nothing. `--llm` sends the main-content Markdown of up to 10 pages to the Anthropic API with your own key (`ANTHROPIC_API_KEY` or the OS keychain). The results are stored apart from findings, never change the score and appear only in `peakfocal report --include-assessments`. Options: `--max-pages`, `--max-chars`, `--token-budget` and `--model` (default `claude-sonnet-5-5`).

To keep the key in the OS keychain instead of the environment:

```sh
secret-tool store --label=peakfocal service peakfocal account anthropic   # Linux (libsecret)
security add-generic-password -s peakfocal -a anthropic -w               # macOS
```

Windows reads `ANTHROPIC_API_KEY` only. The key is never stored by PeakFocal.

## Compare two crawls (**Proposed**)

```sh
peakfocal diff before.peakfocal after.peakfocal --fail-on-new error
```

lists findings that are new, resolved, unchanged or not rechecked.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Runtime error |
| 2 | Usage error (a bad flag or argument) |
| 3 | Findings at or above `--fail-on` (or `--fail-on-new` for `diff`) exist |