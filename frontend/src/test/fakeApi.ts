// SPDX-License-Identifier: Apache-2.0
// A fake Api for component and store tests: answers come from the
// handlers below, every call is recorded, events are fired by hand.

import type { Api } from "../api/api";
import type {
  Column,
  CrawlStats,
  config,
  DataChanged,
  GridRequest,
  GridWindow,
  JobProgress,
  Section,
  StateChange,
  Status,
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
    ...over,
  };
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
    path: "/tmp/c1.sitewise",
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
  startError: Error | null = null;
  private listeners = {
    stats: new Set<Listener<CrawlStats>>(),
    state: new Set<Listener<StateChange>>(),
    changed: new Set<Listener<DataChanged>>(),
    job: new Set<Listener<JobProgress>>(),
  };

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
    return { name: "X", product_name: "X", version: "dev", file_ext: ".x", licence: "Apache-2.0", data_dir: "/data" };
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
    return [{ id: "all", count: this.total }];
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
  async startExport() {
    return "export-1";
  }
  async cancelJob() {}
  async pickCrawlFile() {
    return null;
  }
  async pickSavePath() {
    return null;
  }
  async pickDirectory() {
    return null;
  }
  async copyText() {}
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
}
