// SPDX-License-Identifier: Apache-2.0
// The grid frame-rate harness: the app's GridPane and its store against a
// fake back end that answers windows of a 1,000,000-row crawl after a set
// delay (?latency=ms, the Go window times measured in TestGridScale), in a
// 1440x900 frame. window.runBench drives the scroll area from
// requestAnimationFrame and reports frame times and how long rows stay
// placeholders. internal/desktop's chrome-tagged TestGridFrameRate runs it
// in headless Chromium.

import "@fontsource-variable/inter";
import "@fontsource-variable/jetbrains-mono";
import "./bench.css";

import { createRoot } from "react-dom/client";
import type { Column, GridRequest, GridWindow } from "../src/api/types";
import { createAppStore } from "../src/store/app";
import { StoresProvider } from "../src/store/context";
import { createGridStore } from "../src/store/grid";
import { FakeApi, makeStatus } from "../src/test/fakeApi";
import { GridPane } from "../src/workspace/GridPane";

const ROWS = 1_000_000;
const params = new URLSearchParams(location.search);
const latency = Number(params.get("latency") ?? "0");

const columns: Column[] = [
  { name: "url", type: "string" },
  { name: "status_code", type: "int" },
  { name: "title", type: "string" },
  { name: "title_length", type: "int" },
  { name: "indexability_reason", type: "string" },
  { name: "depth", type: "int" },
  { name: "inlinks", type: "int" },
  { name: "response_ms", type: "int" },
  { name: "content_length", type: "int" },
] as Column[];

function window1M(req: GridRequest): GridWindow {
  const n = Math.max(0, Math.min(req.limit, ROWS - req.offset));
  const rows = Array.from({ length: n }, (_, i) => {
    const r = req.offset + i;
    return {
      cells: [
        `https://scale.test/section-${r % 97}/page-${r}`,
        r % 50 === 0 ? "404" : "200",
        `Page ${(r * 7919) % 1000003} about widgets`,
        String(20 + (r % 50)),
        r % 20 === 0 ? "redirected" : null,
        String(r % 12),
        String((r * 13) % 400),
        String((r * 31) % 2000),
        String(2000 + ((r * 7919) % 90000)),
      ],
    };
  });
  return {
    columns,
    rows,
    offset: req.offset,
    limit: req.limit,
    total: req.count_total ? ROWS : -1,
    has_more: req.offset + n < ROWS,
    inspect_column: 0,
  };
}

const api = new FakeApi();
api.total = ROWS;
api.rowsHandler = (req) => new Promise((resolve) => setTimeout(() => resolve(window1M(req)), latency));
const app = createAppStore(api);
app.setState({ crawl: makeStatus(), screen: "workspace", ready: true });
const grid = createGridStore(api);

const root = document.getElementById("root");
if (root) {
  root.style.width = "1440px";
  root.style.height = "900px";
  createRoot(root).render(
    <StoresProvider stores={{ api, app, grid }}>
      <div style={{ display: "flex", height: "900px", width: "1440px" }}>
        <GridPane />
      </div>
    </StoresProvider>,
  );
}
void grid.getState().attach("c1");

interface Result {
  frames: number;
  seconds: number;
  fps: number;
  p50: number;
  p95: number;
  p99: number;
  max: number;
  over20ms: number;
  over34ms: number;
  placeholderFrames: number;
  fillMs: number[];
}

function scroller(): HTMLElement {
  const el = document.querySelector<HTMLElement>("[data-testid=grid-scroll]");
  if (!el) throw new Error("no grid");
  return el;
}

/** Visible rows that are still placeholders (their block has not arrived). */
function placeholders(el: HTMLElement): number {
  const top = el.scrollTop;
  const bottom = top + el.clientHeight;
  let n = 0;
  for (const tr of el.querySelectorAll<HTMLTableRowElement>("tbody tr")) {
    const y = Number(tr.getAttribute("aria-rowindex") ?? "0") * 30 - 60;
    if (y + 30 < top || y > bottom) continue;
    if (tr.cells.length === 1) n++;
  }
  return n;
}

function percentile(xs: number[], p: number): number {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.min(s.length - 1, Math.floor((p / 100) * s.length))] ?? 0;
}

/**
 * mode "fling" scrolls step pixels every frame; "jumps" moves the scroll
 * position to a random place every interval ms and records how long the
 * visible rows stay placeholders.
 */
async function runBench(mode: "fling" | "jumps", seconds: number, step = 600, interval = 400): Promise<Result> {
  const el = scroller();
  el.scrollTop = 0;
  await new Promise((r) => setTimeout(r, 500));
  const dts: number[] = [];
  const fill: number[] = [];
  let phFrames = 0;
  let last = performance.now();
  const end = last + seconds * 1000;
  let nextJump = last;
  let jumpAt = -1;
  let dir = 1;
  await new Promise<void>((done) => {
    const frame = (t: number) => {
      dts.push(t - last);
      last = t;
      const ph = placeholders(el);
      if (ph > 0) phFrames++;
      if (mode === "fling") {
        if (el.scrollTop + el.clientHeight + step >= el.scrollHeight) dir = -1;
        if (el.scrollTop - step <= 0) dir = 1;
        el.scrollTop += dir * step;
      } else {
        if (jumpAt >= 0 && ph === 0) {
          fill.push(t - jumpAt);
          jumpAt = -1;
        }
        if (t >= nextJump && jumpAt < 0) {
          el.scrollTop = Math.floor(Math.random() * (el.scrollHeight - el.clientHeight));
          jumpAt = t;
          nextJump = t + interval;
        }
      }
      if (t < end) requestAnimationFrame(frame);
      else done();
    };
    requestAnimationFrame(frame);
  });
  dts.shift();
  const total = dts.reduce((a, b) => a + b, 0);
  return {
    frames: dts.length,
    seconds: total / 1000,
    fps: dts.length / (total / 1000),
    p50: percentile(dts, 50),
    p95: percentile(dts, 95),
    p99: percentile(dts, 99),
    max: Math.max(...dts),
    over20ms: dts.filter((d) => d > 20).length,
    over34ms: dts.filter((d) => d > 34).length,
    placeholderFrames: phFrames,
    fillMs: fill,
  };
}

/** Frame times with nothing changing, as a baseline of the browser's cadence. */
async function idle(seconds: number): Promise<Result> {
  const dts: number[] = [];
  let last = performance.now();
  const end = last + seconds * 1000;
  await new Promise<void>((done) => {
    const f = (t: number) => {
      dts.push(t - last);
      last = t;
      if (t < end) requestAnimationFrame(f);
      else done();
    };
    requestAnimationFrame(f);
  });
  dts.shift();
  const total = dts.reduce((a, b) => a + b, 0);
  return {
    frames: dts.length,
    seconds: total / 1000,
    fps: dts.length / (total / 1000),
    p50: percentile(dts, 50),
    p95: percentile(dts, 95),
    p99: percentile(dts, 99),
    max: Math.max(...dts),
    over20ms: dts.filter((d) => d > 20).length,
    over34ms: dts.filter((d) => d > 34).length,
    placeholderFrames: 0,
    fillMs: [],
  };
}

Object.assign(window, { runBench, idle, benchReady: () => document.querySelectorAll("tbody tr").length > 0 });
