// SPDX-License-Identifier: Apache-2.0
import { useEffect } from "react";
import { Dialogs } from "./components/Dialogs";
import { Jobs } from "./components/Jobs";
import { Splash } from "./components/Splash";
import { SettingsScreen } from "./screens/SettingsScreen";
import { StartScreen } from "./screens/StartScreen";
import { useApi, useApp, useAppStore, useGridStore } from "./store/context";
import { Workspace } from "./workspace/Workspace";

/** Navigation entries the View menu's shortcuts open. */
export const menuSections: Record<string, string> = {
  view_overview: "overview",
  view_urls: "all",
  view_issues: "issues",
  view_compare: "compare",
  view_agent: "agent_view",
  view_ai_access: "ai_access",
  view_report: "report",
  view_structure: "structure",
  view_duplicates: "duplicates",
};

const busyStates = ["running", "pausing", "analysing"];

/** Carries out the application menu's commands. */
function useMenu() {
  const api = useApi();
  const app = useAppStore();
  const grid = useGridStore();
  useEffect(
    () =>
      api.onMenu((m) => {
        const s = app.getState();
        // Opening or starting another crawl closes the open one, unless
        // it is still working.
        const leave = async (): Promise<boolean> => {
          if (!s.crawl) return true;
          if (busyStates.includes(s.crawl.state)) {
            s.setNotice({ tone: "info", text: "Stop or pause the current crawl first." });
            return false;
          }
          await s.closeCrawl();
          return app.getState().crawl === null;
        };
        switch (m.action) {
          case "new_crawl":
            void leave().then((ok) => {
              if (ok) void s.configure("");
            });
            return;
          case "open":
            void leave().then((ok) => {
              if (ok) void s.openFile();
            });
            return;
          case "export":
            if (s.crawl) s.setDialog("export");
            return;
          case "close":
            if (s.crawl) void s.closeCrawl();
            return;
          case "profiles":
          case "about":
          case "shortcuts":
            s.setDialog(m.action);
            return;
          case "settings":
            s.setDialog("preferences");
            return;
        }
        const section = menuSections[m.action];
        if (section && s.crawl && s.screen === "workspace") grid.getState().setSection(section);
      }),
    [api, app, grid],
  );
}

export function App() {
  const ready = useApp((s) => s.ready);
  const screen = useApp((s) => s.screen);
  useMenu();
  if (!ready) return <Splash />;
  return (
    <>
      {screen === "start" ? <StartScreen /> : screen === "settings" ? <SettingsScreen /> : <Workspace />}
      <Jobs />
      <Dialogs />
    </>
  );
}
