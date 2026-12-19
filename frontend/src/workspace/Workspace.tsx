// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef } from "react";
import { Group, Panel } from "react-resizable-panels";
import { AgentScreen } from "../analysis/AgentScreen";
import { AIAccessScreen } from "../analysis/AIAccessScreen";
import { CompareScreen } from "../analysis/CompareScreen";
import { DuplicatesScreen } from "../analysis/DuplicatesScreen";
import { FindingsScreen } from "../analysis/FindingsScreen";
import { OverviewScreen } from "../analysis/OverviewScreen";
import { ReportScreen } from "../analysis/ReportScreen";
import { StructureScreen } from "../analysis/StructureScreen";
import { Notice } from "../components/Notice";
import { areaRegistry } from "../shell/areas";
import { CRAWLER_AREA_ID } from "../shell/crawlerArea";
import { LOCKED_ID } from "../shell/lockedItem";
import { ProTeaser } from "../shell/ProTeaser";
import { ColumnPanel, Shell } from "../shell/Shell";
import { useOpenAreaId } from "../shell/useOpenArea";
import { useApp, useAppStore, useGrid, useGridStore, useShell, useShellStore } from "../store/context";
import { GridPane } from "./GridPane";
import { Handle } from "./Handle";
import { Inspector } from "./Inspector";
import { StatusBar } from "./StatusBar";
import { TopBar } from "./TopBar";

const busyStates = ["running", "pausing", "stopping", "analysing"];

/** The screen of a navigation entry that is not a grid. */
function AnalysisScreen({ screen }: { screen: string }) {
  switch (screen) {
    case "overview":
      return <OverviewScreen />;
    case "findings":
      return <FindingsScreen />;
    case "compare":
      return <CompareScreen />;
    case "agent":
      return <AgentScreen />;
    case "ai_access":
      return <AIAccessScreen />;
    case "report":
      return <ReportScreen />;
    case "structure":
      return <StructureScreen />;
    case "duplicates":
      return <DuplicatesScreen />;
    default:
      return null;
  }
}

export function Workspace() {
  const crawlId = useApp((s) => s.crawl?.id);
  const grid = useGridStore();
  const shell = useShellStore();
  const app = useAppStore();
  const crawlState = useApp((s) => s.crawl?.state);
  const screen = useGrid((s) => s.section()?.screen ?? "grid");
  const areaId = useOpenAreaId();
  const itemId = useShell((s) => s.items[areaId]);
  // A page of another area, from the build that registered it.
  const Page = areaId === CRAWLER_AREA_ID || areaId === LOCKED_ID ? undefined : areaRegistry.get(areaId)?.page;
  const pageItem = itemId ?? areaRegistry.get(areaId)?.firstRoute ?? "";

  // Alt+Left is Back, as in a browser; the visible control is BackButton.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Back belongs to the Crawler's views, and a text field keeps its own Alt+Left.
      if (shell.getState().areaId !== CRAWLER_AREA_ID) return;
      const t = e.target;
      if (t instanceof HTMLElement && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName)))
        return;
      if (e.altKey && e.key === "ArrowLeft") {
        e.preventDefault();
        grid.getState().back();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [grid, shell]);

  useEffect(() => {
    if (!crawlId) return;
    // A crawl that is working opens on its URLs, to watch them arrive; any
    // other (a crawl opened from disk, a paused or finished one) on the Overview.
    const working = busyStates.includes(app.getState().crawl?.state ?? "");
    void grid.getState().attach(crawlId, working ? "all" : "overview");
    return () => grid.getState().detach();
  }, [crawlId, grid, app]);

  // When the crawl finishes, show the Overview, unless the reader has
  // already gone somewhere on purpose (anything but the URL list).
  const wasWorking = useRef(false);
  useEffect(() => {
    const working = busyStates.includes(crawlState ?? "");
    if (wasWorking.current && crawlState === "complete" && grid.getState().sectionId === "all") {
      grid.getState().setSection("overview");
    }
    wasWorking.current = working;
  }, [crawlState, grid]);

  return (
    <div className="flex h-full flex-col">
      <TopBar />
      <Notice className="mx-4 mt-2" />
      <Shell>
        <Group orientation="horizontal" className="min-h-0 min-w-0 flex-1">
          <ColumnPanel />
          {areaId !== CRAWLER_AREA_ID ? (
            <Panel id="area-page" minSize="50%" className="h-full overflow-auto">
              {areaId === LOCKED_ID ? <ProTeaser /> : Page ? <Page itemId={pageItem} /> : null}
            </Panel>
          ) : screen === "grid" ? (
            <>
              <Panel id="grid" minSize="35%" className="h-full">
                <GridPane />
              </Panel>
              <Handle />
              <Panel id="inspector" defaultSize="26%" minSize="260px" maxSize="45%" className="h-full">
                <Inspector />
              </Panel>
            </>
          ) : (
            <Panel id="screen" minSize="50%" className="h-full">
              <AnalysisScreen screen={screen} />
            </Panel>
          )}
        </Group>
      </Shell>
      <StatusBar />
    </div>
  );
}
