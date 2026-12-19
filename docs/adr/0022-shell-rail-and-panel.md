# ADR 0022: Shell: rail and second column

Status: Accepted (owner choice, 19 Dec 2026). Companion record in the paid edition's repository: its ADR 0018. Implementation instructions: `docs/REDESIGN.md`. Visual reference: `docs/mockups/redesign/`.

## Context

The workspace has one navigation panel on the left (`frontend/src/workspace/Nav.tsx`) with four groups: Overview, Crawl data, Analysis and Selected page. It works for one set of screens. A build that adds more screens (the paid edition adds about six areas of its own) needs more room than one list. The owner compared four layouts on a design canvas and chose the rail and second column. The other three were: one longer tree, two top tabs, and a single entry with the extra features inside the crawler screens.

## Decision

The shell has a top bar, a **rail** of areas, a **second column** with the tree of the selected area, the page with its inspector, and the status bar.

- **Areas.** The rail holds one item for each area: an icon and a label of at most 10 characters. This app ships one area, **Crawler**, built into the shell. Its second column is today's navigation, unchanged, as `api.sections()` returns it (`internal/desktop/sections.go`): Overview; Crawl data (21 views, All URLs to Agent signals); Analysis (Issues, Site structure, Duplicates, AI access audit, Report); Selected page (Raw vs rendered, Agent view). The column scrolls, as the panel does today. Labels stay as they are, so the first Analysis item is "Issues".
- **Area registry.** The shell reads a registry of areas. An area has an id, a label, an icon, an order, a second-column tree, its screens, a first screen and an optional top-bar slot. The Crawler area is not registered; the shell owns it, so this app registers nothing. A build that extends the app registers more areas before the first render.
- **Second column.** It is the only tree level. A view of a screen is an item in the column, not a tab or a third level. Counts show at the right of an item, as now.
- **Top bar.** The mark and the name are first on the left. The crawl controls (start URL, Pause or Continue, Stop, the progress bar, the credentials button, Export, Close) show only while the Crawler area is open. Other areas may add items on the right through the top-bar slot.
- **Locked Pro item.** While no extra area is registered, the rail shows one more item: the name "Pro" with a lock symbol. It opens a static page, "What Pro adds", with a short description and, if the app already has a way to open the browser, a link to the product page. It makes no network request and sends no data. No second column shows for it, and the top bar shows only the logo. When a build registers its own areas, the item is not shown. This is the only place this app names the paid edition (owner decision, 19 Dec 2026). Its strings are in one file. See `docs/REDESIGN.md`, step R5.
- **Bottom of the rail.** A "Collapse" button. An area may also ask for a place at the bottom of the rail (Settings, in the paid edition).
- **Collapse, three levels.**
  1. The Collapse button, or Cmd+B (Ctrl+B), hides the second column. The rail stays and the button reads "Expand". A breadcrumb above the page title shows the place (Crawler, Analysis, Issues).
  2. While the column is hidden, hovering or focusing a rail item shows its column over the page without moving the page. A click on the page or Esc closes it.
  3. Cmd+Shift+B (Ctrl+Shift+B) hides the rail as well. A small tab on the left edge brings it back.
- **Narrow windows.** Below 1100 px the second column collapses on its own. The state is kept on this computer (see `docs/REDESIGN.md`, step R3).

The owner accepted the three shortcuts, the 1100 px limit, the hover peek and the tab on the left edge (19 Dec 2026).

## Consequences

- **All users see the new shell.** It is a visible change of a released app. Ship it in a minor release with a CHANGELOG entry and the screens in `docs/mockups/redesign/`.
- **Rail visibility.** The rail shows when it has two or more items: areas, or an area and the locked Pro item. With one item it is hidden, the second column sits at the left edge as the navigation does today, and the Collapse button moves to the top of the column. This app shows the locked item, so its rail shows.
- **Menu.** The View menu entries open sections through `menuSections` in `App.tsx`. They must keep working: choosing an entry selects the Crawler area and the section. Menu entries for the three collapse levels are optional and need a change in `internal/desktop`. The shortcuts work without them.
- **No engine change.** Nothing in Go changes. The section list, counts and crawl state come from the same calls as now.
- **Extension point.** The area registry is the "route and navigation registry" that the paid edition needs (its UP-5). The Issues action slot and the grid column slot are separate and are not part of this record.
- **Not changed:** the screens inside the page, the grid, the inspector, the status bar, the crawl file, and the design tokens.

Do not reopen without a concrete blocker.
