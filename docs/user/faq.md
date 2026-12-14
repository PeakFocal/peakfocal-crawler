# FAQ, limits, safety and privacy

## Does PeakFocal send anything about me anywhere?

No telemetry, no analytics, no crash reports and no calls home. These are every outbound connection the code makes, and when:

| Connection | When | Who it reaches |
| --- | --- | --- |
| Crawl requests: pages, robots.txt, sitemaps, redirects, external links (status only), image checks if turned on, the Markdown probe and `/llms.txt` | Only during a crawl you start | The sites you crawl, through your proxy if you set one, within the network policy |
| The rendering browser's requests | Only with rendering on | The crawled sites, filtered by robots.txt and the network policy; images, fonts and media blocked by default. The browser's own background connections (Chrome's update, sign-in and other Google services) go through a local filter in PeakFocal that admits only connections the page itself made, so they are refused; a background connection to a host the page already used could still pass. A proxy you configure is not used by the browser |
| Browser download | Only `peakfocal browser install --yes` | Google's Chrome for Testing: the version list at `googlechromelabs.github.io` and the HTTPS download address it names |
| Inferred assessments | Only `peakfocal assess --llm` with your API key | The Anthropic API (`api.anthropic.com`): the main-content Markdown of the sampled pages; `--dry-run` shows exactly what would be sent. Every page sent is recorded in the crawl file |
| Update check | Desktop app only, once at start, when the setting is on and the build has a release address | GitHub's API (`api.github.com`): one request for the latest release; GitHub sees your IP address and the app's version |
| WebView2 bootstrapper | Windows installer only, when the WebView2 runtime is missing | Microsoft, to download the runtime |

The CLI and the MCP server never check for updates. API keys come from the environment or the OS keychain and are never written to a crawl file, a profile or a log; passwords and secret headers stay in memory.

## Is it polite to the sites it crawls?

By default it respects robots.txt, makes at most 5 requests at a time (5 per host), backs off on 429 and 503 and honours `Retry-After`, gives up a request after 30 seconds and reads at most 20 MB of one response. You can add a rate cap (`--rate`). Ignoring robots.txt is an explicit setting, and the crawl file and the report record that it was used. The default user agent names the product and version, `Mozilla/5.0 (compatible; PeakFocal/<version>; +https://peakfocal.com/bot)`, and robots.txt groups for `PeakFocal` apply to it.

Only crawl sites you are allowed to crawl.

## What is the network policy?

`local` (the CLI and desktop default) lets you crawl localhost, staging and private hosts. `strict` refuses loopback, private, link-local, carrier-grade NAT and cloud metadata addresses for every request, redirect and renderer subrequest, and checks the address it actually connects to. The MCP server uses `strict` by default, because an agent may take a crawl target from untrusted content.

## What does it not do?

Version 0.1.0 does not do custom extraction, structured-data validation against schema.org or search engine requirements, log file analysis, Search Console or analytics integrations, scheduled crawls, full crawl-to-crawl comparison (only the proposed findings diff), general accessibility, security-header or performance audits, forms-based logins, or anything that writes to a website. It does not measure AI search visibility or citations. The full list of non-goals is in the PRD (`docs/PRD.md`, section 10), and the [feature matrix](../FEATURE_MATRIX.md) lists what is built and tested.

## Limits worth knowing

- Rendering needs Chrome, Chromium or Edge, or the downloaded `chrome-headless-shell`; Linux on arm64 has no published `chrome-headless-shell`, so install Chromium there.
- Token counts are estimates, labelled as such.
- The AI Readiness rubric's weights were approved by the owner on 22 Nov 2026 (rubric version 1).
- The desktop builds for macOS and Windows are unsigned until certificates exist (see [install](install.md)).
- The Linux AppImage is about 113 MB because it carries GTK and WebKitGTK; the `.deb` and `.rpm` are about 11 MB.

## Where are my files?

| What | Where |
| --- | --- |
| Crawl files | Where you save them (CLI: `-o`, default `<host>-<timestamp>.peakfocal` in the current folder; desktop: `~/Documents/PeakFocal`) |
| Profiles | `<user config folder>/peakfocal/profiles/` |
| MCP crawl files | `<user config folder>/peakfocal/crawls` unless `--data-dir` |
| Desktop app settings | `<user config folder>/peakfocal/desktop.json` |
| Managed browser | `<user cache folder>/peakfocal/browser` |

The user config folder is `~/.config` on Linux, `~/Library/Application Support` on macOS and `%AppData%` on Windows; the cache folder is `~/.cache`, `~/Library/Caches` and `%LocalAppData%`.

## How do I report a security problem?

See [SECURITY.md](../../SECURITY.md).
