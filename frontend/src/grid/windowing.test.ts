// SPDX-License-Identifier: Apache-2.0
import { afterEach, describe, expect, it, vi } from "vitest";
import { BLOCK_SIZE, blocksFor, MAX_BLOCKS, MAX_SCROLL_PX, scrollableRows, throttle, WindowCache } from "./windowing";

const rows = (block: number, n = BLOCK_SIZE) => Array.from({ length: n }, (_, i) => [`r${block * BLOCK_SIZE + i}`]);

describe("blocksFor", () => {
  it("covers the visible range with whole blocks", () => {
    expect(blocksFor(0, 0)).toEqual([0]);
    expect(blocksFor(0, 99)).toEqual([0]);
    expect(blocksFor(95, 105)).toEqual([0, 1]);
    expect(blocksFor(250, 420)).toEqual([2, 3, 4]);
  });
  it("is empty for an empty or inverted range", () => {
    expect(blocksFor(10, 5)).toEqual([]);
    expect(blocksFor(-5, -1)).toEqual([]);
  });
});

describe("scrollableRows", () => {
  it("is the total while it fits", () => {
    expect(scrollableRows(1_000_000, 28)).toBe(1_000_000);
    expect(scrollableRows(0, 28)).toBe(0);
    expect(scrollableRows(-1, 28)).toBe(0);
  });
  it("caps very long lists below the browser's element height limit", () => {
    expect(scrollableRows(5_000_000, 30) * 30).toBeLessThanOrEqual(MAX_SCROLL_PX);
  });
});

describe("WindowCache", () => {
  it("claims each missing block once", () => {
    const c = new WindowCache();
    expect(c.claim(0, 150)).toEqual([0, 1]);
    expect(c.claim(0, 150), "already requested").toEqual([]);
    expect(c.put(0, c.generation, rows(0), 0)).toBe(true);
    expect(c.claim(0, 250)).toEqual([2]);
    expect(c.row(42)).toEqual(["r42"]);
    expect(c.row(150)).toBeUndefined();
  });

  it("holds at most MAX_BLOCKS blocks, keeping those near the view", () => {
    const c = new WindowCache();
    for (let b = 0; b < 50; b++) {
      c.claim(b * BLOCK_SIZE, b * BLOCK_SIZE);
      c.put(b, c.generation, rows(b), b * BLOCK_SIZE);
    }
    expect(c.size).toBeLessThanOrEqual(MAX_BLOCKS * BLOCK_SIZE);
    expect(c.heldBlocks()).toEqual([44, 45, 46, 47, 48, 49]);
    expect(c.row(49 * BLOCK_SIZE)).toEqual([`r${49 * BLOCK_SIZE}`]);
    expect(c.row(0)).toBeUndefined();
  });

  it("drops answers to requests made before a refresh, but keeps showing old rows", () => {
    const c = new WindowCache();
    c.claim(0, 10);
    c.put(0, c.generation, rows(0), 0);
    const old = c.generation;
    c.claim(100, 110);
    c.refresh();
    expect(c.put(1, old, rows(1), 0), "stale answer").toBe(false);
    expect(c.row(100)).toBeUndefined();
    expect(c.row(5), "still shown until fresh rows arrive").toEqual(["r5"]);
    expect(c.claim(0, 10), "the shown block is fetched again").toEqual([0]);
    expect(c.put(0, c.generation, [["fresh"]], 0)).toBe(true);
    expect(c.row(0)).toEqual(["fresh"]);
  });

  it("forgets everything on reset", () => {
    const c = new WindowCache();
    c.claim(0, 10);
    c.put(0, c.generation, rows(0), 0);
    c.reset();
    expect(c.row(0)).toBeUndefined();
    expect(c.size).toBe(0);
  });

  it("lets a failed block be requested again", () => {
    const c = new WindowCache();
    expect(c.claim(0, 10)).toEqual([0]);
    c.fail(0, c.generation);
    expect(c.claim(0, 10)).toEqual([0]);
  });
});

describe("throttle", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("runs at once, then folds calls into one trailing call per interval", () => {
    vi.useFakeTimers();
    const f = vi.fn();
    const t = throttle(f, 1000);
    t();
    expect(f).toHaveBeenCalledTimes(1);
    for (let i = 0; i < 20; i++) {
      vi.advanceTimersByTime(40);
      t();
    }
    expect(f).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(1000);
    expect(f).toHaveBeenCalledTimes(2);
    vi.advanceTimersByTime(5000);
    expect(f, "no calls, no runs").toHaveBeenCalledTimes(2);
  });

  it("can be cancelled", () => {
    vi.useFakeTimers();
    const f = vi.fn();
    const t = throttle(f, 1000);
    t();
    t();
    t.cancel();
    vi.advanceTimersByTime(2000);
    expect(f).toHaveBeenCalledTimes(1);
  });
});
