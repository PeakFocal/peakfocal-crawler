// SPDX-License-Identifier: Apache-2.0
// The analysis screens: what each asks of Go, and that crawled content
// (titles, evidence, documents, console messages, the HTML report) is
// shown as text or in a sandboxed frame, never as the app's own markup.

import { act, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { type PageRecord, State } from "../api/types";
import { createAppStore } from "../store/app";
import { StoresProvider } from "../store/context";
import { createGridStore } from "../store/grid";
import { FakeApi, makeReport, makeSection, makeStatus } from "../test/fakeApi";
import { AgentFacts } from "./AgentScreen";
import { AIAccessScreen, robotsNote } from "./AIAccessScreen";
import { CompareScreen, fieldFlag } from "./CompareScreen";
import { DuplicatesScreen } from "./DuplicatesScreen";
import { FindingsScreen } from "./FindingsScreen";
import { changedCount, paneRows } from "./lines";
import { OverviewScreen } from "./OverviewScreen";
import { ReportScreen, reportFramePolicy, sandboxedDoc } from "./ReportScreen";
import { StructureScreen } from "./StructureScreen";

const hostile =
  '<script>window.pwned = 1</script><img src="x" onerror="window.pwned = 2"><a href="javascript:alert(1)">x</a>';
const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => 1200 });
  Object.defineProperty(HTMLElement.prototype, "offsetHeight", { configurable: true, get: () => 800 });
  Object.defineProperty(HTMLElement.prototype, "offsetWidth", { configurable: true, get: () => 1200 });
});

async function mount(api: FakeApi, ui: ReactNode, selected?: string) {
  const app = createAppStore(api);
  const grid = createGridStore(api);
  app.setState({ crawl: makeStatus({ state: State.StateComplete }), screen: "workspace", ready: true });
  if (selected) grid.getState().focus(selected);
  const r = render(<StoresProvider stores={{ api, app, grid }}>{ui}</StoresProvider>);
  await tick();
  await tick();
  return { ...r, app, grid };
}

function noMarkup(container: HTMLElement) {
  expect(container.querySelectorAll("script, img[onerror], a[href^='javascript']")).toHaveLength(0);
  expect((window as unknown as { pwned?: number }).pwned).toBeUndefined();
}

describe("report preview", () => {
  it("puts the policy first in the head, or before a document without one", () => {
    const doc = sandboxedDoc("<html><head><title>T</title></head><body></body></html>");
    expect(doc.indexOf("Content-Security-Policy")).toBeLessThan(doc.indexOf("<title>"));
    expect(doc).toContain(reportFramePolicy);
    expect(sandboxedDoc("<p>x</p>").startsWith("<meta")).toBe(true);
    expect(sandboxedDoc('<HEAD lang="en">x').indexOf("<meta")).toBe('<HEAD lang="en">'.length);
    expect(reportFramePolicy).toContain("default-src 'none'");
    expect(reportFramePolicy).not.toMatch(/script-src/);
  });

  it("shows the HTML report only in a frame that allows nothing", async () => {
    const api = new FakeApi();
    api.reportPreview = makeReport({
      html: `<!DOCTYPE html><html><head><title>R</title></head><body><h1>Audit</h1>${hostile}</body></html>`,
    });
    const { container } = await mount(api, <ReportScreen />);
    const frame = container.querySelector("iframe");
    expect(frame).not.toBeNull();
    expect(frame?.getAttribute("sandbox")).toBe("");
    expect(frame?.getAttribute("srcdoc")).toContain("Content-Security-Policy");
    expect(frame?.getAttribute("srcdoc")).toContain("<h1>Audit</h1>");
    // Nothing of the report is in the app's own page.
    noMarkup(container);
    expect(container.querySelector("h1")).toBeNull();
    expect(screen.getByText("Rubric 0.1")).toBeTruthy();
    expect(screen.queryByText(/approved by the owner/i)).toBeNull();
    // The Markdown and the source are text.
    fireEvent.click(screen.getByRole("button", { name: "HTML source" }));
    expect(container.querySelector("iframe")).toBeNull();
    expect(screen.getByText(/<h1>Audit<\/h1>/)).toBeTruthy();
    noMarkup(container);
  });

  it("keeps the inferred-assessments switch off without an API key and says why", async () => {
    const api = new FakeApi();
    await mount(api, <ReportScreen />);
    const box = screen.getByLabelText("Include inferred assessments") as HTMLInputElement;
    expect(box.disabled).toBe(true);
    expect(screen.getByText(/never part of the score/)).toBeTruthy();
    expect(screen.getByText(/no API key was found/)).toBeTruthy();
    expect(api.callsOf("report").every((c) => c.args[1] === false)).toBe(true);
  });

  it("includes stored assessments when a key is present and exports both formats", async () => {
    const api = new FakeApi();
    api.assessment = {
      key_present: true,
      key_source: "environment",
      key_env: "K",
      stored: true,
      provider: "anthropic",
      model: "m",
    };
    api.savePath = "/out/report.html";
    await mount(api, <ReportScreen />);
    const box = screen.getByLabelText("Include inferred assessments") as HTMLInputElement;
    expect(box.disabled).toBe(false);
    fireEvent.click(box);
    await tick();
    await tick();
    expect(api.callsOf("report").at(-1)?.args[1]).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: /Export HTML/ }));
    await tick();
    const ex = api.callsOf("startExport").at(-1)?.args[0] as {
      format: string;
      include_assessments: boolean;
      path: string;
    };
    expect(ex.format).toBe("report_html");
    expect(ex.include_assessments).toBe(true);
    expect(ex.path).toBe("/out/report.html");
  });
});

describe("findings", () => {
  it("lists issue types, filters by severity and explains the selected one", async () => {
    const api = new FakeApi();
    api.findingDetail = {
      ...api.findingDetail,
      observed: hostile,
      examples: [
        { url: "https://site.test/a", evidence: [{ url: "u", source: "rendered", field: "title", value: hostile }] },
      ],
    };
    const { container } = await mount(api, <FindingsScreen />);
    expect(screen.getByText("Multiple H1 headings")).toBeTruthy();
    expect(screen.getByText("4.0%")).toBeTruthy();
    expect(api.callsOf("finding")[0]?.args[1]).toBe(1);
    expect(screen.getAllByText(hostile).length).toBeGreaterThan(0);
    noMarkup(container);
    fireEvent.click(screen.getByRole("button", { name: /Errors/ }));
    await tick();
    expect(api.callsOf("findings").at(-1)?.args[1]).toBe("error");
    fireEvent.click(screen.getByText("Multiple H1 headings"));
    await tick();
    expect(api.callsOf("finding").at(-1)?.args[1]).toBe(2);
  });

  it("exports a finding's URLs as CSV to the chosen file", async () => {
    const api = new FakeApi();
    api.savePath = "/out/issue.csv";
    await mount(api, <FindingsScreen />);
    fireEvent.click(screen.getByRole("button", { name: /Export CSV/ }));
    await tick();
    expect(api.callsOf("exportFindingURLs")[0]?.args).toEqual(["c1", 1, "/out/issue.csv"]);
  });

  it("groups a finding's URLs by path pattern, as the report does", async () => {
    const api = new FakeApi();
    const groups = Array.from({ length: 12 }, (_, i) => ({
      pattern: i === 0 ? hostile : `https://site.test/p${i}/*`,
      count: 12 - i,
      example: `https://site.test/p${i}/x`,
    }));
    api.findingDetail = { ...api.findingDetail, url_count: 6000, patterns: { groups, grouped: 5000, total: 6000 } };
    const { container } = await mount(api, <FindingsScreen />);
    expect(screen.getByText("URLs by path pattern")).toBeTruthy();
    expect(screen.getByText(hostile)).toBeTruthy();
    expect(screen.getByText("https://site.test/p9/*")).toBeTruthy();
    expect(screen.queryByText("https://site.test/p10/*"), "ten patterns, as the report").toBeNull();
    expect(screen.getByText("2 more patterns")).toBeTruthy();
    expect(screen.getByText(/Grouped from the first 5,000 of 6,000 URLs/)).toBeTruthy();
    noMarkup(container);
  });

  it("lists one path pattern that covers several URLs", async () => {
    const api = new FakeApi();
    api.findingDetail = {
      ...api.findingDetail,
      patterns: {
        groups: [{ pattern: "https://site.test/blog/*", count: 4, example: "https://site.test/blog/a" }],
        grouped: 4,
        total: 4,
      },
    };
    await mount(api, <FindingsScreen />);
    expect(screen.getByText("URLs by path pattern")).toBeTruthy();
    expect(screen.getByText("https://site.test/blog/*")).toBeTruthy();
    expect(screen.queryByText(/more patterns/)).toBeNull();
    expect(screen.queryByText(/Grouped from the first/)).toBeNull();
  });

  it("lists no path patterns for a finding on one URL", async () => {
    const api = new FakeApi();
    api.findingDetail = {
      ...api.findingDetail,
      url_count: 1,
      patterns: {
        groups: [{ pattern: "https://site.test/*", count: 1, example: "https://site.test/a-b" }],
        grouped: 1,
        total: 1,
      },
    };
    await mount(api, <FindingsScreen />);
    expect(screen.queryByText("URLs by path pattern")).toBeNull();
    expect(screen.getByText(/Examples/)).toBeTruthy();
  });

  it("windows a finding's URLs", async () => {
    const api = new FakeApi();
    api.findingUrls = [{ url: "https://site.test/u1", evidence: [] }];
    await mount(api, <FindingsScreen />);
    fireEvent.click(screen.getByRole("button", { name: /View 4 URLs/ }));
    await tick();
    expect(api.callsOf("findingURLs")[0]?.args).toEqual(["c1", 1, 0, 50]);
    expect(screen.getByText("https://site.test/u1")).toBeTruthy();
  });
});

describe("raw versus rendered", () => {
  it("flags each field with what JavaScript did", () => {
    expect(fieldFlag({ field: "h1", raw: "", rendered: "Hi", changed: true, only_rendered: true }).label).toBe(
      "Only after JavaScript",
    );
    expect(fieldFlag({ field: "title", raw: "A", rendered: "B", changed: true }).label).toBe("Changed by JavaScript");
    expect(fieldFlag({ field: "title", raw: "A", rendered: "", changed: true }).label).toBe("Removed by JavaScript");
    expect(fieldFlag({ field: "title", raw: "A", rendered: "A", changed: false }).label).toBe("Same");
  });

  it("keeps changed lines with context and counts what it leaves out", () => {
    const lines = Array.from({ length: 20 }, (_, i) => ({ no: i + 1, text: `l${i + 1}`, changed: i === 9 }));
    const rows = paneRows(lines, true);
    expect(rows[0]).toEqual({ kind: "gap", hidden: 7 });
    expect(rows.filter((r) => r.kind === "line")).toHaveLength(5);
    expect(rows.at(-1)).toEqual({ kind: "gap", hidden: 8 });
    expect(paneRows(lines, false)).toHaveLength(20);
    expect(changedCount(lines)).toBe(1);
    expect(paneRows([], true)).toEqual([]);
  });

  it("shows both documents and the console as text with changed lines marked", async () => {
    const api = new FakeApi();
    api.comparison = {
      url: "https://site.test/a",
      fields: [{ field: "title", raw: hostile, rendered: "New", changed: true }],
      render: {
        url: "https://site.test/a",
        rendered: true,
        status: "ok",
        load_ms: 1800,
        total_ms: 2900,
        console_errors: 1,
        failed_requests: 0,
        blocked_requests: 1,
        console: [{ type: "error", text: hostile }],
        requests: [{ url: "https://assets.test/x.js", outcome: "blocked", reason: "robots.txt" }],
        screenshot: "iVBORw0KGgoAAAANSUhEUg==",
      },
    };
    api.sources = {
      url: "https://site.test/a",
      raw: [
        { no: 1, text: "<head>" },
        { no: 2, text: hostile, changed: true },
      ],
      rendered: [
        { no: 1, text: "<head>" },
        { no: 2, text: "<title>New</title>", changed: true },
      ],
      raw_bytes: 100,
      rendered_bytes: 200,
    };
    const { container } = await mount(api, <CompareScreen />, "https://site.test/a");
    expect(api.callsOf("compare")[0]?.args).toEqual(["c1", "https://site.test/a"]);
    expect(screen.getByText("Changed by JavaScript")).toBeTruthy();
    expect(screen.getByText("1.8 s")).toBeTruthy();
    expect(screen.getAllByText(hostile).length).toBeGreaterThanOrEqual(2);
    noMarkup(container);
    const raw = screen.getByTestId("pane-raw");
    expect(within(raw).getByText(hostile).closest("[data-changed]")).not.toBeNull();
    // The screenshot is a PNG data URL, the only image.
    const imgs = container.querySelectorAll("img");
    expect(imgs).toHaveLength(1);
    expect(imgs[0]?.getAttribute("src")?.startsWith("data:image/png;base64,")).toBe(true);
    // Full source shows every line; Save both asks for a folder.
    fireEvent.click(screen.getByRole("button", { name: "Full source" }));
    api.dirPath = "/out";
    fireEvent.click(screen.getByRole("button", { name: /Save both/ }));
    await tick();
    expect(api.callsOf("saveSources")[0]?.args).toEqual(["c1", "https://site.test/a", "/out"]);
  });

  it("asks for a URL when none is selected", async () => {
    const api = new FakeApi();
    await mount(api, <CompareScreen />);
    expect(screen.getByText(/Select a URL in one of the lists/)).toBeTruthy();
    expect(api.callsOf("compare")).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("Page URL"), { target: { value: "https://site.test/typed" } });
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    await tick();
    expect(api.callsOf("compare")[0]?.args[1]).toBe("https://site.test/typed");
  });
});

describe("agent view", () => {
  it("labels token counts as estimates and shows page text as text", async () => {
    const rec = {
      crawl_id: "c1",
      requested_url: "https://site.test/a",
      final_url: "https://site.test/a",
      status_code: 200,
      content_type: "text/html",
      redirects: [],
      fetched_at: "",
      indexable: true,
      non_rendering: { rendered: true, only_after_js: ["h1"], links_only_after_js: 3, linked_only_after_js: false },
      agent: {
        tokens: { heuristic: "4 bytes a token", raw_html: 4000, markdown: 500, main_start_ratio: 0.42 },
        markdown_probe: { negotiates_markdown: false, vary_accept: false, notes: hostile },
        usage_signals: [{ vocabulary: "content-usage", source: "header", raw: hostile }],
        accessibility: {
          unnamed_controls: 2,
          unlabelled_fields: 0,
          click_on_non_interactive: 1,
          issues: [{ kind: "unnamed", name: hostile }],
        },
      },
    } as unknown as PageRecord;
    const { container } = render(<AgentFacts r={rec} />);
    expect(screen.getByText(/not counted by a model's tokenizer/)).toBeTruthy();
    expect(screen.getByText("≈ 4,000")).toBeTruthy();
    expect(screen.getByText("42%")).toBeTruthy();
    expect(screen.getByText("h1")).toBeTruthy();
    expect(container.textContent).toContain(hostile);
    noMarkup(container);
  });
});

describe("AI access audit", () => {
  it("shows the matrix by purpose with the flags and the robots.txt caveat", async () => {
    const api = new FakeApi();
    api.access = {
      ...api.access,
      origins: [
        {
          origin: "https://site.test",
          robots_url: "https://site.test/robots.txt",
          availability: "found",
          status_code: 200,
          agents: [
            {
              token: "GPTBot",
              vendor: "OpenAI",
              purpose: "training",
              description: "",
              source_url: "",
              checked: "",
              group: "GPTBot",
              own_group: true,
              root_allowed: false,
              root_rule: "Disallow: /",
              paths_checked: 10,
              paths_blocked: 10,
            },
            {
              token: "OAI-SearchBot",
              vendor: "OpenAI",
              purpose: "ai_search",
              description: "",
              source_url: "",
              checked: "",
              group: "*",
              own_group: false,
              root_allowed: true,
              root_rule: "",
              paths_checked: 10,
              paths_blocked: 0,
            },
          ] as never,
          flags: [
            {
              kind: "blocked_by_wildcard",
              tokens: ["X"],
              message: "X may be unintentionally blocked by the * group",
              lines: ["Disallow: /"],
            },
          ],
        },
      ],
    };
    await mount(api, <AIAccessScreen />);
    expect(screen.getByText(robotsNote)).toBeTruthy();
    expect(robotsNote).toMatch(/does not guarantee/);
    expect(screen.getByText("Model training")).toBeTruthy();
    expect(screen.getByText("AI search indexing")).toBeTruthy();
    expect(screen.getByText(/may be unintentionally blocked/)).toBeTruthy();
    expect(screen.getByText("Disallowed")).toBeTruthy();
  });

  it("generates a draft llms.txt and saves it to the chosen file", async () => {
    const api = new FakeApi();
    api.draft = { text: `# Site\n${hostile}`, links: 3, omitted: 0 };
    api.savePath = "/out/llms.txt";
    const { container } = await mount(api, <AIAccessScreen />);
    fireEvent.click(screen.getByRole("button", { name: /Generate draft/ }));
    await tick();
    expect(api.callsOf("draftLLMsTxt")[0]?.args).toEqual(["c1", 100]);
    expect(container.textContent).toContain(hostile);
    noMarkup(container);
    fireEvent.click(screen.getByRole("button", { name: /Save as/ }));
    await tick();
    expect(api.callsOf("saveLLMsTxt")[0]?.args).toEqual(["c1", 100, "/out/llms.txt"]);
  });
});

describe("site structure and duplicates", () => {
  it("opens folders level by level", async () => {
    const api = new FakeApi();
    api.depthList = [
      { depth: 0, pages: 1 },
      { depth: 1, pages: 40 },
    ];
    api.folders = {
      "": [{ path: "https://site.test/", urls: 50, html: 45, errors: 2, not_indexable: 1, min_depth: 0, max_depth: 3 }],
      "https://site.test/": [
        {
          path: "https://site.test/blog/",
          urls: 20,
          html: 20,
          errors: 0,
          not_indexable: 0,
          min_depth: 1,
          max_depth: 2,
        },
      ],
    };
    await mount(api, <StructureScreen />);
    expect(screen.getByText("Start page")).toBeTruthy();
    fireEvent.click(screen.getByText("https://site.test/"));
    await tick();
    expect(api.callsOf("structure").at(-1)?.args).toEqual(["c1", "https://site.test/", 0, 100]);
    expect(screen.getByText("blog/")).toBeTruthy();
  });

  it("lists groups largest first and a group's URLs", async () => {
    const api = new FakeApi();
    api.dupes = {
      items: [{ id: 7, kind: "title", value: hostile, size: 3 }],
      offset: 0,
      limit: 100,
      total: 1,
      has_more: false,
      kinds: [
        { kind: "", count: 1 },
        { kind: "title", count: 1 },
      ],
    };
    api.members = ["https://site.test/a", "https://site.test/b"];
    const { container } = await mount(api, <DuplicatesScreen />);
    noMarkup(container);
    fireEvent.click(screen.getByText(hostile));
    await tick();
    expect(api.callsOf("duplicateMembers")[0]?.args).toEqual(["c1", 7, 0, 100]);
    expect(screen.getByText("https://site.test/b")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /^Titles/ }));
    await tick();
    expect(api.callsOf("duplicates").at(-1)?.args[1]).toBe("title");
  });
});

describe("sections", () => {
  it("a screen-only section asks no rows of the grid", async () => {
    const api = new FakeApi();
    api.sectionsList = [
      makeSection(),
      makeSection({ id: "report", label: "Report", group: "analysis", screen: "report", view: "" as never }),
    ];
    const grid = createGridStore(api);
    await grid.getState().attach("c1");
    const before = api.callsOf("rows").length;
    grid.getState().setSection("report");
    await tick();
    expect(api.callsOf("rows").length).toBe(before);
    expect(api.callsOf("fields").length).toBeGreaterThanOrEqual(0);
  });
});

const mascots = (c: HTMLElement) => [...c.querySelectorAll(".pfm")].map((e) => e.getAttribute("data-mood"));

describe("empty states", () => {
  const none = (api: FakeApi) => {
    api.findingsList = { ...api.findingsList, items: [], total: 0, counts: [] };
    api.overviewData = { ...api.overviewData, top: [], errors: 0, warnings: 0, notices: 0 };
  };

  it("shows the green chameleon only when a finished crawl found nothing", async () => {
    const api = new FakeApi();
    none(api);
    const { container } = await mount(api, <FindingsScreen />);
    expect(screen.getByRole("heading", { name: "No findings in this crawl" })).toBeTruthy();
    expect(mascots(container)).toEqual(["happy"]);
  });

  it("does not claim nothing was found while the crawl runs, is paused or the rules were interrupted", async () => {
    for (const state of [State.StateRunning, State.StatePaused, State.StateIdle]) {
      const api = new FakeApi();
      none(api);
      const { container, app, unmount } = await mount(api, <FindingsScreen />);
      app.setState({ crawl: makeStatus({ state }) });
      await tick();
      expect(mascots(container), state).toEqual([]);
      expect(screen.getByText(/have not finished/), state).toBeTruthy();
      unmount();
    }
    const api = new FakeApi();
    none(api);
    api.findingsList = { ...api.findingsList, incomplete: true };
    const { container } = await mount(api, <FindingsScreen />);
    expect(mascots(container)).toEqual([]);
  });

  it("keeps the overview to one chameleon: blue while crawling, green only when finished and clean", async () => {
    const api = new FakeApi();
    none(api);
    const done = await mount(api, <OverviewScreen />);
    expect(mascots(done.container)).toEqual(["happy"]);
    done.unmount();

    for (const state of [State.StateRunning, State.StatePaused]) {
      const a = new FakeApi();
      none(a);
      const m = await mount(a, <OverviewScreen />);
      m.app.setState({ crawl: makeStatus({ state }) });
      await tick();
      const moods = mascots(m.container);
      expect(moods.includes("happy"), state).toBe(false);
      expect(moods.length, state).toBeLessThanOrEqual(1);
      expect(moods, state).toEqual(state === State.StateRunning ? ["crawling"] : []);
      m.unmount();
    }
  });
});

describe("overview", () => {
  it("shows the score, the top issues and the health counts, and links to the screens that list them", async () => {
    const api = new FakeApi();
    const { grid } = await mount(api, <OverviewScreen />);
    grid.setState({
      sections: [makeSection(), makeSection({ id: "issues", label: "Issues", screen: "findings", group: "analysis" })],
    });
    expect(api.callsOf("overview")).toHaveLength(1);
    expect(screen.getByText("Missing page title")).toBeTruthy();
    expect(screen.getByText(/1 errors, 1 warnings, 0 notices/)).toBeTruthy();
    expect(screen.getByText("90%")).toBeTruthy(); // 90 of 100 pages are indexable
    fireEvent.click(screen.getByText("Missing page title"));
    expect(grid.getState().findingFocus).toBe(1);
    expect(grid.getState().sectionId).toBe("issues");
    expect(grid.getState().trail.at(-1)?.sectionId).toBe("all");
  });

  it("exports the crawl report as HTML or Markdown from its header", async () => {
    const api = new FakeApi();
    api.savePath = "/out/report.html";
    await mount(api, <OverviewScreen />);
    fireEvent.click(screen.getByRole("button", { name: /Export HTML/ }));
    await tick();
    expect(api.callsOf("startExport")[0]?.args[0]).toMatchObject({
      crawl_id: "c1",
      format: "report_html",
      overwrite: true,
    });
    fireEvent.click(screen.getByRole("button", { name: /Export Markdown/ }));
    await tick();
    expect(api.callsOf("startExport")[1]?.args[0]).toMatchObject({ format: "report_markdown" });
  });

  it("copies a prompt for a coding assistant, built by Go, and says what to do with it", async () => {
    const api = new FakeApi();
    const { app } = await mount(api, <OverviewScreen />);
    fireEvent.click(screen.getByRole("button", { name: /Copy AI prompt/ }));
    await tick();
    expect(api.callsOf("fixPrompt")).toHaveLength(1);
    expect(api.callsOf("copyText")[0]?.args[0]).toBe("PROMPT FOR THE ASSISTANT");
    expect(app.getState().notice?.text).toContain("attach the exported report");
  });

  it("holds the score back and disables the export while the crawl is still running", async () => {
    const api = new FakeApi();
    const { app } = await mount(api, <OverviewScreen />);
    app.setState({ crawl: makeStatus({ state: State.StateRunning }) });
    await tick();
    expect(screen.getByRole("status").textContent).toContain("still running");
    expect((screen.getByRole("button", { name: /Export HTML/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
