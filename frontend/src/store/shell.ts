// SPDX-License-Identifier: Apache-2.0
// Shell state: which area is open and how the second column and the rail
// are shown (ADR 0022). Three levels: the column collapsed, the column shown
// over the page (peek), and the rail hidden too. Saving is in shellStorage.ts.

import { createStore } from "zustand/vanilla";
import { CRAWLER_AREA_ID } from "../shell/crawlerArea";

export type ColumnState = "open" | "collapsed";

export interface ShellState {
  areaId: string;
  /** The open item of each area other than the Crawler (the Crawler's is the grid's section). Absent until one is chosen. */
  items: Record<string, string>;
  /** What the reader chose. A narrow window collapses the column without changing this. */
  columnState: ColumnState;
  railHidden: boolean;
  /** The window is below the width where the column fits (the shell sets it). */
  narrow: boolean;
  /** The area whose column shows over the page, or null. Only while the column is not shown. */
  peekId: string | null;

  selectArea(id: string): void;
  /** Open an item of an area: opens the area too, and closes the peek. */
  selectItem(areaId: string, itemId: string): void;
  setColumnState(state: ColumnState): void;
  /** The Collapse and Expand button and Ctrl+B. */
  toggleColumn(): void;
  /** Ctrl+Shift+B: the rail and the column. */
  toggleRail(): void;
  /** The tab on the left edge: bring back what is hidden. `hasRail` is false when the app has only one area. */
  showSidebar(hasRail: boolean): void;
  setNarrow(narrow: boolean): void;
  openPeek(areaId: string): void;
  closePeek(): void;
}

/** True when the second column is pinned open beside the page. */
export const columnOpen = (s: Pick<ShellState, "columnState" | "narrow">): boolean =>
  !s.narrow && s.columnState === "open";

export function createShellStore(initial: Partial<Pick<ShellState, "areaId" | "columnState" | "railHidden">> = {}) {
  return createStore<ShellState>()((set, get) => ({
    areaId: CRAWLER_AREA_ID,
    items: {},
    columnState: "open",
    railHidden: false,
    narrow: false,
    peekId: null,
    ...initial,

    selectArea(id) {
      set({ areaId: id, peekId: null });
    },
    selectItem(areaId, itemId) {
      set({ areaId, items: { ...get().items, [areaId]: itemId }, peekId: null });
    },
    setColumnState(columnState) {
      set({ columnState, peekId: null });
    },
    toggleColumn() {
      const s = get();
      if (s.railHidden) {
        // Everything is hidden: the first step back is the rail.
        set({ railHidden: false, peekId: null });
      } else if (s.narrow) {
        // The window has no room for a pinned column: the button shows it over the page.
        set({ peekId: s.peekId === null ? s.areaId : null });
      } else {
        s.setColumnState(s.columnState === "open" ? "collapsed" : "open");
      }
    },
    toggleRail() {
      set({ railHidden: !get().railHidden, peekId: null });
    },
    showSidebar(hasRail) {
      const s = get();
      if (s.railHidden) set({ railHidden: false, peekId: null });
      else if (s.narrow) set({ peekId: s.areaId });
      else if (!hasRail) set({ columnState: "open", peekId: null });
    },
    setNarrow(narrow) {
      if (narrow !== get().narrow) set({ narrow, peekId: null });
    },
    openPeek(areaId) {
      if (columnOpen(get()) || get().railHidden) return;
      set({ peekId: areaId });
    },
    closePeek() {
      if (get().peekId !== null) set({ peekId: null });
    },
  }));
}

export type ShellStore = ReturnType<typeof createShellStore>;
