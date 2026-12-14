# Mockups

Five static dark-theme mockups of the desktop app (Phase 5), exported 20 Nov 2026 from the design canvas linked in `docs/HANDOFF.md` section 11.

**Naming warning.** The mockups use an earlier placeholder product name, "Silanthi", with the file extension `.silanthi`. The product is **PeakFocal Crawler**; use `PeakFocal` in the UI and `.peakfocal` as the crawl-file extension. The name stays in one constants file. The sample site `fernhollow.example` and its URLs are fake data.

**Design rules** (handoff section 11): dark theme by default; Inter for UI, Space Grotesk for headings, JetBrains Mono for URLs and code, all bundled locally; one lime accent on dark slate. The layout is original: do not copy the layout, icons or wording of any commercial crawler. The webview loads only bundled assets, and crawled HTML is shown as escaped text.

| File | Screen | What it shows |
| --- | --- | --- |
| `01-start-screen.png` | Start | Product header, URL field, Start crawl and Configure buttons, a line stating the active profile (5 parallel requests, robots.txt respected, JavaScript rendering off), recent crawls with file name, host, URL count and date, an Open crawl file button, and a footer (version, Apache-2.0, "Everything stays on this computer") |
| `02-new-crawl-settings.png` | New crawl | Start URL, source (crawl from URL), profile; scope (whole site, this host only, this folder only), maximum URLs and depth, exclude patterns; parallel requests, URLs-per-second cap, user agent; rendering mode (Off, JavaScript, Automatic), browser tabs, wait after load, viewport, skip images and media, store raw and rendered HTML, screenshots; robots handling (respect, or ignore but report), follow nofollow, read sitemaps from robots.txt, crawl canonical targets; Save as profile, Cancel, Start crawl |
| `03-crawl-in-progress.png` | Workspace, crawling | Top bar with start URL, Pause, Stop, progress and Export; left navigation (crawl data views with counts, analysis: Issues, Site structure, Duplicates); virtualised grid with type filters, URL filter and Columns; right URL inspector with tabs (Details, Inlinks, Outlinks, Headers, Source), issues on this URL and a search snippet preview; status bar with workers, URLs per second, rendering tabs, queue, elapsed time and memory |
| `04-issues.png` | Issues | Issue types with severity, URL count and share; severity filter chips; right panel with what was found, why it matters, how to fix, and example URLs with raw versus rendered values; View URLs and Export CSV |
| `05-raw-and-rendered-comparison.png` | Raw versus rendered | Per-field table (title, canonical, meta description, H1, internal links, word count) with a flag per row; side-by-side raw HTML and rendered DOM with changed lines marked; screenshot placeholder, render timing, console errors, and a Changes only / Full source toggle with Save both |

**Not mocked yet.** Agent view, AI access audit, report preview, Site structure and Duplicates screens appear in the handoff's screen list or the navigation but have no mockup. In Phase 5, build them in the same visual language and show them for review before finishing the phase. The five mockups above are the design reference, not a pixel spec: take the real tokens from them (colours, spacing, type) and record them in the front end's theme file.
