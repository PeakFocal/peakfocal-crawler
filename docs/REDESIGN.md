# Shell redesign: instructions

Status: done on 20 Dec 2026 (R1 to R6); the desktop build and a check in the Wails window are left to the owner. This file is the work order for ADR 0022 (rail and second column). Branch: `redesign/rail-shell`.

Read first: `CLAUDE.md`, `docs/adr/0022-shell-rail-and-panel.md`, and the five screens in `docs/mockups/redesign/`. They began as static mockups (19 Dec 2026, in the git history at `04dd020`) and are now screenshots of the real front end with sample data (R6).

## Goal

Replace the single navigation panel with a rail of areas and a second column, add three collapse levels, and expose an area registry so another build can add areas. The screens inside the page do not change.

## Rules for this work

- Front end only. Do not change Go code, the crawl file, or any screen's content. Do not add a dependency.
- One step at a time (CLAUDE.md). End each step with its checklist, pass or fail, with evidence, then stop for review.
- Tests with the code. TypeScript strict, no `any`, Biome clean. Run `pnpm check` in `frontend/` (it runs `tsc`, Biome and Vitest).
- Every new source file starts with `// SPDX-License-Identifier: Apache-2.0`.
- Do not name any other edition of the app in code, comments or tests, except in the locked item of step R5 (one strings file). The registry is generic.
- Text of 13 px or more for new labels, sentence case, no new colours. Use the tokens in `frontend/src/theme/tokens.ts` and the matching theme variables in `styles.css`.
- If the ADR or the mockups are wrong, unclear or contradict each other, stop and ask with a recommended answer. Small gaps are yours; list them in the step summary.

## What exists now

Verified in the code on 19 Dec 2026:

- `frontend/src/workspace/Workspace.tsx` lays out a horizontal `react-resizable-panels` `Group`: a `Panel` with `Nav` (16% default, 180 px minimum, 30% maximum), a `Separator`, then the grid with the `Inspector`, or an analysis screen. `TopBar` is above it, `StatusBar` below.
- `frontend/src/workspace/Nav.tsx` renders the groups `overview`, `crawl`, `analysis` and `page` from `useGrid((s) => s.sections)`, with counts from `s.counts`, and calls `setSection`. It filters by group only, so every group always shows. The section list is built in Go, in `internal/desktop/sections.go`: Overview; 21 Crawl data views (All URLs to Agent signals); Analysis (Issues, Site structure, Duplicates, AI access audit, Report); Selected page (Raw vs rendered, Agent view). The list is about 30 rows, so the column scrolls today. Keep that.
- `frontend/src/workspace/TopBar.tsx` shows the logo, the start URL, Pause or Continue, Stop, the crawl progress bar, the credentials button (only for a crawl that can resume), Export and Close. It returns `null` when no crawl is open.
- `frontend/src/App.tsx` maps View-menu actions to section ids (`menuSections`) and calls `grid.setSection`.
- State is in two zustand stores, created in `store/app.ts` and `store/grid.ts` and handed to components through React context (`store/context.tsx`, with the hooks `useApp` and `useGrid`). They are not singletons. There is no `localStorage` use yet. `PreferencesDialog` in `components/Dialogs.tsx` stores no UI settings (only the update check, through the Go API).

## Target structure

```
frontend/src/shell/
  areas.ts        types: Area, AreaTree; the registry; registerAreas()
  crawlerArea.ts  the built-in Crawler area (tree from the sections list)
  Rail.tsx        the rail
  Column.tsx      the second column (and the peek overlay)
  Breadcrumb.tsx  shown when the column is hidden
  Shell.tsx       the layout that replaces the Nav panel in Workspace
  *.test.ts(x)    tests next to each file
```

The shell store is `store/shell.ts` (`createShellStore`, hooks `useShell` and `useShellStore` in `store/context.tsx`), next to the two stores it follows.

An `Area` is `{ id, label, icon, order, position: "main" | "bottom", firstRoute, tree(state), topBar? }`. `tree(state)` returns a list of groups with items `{ id, label, count? }`; `state` is `{ sections, counts }`. Keep the type small; add a field only when a step needs it.

## Steps

### R1: registry and shell store (no visual change)

Status: done on 19 Dec 2026 (see the notes at the end of this step).

Add `areas.ts`, `crawlerArea.ts` and the shell store (`store/shell.ts`). The Crawler area builds its tree from `sections` and `counts` exactly as `Nav.tsx` does today, with the same four groups, always shown. Selecting an item still calls `setSection`.

Exit: the registry holds one area; unit tests cover registration order, duplicate ids (throw), and the Crawler tree matching today's `Nav` output. `frontend/src/test/fakeApi.ts` holds only two sections, so the test must supply a fuller list with one section in each of the four groups and some counts.

Done notes for R1:

- Files: `shell/areas.ts` (types, `createAreaRegistry`, the app's `areaRegistry`, `registerAreas`), `shell/crawlerArea.ts` (`crawlerTree`, `crawlerArea`), `store/shell.ts`, and the tests `shell/areas.test.ts`, `shell/crawlerTree.test.tsx`, `store/shell.test.ts`.
- The registry has `seal()`. The shell must call it on its first render (R2); after that `registerAreas` throws. A bad batch adds nothing. A label is 1 to 10 characters.
- `StoresProvider` makes its own shell store when none is passed, so existing tests did not change. `main.tsx` passes one.
- Not in R1, as the steps say: saving the state and the narrow-window rule (R3), and anything visible (R2). The store only holds state and the moves between states; `openPeek` does nothing unless the column is collapsed and the rail shown.
- The Crawler area is an entry of the registry (the ADR says the shell owns it; the registry holds it for the shell). "An extra area" in R2 and R5 means any area beyond it: `list().length > 1`.
- Selecting an item is not part of the `Area` type yet. R2 routes a Crawler item to `grid.setSection`; how another area's items select is decided in R4.
- `tree` takes the state as an argument, so the Crawler area reads `sections` and `counts` through the shell and a registered area can read its own data. The Crawler tree is compared with the rendered `Nav` in `shell/crawlerTree.test.tsx`.

### R2: rail and second column

Status: done on 19 Dec 2026 (see the notes at the end of this step).

Add `Rail.tsx`, `Column.tsx` and `Shell.tsx`. In `Workspace.tsx` replace the `Nav` panel with the shell. Keep the resizable column (same limits as the old panel). Move nothing else. Delete `Nav.tsx` when its tests and callers are gone. Keep `aria-current="page"` on the active item.

- The rail is a `nav` landmark labelled "Areas". An item is a button with an icon (lucide, 1.5 px stroke) over a 13 px label, 84 px wide. The selected area has the selected background and the 3 px accent edge, as in the mockups. A "Collapse" button sits at the bottom.
- The column is a `nav` landmark labelled with the area name.
- The rail renders only when it has two or more items (areas plus the locked item of R5). With one item it is hidden, the column sits at the left edge, and the Collapse button moves to the top of the column.
- The top bar keeps the logo first on the left. The whole crawl group (start URL, Pause or Continue, Stop, progress bar, credentials button, Export, Close) shows only while the Crawler area is open. While the locked item of R5 is selected the top bar shows only the logo.

Exit: every View-menu action still selects the right section (test `App` with a menu event); keyboard order is rail, then column, then page. Until R5 the rail has one item and is hidden, so with only Crawler the app looks as it does today, with Collapse at the top of the column. Test the rail with a second area registered in the test (and in the dev build); with it the app looks like `1-rail-and-column.html`.

Done notes for R2:

- Files: `shell/Rail.tsx`, `shell/Column.tsx`, `shell/Shell.tsx` (`Shell` draws the rail when there are two or more areas and calls `areaRegistry.seal()`; `ColumnPanel` is the first resizable panel, id `column`, same limits as the old panel), `workspace/Handle.tsx` (moved out of `Workspace.tsx`). `workspace/Nav.tsx` is deleted.
- With one area (this app until R5) there is no rail. The column sits at the left edge and has a Collapse button at its top. Collapsing it shows a thin "Expand" strip so the column can always be brought back; R3 replaces that with the left-edge tab and the shortcuts.
- The rail's Collapse and Expand button already toggles the column (`columnState`). The breadcrumb, peek, shortcuts, rail hiding, the 1100 px rule and saving the state are R3.
- `TopBar` shows the whole crawl group only while the Crawler area is open; another area gets the logo only (its own items are R4). View-menu actions select the Crawler area, then the section.
- An `Area` has an optional `select(itemId)`, which `Column` calls for areas other than the Crawler. Which item is marked as open for such an area, and what the page shows, is R4. Until R4 the page area keeps showing the Crawler screens whatever area is open.
- The Crawler column is labelled "Crawler" (it was "Views").
- Known gap for R3: collapsing unmounts the column panel, so a width the reader dragged is lost when the column comes back (16% again). R3 should keep the column mounted as a collapsible panel, or keep the layout with `useDefaultLayout`.
- With one area, focus moves to the Expand strip after Collapse and back after Expand (tested). On the rail the open area has `aria-current="true"` and the column item `aria-current="page"`, so only one control claims the page.


### R3: collapse

Status: done on 20 Dec 2026 (see the notes at the end of this step).

Implement the three levels from the ADR: column hidden (Collapse or Expand button, Cmd/Ctrl+B), peek (hover or focus on a rail item while the column is hidden; closes on page click or Esc; the page does not move), and rail hidden (Cmd/Ctrl+Shift+B, with a left-edge tab to restore). Show `Breadcrumb.tsx` above the page title while the column is hidden. Collapse the column below 1100 px of window width, using a `ResizeObserver` or a media query. Never trap focus in the peek overlay. While the rail is hidden because it has one item (R2 to R4 builds, tests), Collapse hides the only navigation: show the left-edge tab for that state too.

Persist `columnState` and `railHidden`. Prefer the mechanism the preferences dialog already uses, if it stores UI settings. If it stores none, use `localStorage` under `peakfocal.shell.v1`, read inside a `try` and fall back to the defaults. Nothing sensitive is stored.

Add the shortcuts to the shortcuts dialog. Respect `prefers-reduced-motion` for the peek slide (no animation).

Exit: tests for each level and for restoring from storage; the shortcuts work with a focused grid cell and in an open dialog (they must not fire inside a text field); with a second area registered, the app looks like the mockups `2-`, `3-` and `4-` (the HTML files of 19 Dec 2026, in the git history at `04dd020`; the folder now holds screenshots).

Done notes for R3:

- Store (`store/shell.ts`): `narrow` (set by the shell from a `(max-width: 1099.98px)` media query), `columnOpen(state)` (open and not narrow), `showSidebar(hasRail)`. `columnState` and `railHidden` are what the reader chose; a narrow window changes what is shown, not the choice, so widening the window brings the column back.
- Persistence (`store/shellStorage.ts`): `localStorage` under `<brand.binary>.shell.v1` (`peakfocal.shell.v1`), because the settings API holds no UI settings. Read in a `try`, defaults on any fault, only `columnState` and `railHidden` are saved.
- Shell (`shell/Shell.tsx`): the column is pinned only while `columnOpen`; `ColumnPanel` leaves the layout otherwise and returns at the width the reader had (kept in a ref, which also closes the R2 gap about a lost width). Peek is an overlay (`aside` "Second column", 240 px, absolute, so the page does not move); opened by pointer or focus on a rail item, kept while the pointer or focus is on the rail or the peek, closed 300 ms after leaving, on Esc, on a press on the page, or when an item is chosen. Focus is never trapped. The left-edge tab shows when the rail is hidden, or when there is no rail and the column is not pinned.
- Shortcuts: Ctrl/Cmd+B (column), Ctrl/Cmd+Shift+B (rail and column), Esc (closes the peek); ignored in input, textarea, select and editable elements; listed in the shortcuts dialog. The grid and dialogs do not stop key events, so they work from there.
- `Breadcrumb.tsx` (Area, group, item) shows above the page while the column is not pinned.
- With one area (this app until R5), Collapse leaves the left-edge tab, which replaces the R2 "Expand" strip; focus moves between the two.
- With the column collapsed and a narrow window, the rail's Expand button shows the column as a peek and does not change the saved choice.
- Motion: the peek slides in 120 ms only inside the `prefers-reduced-motion: no-preference` block.
- Looked at in a browser (Vite, test fake API) at 1440 px and 1000 px: collapsed with breadcrumb, peek of another area, rail hidden with edge tab, saved state after reload, narrow window. Not run in the Wails window. Not compared pixel by pixel with `2-`, `3-` and `4-`.
- Keyboard: the document order is the edge tab, the rail, the peek, then the page, so the peek can be reached with Tab from the rail. When the control that had focus goes away (peek closed, rail or column hidden or shown) focus moves to its replacement (the rail item that opened the peek, the edge tab, the first rail item, or the column's Collapse button), without opening a peek. Ctrl+B uses the letter the key types (not the physical key, except for layouts that type no Latin letter) and ignores key repeat.
- Not done, for the owner to know: the peek stays open if the window loses focus with the pointer inside it (no `pointerleave`); that the saved width of the column survives leaving and returning depends on react-resizable-panels honouring `defaultSize` for a returning panel (looked at in a browser, no jsdom test); `localStorage` in the Wails webview (WebKitGTK on Linux) was not tried. The rail's focus-visible ring and the hover peek on touch devices are not designed here.


### R4: registering areas

Status: done on 20 Dec 2026 (see the notes at the end of this step).

Export `registerAreas(areas: Area[])` for a build that wraps this front end. It must run before the first render and not after. With an extra area registered the rail shows it in `order`, then the `bottom` areas, then the Collapse button. An area's screens render in the page; its top-bar slot renders on the right of the top bar while it is open. Write a test that registers a fake area and walks through selecting it, collapsing, and peeking.

Exit: the fake-area test passes; with no registered area the app is identical to the R3 result (rail hidden).

Done notes for R4:

- `registerAreas` and the sealing rule were done in R1 and R2. R4 adds what an area needs to be usable: `Area.page` (a component that gets `itemId`, rendered as the only panel of the page area, `id="area-page"`), `Area.topBar` (rendered at the right of the top bar while the area is open; the crawl controls belong to the Crawler area), and the open item of each area.
- `ShellState.items` holds the open item of each area other than the Crawler; `selectItem(areaId, itemId)` opens the area, records the item and closes the peek. The rail opens an area at the item the reader left it on, or at `firstRoute`, and calls `area.select(item)` so the wrapping build can move its own router. The Crawler's open item is still the grid's section.
- The column marks the open item of any area with `aria-current="page"`; the breadcrumb names Area, group and item for any area.
- An open area without a `page` shows an empty page; it no longer shows the Crawler's screens.
- With no registered area nothing changed: no rail, the Crawler's screens (the R3 tests are unchanged and pass).
- Test: `shell/ShellWalk.test.tsx` registers a fake area with a page and a top-bar slot and walks through opening it, choosing items, leaving and returning, collapsing with the breadcrumb, and a peek of the Crawler that leads back to it.
- An area id in the store that is not registered counts as the Crawler everywhere (`shell/useOpenArea.ts`). Alt+Left (Back) acts only in the Crawler area and not in a text field. The area's page scrolls inside its panel.
- Not in R4: the area's page is not guarded against errors (a failing page is the wrapping build's to handle); the Inspector and Alt+Left Back stay Crawler-only.


### R5: the locked Pro item

Status: done on 20 Dec 2026 (see the notes at the end of this step).

Decided by the owner on 19 Dec 2026. Add a locked item to the rail while the registry holds no extra area. It is the second rail item, so from this step the rail shows in the shipped app, as in the mockup `1-rail-and-column.html` (git history, `04dd020`).

- The item shows the label "Pro" and a small lock symbol (lucide `Lock`, at least 13 px, top right of the item), in the muted text colour. It is a button. Its accessible name is "Pro, not part of this app".
- Selecting it opens a static page in the page area (`ProTeaser.tsx`): the title "What Pro adds", one sentence ("Your crawler stays exactly as it is. Pro adds areas next to it on the rail."), three short cards (Research, Plan, Repair) and, only if the front end already has a call that opens the system browser, a "Learn more" button. Today there is none (the About dialog has no link), so leave the button out; do not add a Go or Wails call for it. The mockup also shows a subtitle ("PeakFocal Pro is a separate paid edition") and a footnote; both are optional, and the footnote only applies with the button. See the mockup `5-locked-pro-item.html` (git history, `04dd020`; the screenshot `5-locked-pro-item.png` has no subtitle, footnote or button). The second column is not shown for this item, the Collapse button is dimmed, and the top bar shows only the logo (the crawl controls belong to the Crawler area).
- All its strings are in one file, `shell/proTeaser.strings.ts`. Nothing else in the code, comments or tests names the other edition.
- No network request, no telemetry, no stored state. The page never reads the crawl.
- The item is not shown once the registry has an extra area, and it is not counted as an area by the registry.

Exit: a component test shows the item with one area and not with two; a test selects it and sees the page; a test asserts that no `Api` method is called while it is open.

Done notes for R5:

- Files: `shell/proTeaser.strings.ts` (every string; the only file that names the edition), `shell/ProTeaser.tsx` (the page), `shell/lockedItem.ts` (`LOCKED_ID`, a generic id), and the rail item in `shell/Rail.tsx`. A test (`shell/ProTeaser.test.tsx`) fails if any other source, comment or test says the name.
- The locked item is not an area of the registry. It shows while `areaRegistry.list().length === 1`. Opening it stores the id `locked` as the open area; `useOpenAreaId` accepts that id only while the item is shown, otherwise it counts as the Crawler.
- Open, it has no column (no panel, no peek), the Collapse button on the rail is dimmed (`aria-disabled`) and Ctrl/Cmd+B does nothing; the top bar shows the logo only; there is no breadcrumb. It reads no Api method, no store of the crawl, and stores nothing (tests).
- Added on the owner's request after R6 (20 Dec 2026): a "Get Pro" link on the page, which opens the paid edition's page (`https://<brand.domain>/pro`) in the system browser. It uses the runtime's own `Browser.OpenURL` of `@wailsio/runtime` (already a dependency; the Go side handles it, so no Go or binding change), wrapped in `shell/openLink.ts`; the click is cancelled so the webview never navigates. This replaces "no 'Learn more' button" above. The page itself still makes no request; nothing is stored. The link is not yet tried in the Wails window.
- Also added after R6 on the owner's request: the logo in the top bar is a button that closes the crawl and shows the start screen (the same as the Close button and Ctrl+W), in every area including the locked page (`workspace/TopBar.tsx`). It is disabled while a close is under way. Closing a running crawl is as the Close button does it.
- The guard test scans `frontend/` (ts, tsx, css, html, js, json; not `node_modules`, `dist`, `bindings`, `generated`) for the name as a word. A name joined to other letters (`isPro`) would not be caught; the required file names `ProTeaser.tsx` and `proTeaser.strings.ts` are of that kind.
- Moving to the locked item closes a peek of the Crawler. Ctrl/Cmd+B does nothing on the locked page, except that it brings back a hidden rail. The unselected item and the dimmed Collapse use the muted colour. `showSidebar` lost its `hasRail` parameter.
- Left out as the work order allows: the subtitle and the footnote (both name the edition or belong to the "Learn more" button). No "Learn more" button: the front end has no call that opens the system browser.
- Because the rail now always has two or more items in this app, the "no rail with one area" path is gone: `Column`'s `withCollapse` option, the Expand strip logic and the focus case for it were removed. The tests of that path now check the rail's Collapse and Expand buttons. A build that registers areas has the same rail without the locked item.
- Looked at in a browser (Vite, test fake API) at 1440 px: the rail with the locked item, and its page; it matches the mockup `5-locked-pro-item.html` (git history) without the subtitle and the button. Not run in the Wails window. The dimmed Collapse is lower in contrast than normal text on purpose.


### R6: finish

Status: done on 20 Dec 2026 (see the notes at the end of this step).

Record the checklist in `docs/PHASES.md`, add a CHANGELOG entry ("New shell: a rail of areas and a collapsible second column"), replace the sample screens in `docs/mockups/redesign/` with real screenshots, and run `pnpm check` and the desktop build. Check at 1280, 1440 and 1100 px wide, and with the OS set to reduced motion.

Exit: the checklist with evidence, and the list of small gaps you filled.

Done notes for R6:

- CHANGELOG entry under Unreleased, Changed ("New shell: a rail of areas and a collapsible second column"). `docs/user/desktop.md` describes the rail, the column, Collapse, the peek, the shortcuts and the 1100 px rule.
- `docs/mockups/redesign/`: the five HTML mockups are replaced by five PNG screenshots of the real front end (headless Chrome, 1440 by 900, the test fake of the desktop API with a sample site). They were not taken in the Wails window. README says how to take them again.
- Checks: `tsc`, `biome check .` and `vitest run` (what `pnpm check` runs; `pnpm` itself does not start in a worktree, see R1) pass with 160 tests; `vite build --mode production` builds; `go build ./...`, `go vet ./...`, `go test ./internal/desktop ./internal/archtest` pass; this branch changes no Go file. **The desktop build (`go build -tags desktop`) could not run here: the `webkitgtk-6.0` development package is not installed, and neither `wails3` nor `task` is on the path.** The owner should run `task build` once.
- Widths: looked at 1440, 1280, 1100 and 1099 px. At 1100 the column is pinned; at 1099 it is not (breadcrumb, rail button reads Expand). With the system set to reduced motion (Chrome's `--force-prefers-reduced-motion`) the computed animation of the peek is `none`; without it, `peek-in`.
- A small gap found while taking the screenshots and fixed here: in a window narrower than 1100 px at start-up, the focus-keeping effect of the shell moved focus to the Crawler rail item (a focus ring on first paint). It now moves focus only when the element that had focus has left the page (`shell/Shell.tsx`; tests in `shell/ShellCollapse.test.tsx`: a start-up in a narrow window, and a collapse with nothing focused).
- Not done, as the work order says: the menu entries for the three collapse levels (a Go change).

## Decided by the owner (19 Dec 2026)

1. The app shows a locked Pro item (step R5).
2. The rail shows only when it has two or more items; with one item it is hidden and Collapse moves to the top of the column (step R2). In this app the locked item is always there, so the rail shows.
3. The Analysis screen keeps its name "Issues".
4. The shortcuts, the 1100 px limit, the hover peek and the left-edge tab are accepted (step R3).

Still open: menu entries for the three collapse levels. They need a Go change in `internal/desktop`. Recommended: add later, not in R1 to R6.

## Do not

- Do not show the dashed "Repair in your repository" card of the design boards in the Issues inspector; it is not part of the decision. Do not change the Issues screen, the grid, the inspector, or any crawl logic.
- Do not store crawl data, URLs or credentials in the shell state.
- Do not make the rail depend on the window size, except the 1100 px column rule.
- Do not merge before the owner has seen R2 running.
