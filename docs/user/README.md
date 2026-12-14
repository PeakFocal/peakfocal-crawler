# PeakFocal Crawler user guide

PeakFocal Crawler is an open-source SEO and AI-readiness crawler. It crawls a website, stores everything in one crawl file on your computer, reports findings with evidence and links to the documentation behind each rule, and scores how ready the site is for AI agents and AI search. It runs as a command-line tool (`peakfocal`), as an MCP server for AI agents (`peakfocal mcp`) and as a desktop app.

| Page | What it covers |
| --- | --- |
| [Install](install.md) | Downloads for macOS, Windows and Linux, checksums, unsigned builds, the Linux WebKitGTK dependency, building from source |
| [Quick start (CLI)](quick-start.md) | A first crawl, findings, the report, exports, profiles and exit codes |
| [Desktop app](desktop.md) | A walkthrough of the screens, shortcuts, settings and where files go |
| [MCP setup](mcp.md) | Using PeakFocal from Claude Code, Claude Desktop or another MCP client |
| [Configuration and profiles](configuration.md) | Every crawl setting, its default and its TOML key (generated from the code) |
| [Rules and the score](rules-and-score.md) | How findings work, the rules reference and the AI Readiness rubric |
| [FAQ, limits, safety and privacy](faq.md) | Politeness defaults, what it does not do, and every network connection it makes |

Reference documents elsewhere in the repository: [rules](../RULES.md), [AI Readiness rubric](../RUBRIC.md), [MCP server](../MCP.md), [feature matrix](../FEATURE_MATRIX.md), [changelog](../../CHANGELOG.md).
