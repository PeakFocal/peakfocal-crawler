// SPDX-License-Identifier: Apache-2.0
// The grid's query and its window of rows. The query (section, type
// chip, URL filter, sort, columns) lives here; the rows live in a
// WindowCache that holds only blocks around what is visible. Change
// events from the crawl re-query the visible blocks and the counts,
// throttled.

import { createStore } from "zustand/vanilla";
import type { Api, Unsubscribe } from "../api/api";
import type { Column, CrawlID, Field, Section, Sort, TypeFilter } from "../api/types";
import { type Cells, scrollableRows, throttle, WindowCache } from "../grid/windowing";
import { grid as geometry } from "../theme/tokens";
import { errorText } from "./app";

/** Shortest time between two re-queries caused by crawl progress. */
export const REFRESH_MS = 1000;
/** Shortest time between two recounts of the navigation. */
export const COUNTS_MS = 2000;

export interface Selection {
  index: number;
  url: string | null;
}

/** A view left by a drill-in, with what was selected in it. */
export interface TrailEntry {
  sectionId: string;
  selected: Selection | null;
}

export interface GridState {
  crawlId: CrawlID | null;
  sections: Section[];
  typeFilters: TypeFilter[];
  sectionId: string;
  typeFilter: string;
  search: string;
  sort: Sort[];
  /** Chosen columns per section; absent means the section's default. */
  chosen: Record<string, string[]>;
  /** Field catalogue of the current section's view. */
  fields: Field[];
  columns: Column[];
  inspectColumn: number;
  /** Matching rows, or -1 before the first count. */
  total: number;
  counts: Record<string, number>;
  /** Bumped whenever the held rows change, to re-render. */
  version: number;
  error: string | null;
  selected: Selection | null;

  /** initial is the section the crawl opens on (the Overview for a finished crawl). */
  attach(crawlId: CrawlID, initial?: string): Promise<void>;
  detach(): void;
  /** Top-level navigation (the side list): starts a fresh trail. */
  setSection(id: string): void;
  /** Drill-in from one view to another: remembers where it came from, so Back can return. */
  open(id: string): void;
  /** Returns to the view the last drill-in came from, with its selection. */
  back(): void;
  /** The issue the Issues screen opens on, set by a link from the Overview. */
  findingFocus: number | null;
  focusFinding(id: number | null): void;
  /** Where Back goes, or null when the current view was not reached by a drill-in. */
  trail: TrailEntry[];
  setTypeFilter(id: string): void;
  setSearch(s: string): void;
  toggleSort(field: string): void;
  setColumns(fields: string[]): void;
  ensureRange(first: number, last: number): void;
  refresh(): void;
  refreshCounts(): Promise<void>;
  select(index: number): void;
  /** Selects a URL that is not a row of the grid (from a finding, a duplicate group or a typed address). */
  focus(url: string): void;
  row(index: number): Cells | undefined;
  section(): Section | undefined;
  /** Rows the scroll area shows (the total, capped). */
  scrollRows(): number;
}

export function createGridStore(api: Api, cache = new WindowCache()) {
  let unsubscribe: Unsubscribe[] = [];
  // Each attach gets a token; one that finishes after a newer attach or a
  // detach (a quick close and reopen, or React's double mount in
  // development) does nothing.
  let attachToken = 0;
  let lastRange: [number, number] = [0, 0];
  let countTotal = true;

  return createStore<GridState>()((set, get) => {
    const section = () => get().sections.find((s) => s.id === get().sectionId);

    const fetchBlock = async (block: number, generation: number) => {
      const s = get();
      const sec = section();
      if (!s.crawlId || !sec || sec.screen !== "grid") {
        cache.fail(block, generation);
        return;
      }
      const wantCount = countTotal;
      countTotal = false;
      try {
        const w = await api.rows({
          crawl_id: s.crawlId,
          section: sec.id,
          type_filter: sec.type_filters ? s.typeFilter : "",
          search: s.search,
          sort: s.sort,
          fields: s.chosen[sec.id] ?? [],
          offset: block * cache.blockSize,
          limit: cache.blockSize,
          count_total: wantCount,
        });
        const rows = (w.rows ?? []).map((r) => r.cells ?? []);
        if (!cache.put(block, generation, rows, (lastRange[0] + lastRange[1]) / 2)) return;
        const patch: Partial<GridState> = {
          columns: w.columns ?? [],
          inspectColumn: w.inspect_column,
          version: get().version + 1,
          error: null,
        };
        if (wantCount && w.total >= 0) patch.total = w.total;
        // A row selected before its block arrived gets its URL now.
        const sel = get().selected;
        if (sel && sel.url === null && Math.floor(sel.index / cache.blockSize) === block) {
          const r = cache.row(sel.index);
          const col = patch.inspectColumn ?? -1;
          patch.selected = { index: sel.index, url: r && col >= 0 ? (r[col] ?? null) : null };
        }
        set(patch);
      } catch (e) {
        cache.fail(block, generation);
        if (wantCount) countTotal = true;
        set({ error: errorText(e) });
      }
    };

    const load = () => {
      const gen = cache.generation;
      for (const b of cache.claim(lastRange[0], lastRange[1])) void fetchBlock(b, gen);
    };

    /** The query changed: forget rows, count again, load what is visible. */
    const requery = () => {
      cache.reset();
      countTotal = true;
      set({ total: -1, version: get().version + 1, selected: null, error: null });
      lastRange = [0, Math.max(lastRange[1] - lastRange[0], 40)];
      load();
    };

    const refreshRows = throttle(() => {
      cache.refresh();
      countTotal = true;
      load();
    }, REFRESH_MS);

    const refreshCounts = throttle(() => {
      void get().refreshCounts();
    }, COUNTS_MS);

    const loadFields = async () => {
      const sec = section();
      if (!sec?.view) return;
      try {
        set({ fields: await api.fields(sec.view) });
      } catch (e) {
        set({ error: errorText(e) });
      }
    };

    return {
      crawlId: null,
      sections: [],
      typeFilters: [],
      sectionId: "all",
      trail: [],
      findingFocus: null,
      typeFilter: "all",
      search: "",
      sort: [],
      chosen: {},
      fields: [],
      columns: [],
      inspectColumn: -1,
      total: -1,
      counts: {},
      version: 0,
      error: null,
      selected: null,

      async attach(crawlId, initial = "all") {
        get().detach();
        const token = ++attachToken;
        set({
          crawlId,
          sectionId: initial,
          trail: [],
          findingFocus: null,
          typeFilter: "all",
          search: "",
          sort: [],
          selected: null,
        });
        try {
          const [sections, typeFilters] = await Promise.all([api.sections(), api.typeFilters()]);
          if (token !== attachToken) return;
          set({ sections, typeFilters });
        } catch (e) {
          if (token === attachToken) set({ error: errorText(e) });
          return;
        }
        const onProgress = (id: CrawlID) => {
          if (id !== get().crawlId) return;
          refreshRows();
          refreshCounts();
        };
        // Rows change while pages arrive, and again when the analysis
        // pass ends (inlinks, duplicates, findings) without new pages.
        unsubscribe = [api.onChanged((d) => onProgress(d.id)), api.onState((s) => onProgress(s.id))];
        requery();
        void loadFields();
        void get().refreshCounts();
      },

      detach() {
        attachToken++;
        for (const u of unsubscribe) u();
        unsubscribe = [];
        refreshRows.cancel();
        refreshCounts.cancel();
        cache.reset();
        set({ crawlId: null, total: -1, counts: {}, columns: [], version: get().version + 1 });
      },

      open(id) {
        if (id === get().sectionId) return;
        const entry: TrailEntry = { sectionId: get().sectionId, selected: get().selected };
        const trail = [...get().trail.slice(-19), entry];
        get().setSection(id); // starts a fresh trail, so set ours after
        set({ trail });
      },

      back() {
        const trail = get().trail;
        const entry = trail[trail.length - 1];
        if (!entry) return;
        get().setSection(entry.sectionId);
        set({ trail: trail.slice(0, -1), selected: entry.selected });
        // The grid reloaded without its selection; the inspector reads the URL.
      },

      setSection(id) {
        if (id === get().sectionId) return;
        set({ trail: [] });
        const prev = section();
        const next = get().sections.find((s) => s.id === id);
        // The page screens (comparison, agent view) work on the selected
        // URL: keep it when moving to or between them.
        const keep = next && (next.screen === "compare" || next.screen === "agent");
        const selected = keep ? get().selected : null;
        set({ sectionId: id, sort: [], typeFilter: "all", search: "" });
        if (next?.screen === "grid" || prev?.screen === "grid") requery();
        if (keep) set({ selected });
        void loadFields();
      },

      focusFinding(id) {
        set({ findingFocus: id });
      },

      focus(url) {
        set({ selected: { index: -1, url } });
      },

      setTypeFilter(id) {
        set({ typeFilter: id });
        requery();
      },

      setSearch(s) {
        set({ search: s });
        requery();
      },

      toggleSort(field) {
        const cur = get().sort[0];
        let sort: Sort[];
        if (!cur || cur.field !== field) sort = [{ field }];
        else if (!cur.desc) sort = [{ field, desc: true }];
        else sort = [];
        set({ sort });
        requery();
      },

      setColumns(fields) {
        const sec = section();
        if (!sec) return;
        set({ chosen: { ...get().chosen, [sec.id]: fields } });
        requery();
      },

      ensureRange(first, last) {
        // A window never asks for more rows than the cache keeps: if the
        // layout ever gives the grid an unbounded height, it still holds
        // only a window.
        lastRange = [first, Math.min(last, first + cache.blockSize * (cache.maxBlocks - 1) - 1)];
        load();
      },

      refresh() {
        refreshRows();
      },

      async refreshCounts() {
        const id = get().crawlId;
        if (!id) return;
        try {
          const list = await api.counts(id);
          const counts: Record<string, number> = {};
          for (const c of list) counts[c.id] = c.count;
          if (get().crawlId === id) set({ counts });
        } catch {
          // Counts are a convenience; the grid itself reports errors.
        }
      },

      select(index) {
        const row = cache.row(index);
        const col = get().inspectColumn;
        const url = row && col >= 0 ? (row[col] ?? null) : null;
        set({ selected: { index, url } });
      },

      row(index) {
        return cache.row(index);
      },

      section,

      scrollRows() {
        return scrollableRows(get().total, geometry.rowHeight);
      },
    };
  });
}

export type GridStore = ReturnType<typeof createGridStore>;
