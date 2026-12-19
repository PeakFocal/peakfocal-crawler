# Shell redesign: instructions

Status: ready to build (19 Dec 2026). Not started. This file is the work order for ADR 0022 (rail and second column). Branch: `redesign/rail-shell`.

Read first: `CLAUDE.md`, `docs/adr/0022-shell-rail-and-panel.md`, and the four mockups in `docs/mockups/redesign/` (they show the real navigation labels, scrolled to the Analysis group; open the `.html` files in a browser at a width of 1440 px). The mockups use sample data and are a visual reference, not a pixel spec.

## Goal

Replace the single navigation panel with a rail of areas and a second column, add three collapse levels, and expose an area registry so another build can add areas. The screens inside the page do not change.

## Rules for this work

- Front end only. Do not change Go code, the crawl file, or any screen's content. Do not add a dependency.
- One step at a time (CLAUDE.md). End each step with its checklist, pass or fail, with evidence, then stop for review.
- Tests with the code. TypeScript strict, no `any`, Biome clean. Run `pnpm check` in `frontend/` (it runs `tsc`, Biome and Vitest).
- Every new source file starts with `// SPDX-License-Identifier: Apache-2.0`.
- Do not name any other edition of the app in code, comments or tests. The registry is generic.
- Text of 13 px or more for new labels, sentence case, no new colours. Use the tokens in `frontend/src/theme/tokens.ts` and the matching theme variables in `styles.css`.
- If the ADR or the mockups are wrong, unclear or contradict each other, stop and ask with a recommended answer. Small gaps are yours; list them in the step summary.

## What exists now

Verified in the code on 19 Dec 2026:

- `frontend/src/workspace/Workspace.tsx` lays out a horizontal `react-resizable-panels` `Group`: a `Panel` with `Nav` (16% default, 180 px minimum, 30% maximum), a `Separator`, then the grid with the `Inspector`, or an analysis screen. `TopBar` is above it, `StatusBar` below.
- `frontend/src/workspace/Nav.tsx` renders the groups `overview`, `crawl`, `analysis` and `page` from `useGrid((s) => s.sections)`, with counts from `s.counts`, and calls `setSection`. It filters by group only, so every group always shows. The section list is built in Go, in `internal/desktop/sections.go`: Overview; 21 Crawl data views (All URLs to Agent signals); Analysis (Issues, Site structure, Duplicates, AI access audit, Report); Selected page (Raw vs rendered, Agent view). The list is about 34 rows, so the column scrolls today. Keep that.
- `frontend/src/workspace/TopBar.tsx` shows the logo, the start URL, Pause or Continue, Stop, the crawl progress bar, the credentials button (only for a crawl that can resume), Export and Close. It returns `null` when no crawl is open.
- `frontend/src/App.tsx` maps View-menu actions to section ids (`menuSections`) and calls `grid.setSection`.
- State is in two zustand stores, created in `store/app.ts` and `store/grid.ts` and handed to components through React context (`store/context.tsx`, with the hooks `useApp` and `useGrid`). They are not singletons. There is no `localStorage` use yet. `PreferencesDialog` in `components/Dialogs.tsx` stores no UI settings (only the update check, through the Go API).

## Target structure

```
frontend/src/shell/
  areas.ts        types: Area, AreaTree; the registry; registerAreas()
  crawlerArea.ts  the built-in Crawler area (tree from the sections list)
  shellStore.ts   a zustand store (created like the two existing ones and added to the context): areaId, columnState, railHidden, peek; persistence
  Rail.tsx        the rail
  Column.tsx      the second column (and the peek overlay)
  Breadcrumb.tsx  shown when the column is hidden
  Shell.tsx       the layout that replaces the Nav panel in Workspace
  *.test.ts(x)    tests next to each file
```

An `Area` is `{ id, label, icon, order, position: "main" | "bottom", tree, firstRoute, topBar? }`. `tree` is a list of groups with items `{ id, label, count? }`. Keep the type small; add a field only when a step needs it.

## Steps

### R1: registry and shell store (no visual change)

Add `areas.ts`, `crawlerArea.ts` and `shellStore.ts`. The Crawler area builds its tree from `sections` and `counts` exactly as `Nav.tsx` does today, with the same four groups, always shown. Selecting an item still calls `setSection`.

Exit: the registry holds one area; unit tests cover registration order, duplicate ids (throw), and the Crawler tree matching today's `Nav` output. `frontend/src/test/fakeApi.ts` holds only two sections, so the test must supply a fuller list with one section in each of the four groups and some counts.

### R2: rail and second column

Add `Rail.tsx`, `Column.tsx` and `Shell.tsx`. In `Workspace.tsx` replace the `Nav` panel with the shell. Keep the resizable column (same limits as the old panel). Move nothing else. Delete `Nav.tsx` when its tests and callers are gone. Keep `aria-current="page"` on the active item.

- The rail is a `nav` landmark labelled "Areas". An item is a button with an icon (lucide, 1.5 px stroke) over a 13 px label, 84 px wide. The selected area has the selected background and the 3 px accent edge, as in the mockups. A "Collapse" button sits at the bottom.
- The column is a `nav` landmark labelled with the area name.
- The top bar keeps the logo first on the left. The whole crawl group (start URL, Pause or Continue, Stop, progress bar, credentials button, Export, Close) shows only while the Crawler area is open. In this app that is always, so the top bar looks as it does today.

Exit: every View-menu action still selects the right section (test `App` with a menu event); keyboard order is rail, then column, then page; the app looks like `1-rail-and-column.html`.

### R3: collapse

Implement the three levels from the ADR: column hidden (Collapse or Expand button, Cmd/Ctrl+B), peek (hover or focus on a rail item while the column is hidden; closes on page click or Esc; the page does not move), and rail hidden (Cmd/Ctrl+Shift+B, with a left-edge tab to restore). Show `Breadcrumb.tsx` above the page title while the column is hidden. Collapse the column below 1100 px of window width, using a `ResizeObserver` or a media query. Never trap focus in the peek overlay.

Persist `columnState` and `railHidden`. Prefer the mechanism the preferences dialog already uses, if it stores UI settings. If it stores none, use `localStorage` under `peakfocal.shell.v1`, read inside a `try` and fall back to the defaults. Nothing sensitive is stored.

Add the shortcuts to the shortcuts dialog. Respect `prefers-reduced-motion` for the peek slide (no animation).

Exit: tests for each level and for restoring from storage; the shortcuts work with a focused grid cell and in an open dialog (they must not fire inside a text field); the app looks like `2-`, `3-` and `4-` in `docs/mockups/redesign/`.

### R4: registering areas

Export `registerAreas(areas: Area[])` for a build that wraps this front end. It must run before the first render and not after. With an extra area registered the rail shows it in `order`, then the `bottom` areas, then the Collapse button. An area's screens render in the page; its top-bar slot renders on the right of the top bar while it is open. Write a test that registers a fake area and walks through selecting it, collapsing, and peeking.

Exit: the fake-area test passes; with no registered area the app is identical to the R3 result.

### R5: finish

Record the checklist in `docs/PHASES.md`, add a CHANGELOG entry ("New shell: a rail of areas and a collapsible second column"), replace the sample screens in `docs/mockups/redesign/` with real screenshots, and run `pnpm check` and the desktop build. Check at 1280, 1440 and 1100 px wide, and with the OS set to reduced motion.

Exit: the checklist with evidence, and the list of small gaps you filled.

### Optional, only if the owner says yes: a teaser for the extended edition

Not part of R1 to R5. The mockups do not show it. If the owner wants a locked item on the rail while no extra area is registered, add it as a separate step with its own ADR line: a static page, no network call, gone as soon as an area registers.

## Open for the owner before R2

1. **One area.** With only the Crawler area, the rail holds one item. Recommended: hide the rail while the registry has one area, so the app looks like today's with a Collapse control on the column, and show the rail when a second area registers. The mockups show the rail.
2. **Shortcuts and the 1100 px limit.** Marked Proposed in the ADR. Recommended: accept as written.
3. **Menu entries** for the three collapse levels. Needs a Go change in `internal/desktop`. Recommended: add later, not in R1 to R5.

## Do not

- Do not change the Findings screen, the grid, the inspector, or any crawl logic.
- Do not store crawl data, URLs or credentials in the shell state.
- Do not make the rail depend on the window size, except the 1100 px column rule.
- Do not merge before the owner has seen R2 running.
