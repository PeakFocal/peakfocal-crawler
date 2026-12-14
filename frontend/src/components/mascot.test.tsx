// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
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

  it("moves only when the system has not asked for less", () => {
    const css = readFileSync(join(__dirname, "..", "styles.css"), "utf8");
    const firstAnimation = css.indexOf("animation:");
    expect(firstAnimation).toBeGreaterThan(-1);
    const guard = css.indexOf("@media (prefers-reduced-motion: no-preference)");
    expect(guard).toBeGreaterThan(-1);
    // Every animation declaration sits after the guard opens.
    expect(firstAnimation).toBeGreaterThan(guard);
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

  it("says only that the app is opening", () => {
    render(<Splash />);
    expect(screen.getByRole("status").textContent).toContain("Opening");
    expect(screen.queryByRole("progressbar")).toBeNull();
  });
});
