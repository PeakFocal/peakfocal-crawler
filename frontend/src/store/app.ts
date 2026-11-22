// SPDX-License-Identifier: Apache-2.0
// App-level state: screens, the open crawl and its live stats, profiles,
// recent crawls and background jobs.

import { createStore } from "zustand/vanilla";
import type { Api, Unsubscribe } from "../api/api";
import type {
  ActiveProfile,
  AppInfo,
  BrowserInfo,
  CrawlStats,
  config,
  JobProgress,
  Recent,
  Status,
} from "../api/types";

export type Screen = "start" | "settings" | "workspace";

export interface Notice {
  tone: "error" | "info";
  text: string;
}

export interface AppState {
  ready: boolean;
  info: AppInfo | null;
  active: ActiveProfile | null;
  recent: Recent[];
  profiles: string[];
  userAgents: config.UserAgentPreset[];
  browser: BrowserInfo | null;
  screen: Screen;
  /** The settings being edited on the New crawl screen. */
  draft: config.CrawlConfig | null;
  /** The profile the draft came from ("" for the defaults). */
  draftProfile: string;
  crawl: Status | null;
  stats: CrawlStats | null;
  jobs: Record<string, JobProgress>;
  notice: Notice | null;
  busy: boolean;

  init(): Promise<void>;
  dispose(): void;
  quickStart(url: string): Promise<void>;
  configure(url: string): Promise<void>;
  setDraft(update: (c: config.CrawlConfig) => config.CrawlConfig): void;
  applyProfile(name: string): Promise<void>;
  saveProfile(name: string): Promise<void>;
  startDraft(): Promise<void>;
  cancelSettings(): void;
  openFile(path?: string): Promise<void>;
  forgetRecent(path: string): Promise<void>;
  pause(): Promise<void>;
  resume(): Promise<void>;
  stop(): Promise<void>;
  closeCrawl(): Promise<void>;
  installBrowser(): Promise<void>;
  setNotice(n: Notice | null): void;
  dismissJob(id: string): void;
}

export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return "Something went wrong.";
}

/** Adds a scheme when the user typed a bare host. */
export function normaliseStartURL(input: string): string {
  const s = input.trim();
  if (s === "") return s;
  return /^[a-z][a-z0-9+.-]*:\/\//i.test(s) ? s : `https://${s}`;
}

export function createAppStore(api: Api) {
  const subs: Unsubscribe[] = [];
  return createStore<AppState>()((set, get) => {
    const fail = (e: unknown) => set({ notice: { tone: "error", text: errorText(e) }, busy: false });

    const refreshHome = async () => {
      const [active, recent, profiles] = await Promise.all([api.activeProfile(), api.recent(), api.profiles()]);
      set({ active, recent, profiles });
    };

    const enter = (crawl: Status) => set({ crawl, stats: null, screen: "workspace", busy: false, notice: null });

    return {
      ready: false,
      info: null,
      active: null,
      recent: [],
      profiles: [],
      userAgents: [],
      browser: null,
      screen: "start",
      draft: null,
      draftProfile: "",
      crawl: null,
      stats: null,
      jobs: {},
      notice: null,
      busy: false,

      async init() {
        subs.push(
          api.onStats((s) => {
            if (get().crawl?.id === s.status.id) set({ stats: s, crawl: s.status });
          }),
          api.onState((c) => {
            const cur = get().crawl;
            if (cur && cur.id === c.id) set({ crawl: { ...cur, state: c.to, error: c.error ?? cur.error } });
          }),
          api.onJob((j) => set({ jobs: { ...get().jobs, [j.job_id]: j } })),
        );
        try {
          const [info, userAgents] = await Promise.all([api.appInfo(), api.userAgents()]);
          set({ info, userAgents });
          await refreshHome();
          set({ ready: true });
        } catch (e) {
          set({ ready: true });
          fail(e);
        }
      },

      dispose() {
        for (const u of subs.splice(0)) u();
      },

      async quickStart(url) {
        const start = normaliseStartURL(url);
        if (start === "") {
          set({ notice: { tone: "error", text: "Enter the address of the website to crawl." } });
          return;
        }
        set({ busy: true, notice: null });
        try {
          const active = get().active ?? (await api.activeProfile());
          // The start screen crawls from a URL, whatever source the
          // profile was saved with.
          enter(await api.start({ ...active.config, mode: "spider" as config.CrawlConfig["mode"], start_url: start }));
        } catch (e) {
          fail(e);
        }
      },

      async configure(url) {
        set({ busy: true, notice: null });
        try {
          const active = get().active ?? (await api.activeProfile());
          const browser = await api.browser().catch(() => null);
          set({
            draft: { ...active.config, start_url: normaliseStartURL(url) },
            draftProfile: active.name,
            browser,
            screen: "settings",
            busy: false,
          });
        } catch (e) {
          fail(e);
        }
      },

      setDraft(update) {
        const d = get().draft;
        if (d) set({ draft: update(d) });
      },

      async applyProfile(name) {
        const d = get().draft;
        if (!d) return;
        try {
          const c = name === "" ? await api.defaultConfig() : await api.loadProfile(name);
          // A profile holds settings, not a target: keep what is typed.
          set({
            draft: { ...c, mode: d.mode, start_url: d.start_url, urls: d.urls, sitemap_url: d.sitemap_url },
            draftProfile: name,
          });
        } catch (e) {
          fail(e);
        }
      },

      async saveProfile(name) {
        const d = get().draft;
        if (!d) return;
        try {
          await api.saveProfile(name, d);
          await api.setActiveProfile(name);
          set({ draftProfile: name, notice: { tone: "info", text: `Saved profile “${name}”.` } });
          await refreshHome();
        } catch (e) {
          fail(e);
        }
      },

      async startDraft() {
        const d = get().draft;
        if (!d) return;
        set({ busy: true, notice: null });
        try {
          await api.validateConfig(d);
          enter(await api.start(d));
        } catch (e) {
          fail(e);
        }
      },

      cancelSettings() {
        set({ screen: "start", draft: null, notice: null });
      },

      async openFile(path) {
        try {
          const ext = get().info?.file_ext ?? "";
          const chosen = path ?? (await api.pickCrawlFile(ext));
          if (!chosen) return;
          set({ busy: true, notice: null });
          enter(await api.open(chosen));
        } catch (e) {
          fail(e);
        }
      },

      async forgetRecent(path) {
        try {
          await api.forgetRecent(path);
          set({ recent: await api.recent() });
        } catch (e) {
          fail(e);
        }
      },

      async pause() {
        const c = get().crawl;
        if (c) await api.pause(c.id).catch(fail);
      },
      async resume() {
        const c = get().crawl;
        if (c) await api.resume(c.id).catch(fail);
      },
      async stop() {
        const c = get().crawl;
        if (c) await api.stop(c.id).catch(fail);
      },

      async closeCrawl() {
        const c = get().crawl;
        set({ busy: true });
        try {
          if (c) await api.close(c.id);
          set({ crawl: null, stats: null, screen: "start", busy: false });
          await refreshHome();
        } catch (e) {
          fail(e);
        }
      },

      async installBrowser() {
        try {
          await api.installBrowser();
        } catch (e) {
          fail(e);
        }
      },

      setNotice(n) {
        set({ notice: n });
      },

      dismissJob(id) {
        const { [id]: _gone, ...rest } = get().jobs;
        set({ jobs: rest });
      },
    };
  });
}

export type AppStore = ReturnType<typeof createAppStore>;
