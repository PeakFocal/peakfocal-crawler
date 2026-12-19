// SPDX-License-Identifier: Apache-2.0
// The shell layout (ADR 0022): the rail, then the page area, where the
// second column is the first resizable panel.

import { PanelLeftOpen } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { Panel } from "react-resizable-panels";
import { useShell, useShellStore } from "../store/context";
import { Handle } from "../workspace/Handle";
import { type Area, areaRegistry } from "./areas";
import { Column } from "./Column";
import { Rail } from "./Rail";

/** The areas for the rail. The registry closes at the first render, so nothing registers after it. */
function useAreas(): Area[] {
  useState(() => areaRegistry.seal());
  return areaRegistry.list();
}

/** The rail is drawn when it has two or more items; with one it would only repeat the column. */
export function Shell({ children }: { children: ReactNode }) {
  const areas = useAreas();
  return (
    <div className="flex min-h-0 flex-1">
      {areas.length >= 2 ? <Rail areas={areas} /> : null}
      {children}
    </div>
  );
}

/** The second column as the first panel of the page group, or a thin strip to bring it back. */
export function ColumnPanel() {
  const areas = useAreas();
  const shell = useShellStore();
  const areaId = useShell((s) => s.areaId);
  const collapsed = useShell((s) => s.columnState === "collapsed");
  const area = areas.find((a) => a.id === areaId) ?? areas[0];
  const rail = areas.length >= 2;
  // With no rail, the button that was clicked is replaced by its counterpart: keep keyboard focus on it.
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    if (rail || document.activeElement !== document.body) return;
    document.getElementById(collapsed ? "shell-expand" : "shell-collapse")?.focus();
  }, [collapsed, rail]);
  if (!area) return null;
  if (collapsed) {
    // With a rail its Expand button brings the column back; without one, this strip does.
    return rail ? null : (
      <button
        type="button"
        id="shell-expand"
        aria-label="Expand"
        title="Expand the second column"
        className="flex w-9 flex-none items-start justify-center border-r border-border bg-surface pt-4 text-muted hover:bg-raised"
        onClick={() => shell.getState().toggleColumn()}
      >
        <PanelLeftOpen className="size-4" aria-hidden />
      </button>
    );
  }
  return (
    <>
      <Panel id="column" defaultSize="16%" minSize="180px" maxSize="30%" className="h-full">
        <Column area={area} withCollapse={!rail} />
      </Panel>
      <Handle />
    </>
  );
}
