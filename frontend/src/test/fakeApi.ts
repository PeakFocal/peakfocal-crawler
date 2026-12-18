// SPDX-License-Identifier: Apache-2.0
// A fake Api for component and store tests: answers come from the
// handlers below, every call is recorded, events are fired by hand.

import { Category, Kind, Severity } from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/rules/models";
import type { Api } from "../api/api";
import type {
  AIAccessReport,
  AssessmentStatus,
  Column,
  Comparison,
  CrawlStats,
  config,
  DataChanged,
  DepthCount,
  DuplicateGroups,
  FindingDetail,
  FindingsList,
  FindingURL,
  FolderNode,
  GridRequest,
  GridWindow,
  JobProgress,
  LLMsTxtDraft,
  MenuAction,
  OpenFile,
  Overview,
  PageRecord,
  ReportPreview,
  Secrets,
  Section,
  SourceComparison,
  StateChange,
  Status,
  UpdateInfo,
  UpdateSettings,
  Window,
} from "../api/types";

type Listener<T> = (v: T) => void;

export function makeSection(over: Partial<Section> = {}): Section {
  return {
    id: "all",
    label: "All URLs",
    group: "crawl",
    view: "urls" as Section["view"],
    columns: ["url", "status_code"],
    inspect_field: "url",
    type_filters: true,
    screen: "grid",
    ...over,
  };
}

export function makeReport(over: Partial<ReportPreview> = {}): ReportPreview {
  return {
    score: {
      rubric_version: "0.1",
      rubric_status: "approved",
      rubric_source: "embedded",
      score: 72,
      coverage: 0.9,
      categories: [
        {
          id: "access",
          title: "Access",
          weight: 30,
          score: 80,
          coverage: 1,
          assessed_checks: 4,
          checks: [],
        },
      ],
      not_assessed: [],
      technical: { findings: 3, errors: 1, warnings: 1, notices: 1 },
    },
    findings: 3,
    blockers: 1,
    quick_wins: 2,
    markdown: "# Report\n",
    html: "<!DOCTYPE html><html><head><title>Report</title><style>p{color:red}</style></head><body><p>Report</p></body></html>",
    assessments: { key_present: false, key_env: "ANTHROPIC_API_KEY", stored: false },
    included_assessments: false,
    ...over,
  };
}

function win<T>(items: T[], offset = 0, limit = 100): Window<T> {
  return { items, offset, limit, total: items.length, has_more: false };
}

export function makeConfig(): config.CrawlConfig {
  return {
    mode: "spider",
    start_url: "",
    scope: "host",
    limits: { max_urls: 0, max_depth: 0, max_response_bytes: 20971520, request_timeout: "30s", max_redirects: 10 },
    filters: { check_external: true, check_images: false },
    speed: { workers: 5, per_host: 5, max_urls_per_second: 0, max_retries: 3, max_backoff: "1m0s" },
    robots: "respect",
    request: { user_agent: "default", cookies: false, basic_auth: {} },
    network_policy: "local",
    render: {
      mode: "off",
      tabs: 4,
      viewport: "mobile",
      block_media: true,
      idle_wait: "500ms",
      wait_cap: "5s",
      timeout: "30s",
      screenshot: false,
    },
    store: { raw_html: false, rendered_html: false, markdown: true },
    rules: {},
    agent: { markdown_probe: true, llms_txt: true },
    analysis: { near_duplicate_distance: 3 },
  } as unknown as config.CrawlConfig;
}

export function makeStatus(over: Partial<Status> = {}): Status {
  return {
    id: "c1",
    path: "/tmp/c1.crawl",
    state: "running",
    read_only: false,
    start_url: "https://site.test/",
    counters: {
      discovered: 0,
      queued: 0,
      in_flight: 0,
      done: 0,
      failed: 0,
      skipped: 0,
      rendered: 0,
      render_failed: 0,
      findings: 0,
      bytes_downloaded: 0,
    },
    urls_per_second: 0,
    ...over,
  } as Status;
}

/** Rows of a window: one cell, the row index as a URL. */
export function windowFor(req: GridRequest, total: number): GridWindow {
  const n = Math.max(0, Math.min(req.limit, total - req.offset));
  return {
    columns: [{ name: "url", type: "string" } as Column],
    rows: Array.from({ length: n }, (_, i) => ({ cells: [`https://site.test/p/${req.offset + i}`] })),
    offset: req.offset,
    limit: req.limit,
    total: req.count_total ? total : -1,
    has_more: req.offset + n < total,
    inspect_column: 0,
  };
}

export class FakeApi implements Api {
  calls: { name: string; args: unknown[] }[] = [];
  total = 1000;
  sectionsList: Section[] = [makeSection(), makeSection({ id: "external", label: "External", type_filters: false })];
  rowsHandler: (req: GridRequest) => Promise<GridWindow> = async (req) => windowFor(req, this.total);
  sourceText = "";
  countsOverride: { id: string; count: number }[] | null = null;
  startError: Error | null = null;
  opens: string[] = [];
  update: UpdateSettings = { enabled: true, endpoint: "https://updates.invalid/x.json", configured: false };
  findingsList: FindingsList = {
    items: [
      {
        finding_id: 1,
        rule_id: "TITLE_MISSING",
        title: "Missing page title",
        severity: Severity.SeverityError,
        category: Category.CategoryOnPage,
        url_count: 4,
        share: 0.04,
      },
      {
        finding_id: 2,
        rule_id: "H1_MULTIPLE",
        title: "Multiple H1 headings",
        severity: Severity.SeverityWarning,
        category: Category.CategoryOnPage,
        url_count: 2,
        share: 0.02,
      },
    ],
    offset: 0,
    limit: 100,
    total: 2,
    has_more: false,
    counts: [
      { severity: "", count: 2 },
      { severity: "error", count: 1 },
      { severity: "warning", count: 1 },
      { severity: "notice", count: 0 },
    ],
    pages: 100,
  };
  findingDetail: FindingDetail = {
    finding_id: 1,
    title: "Missing page title",
    id: "TITLE_MISSING",
    category: Category.CategoryOnPage,
    severity: Severity.SeverityError,
    kind: Kind.KindDeterministic,
    urls: [],
    url_count: 4,
    observed: "4 pages have no title.",
    evidence: [],
    rule: {
      rationale: [{ title: "Title links", url: "https://developers.google.com/search/docs/appearance/title-link" }],
    },
    why: "Search engines use the title.",
    fix: "Add a title.",
    validate: "Crawl again.",
    examples: [
      {
        url: "https://site.test/a",
        evidence: [{ url: "https://site.test/a", source: "raw", field: "title", value: "" }],
      },
    ],
    examples_total: 4,
    patterns: {
      groups: [
        { pattern: "https://site.test/blog/*", count: 3, example: "https://site.test/blog/a" },
        { pattern: "https://site.test/", count: 1, example: "https://site.test/" },
      ],
      grouped: 4,
      total: 4,
    },
  };
  findingUrls: FindingURL[] = [];
  comparison: Comparison = {
    url: "https://site.test/a",
    fields: [],
    render: { url: "https://site.test/a", rendered: false, console_errors: 0, failed_requests: 0, blocked_requests: 0 },
  };
  sources: SourceComparison = { url: "https://site.test/a", raw: [], rendered: [], raw_bytes: 0, rendered_bytes: 0 };
  record: PageRecord | null = null;
  access: AIAccessReport = {
    crawl_id: "c1",
    agent_list: { source: "embedded", checked: "2026-11-22", agents: 1 },
    origins: [],
    llms_txt: [],
    notes: [],
  };
  draft: LLMsTxtDraft = { text: "# Site\n", links: 1, omitted: 0 };
  reportPreview: ReportPreview = makeReport();
  assessment: AssessmentStatus = { key_present: false, key_env: "ANTHROPIC_API_KEY", stored: false };
  folders: Record<string, FolderNode[]> = {};
  depthList: DepthCount[] = [];
  overviewData: Overview = {
    urls: 120,
    external: 20,
    fetched: 100,
    pages: 100,
    indexable: 90,
    not_indexable: 10,
    redirects: 5,
    client_errors: 3,
    server_errors: 0,
    fetch_errors: 1,
    broken: 4,
    depths: [
      { depth: 0, pages: 1 },
      { depth: 1, pages: 40 },
    ],
    issue_types: 2,
    errors: 1,
    warnings: 1,
    notices: 0,
    top: [
      {
        finding_id: 1,
        rule_id: "TITLE_MISSING",
        title: "Missing page title",
        severity: Severity.SeverityError,
        url_count: 4,
        share: 0.04,
      },
      {
        finding_id: 2,
        rule_id: "H1_MULTIPLE",
        title: "Multiple H1 headings",
        severity: Severity.SeverityWarning,
        url_count: 2,
        share: 0.02,
      },
    ],
  };
  dupes: DuplicateGroups = { items: [], offset: 0, limit: 100, total: 0, has_more: false, kinds: [] };
  members: string[] = [];
  savePath: string | null = null;
  dirPath: string | null = null;
  private listeners = {
    stats: new Set<Listener<CrawlStats>>(),
    state: new Set<Listener<StateChange>>(),
    changed: new Set<Listener<DataChanged>>(),
    job: new Set<Listener<JobProgress>>(),
    open: new Set<Listener<OpenFile>>(),
    menu: new Set<Listener<MenuAction>>(),
  };

  fireOpen(o: OpenFile) {
    for (const l of this.listeners.open) l(o);
  }
  fireMenu(m: MenuAction) {
    for (const l of this.listeners.menu) l(m);
  }

  private rec(name: string, ...args: unknown[]) {
    this.calls.push({ name, args });
  }

  callsOf(name: string) {
    return this.calls.filter((c) => c.name === name);
  }

  fireChanged(d: DataChanged) {
    for (const l of this.listeners.changed) l(d);
  }
  fireState(s: StateChange) {
    for (const l of this.listeners.state) l(s);
  }
  fireStats(s: CrawlStats) {
    for (const l of this.listeners.stats) l(s);
  }

  async appInfo() {
    return {
      name: "X",
      product_name: "X",
      version: "dev",
      file_ext: ".x",
      licence: "Apache-2.0",
      data_dir: "/data",
      platform: "linux/amd64",
      go: "go1",
    };
  }
  async activeProfile() {
    return { name: "", config: makeConfig() };
  }
  async setActiveProfile(name: string) {
    this.rec("setActiveProfile", name);
  }
  async profiles() {
    return [];
  }
  async loadProfile() {
    return makeConfig();
  }
  async saveProfile(name: string, cfg: config.CrawlConfig) {
    this.rec("saveProfile", name, cfg);
  }
  async deleteProfile() {}
  async defaultConfig() {
    return makeConfig();
  }
  async validateConfig() {}
  async userAgents() {
    return [];
  }
  async browser() {
    return { source: "none" } as Awaited<ReturnType<Api["browser"]>>;
  }
  async installBrowser() {
    return "browser-1";
  }
  async recent() {
    return [];
  }
  async forgetRecent() {}
  async renameProfile(from: string, to: string) {
    this.rec("renameProfile", from, to);
  }
  async updateSettings() {
    return this.update;
  }
  async setUpdateCheck(enabled: boolean) {
    this.rec("setUpdateCheck", enabled);
    this.update = { ...this.update, enabled };
  }
  async checkForUpdate(): Promise<UpdateInfo> {
    this.rec("checkForUpdate");
    return { configured: this.update.configured, current: "dev", newer: false };
  }
  async startWith(cfg: config.CrawlConfig, secrets: Secrets) {
    this.rec("startWith", cfg, secrets);
    if (this.startError) throw this.startError;
    return makeStatus({ start_url: cfg.start_url });
  }
  async resumeWith(id: string, secrets: Secrets) {
    this.rec("resumeWith", id, secrets);
  }
  async pendingOpens() {
    this.rec("pendingOpens");
    const o = this.opens;
    this.opens = [];
    return o;
  }
  async findings(id: string, severity: string, offset: number, limit: number) {
    this.rec("findings", id, severity, offset, limit);
    return this.findingsList;
  }
  async finding(id: string, findingId: number) {
    this.rec("finding", id, findingId);
    return this.findingDetail;
  }
  async findingURLs(id: string, findingId: number, offset: number, limit: number) {
    this.rec("findingURLs", id, findingId, offset, limit);
    return win(this.findingUrls, offset, limit);
  }
  async compare(id: string, url: string) {
    this.rec("compare", id, url);
    return this.comparison;
  }
  async compareSources(id: string, url: string) {
    this.rec("compareSources", id, url);
    return this.sources;
  }
  async saveSources(id: string, url: string, dir: string) {
    this.rec("saveSources", id, url, dir);
    return [`${dir}/a.raw.html`, `${dir}/a.rendered.html`];
  }
  async agentRecord(id: string, url: string) {
    this.rec("agentRecord", id, url);
    return this.record;
  }
  async aiAccess(id: string) {
    this.rec("aiAccess", id);
    return this.access;
  }
  async draftLLMsTxt(id: string, maxLinks: number) {
    this.rec("draftLLMsTxt", id, maxLinks);
    return this.draft;
  }
  async saveLLMsTxt(id: string, maxLinks: number, path: string) {
    this.rec("saveLLMsTxt", id, maxLinks, path);
    return path;
  }
  async report(id: string, include: boolean) {
    this.rec("report", id, include);
    return this.reportPreview;
  }
  async assessmentStatus(id: string) {
    this.rec("assessmentStatus", id);
    return this.assessment;
  }
  async structure(id: string, prefix: string, offset: number, limit: number) {
    this.rec("structure", id, prefix, offset, limit);
    return win(this.folders[prefix] ?? [], offset, limit);
  }
  fixPromptText = "PROMPT FOR THE ASSISTANT";
  async fixPrompt(id: string) {
    this.rec("fixPrompt", id);
    return this.fixPromptText;
  }
  async overview(id: string) {
    this.rec("overview", id);
    return this.overviewData;
  }
  async depths(id: string) {
    this.rec("depths", id);
    return this.depthList;
  }
  async duplicates(id: string, kind: string, offset: number, limit: number) {
    this.rec("duplicates", id, kind, offset, limit);
    return this.dupes;
  }
  async duplicateMembers(id: string, groupId: number, offset: number, limit: number) {
    this.rec("duplicateMembers", id, groupId, offset, limit);
    return win(this.members, offset, limit);
  }
  async exportFindingURLs(id: string, findingId: number, path: string) {
    this.rec("exportFindingURLs", id, findingId, path);
    return "export-2";
  }
  async start(cfg: config.CrawlConfig) {
    this.rec("start", cfg);
    if (this.startError) throw this.startError;
    return makeStatus({ start_url: cfg.start_url });
  }
  async open(path: string) {
    this.rec("open", path);
    return makeStatus();
  }
  async status() {
    return makeStatus();
  }
  async pause(id: string) {
    this.rec("pause", id);
  }
  async resume(id: string) {
    this.rec("resume", id);
  }
  async stop(id: string) {
    this.rec("stop", id);
    return "analysis-1";
  }
  async close(id: string) {
    this.rec("close", id);
  }
  async sections() {
    return this.sectionsList;
  }
  async typeFilters() {
    return [
      { id: "all", label: "All" },
      { id: "html", label: "HTML" },
    ];
  }
  async fields() {
    return [];
  }
  rows(req: GridRequest) {
    this.rec("rows", req);
    return this.rowsHandler(req);
  }
  async counts(id: string) {
    this.rec("counts", id);
    return this.countsOverride ?? [{ id: "all", count: this.total }];
  }
  async details(): Promise<never> {
    throw new Error("not in this test");
  }
  async links(): Promise<never> {
    throw new Error("not in this test");
  }
  async source(id: string, url: string, rep: string, offset: number) {
    this.rec("source", id, url, rep, offset);
    return {
      url,
      representation: rep,
      content: this.sourceText,
      offset,
      total_bytes: this.sourceText.length,
      truncated: false,
    } as Awaited<ReturnType<Api["source"]>>;
  }
  async exportFormats() {
    return [];
  }
  async startExport(input: Parameters<Api["startExport"]>[0]) {
    this.rec("startExport", input);
    return "export-1";
  }
  async cancelJob() {}
  async pickCrawlFile() {
    return null;
  }
  async pickSavePath(title: string, suggested: string) {
    this.rec("pickSavePath", title, suggested);
    return this.savePath;
  }
  async pickDirectory(title: string) {
    this.rec("pickDirectory", title);
    return this.dirPath;
  }
  async copyText(text: string) {
    this.rec("copyText", text);
  }
  onStats(f: Listener<CrawlStats>) {
    this.listeners.stats.add(f);
    return () => this.listeners.stats.delete(f);
  }
  onState(f: Listener<StateChange>) {
    this.listeners.state.add(f);
    return () => this.listeners.state.delete(f);
  }
  onChanged(f: Listener<DataChanged>) {
    this.listeners.changed.add(f);
    return () => this.listeners.changed.delete(f);
  }
  onJob(f: Listener<JobProgress>) {
    this.listeners.job.add(f);
    return () => this.listeners.job.delete(f);
  }
  onOpenFile(f: Listener<OpenFile>) {
    this.listeners.open.add(f);
    return () => this.listeners.open.delete(f);
  }
  onMenu(f: Listener<MenuAction>) {
    this.listeners.menu.add(f);
    return () => this.listeners.menu.delete(f);
  }
}
