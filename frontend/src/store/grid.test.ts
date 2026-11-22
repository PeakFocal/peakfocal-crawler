// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { GridRequest } from "../api/types";
import { BLOCK_SIZE, MAX_BLOCKS } from "../grid/windowing";
import { FakeApi, windowFor } from "../test/fakeApi";
import { createGridStore, REFRESH_MS } from "./grid";

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("grid store", () => {
  let api: FakeApi;
  beforeEach(() => {
    api = new FakeApi();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("asks Go for the first block with a count when attached", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    const rows = api.callsOf("rows").map((c) => c.args[0] as GridRequest);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ crawl_id: "c1", section: "all", offset: 0, limit: BLOCK_SIZE, count_total: true });
    expect(g.getState().total).toBe(1000);
    expect(g.getState().row(5)).toEqual(["https://site.test/p/5"]);
    expect(api.callsOf("counts")).toHaveLength(1);
  });

  it("holds only the window: scrolling far fetches the visible blocks and drops the rest", async () => {
    api.total = 1_000_000;
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    for (let first = 0; first < 20_000; first += 1_000) {
      g.getState().ensureRange(first, first + 40);
      await flush();
    }
    const offsets = api.callsOf("rows").map((c) => (c.args[0] as GridRequest).offset);
    expect(offsets).toContain(19_000);
    expect(offsets, "rows between viewed positions are never fetched").not.toContain(5_000 + BLOCK_SIZE);
    expect(api.callsOf("rows").filter((c) => (c.args[0] as GridRequest).count_total)).toHaveLength(1);
    expect(g.getState().row(19_010)).toEqual(["https://site.test/p/19010"]);
    expect(g.getState().row(0), "far rows were dropped").toBeUndefined();
    let held = 0;
    for (let i = 0; i < 1_000_000; i += BLOCK_SIZE) if (g.getState().row(i)) held++;
    expect(held).toBeLessThanOrEqual(MAX_BLOCKS);
  });

  it("re-queries with a new count when the filter, sort or section changes", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    api.calls = [];
    g.getState().setSearch("/blog");
    await flush();
    g.getState().toggleSort("url");
    await flush();
    g.getState().setTypeFilter("html");
    await flush();
    g.getState().setSection("external");
    await flush();
    const reqs = api.callsOf("rows").map((c) => c.args[0] as GridRequest);
    expect(reqs.map((r) => r.count_total)).toEqual([true, true, true, true]);
    expect(reqs[0]).toMatchObject({ search: "/blog", sort: [] });
    expect(reqs[1]).toMatchObject({ search: "/blog", sort: [{ field: "url" }] });
    expect(reqs[2]).toMatchObject({ type_filter: "html" });
    expect(reqs[3]).toMatchObject({ section: "external", search: "", sort: [], type_filter: "" });
    g.getState().toggleSort("url");
    g.getState().toggleSort("url");
    expect(g.getState().sort, "ascending, descending, then off").toEqual([{ field: "url", desc: true }]);
  });

  it("drops answers that arrive after the query changed", async () => {
    const pending: ((w: ReturnType<typeof windowFor>) => void)[] = [];
    api.rowsHandler = (req) => new Promise((resolve) => pending.push(() => resolve(windowFor(req, 1000))));
    const g = createGridStore(api);
    await g.getState().attach("c1");
    g.getState().setSearch("x");
    expect(pending).toHaveLength(2);
    pending[0]?.(windowFor({ offset: 0, limit: 100 } as GridRequest, 1000));
    await flush();
    expect(g.getState().row(0), "the old query's rows are not shown").toBeUndefined();
    pending[1]?.(windowFor({ offset: 0, limit: 100 } as GridRequest, 1000));
    await flush();
    expect(g.getState().row(0)).toEqual(["https://site.test/p/0"]);
  });

  it("re-queries on crawl progress at most once per interval", async () => {
    vi.useFakeTimers();
    const g = createGridStore(api);
    const attached = g.getState().attach("c1");
    await vi.runOnlyPendingTimersAsync();
    await attached;
    api.calls = [];
    for (let i = 0; i < 50; i++) {
      api.fireChanged({ id: "c1", discovered: i, done: i, findings: 0 });
      await vi.advanceTimersByTimeAsync(20);
    }
    // 50 events over one second: the first runs at once, the rest fold
    // into one trailing re-query.
    expect(api.callsOf("rows").length).toBeLessThanOrEqual(2);
    await vi.advanceTimersByTimeAsync(REFRESH_MS * 3);
    expect(api.callsOf("rows").length).toBeLessThanOrEqual(3);
    api.fireChanged({ id: "other", discovered: 1, done: 1, findings: 0 });
    await vi.advanceTimersByTimeAsync(REFRESH_MS * 2);
    const n = api.callsOf("rows").length;
    expect(n, "events of another crawl are ignored").toBeLessThanOrEqual(3);
  });

  it("never asks for more than the cache holds, whatever range is visible", async () => {
    api.total = 100_000;
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    api.calls = [];
    g.getState().ensureRange(0, 99_999);
    await flush();
    expect(api.callsOf("rows").length).toBeLessThan(MAX_BLOCKS);
    expect(g.getState().row(0)).toEqual(["https://site.test/p/0"]);
  });

  it("re-queries when the crawl's state changes (the analysis pass fills columns)", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    api.calls = [];
    api.fireState({ id: "c1", from: "analysing" as never, to: "complete" as never });
    await flush();
    expect(api.callsOf("rows")).toHaveLength(1);
    expect(api.callsOf("counts")).toHaveLength(1);
  });

  it("ignores an attach overtaken by a newer one or a detach", async () => {
    vi.useFakeTimers();
    const g = createGridStore(api);
    const first = g.getState().attach("c1");
    const second = g.getState().attach("c1");
    await vi.runOnlyPendingTimersAsync();
    await Promise.all([first, second]);
    api.calls = [];
    api.fireChanged({ id: "c1", discovered: 1, done: 1, findings: 0 });
    await vi.advanceTimersByTimeAsync(10);
    expect(api.callsOf("rows"), "one listener, not two").toHaveLength(1);
    const third = g.getState().attach("c1");
    g.getState().detach();
    await third;
    api.calls = [];
    api.fireChanged({ id: "c1", discovered: 2, done: 2, findings: 0 });
    await vi.advanceTimersByTimeAsync(REFRESH_MS * 2);
    expect(api.callsOf("rows"), "a detached store does not listen").toHaveLength(0);
  });

  it("fills in the URL of a row selected before its block arrived", async () => {
    api.total = 10_000;
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    g.getState().select(5_000);
    expect(g.getState().selected).toEqual({ index: 5_000, url: null });
    g.getState().ensureRange(4_990, 5_020);
    await flush();
    expect(g.getState().selected).toEqual({ index: 5_000, url: "https://site.test/p/5000" });
  });

  it("selects a row by its page URL", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    g.getState().select(7);
    expect(g.getState().selected).toEqual({ index: 7, url: "https://site.test/p/7" });
  });

  it("Back returns to the view a drill-in came from, with its selection; the side list starts afresh", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    g.getState().select(3);
    const picked = g.getState().selected;
    g.getState().open("external");
    expect(g.getState().sectionId).toBe("external");
    expect(g.getState().trail).toHaveLength(1);
    g.getState().back();
    expect(g.getState().sectionId).toBe("all");
    expect(g.getState().selected).toEqual(picked);
    expect(g.getState().trail).toEqual([]);
    g.getState().back(); // nothing to go back to: no change
    expect(g.getState().sectionId).toBe("all");
    g.getState().open("external");
    g.getState().setSection("all");
    expect(g.getState().trail, "side-list navigation clears the trail").toEqual([]);
  });

  it("opens on the section it is attached with, and starts on the URL list by default", async () => {
    const g = createGridStore(api);
    await g.getState().attach("c1", "overview");
    await flush();
    expect(g.getState().sectionId).toBe("overview");
    g.getState().detach();
    await g.getState().attach("c1");
    expect(g.getState().sectionId).toBe("all");
  });

  it("reports errors from Go", async () => {
    api.rowsHandler = async () => {
      throw new Error('invalid request: view urls has no field "nope"');
    };
    const g = createGridStore(api);
    await g.getState().attach("c1");
    await flush();
    expect(g.getState().error).toContain("no field");
  });
});
