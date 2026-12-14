# Benchmarks

Measurements of the performance bars in handoff section 14 and PRD section 9, taken for Phase 5b (22 Nov 2026). Each section says how to run the measurement again; numbers change with the machine, the page cache and what else runs.

## Machine

- AMD Ryzen AI 9 HX 370 (12 cores, 24 threads), 46 GB RAM of which about 4 to 5 GB were free during the runs (a desktop session with a browser, an editor and other work open), zram swap.
- NVMe SSD, btrfs on dm-crypt; crawl files on the disk (`/tmp` is tmpfs and was not used for them).
- Linux 7.2.15 (Omarchy), Hyprland 0.56.2 on Wayland, two 1920x1080 monitors at 60 Hz.
- Go 1.27.3, modernc.org/sqlite v1.62.0, Chromium 155.0.8059.84, WebKitGTK 4.1 2.54.1 (the desktop build uses the GTK 3 stack), Node 26.12.0.
- Every run below was made with nothing else heavy running from this work (no build, test or crawl beside it). The page cache was warm unless a line says otherwise: a first query after the file was evicted can be ten to a hundred times slower (one cold run of `TestScale` gave 1.7 s for a filtered sort that takes 88 ms warm).

## Windowed queries at 1,000,000 rows

Bar: under 300 ms for a sort or filter on an indexed column at 1,000,000 rows; under 1 second from opening a file to first results.

The file is the Phase 1 generator's: 1,000,000 URL rows and 2,000,000 links, 1.2 GB (`PEAKFOCAL_SCALE=1000000 PEAKFOCAL_SCALE_DIR=<disk dir> PEAKFOCAL_SCALE_KEEP=1 go test -run 'TestScale$' -v ./internal/store`; generation 3 min 35 s, analysis stage 14 s). Every generated URL is internal HTML, so the sections that keep internal HTML pages keep every row: the worst case for a filter that is not selective.

`store.TestScale` (store queries, warm): open to first results 9 ms; sort by url, title, word count or response time 0.6 to 0.9 ms; filters on status 404, indexable false and a URL prefix 0.4 to 1.6 ms; a status filter sorted by URL 88 ms (it includes counting the view once for the plan); a window at offset 500,000 by URL 31 ms; a scan for text in titles (no index) 139 ms.

`desktop.TestGridScale` times the windows the desktop grid asks for, through the real service and `DataAPI` (`PEAKFOCAL_SCALE_FILE=<file> go test -run TestGridScale -v ./internal/desktop`). Each case ran five times; median and slowest:

| Grid request (100 rows) | Before 5b (median) | After 5b (median / max) |
| --- | --- | --- |
| Open the file read-write to the first window with its count | 699 ms | 594 ms |
| All URLs: first window | 0.2 ms | 0.2 / 0.3 ms |
| All URLs: window in the middle / at the end | 24 / 65 ms | 23 / 24 ms |
| Internal HTML (two conditions, every row matches): middle / end | 85 / 167 ms | 62 / 63 ms |
| Sort by URL, title, response time, inlinks: middle | 14 to 18 ms | 14 to 18 ms |
| Sort by title descending / word count: end | 34 / 28 ms | 33 / 27 ms |
| Internal HTML sorted by title: first window | not measured | 0.5 ms |
| Internal HTML sorted by title: jump to the middle | 4,158 ms | 674 ms |
| Page titles sorted by title length: jump to the middle | 1,214 ms | 550 ms |
| Client errors (20,000 rows) sorted by URL: first / offset 10,000 | 22 / 38 ms | 5 / 40 ms |
| Not indexable (50,000) sorted by URL: middle | 100 ms | 109 ms |
| Depth 3 (83,000) sorted by URL: offset 40,000 | 151 ms | 172 ms |
| URL contains text (no index, scans) | 145 ms | 138 ms |
| Count of internal HTML | 211 ms | 211 ms |
| Navigation counts, every section | 2,790 ms | 639 ms |
| Scrolling on after a jump (the next 10 blocks, median): all URLs | 30 ms | 0.2 ms |
| Scrolling on after a jump: internal HTML sorted by title | not measured | 42 ms |

What changed (`internal/store/plan.go`, `query.go`):

- **Seek from remembered rows.** `Query` remembers the sort keys of the first and last rows of the windows it returns and reads the next window of the same query from the nearest one with a NULL-aware seek condition, instead of stepping over every row before an offset. Anchors are dropped when the file changes (this store's commits, or the size and time of the file and its write-ahead log). A window past the middle of a result whose size is known exactly is read from the end.
- **Walk or sort.** A filtered window sorted by another indexed field either uses the filter's index and sorts every match, or walks the sort key's index and tests the filter on each row. SQLite picks the first even for a filter that keeps every row (with or without `ANALYZE`, which was tried and did not change the plan), which is what made a sorted section take 1.2 to 4 seconds. `chooseWalk` estimates both from the number of matches and the rows to skip.
- **Counts in one pass.** `CountMany` (service `Counts`) counts the sections of one view in one scan, and counts of links leave out the join to the source page.

Against the bar: every sort on an indexed column and every filter on an indexed column is under 300 ms at any position, and so is every first window of a filter combined with a sort. One case is over: jumping to the middle of a list that keeps almost every row (all internal HTML pages) while sorted by a different column takes 0.55 to 0.7 s, because each row walked has to be read to test the filter; scrolling on from there takes 27 to 42 ms a block. Opening the 1.2 GB file to the first window with its count takes 0.6 s (bar 1 s).

Site structure (not a grid window): the root level and the start origin's first level each group every internal URL and took about 2.2 s on this file (the same SQL run in the C SQLite shell, slightly cold cache); the app shows "Loading…" meanwhile.

## Grid scrolling (frame rate)

Bar: 60 frames per second on a 1,000,000-row crawl file.

The desktop app's webview (WebKitGTK) cannot be driven or timed from outside on this Wayland session, so the grid was measured in headless Chromium as a proxy: `frontend/bench` mounts the app's `GridPane` and grid store (the same code) in a 1440x900 page against a fake back end that answers windows of a 1,000,000-row result after a set delay; the chrome-tagged `desktop.TestGridFrameRate` loads it and drives the scroll area from `requestAnimationFrame` (`pnpm bench:build` in `frontend`, then `PEAKFOCAL_GRIDBENCH_DIR=frontend/bench-dist PEAKFOCAL_BROWSER=/usr/bin/chromium go test -tags chrome -run TestGridFrameRate -v ./internal/desktop`). The delays stand for the Go window times above: 1 ms (a fast window), 30 ms (a deep window of a large section) and 120 ms (slower than any measured block except the cross-column jump).

Results after the change that renders body rows as memoised components (frames per second; p95 and p99 frame time; frames over 20 ms; share of frames with placeholder rows on screen):

| Back end | Idle | Scroll 20 rows a frame (1,200 rows/s) | Scroll 100 rows a frame (6,000 rows/s) | Jump to a random place every 400 ms |
| --- | --- | --- | --- | --- |
| 1 ms | 60.0 | 60.0 fps; 16.8 / 16.8 ms; 0 of 361 over 20 ms; 20% | 55.5 fps; 33.3 / 33.4 ms; 25 of 334; 100% | 60.0 fps; rows filled 33 ms after each jump |
| 30 ms | 60.0 | 55.3 fps; 33.3 / 50 ms; 23 of 333; 45% | 42.1 fps; 50 / 83 ms; 73 of 253; 100% | 60.0 fps; filled after 50 ms (67 ms at worst) |
| 120 ms | 60.0 | 59.5 fps; 16.8 / 16.8 ms; 3 of 358; 99% | 34.7 fps; 67 / 83 ms; 85 of 209; 100% | 60.0 fps; filled after 150 ms |

Before the change, the first column was 57.2 fps (p99 50 ms, 10 frames over 20 ms) for 20 rows a frame at 1 ms. Reading the table: ordinary fast scrolling holds 60 fps when windows come back fast and dips to about 55 fps when each window takes 30 ms; jumps never drop frames and fill in two to nine frames; a fling of 6,000 rows a second, faster than the rows can be read, drops to 35 to 55 fps while it shows placeholder rows. At 120 ms the 20-rows case stays at 60 fps only because almost every visible row is a placeholder (cheap to draw).

Not measured: frame rate in WebKitGTK (the real Linux webview), WebView2 (Windows) or WKWebView (macOS), and on a 60 Hz display under the desktop compositor. Headless Chromium paces `requestAnimationFrame` at 60 Hz (the idle column), so the numbers are frame times of the page's own work.

## Desktop cold start

Bar: window visible in under 1.5 seconds.

`bin/peakfocal-desktop` (production build, GTK 3, 25 MB) was launched six times with a separate home folder and no crawl file. A small Go program read Hyprland's event socket and took the time from starting the process to the compositor's `openwindow` event for the app's window: 92, 109, 109, 115, 115 and 121 ms (median 112 ms). In four more runs, a script grabbed the window with `grim` until it was no longer a blank background (the start screen drawn): 335 to 372 ms from launch, including up to one grab interval. The binary and its libraries were in the page cache (warm start); a first start after boot was not measured.

## Crawl memory

Bar: crawler process under 1 GB at 1,000,000 URLs, excluding Chromium.

Resident memory of the CLI (`bin/peakfocal crawl`), sampled every 200 ms from `/proc/<pid>/status` (VmRSS, and VmHWM for the peak), rendering off:

| Crawl | URLs | Peak resident | Notes |
| --- | --- | --- | --- |
| Whole fixture site (3,000 generated pages and every case, including two 20 MB pages and a decompression bomb), before the fix | 3,171 | 707 MB (VmHWM) | 5a saw 425 to 629 MB here |
| The same, after the fix | 3,171 | 404 to 410 MB (VmHWM, three runs) | 322 MB when the turn also covered the Markdown probe's requests, which a review found could hold large pages back behind a slow host |
| `/gen` tree only (`--include /gen/`), 10 workers | 10,001 | 85 MB | 17.6 s |
| `/gen` tree only, 10 workers | 50,001 | 81 MB | 110 s, file 319 MB |
| `/gen` tree only, 10 workers | 200,001 | 94 MB | 419 s, file 1.16 GB |

Where the memory went: a heap profile taken at the peak of the whole-fixture crawl (`runtime/pprof`, a throwaway test) put 80% of the live heap in Markdown extraction (go-readability and html-to-markdown each building a tree of the page, about ten times the document) and the rest in the HTML parser and the response body, all for the two 20 MB pages being processed by several workers at once. It was over-buffering, not a leak. Since this phase, a document over 1 MB is parsed and extracted while no other large document is (the turn is given back before the Markdown probe's network requests), and documents over 4 MB are not extracted to Markdown (the extraction record says so, as low confidence); after the change the parser of one 20 MB page (about 130 MB) is the largest item, with a second large page's body and probe on top at times.

Extrapolation: on uniform pages the peak grows by about 9 MB from 50,000 to 200,000 URLs (0.06 KB per URL), which would put a 1,000,000-URL crawl near 150 MB for the per-URL part. Large pages add a bounded transient (one document of at most the 20 MB response limit parsed at a time, about 300 to 400 MB at worst on the fixture's two 20 MB pages), and SQLite's page cache and the Go runtime's slack come on top. A 1,000,000-URL crawl was not run end to end, real sites have larger and more varied pages than `/gen`, and rendering (Chromium, excluded by the bar) was off; with those caveats the 1 GB bar looks safe by a wide margin.

## Release artefact sizes (Phase 6)

Measured on the machine above on 22 Nov 2026. The bar (handoff section 14) is under 40 MB per installer.

| Artefact | Size | Notes |
| --- | --- | --- |
| CLI archives (`make release-cli`) | 9.1 to 10.2 MB each (darwin amd64 10.1, darwin arm64 9.4, linux amd64 10.0, linux arm64 9.1, windows amd64 10.2, windows arm64 9.2) | Binaries 23 to 25 MB uncompressed; reproducible (identical checksums on a second run) |
| Linux `.deb` (amd64) | 11.3 MB | Built here with `-tags gtk3` (WebKitGTK 4.1); release builds use GTK 4 |
| Linux `.rpm` (amd64) | 11.5 MB | As above |
| Arch Linux package (amd64) | 11.1 MB | Made by the same Wails task; not a release artefact |
| Linux AppImage (x86_64) | 112.7 MB | Larger than 40 MB by design (bundles GTK and WebKitGTK); the owner waived the bar for the AppImage |
| macOS `.dmg`, Windows NSIS installers | not measured | CI only |
