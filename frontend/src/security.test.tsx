// SPDX-License-Identifier: Apache-2.0
// The escaping guarantee (handoff section 11): crawled HTML is shown as
// text, never rendered, and nothing in the source can render markup from a
// string or load a remote asset.

import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { contentSecurityPolicy } from "../vite.config";
import { Code } from "./components/ui";
import { brand } from "./generated/brand";
import { FakeApi } from "./test/fakeApi";
import { Cell } from "./workspace/cells";
import { SourceTab } from "./workspace/Inspector";

const hostile =
  '<script>window.pwned = 1</script><img src="x" onerror="window.pwned = 2"><a href="javascript:alert(1)">x</a><iframe src="https://evil.test"></iframe>';

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : [p];
  });
}

const root = join(__dirname, "..");
const sources = files(join(root, "src")).filter((f) => /\.(ts|tsx|css)$/.test(f));

describe("crawled content is text", () => {
  it("shows a stored document as escaped text", async () => {
    const api = new FakeApi();
    api.sourceText = hostile;
    const { container } = render(<SourceTab api={api} crawlId="c1" url="https://site.test/" />);
    expect(await screen.findByText(hostile)).toBeTruthy();
    for (const tag of ["script", "img", "iframe", "a"]) {
      expect(container.querySelector(tag), tag).toBeNull();
    }
    expect((window as unknown as { pwned?: number }).pwned).toBeUndefined();
  });

  it("shows grid values and code blocks as text", () => {
    const { container } = render(
      <>
        <Cell name="title" type="string" value={hostile} origin={undefined} row={[hostile]} columns={["title"]} />
        <Code>{hostile}</Code>
      </>,
    );
    expect(container.querySelectorAll("script, img, iframe, a")).toHaveLength(0);
    expect(container.textContent).toContain(hostile);
  });
});

describe("source guards", () => {
  const self = "security.test.tsx";

  it("never renders markup from a string", () => {
    for (const f of sources.filter((f) => !f.endsWith(self))) {
      const s = readFileSync(f, "utf8");
      for (const banned of [
        "dangerouslySetInnerHTML",
        "innerHTML",
        "outerHTML",
        "insertAdjacentHTML",
        "document.write",
        "eval(",
      ]) {
        expect(s.includes(banned), `${f} uses ${banned}`).toBe(false);
      }
    }
  });

  it("names the product only through the generated brand module", () => {
    for (const f of sources.filter((f) => !f.endsWith(self) && !f.includes(join("src", "generated")))) {
      const s = readFileSync(f, "utf8");
      expect(s.toLowerCase().includes("silanthi"), `${f} uses the old placeholder name`).toBe(false);
      // The Go module path (in generated binding imports) is not a use of the name.
      const code = s.replaceAll("github.com/PeakFocal/peakfocal-crawler", "");
      expect(code.includes(brand.name), `${f} spells the product name; import it from generated/brand`).toBe(false);
      expect(code.toLowerCase().includes(brand.binary), `${f} spells the product name in lower case`).toBe(false);
    }
    for (const f of ["index.html", "vite.config.ts", "package.json"]) {
      const s = readFileSync(join(root, f), "utf8").toLowerCase();
      expect(s.includes(brand.binary), `${f} spells the product name`).toBe(false);
    }
  });

  it("loads nothing from another origin", () => {
    for (const f of [...sources.filter((f) => !f.endsWith(self)), join(root, "index.html")]) {
      const s = readFileSync(f, "utf8");
      expect(/(src|href)=["']https?:/.test(s), `${f} links a remote asset`).toBe(false);
      expect(/@import\s+(url\()?["']?https?:/.test(s), `${f} imports remote CSS`).toBe(false);
      expect(/fonts\.googleapis|cdn\.|unpkg\.com|jsdelivr/.test(s), `${f} refers to a CDN`).toBe(false);
    }
  });

  it("renders documents only in the report's sandboxed frame", () => {
    const report = join("src", "analysis", "ReportScreen.tsx");
    for (const f of sources.filter((f) => !f.endsWith(self) && !f.endsWith(".test.tsx"))) {
      const s = readFileSync(f, "utf8");
      expect(/allow-(scripts|same-origin|forms|popups|top-navigation|modals)/.test(s), `${f} loosens a sandbox`).toBe(
        false,
      );
      const frames = s.includes("<iframe") || s.includes("srcDoc");
      if (f.endsWith(report)) {
        expect(s).toContain('sandbox=""');
        expect(s).toContain("srcDoc={sandboxedDoc(");
      } else {
        expect(frames, `${f} creates a frame; only the report preview may, sandboxed`).toBe(false);
      }
    }
  });

  it("ships a strict Content Security Policy", () => {
    expect(contentSecurityPolicy).toContain("default-src 'self'");
    expect(contentSecurityPolicy).toContain("script-src 'self'");
    expect(contentSecurityPolicy).not.toMatch(/script-src[^;]*unsafe/);
    expect(contentSecurityPolicy).not.toMatch(/https?:/);
  });
});
