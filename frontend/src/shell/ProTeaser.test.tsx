// SPDX-License-Identifier: Apache-2.0
// The locked rail item: shown while the Crawler is the only area, a static page, no calls.

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { brand } from "../generated/brand";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { persistShell } from "../store/shellStorage";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";
import { openLink } from "./openLink";
import { teaser } from "./proTeaser.strings";

vi.mock("./openLink", () => ({ openLink: vi.fn() }));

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
  persistShell(shell);
  app.setState({ crawl: makeStatus({ state: "running" as never }), screen: "workspace" });
  render(
    <StoresProvider stores={{ api, app, grid, shell }}>
      <Workspace />
    </StoresProvider>,
  );
  await tick();
  await tick();
  return { api, grid, shell };
}

const rail = () => screen.getByRole("navigation", { name: "Areas" });

describe("the locked rail item", () => {
  it("is the second rail item while the Crawler is the only area, with a name that says what it is", async () => {
    await open();
    const buttons = within(rail()).getAllByRole("button");
    expect(buttons.map((b) => b.getAttribute("aria-label") ?? b.textContent)).toEqual([
      expect.stringContaining("Crawler"),
      teaser.itemName,
      expect.stringContaining("Collapse"),
    ]);
    expect(within(rail()).getByRole("button", { name: teaser.itemName }).textContent).toBe(teaser.label);
  });

  it("opens the static page, with no column, the logo alone in the top bar and Collapse dimmed", async () => {
    const { shell } = await open();
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    expect(screen.getByRole("heading", { level: 1, name: teaser.title })).toBeTruthy();
    expect(screen.getByText(teaser.lead)).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual(
      teaser.cards.map((c) => c.title),
    );
    // Each card has an icon, hidden from assistive technology.
    const cards = within(screen.getByRole("region", { name: teaser.title })).getAllByRole("listitem");
    expect(cards).toHaveLength(teaser.cards.length);
    for (const c of cards) expect(c.querySelector("svg[aria-hidden='true']")).not.toBeNull();
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    expect(screen.queryByText("Start URL")).toBeNull();
    expect(screen.queryByTestId("grid-scroll")).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Breadcrumb" })).toBeNull();
    const collapse = within(rail()).getByRole("button", { name: /Collapse/ });
    expect(collapse.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(collapse);
    expect(shell.getState().columnState).toBe("open");
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true })));
    expect(shell.getState().columnState).toBe("open");
    // Back to the Crawler: its column and controls return.
    fireEvent.click(within(rail()).getByRole("button", { name: /Crawler/ }));
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
    expect(screen.getByText("Start URL")).toBeTruthy();
  });

  it("has a link that opens the page in the system browser and does not navigate the window", async () => {
    await open();
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    const link = screen.getByRole("link", { name: teaser.cta });
    expect(new URL(teaser.url).hostname).toBe(brand.domain);
    expect(link.getAttribute("href")).toBe(teaser.url);
    expect(fireEvent.click(link)).toBe(false); // default prevented
    expect(openLink).toHaveBeenCalledWith(teaser.url);
  });

  it("the logo on the locked page also goes home", async () => {
    const { api } = await open();
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    fireEvent.click(screen.getByRole("button", { name: new RegExp(`^${brand.name}, close the crawl`) }));
    await tick();
    expect(api.callsOf("close")).toHaveLength(1);
  });

  it("calls no Api method while the page is open, and puts nothing in storage", async () => {
    const { api } = await open();
    const before = api.calls.length;
    const keys = Object.keys(localStorage).length;
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    await tick();
    await tick();
    expect(api.calls.length).toBe(before);
    expect(Object.keys(localStorage)).toHaveLength(keys);
  });

  it("moving to the locked item closes a peek of the Crawler, and it shows no column of its own", async () => {
    const { shell } = await open();
    act(() => shell.getState().setColumnState("collapsed"));
    fireEvent.pointerEnter(within(rail()).getByRole("button", { name: /Crawler/ }));
    expect(shell.getState().peekId).toBe("crawler");
    fireEvent.pointerEnter(within(rail()).getByRole("button", { name: teaser.itemName }));
    expect(shell.getState().peekId).toBeNull();
    expect(screen.queryByRole("complementary")).toBeNull();
  });

  it("Ctrl+B brings the rail back while the locked page is open and the rail is hidden", async () => {
    const { shell } = await open();
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "B", ctrlKey: true, shiftKey: true })));
    expect(shell.getState().railHidden).toBe(true);
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true })));
    expect(shell.getState().railHidden).toBe(false);
  });

  it("the dimmed Collapse button does not claim to be expanded", async () => {
    await open();
    fireEvent.click(within(rail()).getByRole("button", { name: teaser.itemName }));
    expect(
      within(rail())
        .getByRole("button", { name: /Collapse/ })
        .hasAttribute("aria-expanded"),
    ).toBe(false);
  });
});

describe("the paid edition is named in one file only", () => {
  it("no other source, comment or test says its name", () => {
    const word = new RegExp(["\\b", "pr", "o\\b"].join(""), "i");
    const files: string[] = [];
    const walk = (dir: string) => {
      for (const e of readdirSync(dir, { withFileTypes: true })) {
        const p = join(dir, e.name);
        if (e.isDirectory()) {
          if (!["node_modules", "dist", "bindings", "generated"].includes(e.name)) walk(p);
        } else if (/\.(ts|tsx|css|html|js|json)$/.test(e.name)) files.push(p);
      }
    };
    walk(join(__dirname, "..", ".."));
    const offenders = files.filter((f) => !f.endsWith("proTeaser.strings.ts") && word.test(readFileSync(f, "utf8")));
    expect(files.length).toBeGreaterThan(50);
    expect(offenders).toEqual([]);
  });
});
