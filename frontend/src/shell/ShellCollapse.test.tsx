// SPDX-License-Identifier: Apache-2.0
// The three collapse levels (ADR 0022): the column collapsed, the column over the page, the rail hidden.

import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { Sparkles } from "lucide-react";
import { Dialog } from "radix-ui";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";
import { registerAreas } from "./areas";

registerAreas([
  {
    id: "today",
    label: "Today",
    icon: Sparkles,
    order: 10,
    position: "main",
    firstRoute: "inbox",
    tree: () => [{ id: "inbox", title: "Inbox", items: [{ id: "needs", label: "Needs you" }] }],
  },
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
afterEach(() => vi.useRealTimers());

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

async function open(initial: Parameters<typeof createShellStore>[0] = {}) {
  const api = new FakeApi();
  api.sectionsList = [
    makeSection({ id: "overview", label: "Overview", group: "overview", screen: "overview" }),
    makeSection({ id: "all", label: "All URLs", group: "crawl" }),
    makeSection({ id: "issues", label: "Issues", group: "analysis", screen: "findings" }),
  ];
  const app = createAppStore(api);
  const grid = createGridStore(api);
  const shell = createShellStore(initial);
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

const press = (init: KeyboardEventInit) => act(() => void window.dispatchEvent(new KeyboardEvent("keydown", init)));

describe("collapse levels", () => {
  it("Ctrl+B collapses and restores the column, and the breadcrumb names the open page", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    expect(screen.queryByRole("navigation", { name: "Breadcrumb" })).toBeNull();
    press({ key: "b", ctrlKey: true });
    expect(shell.getState().columnState).toBe("collapsed");
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    expect(screen.getByRole("navigation", { name: "Breadcrumb" }).textContent?.replace(/\s+/g, " ").trim()).toBe(
      "Crawler › Crawl data › All URLs",
    );
    press({ key: "b", metaKey: true });
    expect(shell.getState().columnState).toBe("open");
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "Breadcrumb" })).toBeNull();
  });

  it("does not take Ctrl+B while a text field has focus", async () => {
    const { shell } = await open();
    const input = document.createElement("input");
    document.body.append(input);
    input.focus();
    act(() => void input.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true })));
    expect(shell.getState().columnState).toBe("open");
    input.remove();
  });

  it("takes Ctrl+B from the focused grid", async () => {
    const { shell, grid } = await open();
    await act(() => grid.getState().attach("c1"));
    await tick();
    const g = screen.getByRole("grid");
    g.focus();
    act(() => void g.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true })));
    expect(shell.getState().columnState).toBe("collapsed");
  });

  it("takes Ctrl+B from inside an open dialog", async () => {
    const { shell } = await open();
    render(
      <Dialog.Root open>
        <Dialog.Portal>
          <Dialog.Content aria-describedby={undefined}>
            <Dialog.Title>Test</Dialog.Title>
            <button type="button">Inside</button>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>,
    );
    const b = screen.getByRole("button", { name: "Inside" });
    b.focus();
    act(() => void b.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true })));
    expect(shell.getState().columnState).toBe("collapsed");
  });

  it("uses the letter the key types, and ignores a key held down", async () => {
    const { shell } = await open();
    press({ key: "x", code: "KeyB", ctrlKey: true }); // Dvorak: the physical B key types x
    expect(shell.getState().columnState).toBe("open");
    press({ key: "b", code: "KeyN", ctrlKey: true });
    expect(shell.getState().columnState).toBe("collapsed");
    press({ key: "b", ctrlKey: true, repeat: true });
    expect(shell.getState().columnState).toBe("collapsed");
  });

  it("keeps keyboard focus when the control that had it goes away", async () => {
    const { shell } = await open({ columnState: "collapsed" });
    const rail = screen.getByRole("navigation", { name: "Areas" });
    const today = within(rail).getByRole("button", { name: "Today" });
    today.focus();
    fireEvent.focus(today);
    expect(shell.getState().peekId).toBe("today");
    // The peek closes while focus is inside it: focus returns to the rail item that opened it.
    const item = within(screen.getByRole("complementary")).getByRole("button", { name: "Needs you" });
    item.focus();
    press({ key: "Escape" });
    await tick();
    expect(document.activeElement).toBe(today);
    // The rail is hidden and brought back with the edge tab.
    press({ key: "B", ctrlKey: true, shiftKey: true });
    await tick();
    const tab = screen.getByRole("button", { name: "Show the sidebar" });
    expect(document.activeElement).toBe(tab);
    fireEvent.click(tab);
    await tick();
    expect(screen.getByRole("navigation", { name: "Areas" }).contains(document.activeElement)).toBe(true);
  });

  it("an item of the open area's peek closes the peek", async () => {
    const { shell } = await open({ columnState: "collapsed" });
    fireEvent.pointerEnter(
      within(screen.getByRole("navigation", { name: "Areas" })).getByRole("button", { name: "Crawler" }),
    );
    expect(shell.getState().peekId).toBe("crawler");
    fireEvent.click(within(screen.getByRole("complementary")).getAllByRole("button")[0] as HTMLElement);
    expect(shell.getState().peekId).toBeNull();
  });

  it("the edge tab comes first and the peek follows the rail in the tab order", async () => {
    await open({ columnState: "collapsed" });
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.pointerEnter(within(rail).getByRole("button", { name: "Today" }));
    const peek = screen.getByRole("complementary");
    const page = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(rail.compareDocumentPosition(peek) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(peek.compareDocumentPosition(page) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("Ctrl+Shift+B hides the rail and the column, and the edge tab brings the rail back", async () => {
    const { shell } = await open();
    press({ key: "B", ctrlKey: true, shiftKey: true });
    expect(shell.getState().railHidden).toBe(true);
    expect(screen.queryByRole("navigation", { name: "Areas" })).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Show the sidebar" }));
    expect(shell.getState().railHidden).toBe(false);
    expect(screen.getByRole("navigation", { name: "Areas" })).toBeTruthy();
  });

  it("with the column collapsed, pointing at a rail item shows its column over the page, and Escape closes it", async () => {
    const { shell } = await open({ columnState: "collapsed" });
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.pointerEnter(within(rail).getByRole("button", { name: "Today" }));
    const peek = screen.getByRole("complementary", { name: "Second column" });
    expect(within(peek).getByRole("navigation", { name: "Today" })).toBeTruthy();
    expect(shell.getState().areaId).toBe("crawler");
    press({ key: "Escape" });
    expect(screen.queryByRole("complementary", { name: "Second column" })).toBeNull();
  });

  it("an item of the peek opens its area, and a press on the page closes the peek", async () => {
    const { shell } = await open({ columnState: "collapsed" });
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.pointerEnter(within(rail).getByRole("button", { name: "Today" }));
    fireEvent.click(within(screen.getByRole("complementary")).getByRole("button", { name: "Needs you" }));
    expect(shell.getState().areaId).toBe("today");
    fireEvent.pointerEnter(within(rail).getByRole("button", { name: "Crawler" }));
    expect(screen.getByRole("complementary")).toBeTruthy();
    fireEvent.pointerDown(screen.getByRole("navigation", { name: "Breadcrumb" }));
    expect(screen.queryByRole("complementary")).toBeNull();
  });

  it("leaving the rail closes the peek after a short delay, and coming back in time keeps it", async () => {
    const { shell } = await open({ columnState: "collapsed" });
    vi.useFakeTimers();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.pointerEnter(within(rail).getByRole("button", { name: "Today" }));
    expect(shell.getState().peekId).toBe("today");
    fireEvent.pointerLeave(rail);
    act(() => void vi.advanceTimersByTime(100));
    fireEvent.pointerEnter(screen.getByRole("complementary"));
    act(() => void vi.advanceTimersByTime(1000));
    expect(shell.getState().peekId).toBe("today");
    fireEvent.pointerLeave(screen.getByRole("complementary"));
    act(() => void vi.advanceTimersByTime(1000));
    expect(shell.getState().peekId).toBeNull();
  });

  it("pointing at the rail does nothing while the column is pinned", async () => {
    const { shell } = await open();
    fireEvent.pointerEnter(
      within(screen.getByRole("navigation", { name: "Areas" })).getByRole("button", { name: "Today" }),
    );
    expect(shell.getState().peekId).toBeNull();
  });
});

describe("narrow windows", () => {
  function matchMedia(narrow: boolean) {
    const listeners = new Set<() => void>();
    const mq = {
      matches: narrow,
      addEventListener: (_: string, f: () => void) => listeners.add(f),
      removeEventListener: (_: string, f: () => void) => listeners.delete(f),
    };
    window.matchMedia = vi.fn(() => mq as unknown as MediaQueryList);
    return {
      set(v: boolean) {
        mq.matches = v;
        act(() => listeners.forEach((f) => void f()));
      },
    };
  }
  afterEach(() => {
    Reflect.deleteProperty(window, "matchMedia");
  });

  it("below 1100 px the column is not pinned, whatever the reader chose, and the choice is kept", async () => {
    const mm = matchMedia(true);
    const { shell } = await open();
    expect(shell.getState().narrow).toBe(true);
    expect(shell.getState().columnState).toBe("open");
    expect(screen.queryByRole("navigation", { name: "Crawler" })).toBeNull();
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toBeTruthy();
    mm.set(false);
    expect(screen.getByRole("navigation", { name: "Crawler" })).toBeTruthy();
  });

  it("a window that opens narrow does not take focus", async () => {
    matchMedia(true);
    await open();
    expect(document.activeElement).toBe(document.body);
  });

  it("the rail's Expand button shows the column over the page when the window is narrow", async () => {
    matchMedia(true);
    const { shell } = await open();
    const rail = screen.getByRole("navigation", { name: "Areas" });
    fireEvent.click(within(rail).getByRole("button", { name: "Expand" }));
    expect(shell.getState().peekId).toBe("crawler");
    expect(shell.getState().columnState).toBe("open");
    expect(screen.getByRole("complementary", { name: "Second column" })).toBeTruthy();
  });

  it("the query is for a width under 1100 px", async () => {
    matchMedia(false);
    await open();
    expect(window.matchMedia).toHaveBeenCalledWith(expect.stringMatching(/max-width:\s*1099/));
  });
});

describe("focus is not taken when nothing had it", () => {
  it("collapsing with the body focused leaves focus alone", async () => {
    const { shell } = await open();
    (document.activeElement as HTMLElement | null)?.blur();
    press({ key: "b", ctrlKey: true });
    await tick();
    expect(shell.getState().columnState).toBe("collapsed");
    expect(document.activeElement).toBe(document.body);
  });
});
