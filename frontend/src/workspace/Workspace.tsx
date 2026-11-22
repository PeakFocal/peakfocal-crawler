// SPDX-License-Identifier: Apache-2.0
import { useEffect } from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { Notice } from "../components/Notice";
import { useApp, useGridStore } from "../store/context";
import { GridPane } from "./GridPane";
import { Inspector } from "./Inspector";
import { Nav } from "./Nav";
import { StatusBar } from "./StatusBar";
import { TopBar } from "./TopBar";

function Handle() {
  return <Separator className="w-px bg-border transition-colors hover:bg-accent data-[separator=active]:bg-accent" />;
}

export function Workspace() {
  const crawlId = useApp((s) => s.crawl?.id);
  const grid = useGridStore();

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
        <Panel minSize="35%" className="h-full">
          <GridPane />
        </Panel>
        <Handle />
        <Panel defaultSize="26%" minSize="260px" maxSize="45%" className="h-full">
          <Inspector />
        </Panel>
      </Group>
      <StatusBar />
    </div>
  );
}
