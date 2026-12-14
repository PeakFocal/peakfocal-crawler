// SPDX-License-Identifier: Apache-2.0
// The second part of the desktop app's store: credentials held in memory
// and handed to Go only when a crawl starts or resumes, files the
// operating system asks to open, and the application menu.

import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { App } from "../App";
import { updateHost } from "../components/Dialogs";
import { parseHeaders } from "../screens/AccessSection";
import { FakeApi, makeSection, makeStatus } from "../test/fakeApi";
import { createAppStore, hasSecrets } from "./app";
import { StoresProvider } from "./context";
import { createGridStore } from "./grid";

const tick = () => act(() => new Promise((r) => setTimeout(r, 0)));

describe("credentials", () => {
  it("splits headers into settings and secrets", () => {
    const p = parseHeaders("Accept-Language: en\nAuthorization: Bearer t\nX-Api-Key: k\nCookie: a=b\nnot a header\n\n");
    expect(p.plain).toEqual({ "Accept-Language": "en" });
    expect(p.secret).toEqual({ Authorization: "Bearer t", "X-Api-Key": "k", Cookie: "a=b" });
    expect(p.bad).toEqual(["not a header"]);
  });

  it("are given to Go when a crawl starts and when a reopened crawl resumes, never saved in a profile", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    await app.getState().configure("https://site.test/");
    app.getState().setSecrets({
      basic_auth_password: "pw",
      proxy_username: "",
      proxy_password: "",
      headers: { Authorization: "t" },
    });
    expect(hasSecrets(app.getState().secrets)).toBe(true);
    await app.getState().saveProfile("p1");
    const saved = JSON.stringify(api.callsOf("saveProfile")[0]?.args);
    expect(saved).not.toContain("pw");
    expect(saved).not.toContain('"t"');
    await app.getState().startDraft();
    const started = api.callsOf("startWith")[0]?.args;
    expect(started?.[1]).toEqual({
      basic_auth_password: "pw",
      proxy_username: "",
      proxy_password: "",
      headers: { Authorization: "t" },
    });
    app.setState({ crawl: makeStatus({ state: "idle" as never }) });
    await app.getState().resume();
    expect(api.callsOf("resumeWith")[0]?.args[0]).toBe("c1");
    app.getState().setSecrets({ basic_auth_password: "", proxy_username: "", proxy_password: "", headers: {} });
    await app.getState().resume();
    expect(api.callsOf("resume")).toHaveLength(1);
  });

  it("belong to one crawl: opening or closing another forgets them", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    app.setState({ crawl: makeStatus({ id: "a", state: "paused" as never }), screen: "workspace" });
    app.getState().setSecrets({ basic_auth_password: "pw-a", proxy_username: "", proxy_password: "", headers: {} });
    expect(app.getState().secretsCrawl).toBe("a");
    // Another crawl file is opened: the secrets of "a" must not reach it.
    await app.getState().openFile("/data/b.crawl");
    expect(hasSecrets(app.getState().secrets)).toBe(false);
    app.setState({ crawl: makeStatus({ id: "b", state: "paused" as never }) });
    await app.getState().resume();
    expect(api.callsOf("resumeWith")).toHaveLength(0);
    expect(api.callsOf("resume")).toHaveLength(1);
    // Secrets held for one crawl are not used to resume another.
    app.getState().setSecrets({ basic_auth_password: "pw-b", proxy_username: "", proxy_password: "", headers: {} });
    app.setState({ crawl: makeStatus({ id: "c", state: "paused" as never }) });
    await app.getState().resume();
    expect(api.callsOf("resumeWith")).toHaveLength(0);
    await app.getState().closeCrawl();
    expect(hasSecrets(app.getState().secrets)).toBe(false);
    // A new crawl starts with none.
    app.getState().setSecrets({ basic_auth_password: "x", proxy_username: "", proxy_password: "", headers: {} });
    await app.getState().configure("https://site.test/");
    expect(hasSecrets(app.getState().secrets)).toBe(false);
  });
});

describe("the resume credentials dialog", () => {
  it("keeps what is typed, partial lines included, and holds it for the open crawl", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <App minSplashMs={0} />
      </StoresProvider>,
    );
    await act(() => app.getState().init());
    act(() => app.setState({ crawl: makeStatus({ id: "c9", state: "paused" as never }), screen: "start" }));
    act(() => app.getState().setDialog("credentials"));
    const box = screen.getByLabelText(/Secret headers/) as HTMLTextAreaElement;
    for (const text of [
      "A",
      "Authorization",
      "Authorization: Bearer t",
      "Authorization: Bearer t\n",
      "Authorization: Bearer t\nX-Api-Key: k",
    ]) {
      fireEvent.change(box, { target: { value: text } });
      expect(box.value).toBe(text);
    }
    expect(app.getState().secrets.headers).toEqual({ Authorization: "Bearer t", "X-Api-Key": "k" });
  });
});

describe("files the operating system opens", () => {
  it("opens a pending file at start and a later one when nothing is running", async () => {
    const api = new FakeApi();
    api.opens = ["/data/a.crawl"];
    const app = createAppStore(api);
    await app.getState().init();
    expect(api.callsOf("open")[0]?.args[0]).toBe("/data/a.crawl");
    expect(app.getState().screen).toBe("workspace");

    // A running crawl is not closed under the user.
    app.setState({ crawl: makeStatus({ state: "running" as never }) });
    api.opens = ["/data/b.crawl"];
    api.fireOpen({ path: "/data/b.crawl" });
    await tick();
    expect(api.callsOf("open")).toHaveLength(1);
    expect(app.getState().notice?.text).toMatch(/Stop or close the current crawl/);

    app.setState({ crawl: makeStatus({ state: "complete" as never }) });
    api.opens = ["/data/c.crawl"];
    api.fireOpen({ path: "/data/c.crawl" });
    await tick();
    await tick();
    expect(api.callsOf("close")).toHaveLength(1);
    expect(api.callsOf("open").at(-1)?.args[0]).toBe("/data/c.crawl");
  });
});

describe("the application menu", () => {
  it("opens dialogs and switches views", async () => {
    // The workspace's resizable panels observe their size; jsdom has no layout.
    globalThis.ResizeObserver ??= class {
      observe() {}
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver;
    const api = new FakeApi();
    api.sectionsList = [
      makeSection(),
      makeSection({ id: "issues", label: "Issues", group: "analysis", screen: "findings" }),
    ];
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <App minSplashMs={0} />
      </StoresProvider>,
    );
    await act(() => app.getState().init());
    act(() => api.fireMenu({ action: "about" }));
    expect(app.getState().dialog).toBe("about");
    expect(screen.getByText(/Show the licence/)).toBeTruthy();
    act(() => app.getState().setDialog(null));

    app.setState({ crawl: makeStatus({ state: "complete" as never }), screen: "workspace" });
    await act(() => grid.getState().attach("c1"));
    act(() => api.fireMenu({ action: "view_issues" }));
    expect(grid.getState().sectionId).toBe("issues");
    act(() => api.fireMenu({ action: "export" }));
    expect(app.getState().dialog).toBe("export");
    act(() => api.fireMenu({ action: "settings" }));
    expect(app.getState().dialog).toBe("preferences");
  });

  it("says in Settings which server the update check asks, only when an address is configured", async () => {
    const api = new FakeApi();
    api.update = { enabled: true, endpoint: "https://api.github.com/repos/o/r/releases/latest", configured: true };
    const app = createAppStore(api);
    const grid = createGridStore(api);
    render(
      <StoresProvider stores={{ api, app, grid }}>
        <App minSplashMs={0} />
      </StoresProvider>,
    );
    await act(() => app.getState().init());
    await act(async () => api.fireMenu({ action: "settings" }));
    expect(await screen.findByText(/asks api\.github\.com once at start/)).toBeTruthy();
    expect(updateHost("not a url")).toBe("the release server");
  });

  it("checks for updates at start only when the setting is on and an address is configured", async () => {
    const api = new FakeApi();
    const app = createAppStore(api);
    await app.getState().init();
    expect(api.callsOf("checkForUpdate")).toHaveLength(0);
    api.update = { enabled: true, endpoint: "https://updates.example/x.json", configured: true };
    await app.getState().checkForUpdate();
    expect(api.callsOf("checkForUpdate")).toHaveLength(1);
    api.update = { ...api.update, enabled: false };
    await app.getState().checkForUpdate();
    expect(api.callsOf("checkForUpdate")).toHaveLength(1);
  });
});
