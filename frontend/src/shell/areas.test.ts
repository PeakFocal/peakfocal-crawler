// SPDX-License-Identifier: Apache-2.0
import { Globe } from "lucide-react";
import { describe, expect, it } from "vitest";
import { makeSection } from "../test/fakeApi";
import { type Area, areaRegistry, createAreaRegistry, registerAreas } from "./areas";
import { crawlerArea, crawlerTree } from "./crawlerArea";

const area = (over: Partial<Area> = {}): Area => ({
  id: "extra",
  label: "Extra",
  icon: Globe,
  order: 10,
  position: "main",
  firstRoute: "home",
  tree: () => [],
  ...over,
});

describe("area registry", () => {
  it("holds the Crawler area and nothing else by default", () => {
    expect(areaRegistry.list().map((a) => a.id)).toEqual(["crawler"]);
    expect(areaRegistry.get("crawler")).toBe(crawlerArea);
  });

  it("lists main areas by order, then bottom areas by order, and keeps registration order for a tie", () => {
    const r = createAreaRegistry([crawlerArea]);
    r.register([
      area({ id: "b", label: "B", order: 20 }),
      area({ id: "set", label: "Settings", order: 1, position: "bottom" }),
      area({ id: "a", label: "A", order: 10 }),
      area({ id: "a2", label: "A2", order: 10 }),
    ]);
    expect(r.list().map((a) => a.id)).toEqual(["crawler", "a", "a2", "b", "set"]);
  });

  it("throws for a duplicate id, and for the id of the built-in area", () => {
    const r = createAreaRegistry([crawlerArea]);
    r.register([area()]);
    expect(() => r.register([area()])).toThrow(/already registered/);
    expect(() => r.register([area({ id: "crawler" })])).toThrow(/already registered/);
  });

  it("a batch with a bad area adds nothing", () => {
    const r = createAreaRegistry([crawlerArea]);
    expect(() => r.register([area({ id: "ok" }), area({ id: "ok" })])).toThrow();
    expect(r.list().map((a) => a.id)).toEqual(["crawler"]);
    r.register([area({ id: "ok" })]);
    expect(r.list()).toHaveLength(2);
  });

  it("refuses a label that is empty or longer than 10 characters", () => {
    const r = createAreaRegistry([]);
    expect(() => r.register([area({ label: "" })])).toThrow(/label/);
    expect(() => r.register([area({ label: "Elevenchars" })])).toThrow(/label/);
    r.register([area({ label: "Tenletters" })]);
  });

  it("refuses an order that is not a number, a position that is not main or bottom, and a blank label", () => {
    const r = createAreaRegistry([]);
    expect(() => r.register([area({ order: Number.NaN })])).toThrow(/order/);
    expect(() => r.register([area({ position: "left" as Area["position"] })])).toThrow(/position/);
    expect(() => r.register([area({ label: "  " })])).toThrow(/label/);
  });

  it("refuses new areas once sealed", () => {
    const r = createAreaRegistry([crawlerArea]);
    r.seal();
    expect(() => r.register([area()])).toThrow(/before the first render/);
    expect(r.list()).toHaveLength(1);
  });

  it("registerAreas uses the registry of the app", () => {
    // This adds to the registry of the app for the rest of this file (Vitest isolates each file). Keep it last.
    // Not sealed in this test run: nothing renders here. Sealing is tested above.
    registerAreas([area({ id: "app-extra" })]);
    expect(areaRegistry.get("app-extra")?.label).toBe("Extra");
  });
});

describe("Crawler tree", () => {
  const sections = [
    makeSection({ id: "overview", label: "Overview", group: "overview" }),
    makeSection({ id: "all", label: "All URLs", group: "crawl" }),
    makeSection({ id: "external", label: "External", group: "crawl" }),
    makeSection({ id: "issues", label: "Issues", group: "analysis" }),
    makeSection({ id: "compare", label: "Raw vs rendered", group: "page" }),
  ];

  it("has the four groups of the old navigation, in order, each with its sections", () => {
    const tree = crawlerTree({ sections, counts: {} });
    expect(tree.map((g) => [g.id, g.title])).toEqual([
      ["overview", ""],
      ["crawl", "Crawl data"],
      ["analysis", "Analysis"],
      ["page", "Selected page"],
    ]);
    expect(tree.map((g) => g.items.map((i) => i.id))).toEqual([
      ["overview"],
      ["all", "external"],
      ["issues"],
      ["compare"],
    ]);
    expect(tree[1]?.items[0]?.label).toBe("All URLs");
  });

  it("shows a count when there is one, including 0, and none for a missing or negative count", () => {
    const tree = crawlerTree({ sections, counts: { all: 1200, external: 0, issues: -1 } });
    const by = Object.fromEntries(tree.flatMap((g) => g.items).map((i) => [i.id, i.count]));
    expect(by).toMatchObject({ all: 1200, external: 0, issues: undefined, overview: undefined });
  });

  it("keeps every group when a group has no sections", () => {
    const tree = crawlerTree({ sections: [makeSection({ id: "all" })], counts: {} });
    expect(tree).toHaveLength(4);
    expect(tree[3]?.items).toEqual([]);
  });

  it("is the tree of the Crawler area", () => {
    expect(crawlerArea.tree({ sections, counts: {} })).toEqual(crawlerTree({ sections, counts: {} }));
    expect(crawlerArea).toMatchObject({ id: "crawler", label: "Crawler", position: "main", firstRoute: "all" });
  });
});
