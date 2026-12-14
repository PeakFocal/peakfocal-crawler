// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { act, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { App } from "../App";
import { brand } from "../generated/brand";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi } from "../test/fakeApi";
import { colors } from "../theme/tokens";
import { EmptyState } from "./EmptyState";
import { Mascot, type Mood } from "./Mascot";
import { Splash } from "./Splash";

const skin: Record<Mood, string> = {
  default: colors.accent,
  crawling: colors.info,
  calm: colors.info,
  happy: colors.ok,
  warn: colors.warn,
  error: colors.error,
};

describe("Mascot", () => {
  it.each(Object.keys(skin) as Mood[])("is %s: decorative and coloured by its state", (mood) => {
    const { container } = render(<Mascot mood={mood} />);
    const root = container.querySelector(".pfm");
    expect(root?.getAttribute("aria-hidden")).toBe("true");
    expect(root?.getAttribute("data-mood")).toBe(mood);
    expect(container.querySelector("path.sk")?.getAttribute("fill")).toBe(skin[mood]);
  });

  it("plays only the motion it is given", () => {
    const { container } = render(<Mascot motion={["blink", "tail"]} />);
    const cls = container.querySelector(".pfm")?.className ?? "";
    expect(cls).toContain("a-blink");
    expect(cls).toContain("a-tail");
    expect(cls).not.toContain("a-sway");
  });

  it("draws a different face for each state", () => {
    const faces: Record<Mood, string> = {
      default: "M153 76 C146 80 136 82 126 80", // open eyes, a neutral mouth
      crawling: "M153 76 C146 80 136 82 126 80",
      calm: "M117 63 Q128 70 139 63", // closed eyes
      happy: "M118 66 Q128 54 138 66", // arched eyes
      warn: "M114 56 L139 49", // a brow
      error: "M138 48 L146 54 M146 48 L138 54", // crossed eye
    };
    for (const [mood, d] of Object.entries(faces) as [Mood, string][]) {
      const { container, unmount } = render(<Mascot mood={mood} />);
      expect(container.querySelector(`path[d="${d}"]`), mood).not.toBeNull();
      // Only the states that look about have pupils to move.
      expect(container.querySelector(".pN") !== null, mood).toBe(
        mood === "default" || mood === "crawling" || mood === "warn",
      );
      unmount();
    }
  });

  it("moves only when the system has not asked for less", () => {
    const css = readFileSync(join(__dirname, "..", "styles.css"), "utf8");
    // Remove the guarded block by matching its braces; nothing may animate outside it.
    const open = css.indexOf("@media (prefers-reduced-motion: no-preference)");
    expect(open).toBeGreaterThan(-1);
    let depth = 0;
    let end = -1;
    for (let i = css.indexOf("{", open); i < css.length; i++) {
      if (css[i] === "{") depth++;
      if (css[i] === "}" && --depth === 0) {
        end = i;
        break;
      }
    }
    expect(end).toBeGreaterThan(open);
    const outside = css.slice(0, open) + css.slice(end + 1);
    expect(outside).not.toMatch(/animation\s*:/);
    expect(outside).not.toMatch(/\.pf-bar\s*>\s*i/); // the splash bar's fill is drawn only inside it
    expect(css.slice(open, end)).toMatch(/animation\s*:/);
  });
});

describe("EmptyState and Splash", () => {
  it("gives a cause and an action next to the chameleon", () => {
    render(
      <EmptyState mood="calm" title="No crawls yet" action={<button type="button">Start</button>}>
        Crawls appear here.
      </EmptyState>,
    );
    expect(screen.getByRole("heading", { name: "No crawls yet" })).toBeTruthy();
    expect(screen.getByText("Crawls appear here.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Start" })).toBeTruthy();
  });

  it("says only that the app is opening, with a bar that claims no progress", () => {
    render(<Splash />);
    expect(screen.getByRole("status").textContent).toBe(`${brand.productName}OpeningEverything stays on this computer`);
    expect(screen.queryByRole("progressbar")).toBeNull();
  });
});

describe("App splash", () => {
  it("stays for the minimum time even when the app is ready at once", async () => {
    vi.useFakeTimers();
    const api = new FakeApi();
    const app = createAppStore(api);
    app.setState({ ready: true, screen: "start" });
    render(
      <StoresProvider stores={{ api, app, grid: createGridStore(api) }}>
        <App minSplashMs={1500} />
      </StoresProvider>,
    );
    expect(screen.getByRole("status").textContent).toContain("Opening");
    await act(async () => {
      vi.advanceTimersByTime(1499);
    });
    expect(screen.queryByRole("status")?.textContent).toContain("Opening");
    await act(async () => {
      vi.advanceTimersByTime(2);
    });
    expect(screen.queryByText("Opening")).toBeNull();
    vi.useRealTimers();
  });
});
