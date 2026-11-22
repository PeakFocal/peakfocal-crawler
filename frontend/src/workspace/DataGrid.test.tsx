// SPDX-License-Identifier: Apache-2.0
import { act, render, screen } from "@testing-library/react";
import { beforeAll, describe, expect, it } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi } from "../test/fakeApi";
import { DataGrid } from "./DataGrid";

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

// jsdom has no layout: give elements a size so the virtualiser has a
// viewport.
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => 1200 });
});

describe("DataGrid", () => {
  it("renders only the visible window and keeps rows on screen across refreshes", async () => {
    const api = new FakeApi();
    api.total = 100_000;
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <DataGrid />
      </StoresProvider>,
    );
    await act(() => grid.getState().attach("c1"));
    await tick();
    await tick();
    act(() => {
      screen.getByTestId("grid-scroll").dispatchEvent(new Event("scroll"));
    });
    await tick();
    await tick();
    expect(screen.getByText("https://site.test/p/0")).toBeTruthy();
    const rendered = document.querySelectorAll("tbody tr").length;
    expect(rendered).toBeGreaterThan(5);
    expect(rendered).toBeLessThan(200);
    // Crawl progress re-queries the window; the rows stay.
    for (let i = 0; i < 3; i++) {
      act(() => api.fireChanged({ id: "c1", discovered: i, done: i, findings: 0 }));
      await act(() => new Promise((r) => setTimeout(r, 1100)));
      await tick();
      expect(screen.getByText("https://site.test/p/0")).toBeTruthy();
    }
  }, 10_000);
});
