// SPDX-License-Identifier: Apache-2.0
import { act, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi, makeSection } from "../test/fakeApi";
import { Column } from "./Column";
import { crawlerArea, crawlerTree } from "./crawlerArea";

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

describe("Column shows the Crawler tree", () => {
  it("lists the same groups, labels and counts as the tree does for the same sections", async () => {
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
        <Column area={crawlerArea} withCollapse={false} />
      </StoresProvider>,
    );
    await act(() => grid.getState().attach("c1"));
    await tick();
    const { sections, counts } = grid.getState();
    expect(counts).toEqual({ all: 1200, external: 0, issues: -1 });
    const tree = crawlerTree({ sections, counts });

    const nav = screen.getByRole("navigation", { name: "Crawler" });
    const shown = within(nav)
      .getAllByRole("button")
      .map((b) => b.textContent);
    // Written out, so a fault in crawlerTree cannot also be in the expectation.
    expect(shown).toEqual(["Overview", "All URLs1,200", "External0", "Issues", "Raw vs rendered"]);
    expect(
      within(nav)
        .getAllByRole("heading")
        .map((h) => h.textContent),
    ).toEqual(["Crawl data", "Analysis", "Selected page"]);
    // Each group's list holds the items of that group.
    const lists = within(nav).getAllByRole("list");
    expect(lists.map((l) => within(l).getAllByRole("button").length)).toEqual(tree.map((g) => g.items.length));
  });
});
