// SPDX-License-Identifier: Apache-2.0
// The shell of this app as it ships: the Crawler is the only area, so the rail holds it and the locked item.

import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, describe, expect, it } from "vitest";
import { App } from "../App";
import { brand } from "../generated/brand";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";

beforeAll(() => {
  // The resizable panels observe their size; jsdom has no layout.
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => 1200 });
});

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

function sections() {
  return [
    makeSection({ id: "overview", label: "Overview", group: "overview", screen: "overview" }),
    makeSection({ id: "all", label: "All URLs", group: "crawl" }),
    makeSection({ id: "external", label: "External", group: "crawl" }),
    makeSection({ id: "issues", label: "Issues", group: "analysis", screen: "findings" }),
    makeSection({ id: "compare", label: "Raw vs rendered", group: "page", screen: "compare" }),
  ];
}

async function open(ui: "workspace" | "app" = "workspace") {
  const api = new FakeApi();
  api.sectionsList = sections();
  const app = createAppStore(api);
  const grid = createGridStore(api);
  const shell = createShellStore();
  if (ui === "app") await act(() => app.getState().init());
  app.setState({ crawl: makeStatus({ state: "running" as never }), screen: "workspace" });
  render(
    <StoresProvider stores={{ api, app, grid, shell }}>
      {ui === "app" ? <App minSplashMs={0} /> : <Workspace />}
    </StoresProvider>,
  );
  await tick();
  await tick();
  return { api, app, grid, shell };
}

describe("the shell with one area", () => {
  it("has the rail, and the column has the Crawler tree with the open section marked", async () => {
    await open();
    expect(screen.getByRole("navigation", { name: "Areas" })).toBeTruthy();
    const column = screen.getByRole("navigation", { name: "Crawler" });
    expect(
      within(column)
        .getByRole("button", { name: /All URLs/ })
        .getAttribute("aria-current"),
    ).toBe("page");
    expect(
      within(column)
        .getByRole("button", { name: /Issues/ })
        .getAttribute("aria-current"),
    ).toBeNull();
    expect(
      within(column)
        .getAllByRole("heading")
        .map((h) => h.textContent),
    ).toEqual(["Crawl data", "Analysis", "Selected page"]);
  });

  it("choosing an item selects that section", async () => {
    const { grid } = await open();
    fireEvent.click(
      within(screen.getByRole("navigation", { name: "Crawler" })).getByRole("button", { name: /External/ }),
    );
    expect(grid.getState().sectionId).toBe("external");
  });

  it("collapses the column with the rail's button and shows it again", async () => {
    const { shell } = await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.click(within(rail).getByRole("button", { name: "Collapse" }));
    expect(shell.getState().columnState).toBe("collapsed");
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    fireEvent.click(within(rail).getByRole("button", { name: "Expand" }));
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
  });

  it("the logo goes home: it closes the crawl and shows the start screen, from any area", async () => {
    const { api, app } = await open();
    fireEvent.click(screen.getByRole("button", { name: new RegExp(`^${brand.name}, close the crawl`) }));
    await tick();
    expect(api.callsOf("close")).toHaveLength(1);
    expect(app.getState().screen).toBe("start");
    expect(app.getState().crawl).toBeNull();
  });

  it("keeps the logo and the crawl controls in the top bar", async () => {
    await open();
    expect(screen.getByText("Start URL")).toBeTruthy();
    expect(screen.getByRole("button", { name: /Pause/ })).toBeTruthy();
  });

  it("every View-menu action selects its section", async () => {
    const { api, grid } = await open("app");
    const cases: [string, string][] = [
      ["view_overview", "overview"],
      ["view_urls", "all"],
      ["view_issues", "issues"],
      ["view_compare", "compare"],
    ];
    for (const [action, id] of cases) {
      act(() => api.fireMenu({ action }));
      expect(grid.getState().sectionId).toBe(id);
    }
  });
});
