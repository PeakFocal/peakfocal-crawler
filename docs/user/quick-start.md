# Quick start: the command-line tool

Every command takes `--json` for machine-readable output on stdout; progress goes to stderr. `sitewise <command> --help` lists every flag.

## Crawl a site

```sh
sitewise crawl https://example.com -o example.sitewise
```

This follows links breadth-first on the start host, 5 requests at a time, respecting robots.txt, and writes everything to `example.sitewise` (one SQLite file). Ctrl-C stops the crawl resumably; `sitewise resume example.sitewise` continues it, also after a crash or a kill.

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

Secrets are never written to the crawl file: a basic-auth password comes from `SITEWISE_BASIC_AUTH_PASSWORD`, proxy credentials from `SITEWISE_PROXY_USER` and `SITEWISE_PROXY_PASSWORD`, and secret-looking headers given with `--header` are kept in memory only. Give them again when you resume.

## Read the results

```sh
sitewise findings example.sitewise                       # findings, most severe first
sitewise findings example.sitewise --severity warning --format md
sitewise findings example.sitewise --urls <finding id>   # a finding's URLs with evidence
sitewise query example.sitewise --view urls --filter 'status_code>=400' --sort -status_code
sitewise ai-access example.sitewise                      # AI bot access matrix, usage preferences, llms.txt
```

`query` and `export` work on views: `urls`, `links`, `images`, `redirects`, `headings`, `hreflang`, `structured_data`, `sitemap`, `duplicates`, `duplicate_groups`, `findings`, `finding_urls`, `render`, `render_diff`, `chains`, `agent` and `llms_links`.

## The AI Readiness Audit

```sh
sitewise report example.sitewise       # example-report.md and a self-contained example-report.html
```

The report opens with a crawl overview (what was crawled, how the site is working, the issues to fix first), then the AI Readiness Audit. The audit has a 0 to 100 score in four categories (AI crawler access, content extractability, structured data, internal discoverability) computed from deterministic findings only; checks that could not run are listed as not assessed. The score is this tool's own diagnostic framework and predicts neither rankings nor AI citations. Its weights are proposed and await the owner's approval ([rubric](../RUBRIC.md)).

## Export

```sh
sitewise export example.sitewise --view urls -o urls.xlsx          # CSV, NDJSON or XLSX by extension
sitewise export example.sitewise --format markdown -o corpus/      # Markdown corpus, one file per page
sitewise export example.sitewise --format pages-ndjson -o pages.ndjson
sitewise llms-txt example.sitewise                                  # a draft llms.txt
```

## Optional inferred assessments

`sitewise assess example.sitewise --dry-run` prints exactly what would be sent to a language model and sends nothing. `--llm` sends the main-content Markdown of up to 10 pages to the Anthropic API with your own key (`ANTHROPIC_API_KEY` or the OS keychain). The results are stored apart from findings, never change the score and appear only in `sitewise report --include-assessments`. Options: `--max-pages`, `--max-chars`, `--token-budget` and `--model` (default `claude-sonnet-5-5`).

To keep the key in the OS keychain instead of the environment:

```sh
secret-tool store --label=sitewise service sitewise account anthropic   # Linux (libsecret)
security add-generic-password -s sitewise -a anthropic -w               # macOS
```

Windows reads `ANTHROPIC_API_KEY` only. The key is never stored by Sitewise.

## Compare two crawls (**Proposed**)

```sh
sitewise diff before.sitewise after.sitewise --fail-on-new error
```

lists findings that are new, resolved, unchanged or not rechecked.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Runtime error |
| 2 | Usage error (a bad flag or argument) |
| 3 | Findings at or above `--fail-on` (or `--fail-on-new` for `diff`) exist |