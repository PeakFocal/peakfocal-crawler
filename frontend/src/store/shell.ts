// SPDX-License-Identifier: Apache-2.0
// Shell state: which area is open and how the second column and the rail
// are shown (ADR 0022). Saving the choice and the narrow-window rule come
// with the collapse step.

import { createStore } from "zustand/vanilla";
import { CRAWLER_AREA_ID } from "../shell/crawlerArea";

export type ColumnState = "open" | "collapsed";

export interface ShellState {
  areaId: string;
  columnState: ColumnState;
  railHidden: boolean;
  /** The area whose column shows over the page, or null. Only while the column is collapsed. */
  peekId: string | null;

  selectArea(id: string): void;
  setColumnState(state: ColumnState): void;
  toggleColumn(): void;
  toggleRail(): void;
  openPeek(areaId: string): void;
  closePeek(): void;
}

export function createShellStore(initial: Partial<Pick<ShellState, "areaId" | "columnState" | "railHidden">> = {}) {
  return createStore<ShellState>()((set, get) => ({
    areaId: CRAWLER_AREA_ID,
    columnState: "open",
    railHidden: false,
    peekId: null,
    ...initial,

    selectArea(id) {
      set({ areaId: id, peekId: null });
    },
    setColumnState(columnState) {
      set({ columnState, peekId: null });
    },
    toggleColumn() {
      get().setColumnState(get().columnState === "open" ? "collapsed" : "open");
    },
    toggleRail() {
      set({ railHidden: !get().railHidden, peekId: null });
    },
    openPeek(areaId) {
      if (get().columnState !== "collapsed" || get().railHidden) return;
      set({ peekId: areaId });
    },
    closePeek() {
      if (get().peekId !== null) set({ peekId: null });
    },
  }));
}

export type ShellStore = ReturnType<typeof createShellStore>;
