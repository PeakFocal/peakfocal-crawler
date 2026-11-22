// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import type { config } from "../api/types";
import { FakeApi, makeConfig, makeStatus } from "../test/fakeApi";
import { createAppStore, normaliseStartURL } from "./app";

describe("app store", () => {
  it("adds https to a bare host", () => {
    expect(normaliseStartURL(" example.com ")).toBe("https://example.com");
    expect(normaliseStartURL("http://example.com/a")).toBe("http://example.com/a");
    expect(normaliseStartURL("")).toBe("");
  });

  it("starts a crawl with the active profile and opens the workspace", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().quickStart("site.test");
    const cfg = api.callsOf("start")[0]?.args[0] as config.CrawlConfig;
    expect(cfg.start_url).toBe("https://site.test");
    expect(cfg.speed.workers).toBe(5);
    expect(app.getState().screen).toBe("workspace");
    expect(app.getState().crawl?.id).toBe("c1");
  });

  it("crawls from the URL even when the active profile was saved in list mode", async () => {
    const api = new FakeApi();
    const listProfile = { ...makeConfig(), mode: "list" } as config.CrawlConfig;
    api.activeProfile = async () => ({ name: "lists", config: listProfile });
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().quickStart("https://site.test/");
    const cfg = api.callsOf("start")[0]?.args[0] as config.CrawlConfig;
    expect(cfg.mode).toBe("spider");
    expect(cfg.start_url).toBe("https://site.test/");
  });

  it("refuses an empty URL and shows Go's errors", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().quickStart("  ");
    expect(api.callsOf("start")).toHaveLength(0);
    expect(app.getState().notice?.tone).toBe("error");
    api.startError = new Error("invalid crawl configuration: start_url must be an absolute http or https URL");
    await app.getState().quickStart("site.test");
    expect(app.getState().screen).toBe("start");
    expect(app.getState().notice?.text).toContain("start_url");
  });

  it("keeps the typed target when a profile is applied", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().configure("https://site.test/blog/");
    expect(app.getState().screen).toBe("settings");
    await app.getState().applyProfile("");
    expect(app.getState().draft?.start_url).toBe("https://site.test/blog/");
  });

  it("follows live stats of the open crawl only", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().quickStart("site.test");
    const running = makeStatus({ counters: { ...makeStatus().counters, done: 9 } });
    api.fireStats({ status: running, elapsed_ms: 1000, memory_bytes: 1 });
    expect(app.getState().crawl?.counters.done).toBe(9);
    api.fireStats({ status: makeStatus({ id: "other" }), elapsed_ms: 1, memory_bytes: 1 });
    expect(app.getState().crawl?.id).toBe("c1");
  });
});
