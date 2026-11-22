// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { colors } from "./tokens";

const kebab = (s: string) => s.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);

describe("theme tokens", () => {
  it("are the values of the Tailwind theme", () => {
    const css = readFileSync(join(__dirname, "..", "styles.css"), "utf8");
    for (const [name, value] of Object.entries(colors)) {
      expect(css, name).toContain(`--color-${kebab(name)}: ${value};`);
    }
  });
  it("keep one accent: lime on dark slate", () => {
    expect(colors.accent).toBe("#c8f169");
    expect(colors.bg).toBe("#0e1013");
  });
});
