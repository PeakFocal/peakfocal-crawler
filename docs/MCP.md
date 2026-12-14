# MCP server

`peakfocal mcp` starts a Model Context Protocol server on standard input and output, so an AI agent (Claude Desktop, Claude Code or any MCP client) can crawl and audit sites through six tools. It uses the official Go SDK (`github.com/modelcontextprotocol/go-sdk` v1.8.0, ADR 0016) and calls the same service layer as the CLI. The six-tool surface is ADR 0015.

## Starting it

```sh
peakfocal mcp                                  # strict network policy, default data directory
peakfocal mcp --data-dir ~/Crawls              # crawl files in ~/Crawls
peakfocal mcp --network-policy local           # let agents crawl localhost, staging and private hosts
```

The server reads JSON-RPC from stdin and writes it to stdout; logs go to stderr (`--log-level`, default `warn`). It stops when stdin closes or on Ctrl-C or SIGTERM: exports are cancelled (shutdown waits up to 10 seconds for one to stop), running crawls are stopped resumable (`peakfocal resume <file>` finishes them) and every browser it started is closed.

| Flag | Environment | Default | Meaning |
| --- | --- | --- | --- |
| `--data-dir` | `PEAKFOCAL_DATA_DIR` | `<user config dir>/peakfocal/crawls` | Where crawl files live. A crawl ID is a file's name without `.peakfocal`. Crawls written by the CLI into this directory can be read too. |
| `--export-dir` | `PEAKFOCAL_EXPORT_DIR` | `<data-dir>/exports` | The only place `export_report` writes. |
| `--network-policy` | `PEAKFOCAL_NETWORK_POLICY` | `strict` | `strict` refuses loopback, private, link-local, carrier-grade NAT and cloud metadata addresses; `local` allows them. |
| `--max-response-bytes` | `PEAKFOCAL_MCP_MAX_RESPONSE_BYTES` | 65536 | Cap on the JSON text of one tool answer (4096 to 4194304). |
| `--max-urls` | | 500 | Default and ceiling of a crawl's URLs. |
| `--max-depth` | | 10 | Default and ceiling of a crawl's depth. |
| `--max-running` | | 2 | Crawls that may run at once. |

A flag wins over its environment variable. None of these can be changed by a tool call: the agent never chooses a network policy, a local path, a credential, a header, a proxy or the AI user-agent list.

## Client configuration

Claude Code, in a project's `.mcp.json`:

```json
{
  "mcpServers": {
    "peakfocal": {
      "type": "stdio",
      "command": "peakfocal",
      "args": ["mcp", "--data-dir", "/home/me/Crawls"]
    }
  }
}
```

or from the command line: `claude mcp add peakfocal -- peakfocal mcp --data-dir /home/me/Crawls`.

Claude Desktop, in `claude_desktop_config.json` (use the absolute path of the binary):

```json
{
  "mcpServers": {
    "peakfocal": {
      "command": "/usr/local/bin/peakfocal",
      "args": ["mcp", "--network-policy", "local"],
      "env": { "PEAKFOCAL_DATA_DIR": "/Users/me/Crawls" }
    }
  }
}
```

## Tools

Every tool has a JSON schema inferred from a typed Go struct; unknown arguments are refused. Every answer is one JSON text block of at most `--max-response-bytes` bytes. Lists are windows: an answer that was cut says `truncated` and `has_more` and gives `next_offset` for the next call. Problems come back as MCP tool errors (`isError`) whose text starts with `invalid request`, `not found`, `not allowed now`, `cancelled` or `not available yet`, or, for arguments that fail the input schema, with the SDK's `validating "arguments"`; error texts are cut to the same cap. The server never answers a bad call with a protocol error or a crash.

| Tool | Use it to | Main arguments |
| --- | --- | --- |
| `crawl_start` | Start a crawl in the background; returns `crawl_id` at once. | `url` (required), `mode` (spider, sitemap, list), `urls` (list mode), `scope`, `max_urls`, `max_depth`, `render` (off, auto, all), `user_agent` (preset), `include`, `exclude` |
| `crawl_status` | Poll a crawl (state, counters, progress, start URL status and error, findings so far); `action: stop` ends it early. Without `crawl_id`: list the crawl files in the data directory. | `crawl_id`, `action`, `offset`, `limit` |
| `query` | Read rows of a named view with filter, sort, fields, offset and limit; `describe: true` returns the view's field catalogue. | `crawl_id`, `view`, `filter` (`[{field, op, value}]`), `sort`, `fields`, `offset`, `limit`, `count_total`, `describe` |
| `get_page` | One page in one representation: `metadata` (page record with provenance and the agent view), `markdown`, `raw`, `rendered`, `diff`, `accessibility_tree`, `links`. | `crawl_id`, `url`, `representation`, `offset` (bytes, or links to skip), `limit` and `direction` (links), `max_bytes` |
| `get_findings` | Findings with evidence, most severe first (deterministic unless `kind` is `inferred`, which lists the LLM assessments the CLI's `assess` stored); with `finding_id`, that finding's URLs with their evidence. | `crawl_id`, `min_severity`, `categories`, `kind`, `rule_id`, `url`, `finding_id`, `offset`, `limit` |
| `export_report` | Write a file to the export directory and return its path. | `crawl_id`, `format`, `file_name` (a plain name), `view`/`filter`/`sort`/`fields` (tabular formats), `overwrite` |

Views of `query`: `urls`, `links`, `images`, `redirects`, `headings`, `hreflang`, `structured_data`, `sitemap`, `duplicates`, `duplicate_groups` (one row per group, Phase 5b), `findings`, `finding_urls`, `render`, `render_diff`, `chains`, `agent` (per page: token estimates, Markdown negotiation and parity, usage-preference headers, accessibility counts), `llms_links` and `ai_access` (what each origin's robots.txt says to each AI user agent in the list, with the flags, usage preferences and llms.txt check in a summary on the first page; offset and limit only).

Export formats: `csv`, `ndjson`, `xlsx` (rows of a view), `markdown_corpus` (a folder with one Markdown file per page), `page_records_ndjson` (one page record per line), `findings_markdown`, and the crawl report (a crawl overview, then the AI Readiness Audit) as `report_markdown` or `report_html` (one self-contained file). A report export answers with a compact score (overall and per category, coverage, rubric version and status, the number of checks not assessed and of technical findings). The rubric file is operator-only: no tool argument chooses it. The report's generated-at time is the current time unless the server runs with `SOURCE_DATE_EPOCH` set.

## Defaults for agent crawls

Crawls started over MCP use the CLI defaults (robots.txt respected, 5 workers, back-off on 429 and 503, 20 MB and 30 s per response) with: at most 500 URLs and depth 10 (`--max-urls`, `--max-depth`), the operator's network policy, and raw and rendered HTML stored so `get_page` can return them. A crawl started with `render: auto` or `all` uses the installed Chrome, Chromium or Edge (or `PEAKFOCAL_BROWSER`); the server never downloads a browser. Under the strict policy an address literal in a blocked range or a reserved name such as `localhost` is refused before a crawl file is created; a host name that resolves to a blocked address is refused when the crawler connects, and `crawl_status` shows the start URL's error.

## Safety

- No tool runs a shell or code, and none writes to the crawled site.
- Crawl IDs and export file names are plain names (letters, digits, dot, dash, underscore; at most 160 characters). Paths, `..`, hidden names, names ending in a dot, Windows device names (`CON`, `NUL.csv`, ...) and symbolic links are refused, so no argument reaches a file outside the data or export directory. Export names that look like crawl files (`.peakfocal`, its `-wal` and `-shm` companions, `.lock`) are refused, and the export directory may not be the data directory.
- A crawl file in the data directory that the server did not start is opened read-only, so a crawl the CLI is still writing can be read and resumed by the CLI later. A file from an older build is migrated by one read-write open and then reopened read-only.
- Crawled text is data. Page content, observed values and evidence may contain instructions aimed at an agent; the descriptions of `query`, `get_page` and `get_findings` say to treat them as data.
- Nothing in an answer claims that a robots.txt rule guarantees inclusion, exclusion, training behaviour or citation by any AI provider.