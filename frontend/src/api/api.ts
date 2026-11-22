// SPDX-License-Identifier: Apache-2.0
// Api is everything the interface asks of the Go side. The app uses
// wailsApi (the generated bindings and the Wails runtime); tests pass a
// fake. Nothing here holds crawl data: every list is a window.

import type {
  ActiveProfile,
  AppInfo,
  BrowserInfo,
  CrawlID,
  CrawlStats,
  config,
  DataChanged,
  ExportFormatInfo,
  ExportInput,
  Field,
  GridRequest,
  GridWindow,
  JobProgress,
  Link,
  LinkDirection,
  PageDetails,
  Recent,
  Representation,
  Section,
  SectionCount,
  SourceView,
  StateChange,
  Status,
  TypeFilter,
  Window,
} from "./types";

export type Unsubscribe = () => void;

export interface Api {
  appInfo(): Promise<AppInfo>;
  activeProfile(): Promise<ActiveProfile>;
  setActiveProfile(name: string): Promise<void>;
  profiles(): Promise<string[]>;
  loadProfile(name: string): Promise<config.CrawlConfig>;
  saveProfile(name: string, cfg: config.CrawlConfig): Promise<void>;
  deleteProfile(name: string): Promise<void>;
  defaultConfig(): Promise<config.CrawlConfig>;
  validateConfig(cfg: config.CrawlConfig): Promise<void>;
  userAgents(): Promise<config.UserAgentPreset[]>;
  browser(): Promise<BrowserInfo>;
  installBrowser(): Promise<string>;
  recent(): Promise<Recent[]>;
  forgetRecent(path: string): Promise<void>;

  start(cfg: config.CrawlConfig): Promise<Status>;
  open(path: string): Promise<Status>;
  status(id: CrawlID): Promise<Status>;
  pause(id: CrawlID): Promise<void>;
  resume(id: CrawlID): Promise<void>;
  stop(id: CrawlID): Promise<string>;
  close(id: CrawlID): Promise<void>;

  sections(): Promise<Section[]>;
  typeFilters(): Promise<TypeFilter[]>;
  fields(view: string): Promise<Field[]>;
  rows(req: GridRequest): Promise<GridWindow>;
  counts(id: CrawlID): Promise<SectionCount[]>;
  details(id: CrawlID, url: string): Promise<PageDetails>;
  links(id: CrawlID, url: string, dir: LinkDirection, offset: number, limit: number): Promise<Window<Link>>;
  source(id: CrawlID, url: string, rep: Representation, offset: number): Promise<SourceView>;

  exportFormats(): Promise<ExportFormatInfo[]>;
  startExport(input: ExportInput): Promise<string>;
  cancelJob(id: string): Promise<void>;

  /** File dialogs; null when the user cancels. */
  pickCrawlFile(ext: string): Promise<string | null>;
  pickSavePath(title: string, suggested: string): Promise<string | null>;
  pickDirectory(title: string): Promise<string | null>;
  copyText(text: string): Promise<void>;

  onStats(f: (s: CrawlStats) => void): Unsubscribe;
  onState(f: (s: StateChange) => void): Unsubscribe;
  onChanged(f: (d: DataChanged) => void): Unsubscribe;
  onJob(f: (j: JobProgress) => void): Unsubscribe;
}
