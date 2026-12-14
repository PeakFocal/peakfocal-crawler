// SPDX-License-Identifier: Apache-2.0
// New crawl: every setting of mockup 02, bound to config.CrawlConfig.

import { Check, Download, Play, Save, TriangleAlert } from "lucide-react";
import { type ReactNode, useState } from "react";
import type { config } from "../api/types";
import { Notice } from "../components/Notice";
import { Button, Checkbox, Hint, Label, OptionCard, SectionTitle, Select, TextInput } from "../components/ui";
import { brand } from "../generated/brand";
import { useApp } from "../store/context";
import { AccessSection } from "./AccessSection";

type Cfg = config.CrawlConfig;

/** Parses a non-negative whole number; empty or invalid text is 0. */
export function wholeNumber(text: string): number {
  const n = Number.parseInt(text.trim(), 10);
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** One pattern per line, blank lines dropped. */
export function lines(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
}

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return "the start host";
  }
}

const waitChoices = ["1s", "2s", "5s", "10s", "15s"];

function Divider() {
  return <hr className="my-7 border-border" />;
}

function Grid3({ children }: { children: ReactNode }) {
  return <div className="grid grid-cols-3 gap-4">{children}</div>;
}

export function SettingsScreen() {
  const draft = useApp((s) => s.draft);
  const draftProfile = useApp((s) => s.draftProfile);
  const profiles = useApp((s) => s.profiles);
  const userAgents = useApp((s) => s.userAgents);
  const browser = useApp((s) => s.browser);
  const busy = useApp((s) => s.busy);
  const jobs = useApp((s) => s.jobs);
  const setDraft = useApp((s) => s.setDraft);
  const applyProfile = useApp((s) => s.applyProfile);
  const saveProfile = useApp((s) => s.saveProfile);
  const startDraft = useApp((s) => s.startDraft);
  const cancel = useApp((s) => s.cancelSettings);
  const installBrowser = useApp((s) => s.installBrowser);
  const [profileName, setProfileName] = useState<string | null>(null);

  if (!draft) return null;
  const set = (f: (c: Cfg) => Cfg) => setDraft(f);
  const downloading = Object.values(jobs).some((j) => j.kind === "browser" && j.stage === "running");

  return (
    <main className="h-full overflow-y-auto py-10">
      <form
        className="mx-auto max-w-[1000px] rounded-lg border border-border bg-surface px-8 py-8"
        onSubmit={(e) => {
          e.preventDefault();
          void startDraft();
        }}
      >
        <h1 className="font-heading text-2xl font-semibold">New crawl</h1>
        <p className="mt-1 text-sm text-muted">Settings are saved with the crawl file, so you can re-run it later.</p>

        <div className="mt-6 grid grid-cols-[2fr_1fr_1fr] gap-4">
          <div>
            {draft.mode === "list" ? (
              <>
                <Label htmlFor="urls">URLs to crawl (one per line)</Label>
                <textarea
                  id="urls"
                  className="h-24 w-full rounded-md border border-border bg-bg p-3 font-mono text-sm focus:border-accent focus:outline-none"
                  spellCheck={false}
                  value={(draft.urls ?? []).join("\n")}
                  onChange={(e) => set((c) => ({ ...c, urls: lines(e.target.value) }))}
                />
              </>
            ) : draft.mode === "sitemap" ? (
              <>
                <Label htmlFor="sitemap-url">Sitemap URL</Label>
                <TextInput
                  id="sitemap-url"
                  mono
                  value={draft.sitemap_url ?? ""}
                  onChange={(e) => set((c) => ({ ...c, sitemap_url: e.target.value }))}
                />
              </>
            ) : (
              <>
                <Label htmlFor="start-url">Start URL</Label>
                <TextInput
                  id="start-url"
                  mono
                  value={draft.start_url ?? ""}
                  onChange={(e) => set((c) => ({ ...c, start_url: e.target.value }))}
                />
              </>
            )}
          </div>
          <div>
            <Label htmlFor="mode">Source</Label>
            <Select
              id="mode"
              value={draft.mode}
              onChange={(e) => set((c) => ({ ...c, mode: e.target.value as Cfg["mode"] }))}
            >
              <option value="spider">Crawl from URL</option>
              <option value="list">List of URLs</option>
              <option value="sitemap">URLs of a sitemap</option>
            </Select>
          </div>
          <div>
            <Label htmlFor="profile">Profile</Label>
            <Select id="profile" value={draftProfile} onChange={(e) => void applyProfile(e.target.value)}>
              <option value="">Default</option>
              {profiles.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </Select>
          </div>
        </div>

        <Divider />
        <SectionTitle>Scope</SectionTitle>
        <Grid3>
          <OptionCard
            name="scope"
            checked={draft.scope === "subdomains"}
            onSelect={() => set((c) => ({ ...c, scope: "subdomains" as Cfg["scope"] }))}
            title="Whole site"
            description="Host and its subdomains"
          />
          <OptionCard
            name="scope"
            checked={draft.scope === "host"}
            onSelect={() => set((c) => ({ ...c, scope: "host" as Cfg["scope"] }))}
            title="This host only"
            description={hostOf(draft.start_url ?? "")}
          />
          <OptionCard
            name="scope"
            checked={draft.scope === "folder"}
            onSelect={() => set((c) => ({ ...c, scope: "folder" as Cfg["scope"] }))}
            title="This folder only"
            description="Start URL path and below"
          />
        </Grid3>
        <div className="mt-4">
          <Grid3>
            <div>
              <Label htmlFor="max-urls">Maximum URLs</Label>
              <TextInput
                id="max-urls"
                inputMode="numeric"
                placeholder="No limit"
                value={draft.limits.max_urls > 0 ? String(draft.limits.max_urls) : ""}
                onChange={(e) => set((c) => ({ ...c, limits: { ...c.limits, max_urls: wholeNumber(e.target.value) } }))}
              />
            </div>
            <div>
              <Label htmlFor="max-depth">Maximum depth</Label>
              <TextInput
                id="max-depth"
                inputMode="numeric"
                placeholder="No limit"
                value={draft.limits.max_depth > 0 ? String(draft.limits.max_depth) : ""}
                onChange={(e) =>
                  set((c) => ({ ...c, limits: { ...c.limits, max_depth: wholeNumber(e.target.value) } }))
                }
              />
            </div>
            <div>
              <Label htmlFor="exclude">Exclude patterns</Label>
              <textarea
                id="exclude"
                rows={2}
                className="w-full rounded-md border border-border bg-bg px-3 py-2 font-mono text-xs focus:border-accent focus:outline-none"
                spellCheck={false}
                placeholder={"/cart\n\\?sort="}
                value={(draft.filters.exclude ?? []).join("\n")}
                onChange={(e) => set((c) => ({ ...c, filters: { ...c.filters, exclude: lines(e.target.value) } }))}
              />
              <Hint>Regular expressions, one per line</Hint>
            </div>
          </Grid3>
        </div>

        <Divider />
        <SectionTitle>Speed and identity</SectionTitle>
        <Grid3>
          <div>
            <Label htmlFor="workers">Parallel requests</Label>
            <TextInput
              id="workers"
              inputMode="numeric"
              value={String(draft.speed.workers)}
              onChange={(e) =>
                set((c) => {
                  const workers = Math.min(100, Math.max(1, wholeNumber(e.target.value) || 1));
                  // One number on this screen: the per-host cap follows it
                  // (most crawls are of one host).
                  return { ...c, speed: { ...c.speed, workers, per_host: workers } };
                })
              }
            />
            <Hint>Also the limit per host</Hint>
          </div>
          <div>
            <Label htmlFor="rate">Maximum URLs per second</Label>
            <TextInput
              id="rate"
              inputMode="decimal"
              placeholder="No cap"
              value={draft.speed.max_urls_per_second > 0 ? String(draft.speed.max_urls_per_second) : ""}
              onChange={(e) => {
                const v = Number.parseFloat(e.target.value);
                set((c) => ({ ...c, speed: { ...c.speed, max_urls_per_second: Number.isFinite(v) && v > 0 ? v : 0 } }));
              }}
            />
            <Hint>Backs off on 429 and 503</Hint>
          </div>
          <div>
            <Label htmlFor="ua">User agent</Label>
            <Select
              id="ua"
              value={draft.request.user_agent}
              onChange={(e) => set((c) => ({ ...c, request: { ...c.request, user_agent: e.target.value } }))}
            >
              {userAgents.map((u) => (
                <option key={u.name} value={u.name}>
                  {u.name === "default" ? `${brand.name} (default)` : u.name}
                </option>
              ))}
              <option value="custom">Custom…</option>
            </Select>
            {draft.request.user_agent === "custom" ? (
              <TextInput
                className="mt-2"
                mono
                aria-label="Custom user agent"
                value={draft.request.custom_user_agent ?? ""}
                onChange={(e) => set((c) => ({ ...c, request: { ...c.request, custom_user_agent: e.target.value } }))}
              />
            ) : null}
          </div>
        </Grid3>

        <Divider />
        <SectionTitle>JavaScript rendering</SectionTitle>
        <Grid3>
          <OptionCard
            name="render"
            checked={draft.render.mode === "off"}
            onSelect={() => set((c) => ({ ...c, render: { ...c.render, mode: "off" as Cfg["render"]["mode"] } }))}
            title="Off"
            description="Raw HTML only. Fastest."
          />
          <OptionCard
            name="render"
            checked={draft.render.mode === "all"}
            onSelect={() => set((c) => ({ ...c, render: { ...c.render, mode: "all" as Cfg["render"]["mode"] } }))}
            title="JavaScript"
            description="Render every HTML page in Chromium"
          />
          <OptionCard
            name="render"
            checked={draft.render.mode === "auto"}
            onSelect={() => set((c) => ({ ...c, render: { ...c.render, mode: "auto" as Cfg["render"]["mode"] } }))}
            title="Automatic"
            description="Render only pages that look script-built"
          />
        </Grid3>
        <div className="mt-4">
          <Grid3>
            <div>
              <Label htmlFor="tabs">Browser tabs</Label>
              <TextInput
                id="tabs"
                inputMode="numeric"
                value={String(draft.render.tabs)}
                onChange={(e) =>
                  set((c) => ({
                    ...c,
                    render: { ...c.render, tabs: Math.min(32, Math.max(1, wholeNumber(e.target.value) || 1)) },
                  }))
                }
              />
            </div>
            <div>
              <Label htmlFor="wait">Wait after load</Label>
              <Select
                id="wait"
                value={draft.render.wait_cap}
                onChange={(e) => set((c) => ({ ...c, render: { ...c.render, wait_cap: e.target.value } }))}
              >
                {(waitChoices.includes(draft.render.wait_cap)
                  ? waitChoices
                  : [draft.render.wait_cap, ...waitChoices]
                ).map((w) => (
                  <option key={w} value={w}>
                    {w.replace("s", " s")} or network idle
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label htmlFor="viewport">Viewport</Label>
              <Select
                id="viewport"
                value={draft.render.viewport}
                onChange={(e) =>
                  set((c) => ({ ...c, render: { ...c.render, viewport: e.target.value as Cfg["render"]["viewport"] } }))
                }
              >
                <option value="mobile">Mobile 412 × 732</option>
                <option value="desktop">Desktop 1366 × 768</option>
              </Select>
            </div>
          </Grid3>
        </div>
        <div className="mt-4 flex flex-wrap gap-6">
          <Checkbox
            id="block-media"
            checked={draft.render.block_media}
            onChange={(v) => set((c) => ({ ...c, render: { ...c.render, block_media: v } }))}
          >
            Skip images, fonts and media
          </Checkbox>
          <Checkbox
            id="store-html"
            checked={draft.store.raw_html && draft.store.rendered_html}
            onChange={(v) => set((c) => ({ ...c, store: { ...c.store, raw_html: v, rendered_html: v } }))}
          >
            Store raw and rendered HTML
          </Checkbox>
          <Checkbox
            id="screenshots"
            checked={draft.render.screenshot}
            onChange={(v) => set((c) => ({ ...c, render: { ...c.render, screenshot: v } }))}
          >
            Save screenshots
          </Checkbox>
        </div>
        <BrowserLine
          browserPath={browser?.path}
          source={browser?.source}
          version={browser?.version}
          note={browser?.note}
        >
          {browser && browser.source === "none" ? (
            <Button className="ml-3 h-7 px-3 text-xs" disabled={downloading} onClick={() => void installBrowser()}>
              <Download className="size-3.5" aria-hidden /> {downloading ? "Downloading…" : "Download Chromium"}
            </Button>
          ) : null}
        </BrowserLine>

        <Divider />
        <SectionTitle>Robots and discovery</SectionTitle>
        <div className="grid grid-cols-2 gap-4">
          <OptionCard
            name="robots"
            checked={draft.robots === "respect"}
            onSelect={() => set((c) => ({ ...c, robots: "respect" as Cfg["robots"] }))}
            title="Respect robots.txt"
            description="Skip disallowed URLs"
          />
          <OptionCard
            name="robots"
            checked={draft.robots === "ignore_report"}
            onSelect={() => set((c) => ({ ...c, robots: "ignore_report" as Cfg["robots"] }))}
            title="Ignore, but report"
            description="Crawl and flag blocked URLs"
          />
        </div>
        <div className="mt-4 flex flex-wrap gap-6">
          <Checkbox
            id="external"
            checked={draft.filters.check_external}
            onChange={(v) => set((c) => ({ ...c, filters: { ...c.filters, check_external: v } }))}
          >
            Check external links
          </Checkbox>
          <Checkbox
            id="images"
            checked={draft.filters.check_images}
            onChange={(v) => set((c) => ({ ...c, filters: { ...c.filters, check_images: v } }))}
          >
            Check image sizes
          </Checkbox>
          <Checkbox
            id="md-probe"
            checked={draft.agent.markdown_probe}
            onChange={(v) => set((c) => ({ ...c, agent: { ...c.agent, markdown_probe: v } }))}
          >
            Ask pages for Markdown
          </Checkbox>
          <Checkbox
            id="llms"
            checked={draft.agent.llms_txt}
            onChange={(v) => set((c) => ({ ...c, agent: { ...c.agent, llms_txt: v } }))}
          >
            Read llms.txt
          </Checkbox>
        </div>
        <Hint>
          Always on: links marked nofollow are followed (and reported), sitemaps named in robots.txt are read to compare
          with the crawl, and canonical targets are crawled.
        </Hint>

        <Divider />
        <AccessSection draft={draft} set={set} />

        <Notice />

        <Divider />
        <div className="flex items-center justify-between">
          {profileName === null ? (
            <Button variant="ghost" onClick={() => setProfileName(draftProfile)}>
              <Save className="size-4" aria-hidden /> Save as profile
            </Button>
          ) : (
            <div className="flex items-center gap-2">
              <TextInput
                aria-label="Profile name"
                className="w-56"
                placeholder="profile-name"
                value={profileName}
                onChange={(e) => setProfileName(e.target.value.toLowerCase())}
              />
              <Button
                onClick={() => {
                  void saveProfile(profileName);
                  setProfileName(null);
                }}
                disabled={!/^[a-z0-9_-]{1,64}$/.test(profileName)}
              >
                <Check className="size-4" aria-hidden /> Save
              </Button>
              <Button variant="ghost" onClick={() => setProfileName(null)}>
                Cancel
              </Button>
            </div>
          )}
          <div className="flex gap-3">
            <Button onClick={cancel}>Cancel</Button>
            <Button type="submit" variant="primary" disabled={busy}>
              <Play className="size-4" aria-hidden /> Start crawl
            </Button>
          </div>
        </div>
      </form>
    </main>
  );
}

function BrowserLine({
  browserPath,
  source,
  version,
  note,
  children,
}: {
  browserPath: string | undefined;
  source: string | undefined;
  version: string | undefined;
  note: string | undefined;
  children: ReactNode;
}) {
  if (!source) return null;
  if (source === "none") {
    return (
      <p className="mt-4 flex items-center text-sm text-warn">
        <TriangleAlert className="mr-2 size-4" aria-hidden />
        No browser found for rendering.{note ? ` ${note}` : ""}
        {children}
      </p>
    );
  }
  const where = source === "managed" ? "the browser downloaded for this app" : "a browser found on this computer";
  return (
    <p className="mt-4 flex items-center text-sm text-muted">
      <Check className="mr-2 size-4 text-ok" aria-hidden />
      Rendering uses {where}
      {version ? ` (${version})` : ""}: <span className="ml-1 truncate font-mono text-xs">{browserPath}</span>
    </p>
  );
}
