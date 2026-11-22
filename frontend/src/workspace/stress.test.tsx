// SPDX-License-Identifier: Apache-2.0
import { act, render, screen } from "@testing-library/react";
import { beforeAll, describe, expect, it } from "vitest";
import type { GridRequest } from "../api/types";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi, windowFor } from "../test/fakeApi";
import { DataGrid } from "./DataGrid";

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => 1200 });
});

const wait = (ms: number) => act(() => new Promise((r) => setTimeout(r, ms)));

describe("DataGrid under a running crawl", () => {
  it("still shows rows after slow answers and many change events", async () => {
    const api = new FakeApi();
    let total = 50;
    // Answers take longer than the gap between change events, in a fixed
    // pattern, so some arrive after a newer request was made.
    const latencies = [150, 420, 260, 330];
    let n = 0;
    api.rowsHandler = (req: GridRequest) =>
      new Promise((resolve) => setTimeout(() => resolve(windowFor(req, total)), latencies[n++ % latencies.length]));
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <DataGrid />
      </StoresProvider>,
    );
    await act(() => grid.getState().attach("c1"));
    for (let i = 0; i < 8; i++) {
      total += 200;
      act(() => api.fireChanged({ id: "c1", discovered: total, done: total, findings: i }));
      await wait(250);
    }
    await wait(1600);
    expect(screen.getByText("https://site.test/p/0")).toBeTruthy();
  }, 20_000);
});
