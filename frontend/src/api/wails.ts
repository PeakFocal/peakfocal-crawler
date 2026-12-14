// SPDX-License-Identifier: Apache-2.0
// The Api over the generated Wails bindings.

import { Clipboard, Dialogs, Events } from "@wailsio/runtime";
import * as Ev from "../../bindings/events";
import * as Analysis from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/desktop/analysisapi";
import * as Crawl from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/desktop/crawlapi";
import * as Data from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/desktop/dataapi";
import * as Exports from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/desktop/exportapi";
import * as Settings from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/desktop/settingsapi";
import type { View } from "../../bindings/github.com/PeakFocal/peakfocal-crawler/internal/query/models";
import type { Api } from "./api";

const list = async <T>(p: Promise<T[] | null>): Promise<T[]> => (await p) ?? [];

export const wailsApi: Api = {
  appInfo: () => Settings.AppInfo(),
  activeProfile: () => Settings.ActiveProfile(),
  setActiveProfile: (name) => Settings.SetActiveProfile(name),
  profiles: () => list(Settings.Profiles()),
  loadProfile: (name) => Settings.LoadProfile(name),
  saveProfile: (name, cfg) => Settings.SaveProfile(name, cfg),
  deleteProfile: (name) => Settings.DeleteProfile(name),
  defaultConfig: () => Settings.DefaultConfig(),
  validateConfig: (cfg) => Settings.ValidateConfig(cfg),
  userAgents: () => list(Settings.UserAgents()),
  browser: () => Settings.Browser(),
  installBrowser: () => Settings.InstallBrowser(),
  recent: () => list(Settings.Recent()),
  forgetRecent: (path) => Settings.ForgetRecent(path),

  renameProfile: (from, to) => Settings.RenameProfile(from, to),
  updateSettings: () => Settings.UpdateSettings(),
  setUpdateCheck: (enabled) => Settings.SetUpdateCheck(enabled),
  checkForUpdate: () => Settings.CheckForUpdate(),

  start: (cfg) => Crawl.Start(cfg),
  startWith: (cfg, secrets) => Crawl.StartWith(cfg, secrets),
  resumeWith: (id, secrets) => Crawl.ResumeWith(id, secrets),
  pendingOpens: () => list(Crawl.PendingOpens()),
  open: (path) => Crawl.Open(path),
  status: (id) => Crawl.Status(id),
  pause: (id) => Crawl.Pause(id),
  resume: (id) => Crawl.Resume(id),
  stop: (id) => Crawl.Stop(id),
  close: (id) => Crawl.Close(id),

  sections: () => list(Data.Sections()),
  typeFilters: () => list(Data.TypeFilters()),
  fields: (view) => list(Data.Fields(view as View)),
  rows: (req) => Data.Rows(req),
  counts: (id) => list(Data.Counts(id)),
  details: (id, url) => Data.Details(id, url),
  links: (id, url, dir, offset, limit) => Data.Links(id, url, dir, offset, limit),
  source: (id, url, rep, offset) => Data.Source(id, url, rep, offset),

  findings: (id, severity, offset, limit) => Analysis.Findings(id, severity, offset, limit),
  finding: (id, findingId) => Analysis.Finding(id, findingId),
  findingURLs: (id, findingId, offset, limit) => Analysis.FindingURLs(id, findingId, offset, limit),
  compare: (id, url) => Analysis.Compare(id, url),
  compareSources: (id, url) => Analysis.CompareSources(id, url),
  saveSources: (id, url, dir) => list(Analysis.SaveSources(id, url, dir)),
  agentRecord: (id, url) => Analysis.AgentRecord(id, url),
  aiAccess: (id) => Analysis.AIAccess(id),
  draftLLMsTxt: (id, maxLinks) => Analysis.DraftLLMsTxt(id, maxLinks),
  saveLLMsTxt: (id, maxLinks, path) => Analysis.SaveLLMsTxt(id, maxLinks, path),
  report: (id, include) => Analysis.Report(id, include),
  overview: (id) => Analysis.Overview(id),
  fixPrompt: (id) => Analysis.FixPrompt(id),
  assessmentStatus: (id) => Analysis.AssessmentStatus(id),
  structure: (id, prefix, offset, limit) => Analysis.Structure(id, prefix, offset, limit),
  depths: (id) => list(Analysis.Depths(id)),
  duplicates: (id, kind, offset, limit) => Analysis.Duplicates(id, kind, offset, limit),
  duplicateMembers: (id, groupId, offset, limit) => Analysis.DuplicateMembers(id, groupId, offset, limit),

  exportFormats: () => list(Exports.Formats()),
  exportFindingURLs: (id, findingId, path) => Exports.StartFindingURLs(id, findingId, path),
  startExport: (input) => Exports.Start(input),
  cancelJob: (id) => Settings.CancelJob(id),

  pickCrawlFile: async (ext) => {
    const r = await Dialogs.OpenFile({
      Title: "Open crawl file",
      CanChooseFiles: true,
      CanChooseDirectories: false,
      AllowsMultipleSelection: false,
      Filters: [{ DisplayName: `Crawl files (*${ext})`, Pattern: `*${ext}` }],
    });
    return typeof r === "string" && r !== "" ? r : null;
  },
  pickSavePath: async (title, suggested) => {
    const r = await Dialogs.SaveFile({ Title: title, Filename: suggested, CanCreateDirectories: true });
    return r !== "" ? r : null;
  },
  pickDirectory: async (title) => {
    const r = await Dialogs.OpenFile({
      Title: title,
      CanChooseFiles: false,
      CanChooseDirectories: true,
      CanCreateDirectories: true,
      AllowsMultipleSelection: false,
    });
    return typeof r === "string" && r !== "" ? r : null;
  },
  copyText: async (text) => {
    await Clipboard.SetText(text);
  },

  onStats: (f) => Events.On(Ev.CrawlStats, (e) => f(e.data)),
  onState: (f) => Events.On(Ev.CrawlState, (e) => f(e.data)),
  onChanged: (f) => Events.On(Ev.CrawlChanged, (e) => f(e.data)),
  onJob: (f) => Events.On(Ev.JobProgress, (e) => f(e.data)),
  onOpenFile: (f) => Events.On(Ev.AppOpenFile, (e) => f(e.data)),
  onMenu: (f) => Events.On(Ev.AppMenu, (e) => f(e.data)),
};
