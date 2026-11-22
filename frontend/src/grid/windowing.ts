// SPDX-License-Identifier: Apache-2.0
// The grid's window of rows (ADR 0007). The service sorts, filters and
// pages; the interface asks for fixed-size blocks of rows around what is
// visible and keeps at most a few of them. Nothing here knows about
// React or the API, so it is tested on its own.

/** Rows per request. */
export const BLOCK_SIZE = 100;
/** Blocks kept in memory: at most BLOCK_SIZE * MAX_BLOCKS rows. */
export const MAX_BLOCKS = 6;
/**
 * Tallest scroll area the grid creates. WebKit and Chromium lay out
 * elements up to about 33.5 million pixels; staying below keeps the
 * scrollbar exact. Longer lists scroll up to the cap and the grid says so.
 */
export const MAX_SCROLL_PX = 32_000_000;

export type Cells = (string | null)[];

/** Rows the scroll area can hold at a given row height. */
export function scrollableRows(total: number, rowHeight: number): number {
  if (total <= 0) return 0;
  return Math.min(total, Math.floor(MAX_SCROLL_PX / rowHeight));
}

/** Block indices covering rows first..last (inclusive). */
export function blocksFor(first: number, last: number, blockSize = BLOCK_SIZE): number[] {
  if (last < first || last < 0) return [];
  const a = Math.floor(Math.max(0, first) / blockSize);
  const b = Math.floor(last / blockSize);
  const out: number[] = [];
  for (let i = a; i <= b; i++) out.push(i);
  return out;
}

interface Block {
  generation: number;
  rows: Cells[];
}

/**
 * WindowCache holds the blocks of one query. A generation identifies the
 * data a block came from: refresh() starts a new one, so answers to
 * requests made before arrive stale and are dropped, while the rows on
 * screen stay until fresh ones replace them. reset() also forgets every
 * block (the query itself changed).
 */
export class WindowCache {
  readonly blockSize: number;
  readonly maxBlocks: number;
  private blocks = new Map<number, Block>();
  private pending = new Set<string>();
  private gen = 0;

  constructor(blockSize = BLOCK_SIZE, maxBlocks = MAX_BLOCKS) {
    this.blockSize = blockSize;
    this.maxBlocks = maxBlocks;
  }

  get generation(): number {
    return this.gen;
  }

  /** New data generation; rows stay visible until replaced. */
  refresh(): number {
    this.gen++;
    this.pending.clear();
    return this.gen;
  }

  /** New query: forget everything. */
  reset(): number {
    this.blocks.clear();
    return this.refresh();
  }

  /** Blocks of first..last that need a request now (marked pending). */
  claim(first: number, last: number): number[] {
    const out: number[] = [];
    for (const b of blocksFor(first, last, this.blockSize)) {
      const have = this.blocks.get(b);
      const key = `${this.gen}:${b}`;
      if ((have && have.generation === this.gen) || this.pending.has(key)) continue;
      this.pending.add(key);
      out.push(b);
    }
    return out;
  }

  /**
   * Stores an answer. It returns false, and stores nothing, when the
   * answer belongs to an older generation.
   */
  put(block: number, generation: number, rows: Cells[], centre: number): boolean {
    this.pending.delete(`${generation}:${block}`);
    if (generation !== this.gen) return false;
    this.blocks.set(block, { generation, rows });
    this.evict(Math.floor(centre / this.blockSize));
    return true;
  }

  /** Forgets a failed request so it can be made again. */
  fail(block: number, generation: number): void {
    this.pending.delete(`${generation}:${block}`);
  }

  /** Drops the blocks farthest from the centre block beyond maxBlocks. */
  private evict(centreBlock: number): void {
    if (this.blocks.size <= this.maxBlocks) return;
    const order = [...this.blocks.keys()].sort((a, b) => Math.abs(b - centreBlock) - Math.abs(a - centreBlock));
    for (const b of order) {
      if (this.blocks.size <= this.maxBlocks) break;
      this.blocks.delete(b);
    }
  }

  /** The row at an index, if held (possibly from an older generation). */
  row(index: number): Cells | undefined {
    const b = this.blocks.get(Math.floor(index / this.blockSize));
    return b?.rows[index % this.blockSize];
  }

  /** Number of rows held. */
  get size(): number {
    let n = 0;
    for (const b of this.blocks.values()) n += b.rows.length;
    return n;
  }

  heldBlocks(): number[] {
    return [...this.blocks.keys()].sort((a, b) => a - b);
  }
}

/**
 * throttle calls f at most once per interval: the first call runs at
 * once, later ones within the interval are folded into one trailing call.
 */
export function throttle(f: () => void, interval: number): { (): void; cancel(): void } {
  let last = Number.NEGATIVE_INFINITY;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const run = () => {
    timer = undefined;
    last = Date.now();
    f();
  };
  const t = () => {
    const wait = last + interval - Date.now();
    if (wait <= 0 && timer === undefined) {
      run();
    } else if (timer === undefined) {
      timer = setTimeout(run, Math.max(0, wait));
    }
  };
  t.cancel = () => {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
  };
  return t;
}
