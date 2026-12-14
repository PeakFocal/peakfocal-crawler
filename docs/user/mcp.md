# Using PeakFocal from an AI agent (MCP)

`peakfocal mcp` is a Model Context Protocol server on standard input and output. An agent can start a bounded crawl, follow its progress, query views, read a page in seven representations, list findings and export the report, through six tools: `crawl_start`, `crawl_status`, `query`, `get_page`, `get_findings` and `export_report`.

Add it to Claude Code:

```sh
claude mcp add peakfocal -- peakfocal mcp --data-dir ~/Crawls
```

For Claude Desktop and other clients, the flags (data directory, export directory, response size, limits) and the safety rules, see [docs/MCP.md](../MCP.md).

Things to know:

- The network policy is `strict` by default: agents cannot crawl localhost, private networks or cloud metadata addresses. Pass `--network-policy local` when you want an agent to crawl a local or staging site. No tool argument can change it.
- Agent-started crawls are bounded (500 URLs and depth 10 unless you lower or raise the ceilings with `--max-urls` and `--max-depth`) and keep raw and rendered HTML so `get_page` can return them ([MCP defaults](configuration.md#mcp-defaults)).
- There is no tool that runs a shell, executes code or changes the audited site. `export_report` writes only into the export directory.
- Crawl files the CLI writes into the data directory are readable by the agent too.
