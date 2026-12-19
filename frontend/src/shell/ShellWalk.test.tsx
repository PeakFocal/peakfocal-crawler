// SPDX-License-Identifier: Apache-2.0
// A fake area of a wrapping build, walked through: select it, choose items, collapse, peek, come back.

import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { Sparkles } from "lucide-react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";
import { registerAreas } from "./areas";

const select = vi.fn();

registerAreas([
  {
    id: "today",
    label: "Today",
    icon: Sparkles,
    order: 10,
    position: "main",
    firstRoute: "inbox",
    tree: () => [
      {
        id: "g",
        title: "Work",
        items: [
          { id: "inbox", label: "Inbox" },
          { id: "done", label: "Done" },
        ],
      },
    ],
    select,
    page: ({ itemId }) => <div data-testid="today-page">page:{itemId}</div>,
    topBar: () => <button type="button">Today action</button>,
  },
  { id: "bare", label: "Bare", icon: Sparkles, order: 20, position: "main", firstRoute: "x", tree: () => [] },
]);

beforeAll(() => {
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => 1400 });
});

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

async function open() {
  const api = new FakeApi();
  api.sectionsList = [
    makeSection({ id: "overview", label: "Overview", group: "overview", screen: "overview" }),
    makeSection({ id: "all", label: "All URLs", group: "crawl" }),
  ];
  const app = createAppStore(api);
  const grid = createGridStore(api);
  const shell = createShellStore();
  app.setState({ crawl: makeStatus({ state: "running" as never }), screen: "workspace" });
  render(
    <StoresProvider stores={{ api, app, grid, shell }}>
      <Workspace />
    </StoresProvider>,
  );
  await tick();
  await tick();
  return { grid, shell };
}

const rail = () => screen.getByRole("navigation", { name: "Areas" });

describe("a registered area, from the rail to the page", () => {
  it("opens at its first item, shows its page and top-bar slot, and the crawl controls leave", async () => {
    const { shell } = await open();
    expect(screen.queryByTestId("today-page")).toBeNull();
    expect(screen.getByText("Start URL")).toBeTruthy();
    fireEvent.click(within(rail()).getByRole("button", { name: "Today" }));
    expect(select).toHaveBeenLastCalledWith("inbox");
    expect(screen.getByTestId("today-page").textContent).toBe("page:inbox");
    expect(screen.getByRole("button", { name: "Today action" })).toBeTruthy();
    expect(screen.queryByText("Start URL")).toBeNull();
    const column = screen.getByRole("navigation", { name: "Today" });
    expect(within(column).getByRole("button", { name: "Inbox" }).getAttribute("aria-current")).toBe("page");
    expect(shell.getState().areaId).toBe("today");
  });

  it("choosing an item changes the page and the marked item, and the area remembers it", async () => {
    await open();
    fireEvent.click(within(rail()).getByRole("button", { name: "Today" }));
    fireEvent.click(within(screen.getByRole("navigation", { name: "Today" })).getByRole("button", { name: "Done" }));
    expect(select).toHaveBeenLastCalledWith("done");
    expect(screen.getByTestId("today-page").textContent).toBe("page:done");
    expect(
      within(screen.getByRole("navigation", { name: "Today" }))
        .getByRole("button", { name: "Done" })
        .getAttribute("aria-current"),
    ).toBe("page");
    // Back to the Crawler and again to Today: it opens where it was left.
    fireEvent.click(within(rail()).getByRole("button", { name: "Crawler" }));
    expect(screen.queryByTestId("today-page")).toBeNull();
    expect(screen.getByText("Start URL")).toBeTruthy();
    fireEvent.click(within(rail()).getByRole("button", { name: "Today" }));
    expect(select).toHaveBeenLastCalledWith("done");
    expect(screen.getByTestId("today-page").textContent).toBe("page:done");
  });

  it("collapsed: the breadcrumb names the item, a peek of the Crawler leads back to it", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    fireEvent.click(within(rail()).getByRole("button", { name: "Today" }));
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true })));
    expect(screen.queryByRole("navigation", { name: "Today" })).toBeNull();
    expect(screen.getByRole("navigation", { name: "Breadcrumb" }).textContent?.replace(/\s+/g, " ").trim()).toBe(
      "Today › Work › Inbox",
    );
    fireEvent.pointerEnter(within(rail()).getByRole("button", { name: "Crawler" }));
    const peek = screen.getByRole("complementary", { name: "Second column" });
    fireEvent.click(within(peek).getByRole("button", { name: /All URLs/ }));
    expect(shell.getState().areaId).toBe("crawler");
    expect(grid.getState().sectionId).toBe("all");
    expect(screen.queryByTestId("today-page")).toBeNull();
    expect(screen.queryByRole("complementary")).toBeNull();
    expect(screen.getByText("Start URL")).toBeTruthy();
  });

  it("an area with no page shows an empty page, not the Crawler's screens", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    expect(screen.getByTestId("grid-scroll")).toBeTruthy();
    fireEvent.click(within(rail()).getByRole("button", { name: "Bare" }));
    expect(screen.queryByTestId("grid-scroll")).toBeNull();
    expect(screen.queryByTestId("today-page")).toBeNull();
    expect(shell.getState().areaId).toBe("bare");
  });

  it("an area id that is not registered counts as the Crawler everywhere", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    act(() => shell.getState().selectArea("gone"));
    expect(screen.getByTestId("grid-scroll")).toBeTruthy();
    expect(screen.getByText("Start URL")).toBeTruthy();
    expect(within(rail()).getByRole("button", { name: "Crawler" }).getAttribute("aria-current")).toBe("true");
  });

  it("a peek of the Crawler marks no section while another area is open", async () => {
    const { grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    fireEvent.click(within(rail()).getByRole("button", { name: "Today" }));
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true })));
    fireEvent.pointerEnter(within(rail()).getByRole("button", { name: "Crawler" }));
    const peek = screen.getByRole("complementary", { name: "Second column" });
    expect(
      within(peek)
        .queryAllByRole("button")
        .filter((b) => b.getAttribute("aria-current") === "page"),
    ).toHaveLength(0);
  });

  it("Alt+Left goes back only in the Crawler area", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    const back = vi.spyOn(grid.getState(), "back");
    act(() => shell.getState().selectArea("today"));
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", altKey: true })));
    expect(back).not.toHaveBeenCalled();
    act(() => shell.getState().selectArea("crawler"));
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", altKey: true })));
    expect(back).toHaveBeenCalledTimes(1);
  });
});
