// SPDX-License-Identifier: Apache-2.0
import { act, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi, makeSection } from "../test/fakeApi";
import { Nav } from "../workspace/Nav";
import { crawlerTree } from "./crawlerArea";

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

describe("Crawler tree and the navigation it replaces", () => {
  it("lists the same groups, labels and counts as Nav does for the same sections", async () => {
    const api = new FakeApi();
    api.sectionsList = [
      makeSection({ id: "overview", label: "Overview", group: "overview" }),
      makeSection({ id: "all", label: "All URLs", group: "crawl" }),
      makeSection({ id: "external", label: "External", group: "crawl" }),
      makeSection({ id: "issues", label: "Issues", group: "analysis" }),
      makeSection({ id: "compare", label: "Raw vs rendered", group: "page" }),
    ];
    api.countsOverride = [
      { id: "all", count: 1200 },
      { id: "external", count: 0 },
      { id: "issues", count: -1 },
    ];
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <Nav />
      </StoresProvider>,
    );
    await act(() => grid.getState().attach("c1"));
    await tick();
    const { sections, counts } = grid.getState();
    expect(counts).toEqual({ all: 1200, external: 0, issues: -1 });
    const tree = crawlerTree({ sections, counts });

    const nav = screen.getByRole("navigation", { name: "Views" });
    const shown = within(nav)
      .getAllByRole("button")
      .map((b) => b.textContent);
    const expected = tree
      .flatMap((g) => g.items)
      .map((i) => `${i.label}${i.count === undefined ? "" : i.count.toLocaleString("en-US")}`);
    expect(shown).toEqual(expected);
    // Each group's list holds the items of that group.
    const lists = within(nav).getAllByRole("list");
    expect(lists.map((l) => within(l).getAllByRole("button").length)).toEqual(tree.map((g) => g.items.length));
    expect(
      within(nav)
        .getAllByRole("heading")
        .map((h) => h.textContent),
    ).toEqual(tree.filter((g) => g.title).map((g) => g.title));
  });
});
