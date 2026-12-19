// SPDX-License-Identifier: Apache-2.0
// With a second area registered, the locked item is not shown.

import { act, render, screen, within } from "@testing-library/react";
import { Sparkles } from "lucide-react";
import { beforeAll, describe, expect, it } from "vitest";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { createShellStore } from "../store/shell";
import { FakeApi, makeStatus } from "../test/fakeApi";
import { Workspace } from "../workspace/Workspace";
import { areaRegistry, registerAreas } from "./areas";
import { LOCKED_ID } from "./lockedItem";
import { teaser } from "./proTeaser.strings";

registerAreas([
  { id: "today", label: "Today", icon: Sparkles, order: 10, position: "main", firstRoute: "i", tree: () => [] },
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

describe("the locked rail item with a second area", () => {
  it("is not shown, is not an area of the registry, and its id falls back to the Crawler", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    const shell = createShellStore({ areaId: LOCKED_ID });
    app.setState({ crawl: makeStatus({ state: "running" as never }), screen: "workspace" });
    render(
      <StoresProvider stores={{ api, app, grid: createGridStore(api), shell }}>
        <Workspace />
      </StoresProvider>,
    );
    await act(() => new Promise((r) => setTimeout(r, 0)));
    const rail = screen.getByRole("navigation", { name: "Areas" });
    expect(within(rail).queryByRole("button", { name: teaser.itemName })).toBeNull();
    expect(within(rail).getAllByRole("button")).toHaveLength(3);
    expect(areaRegistry.list().map((a) => a.id)).toEqual(["crawler", "today"]);
    expect(screen.queryByRole("heading", { name: teaser.title })).toBeNull();
    expect(screen.getByText("Start URL")).toBeTruthy();
  });
});
