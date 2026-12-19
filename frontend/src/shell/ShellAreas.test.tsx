// SPDX-License-Identifier: Apache-2.0
// The shell with a second area registered, as a build that extends the app has it.

import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { Settings, Sparkles } from "lucide-react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { App } from "../App";
import { brand } from "../generated/brand";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";
import { type Area, registerAreas } from "./areas";

const select = vi.fn();

const extra: Area[] = [
  {
    id: "today",
    label: "Today",
    icon: Sparkles,
    order: 10,
    position: "main",
    firstRoute: "inbox",
    tree: () => [
      { id: "inbox", title: "Inbox", items: [{ id: "needs", label: "Needs you", count: 3 }] },
      { id: "act", title: "Activity", items: [{ id: "running", label: "Running" }] },
    ],
    select,
  },
  {
    id: "settings",
    label: "Settings",
    icon: Settings,
    order: 1,
    position: "bottom",
    firstRoute: "site",
    tree: () => [{ id: "site", title: "Site", items: [{ id: "setup", label: "Setup" }] }],
  },
];
registerAreas(extra);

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

async function open(ui: "workspace" | "app" = "workspace") {
  const api = new FakeApi();
  api.sectionsList = [
    makeSection({ id: "overview", label: "Overview", group: "overview", screen: "overview" }),
    makeSection({ id: "all", label: "All URLs", group: "crawl" }),
    makeSection({ id: "issues", label: "Issues", group: "analysis", screen: "findings" }),
  ];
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

describe("the shell with a second area", () => {
  it("draws the rail: main areas in order, then the bottom area, then Collapse, with the open one marked", async () => {
    await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    expect(
      within(rail)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Crawler", "Today", "Settings", "Collapse"]);
    expect(within(rail).getByRole("button", { name: "Crawler" }).getAttribute("aria-current")).toBe("true");
    expect(within(rail).getByRole("button", { name: "Today" }).getAttribute("aria-current")).toBeNull();
  });

  it("opening an area shows its column, and choosing its items calls the area", async () => {
    await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.click(within(rail).getByRole("button", { name: "Today" }));
    const column = screen.getByRole("navigation", { name: "Today" });
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    expect(
      within(column)
        .getAllByRole("heading")
        .map((h) => h.textContent),
    ).toEqual(["Inbox", "Activity"]);
    expect(within(column).getByRole("button", { name: /Needs you/ }).textContent).toContain("3");
    // No Collapse button inside the column: the rail has one.
    expect(within(column).queryByRole("button", { name: "Collapse" })).toBeNull();
    fireEvent.click(within(column).getByRole("button", { name: /Running/ }));
    expect(select).toHaveBeenCalledWith("running");
    fireEvent.click(within(rail).getByRole("button", { name: "Crawler" }));
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
  });

  it("the crawl controls show only while the Crawler area is open", async () => {
    await open();
    expect(screen.getByText("Start URL")).toBeTruthy();
    fireEvent.click(within(screen.getByRole("navigation", { name: "Areas" })).getByRole("button", { name: "Today" }));
    expect(screen.queryByText("Start URL")).toBeNull();
    expect(screen.queryByRole("button", { name: /Pause/ })).toBeNull();
    expect(screen.getByText(brand.name)).toBeTruthy();
  });

  it("the Collapse button on the rail hides the column and reads Expand", async () => {
    const { shell } = await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.click(within(rail).getByRole("button", { name: "Collapse" }));
    expect(shell.getState().columnState).toBe("collapsed");
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    fireEvent.click(within(rail).getByRole("button", { name: "Expand" }));
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
  });

  it("the order in the document is rail, column, then page", async () => {
    await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    const column = screen.getByRole("navigation", { name: "Crawler" });
    const page = document.querySelector("#grid") ?? screen.getByText("https://site.test/p/0");
    expect(rail.compareDocumentPosition(column) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(column.compareDocumentPosition(page) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("a View-menu action returns to the Crawler area and selects its section", async () => {
    const { api, grid, shell } = await open("app");
    fireEvent.click(within(screen.getByRole("navigation", { name: "Areas" })).getByRole("button", { name: "Today" }));
    expect(shell.getState().areaId).toBe("today");
    act(() => api.fireMenu({ action: "view_issues" }));
    expect(shell.getState().areaId).toBe("crawler");
    expect(grid.getState().sectionId).toBe("issues");
  });

  it("the registry is closed once the shell has rendered", async () => {
    await open();
    expect(() => registerAreas([{ ...(extra[0] as Area), id: "late" }])).toThrow(/before the first render/);
  });
});
