// SPDX-License-Identifier: Apache-2.0
// The extension point: with an empty registry (this app's) the interface
// renders exactly as without one; a registered route, navigation entry
// and finding action appear where they are slotted in.

import { act, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { App } from "../App";
import { FindingsScreen } from "../analysis/FindingsScreen";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Nav } from "../workspace/Nav";
import { createExtensions, type Extensions, type FindingActionProps, noExtensions } from "./registry";

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

beforeAll(() => {
  // The workspace's resizable panels observe their size; jsdom has no layout.
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
});

function sections() {
  return [
    makeSection(),
    makeSection({ id: "issues", label: "Issues", group: "analysis", screen: "findings" }),
    makeSection({ id: "compare", label: "Raw vs rendered", group: "page", screen: "compare" }),
  ];
}

/** Renders ui with fresh stores on an open, finished crawl; extensions undefined leaves the field out. */
async function mount(ui: ReactNode, extensions?: Extensions) {
  const api = new FakeApi();
  api.sectionsList = sections();
  const app = createAppStore(api);
  const grid = createGridStore(api);
  app.setState({ crawl: makeStatus({ state: "complete" as never }), screen: "workspace", ready: true });
  await grid.getState().attach("c1", "issues");
  const stores = extensions ? { api, app, grid, extensions } : { api, app, grid };
  const r = render(<StoresProvider stores={stores}>{ui}</StoresProvider>);
  await tick();
  await tick();
  return { ...r, api, app, grid };
}

function SitesScreen() {
  return <p>Registered sites screen</p>;
}

function RepairAction({ crawlId, finding }: FindingActionProps) {
  return (
    <button type="button">
      Repair {finding.id} in {crawlId}
    </button>
  );
}

const registry = createExtensions({
  routes: [{ screen: "x_sites", Screen: SitesScreen }],
  nav: [{ id: "x_sites", label: "Sites", group: "analysis", screen: "x_sites" }],
  findingActions: [{ id: "x_repair", Action: RepairAction }],
});

describe("the free app's registry", () => {
  it("is empty and frozen", () => {
    expect(noExtensions.routes).toHaveLength(0);
    expect(noExtensions.nav).toHaveLength(0);
    expect(noExtensions.findingActions).toHaveLength(0);
    expect(Object.isFrozen(noExtensions)).toBe(true);
    expect(createExtensions()).toEqual(noExtensions);
  });

  it("leaves the navigation and the Issues screen exactly as without a registry", async () => {
    for (const ui of [<Nav key="nav" />, <FindingsScreen key="findings" />]) {
      const without = await mount(ui);
      const dom = without.container.cloneNode(true);
      expect(dom.textContent).not.toBe("");
      without.unmount();
      const empty = await mount(ui, noExtensions);
      expect(empty.container.textContent).toBe(dom.textContent);
      expect(empty.container.isEqualNode(dom), "same elements, attributes and text").toBe(true);
      empty.unmount();
    }
  });
});

describe("a registered extension", () => {
  it("adds its navigation entry to its group, and the entry opens its route", async () => {
    const { container, api, grid } = await mount(<App minSplashMs={0} />, registry);
    const nav = container.querySelector("nav");
    const labels = [...(nav?.querySelectorAll("button") ?? [])].map((b) => b.textContent);
    expect(labels.indexOf("Sites")).toBe(labels.indexOf("Issues") + 1);
    const rowsBefore = api.callsOf("rows").length;
    fireEvent.click(screen.getByRole("button", { name: "Sites" }));
    await tick();
    expect(grid.getState().sectionId).toBe("x_sites");
    expect(screen.getByText("Registered sites screen")).toBeTruthy();
    expect(api.callsOf("rows")).toHaveLength(rowsBefore);
    expect(screen.getByRole("button", { name: "Sites" }).getAttribute("aria-current")).toBe("page");
    // Back on a section Go lists, its own screen shows again.
    fireEvent.click(screen.getByRole("button", { name: "Issues" }));
    await tick();
    expect(screen.queryByText("Registered sites screen")).toBeNull();
  });

  it("shows its action with the selected finding", async () => {
    await mount(<FindingsScreen />, registry);
    expect(screen.getByRole("button", { name: "Repair TITLE_MISSING in c1" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Export CSV/ })).toBeTruthy();
  });

  it("loses an id clash with a section Go lists", async () => {
    const clash = createExtensions({
      routes: [{ screen: "x_sites", Screen: SitesScreen }],
      nav: [{ id: "issues", label: "Other issues", group: "analysis", screen: "x_sites" }],
    });
    await mount(<Nav />, clash);
    expect(screen.queryByText("Other issues")).toBeNull();
    expect(screen.getByText("Issues")).toBeTruthy();
  });
});

describe("createExtensions", () => {
  it("refuses duplicate ids, built-in screens and entries without a route", () => {
    const route = { screen: "x_a", Screen: SitesScreen };
    expect(() => createExtensions({ routes: [route, route] })).toThrow(/registered twice/);
    expect(() => createExtensions({ routes: [{ screen: "findings", Screen: SitesScreen }] })).toThrow(/built-in/);
    expect(() =>
      createExtensions({ routes: [route], nav: [{ id: "x", label: "X", group: "analysis", screen: "x_b" }] }),
    ).toThrow(/no route x_b/);
    expect(() =>
      createExtensions({
        findingActions: [
          { id: "a", Action: RepairAction },
          { id: "a", Action: RepairAction },
        ],
      }),
    ).toThrow(/registered twice/);
    expect(() => createExtensions({ findingActions: [{ id: "", Action: RepairAction }] })).toThrow(/empty id/);
  });
});
