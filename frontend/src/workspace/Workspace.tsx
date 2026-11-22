// SPDX-License-Identifier: Apache-2.0
import { useEffect } from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { AgentScreen } from "../analysis/AgentScreen";
import { AIAccessScreen } from "../analysis/AIAccessScreen";
import { CompareScreen } from "../analysis/CompareScreen";
import { DuplicatesScreen } from "../analysis/DuplicatesScreen";
import { FindingsScreen } from "../analysis/FindingsScreen";
import { ReportScreen } from "../analysis/ReportScreen";
import { StructureScreen } from "../analysis/StructureScreen";
import { Notice } from "../components/Notice";
import { useApp, useGrid, useGridStore } from "../store/context";
import { GridPane } from "./GridPane";
import { Inspector } from "./Inspector";
import { Nav } from "./Nav";
import { StatusBar } from "./StatusBar";
import { TopBar } from "./TopBar";

function Handle() {
  return <Separator className="w-px bg-border transition-colors hover:bg-accent data-[separator=active]:bg-accent" />;
}

/** The screen of a navigation entry that is not a grid. */
function AnalysisScreen({ screen }: { screen: string }) {
  switch (screen) {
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
  const screen = useGrid((s) => s.section()?.screen ?? "grid");

  // Alt+Left is Back, as in a browser; the visible control is BackButton.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey && e.key === "ArrowLeft") {
        e.preventDefault();
        grid.getState().back();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [grid]);

  useEffect(() => {
    if (!crawlId) return;
    void grid.getState().attach(crawlId);
    return () => grid.getState().detach();
  }, [crawlId, grid]);

  return (
    <div className="flex h-full flex-col">
      <TopBar />
      <Notice className="mx-4 mt-2" />
      <Group orientation="horizontal" className="min-h-0 flex-1">
        <Panel defaultSize="16%" minSize="180px" maxSize="30%" className="h-full">
          <Nav />
        </Panel>
        <Handle />
        {screen === "grid" ? (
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
      <StatusBar />
    </div>
  );
}
