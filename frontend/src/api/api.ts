// SPDX-License-Identifier: Apache-2.0
// Api is everything the interface asks of the Go side. The app uses
// wailsApi (the generated bindings and the Wails runtime); tests pass a
// fake. Nothing here holds crawl data: every list is a window.

import type {
  ActiveProfile,
  AIAccessReport,
  AppInfo,
  AssessmentStatus,
  BrowserInfo,
  Comparison,
  CrawlID,
  CrawlStats,
  config,
  DataChanged,
  DepthCount,
  DuplicateGroups,
  ExportFormatInfo,
  ExportInput,
  Field,
  FindingDetail,
  FindingsList,
  FindingURL,
  FolderNode,
  GridRequest,
  GridWindow,
  JobProgress,
  Link,
  LinkDirection,
  LLMsTxtDraft,
  MenuAction,
  OpenFile,
  Overview,
  PageDetails,
  PageRecord,
  Recent,
  ReportPreview,
  Representation,
  Secrets,
  Section,
  SectionCount,
  SourceComparison,
  SourceView,
  StateChange,
  Status,
  TypeFilter,
  UpdateInfo,
  UpdateSettings,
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

  renameProfile(from: string, to: string): Promise<void>;
  updateSettings(): Promise<UpdateSettings>;
  setUpdateCheck(enabled: boolean): Promise<void>;
  checkForUpdate(): Promise<UpdateInfo>;

  start(cfg: config.CrawlConfig): Promise<Status>;
  /** Starts a crawl with credentials held in memory only. */
  startWith(cfg: config.CrawlConfig, secrets: Secrets): Promise<Status>;
  resumeWith(id: CrawlID, secrets: Secrets): Promise<void>;
  /** Crawl files the operating system asked to open, taken once. */
  pendingOpens(): Promise<string[]>;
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

  findings(id: CrawlID, severity: string, offset: number, limit: number): Promise<FindingsList>;
  finding(id: CrawlID, findingId: number): Promise<FindingDetail>;
  findingURLs(id: CrawlID, findingId: number, offset: number, limit: number): Promise<Window<FindingURL>>;
  compare(id: CrawlID, url: string): Promise<Comparison>;
  compareSources(id: CrawlID, url: string): Promise<SourceComparison>;
  saveSources(id: CrawlID, url: string, dir: string): Promise<string[]>;
  agentRecord(id: CrawlID, url: string): Promise<PageRecord | null>;
  aiAccess(id: CrawlID): Promise<AIAccessReport>;
  draftLLMsTxt(id: CrawlID, maxLinks: number): Promise<LLMsTxtDraft>;
  saveLLMsTxt(id: CrawlID, maxLinks: number, path: string): Promise<string>;
  report(id: CrawlID, includeAssessments: boolean): Promise<ReportPreview>;
  /** The summary a crawl opens on: the same figures as the report's first section. */
  overview(id: CrawlID): Promise<Overview>;
  /** A prompt for a coding assistant to paste together with the exported report. */
  fixPrompt(id: CrawlID): Promise<string>;
  assessmentStatus(id: CrawlID): Promise<AssessmentStatus>;
  structure(id: CrawlID, prefix: string, offset: number, limit: number): Promise<Window<FolderNode>>;
  depths(id: CrawlID): Promise<DepthCount[]>;
  duplicates(id: CrawlID, kind: string, offset: number, limit: number): Promise<DuplicateGroups>;
  duplicateMembers(id: CrawlID, groupId: number, offset: number, limit: number): Promise<Window<string>>;

  exportFormats(): Promise<ExportFormatInfo[]>;
  exportFindingURLs(id: CrawlID, findingId: number, path: string): Promise<string>;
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
  onOpenFile(f: (o: OpenFile) => void): Unsubscribe;
  onMenu(f: (m: MenuAction) => void): Unsubscribe;
}
