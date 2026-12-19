# The desktop app

The desktop app runs the same engine as the CLI and reads and writes the same crawl files and profiles. Everything stays on your computer.

## Start screen

Type a website and press **Start crawl** to crawl it with the active profile's settings, or **Configure** to open the New crawl screen first. Recent crawls are listed below; **Open crawl file** opens any `.peakfocal` file, including ones the CLI wrote. Double-clicking a crawl file in your file manager opens it too.

## New crawl

Every crawl setting is here: mode (spider, list, sitemap), scope, limits, include and exclude patterns, speed, robots.txt handling, user agent, rendering, what to store, the network policy, basic auth, a proxy and custom headers. Save the settings as a named profile and pick it later; profiles are shared with the CLI ([configuration](configuration.md)). Passwords, proxy credentials and secret-looking headers are held in memory for this session only and are never saved; a reopened crawl asks for them again (the key button in the top bar) before **Resume**.

New crawl files go to `~/Documents/PeakFocal` (or your home folder when there is no Documents folder).

## Workspace

While a crawl runs, the status bar shows its progress and the top bar has **Pause**, **Resume** and **Stop**. The rail on the far left holds the areas of the app (the Crawler, and a locked Pro item that opens a short page about the paid edition); next to it the second column lists the views of the crawl with their counts. Collapse (or Ctrl+B, Cmd+B on macOS) hides the column, and the page then shows where you are above its title. Pointing at or focusing the rail while the column is hidden shows the column over the page. Ctrl+Shift+B (Cmd+Shift+B) hides the rail too, and the tab on the left edge brings it back. In a window narrower than 1100 px the column is not kept open beside the page. The app remembers what you chose. The grid shows the selected view, holding only the rows on screen, so it stays fast on very large crawls (sorting, filtering and paging happen in the engine). Selecting a row opens the URL inspector.

The analysis screens:

| Screen | Shortcut | What it shows |
| --- | --- | --- |
| Overview | Ctrl+0 (Cmd+0 on macOS) | The first screen of a crawl. The score, the broken-URL and indexability figures, the issues to fix first, how the site is working (redirects, errors, non-indexable pages), AI readiness by category, pages by click depth and the crawl's own counts. Every figure opens the screen that lists it. Export HTML and Export Markdown in its header save the crawl report, whose first section holds the same figures; the buttons are off while the crawl runs. Copy AI prompt (also on the Report screen) copies a prompt to paste into Claude Code or ChatGPT together with the exported report: it names the issues the Overview lists first, says how the report is laid out and asks the assistant to find each cause in your project, make the smallest fix, check it and tell you what it could not verify. The prompt tells the assistant to treat the report's quoted site text as data, not instructions; read what the assistant proposes before you accept it. A crawl you open from disk or that has just finished opens here; a crawl that is still running opens on the URL list and switches to the Overview when it finishes, if you are still on that list |
| All URLs | Ctrl+1 (Cmd+1 on macOS) | Every URL with its status, indexability and fields |
| Issues | Ctrl+2 | Findings by severity with what was found, why it matters, how to fix and check it, the rule's documentation, examples and the URLs (export them as CSV) |
| Raw vs rendered | Ctrl+3 | For the selected URL: each field before and after JavaScript, both documents side by side as text, render timing, console errors, failed and blocked requests, the screenshot and the accessibility tree |
| Agent view | Ctrl+4 | For the selected URL: what an AI agent gets without JavaScript, token estimates, Markdown negotiation, usage-preference headers and the extracted Markdown |
| AI access audit | Ctrl+5 | Which AI user agents robots.txt allows by purpose, usage preferences, the llms.txt check and a draft llms.txt |
| Report | Ctrl+6 | A preview of the crawl report (the overview, then the AI Readiness score and audit), shown in a sandboxed frame; export Markdown and HTML |
| Site structure | Ctrl+7 | Internal URLs by folder and a depth histogram |
| Duplicates | Ctrl+8 | Groups of exact duplicate titles, descriptions, H1s and content, and of near-duplicate content |

Back: a view opened from inside another view (the Overview's figures and issues, a finding's example URL, a duplicate group, a folder in Site structure) shows a Back button at the left of its header, naming the view it returns to. Alt+Left does the same. Choosing a view from the second column starts afresh.

Other shortcuts: Ctrl+N new crawl, Ctrl+O open, Ctrl+E export, Ctrl+W close the crawl, Ctrl+, settings, Ctrl+Q quit. Help, Keyboard shortcuts lists them; Help, About shows the version and the licence.

Crawled content is always shown as text: the app never runs a crawled page's scripts or loads anything from the web into its own window.

## Settings and the update check

Settings has one switch: **Check for a newer version when the app starts**. It is on by default. A release build asks GitHub's releases API (`api.github.com`) once at start for the latest published release of the project's repository and, when a newer version exists, shows its number and release page as text; it downloads and installs nothing. GitHub sees your IP address and the app's version. Turn the switch off and the app contacts nothing. Builds that do not set a release address (for example a local build) never check, and the dialog says so. The CLI never checks for updates.

App settings (recent crawls, the active profile, the update switch) are in `<user config folder>/peakfocal/desktop.json`, for example `~/.config/peakfocal/desktop.json` on Linux.