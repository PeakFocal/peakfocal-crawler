// SPDX-License-Identifier: Apache-2.0
import { PanelLeft } from "lucide-react";
import { cx } from "../components/ui";
import { useShell, useShellStore } from "../store/context";
import type { Area } from "./areas";

const item = "relative flex w-full flex-col items-center gap-1 py-2.5 text-[13px] font-medium";

/** The rail of areas: an icon over a label for each, the bottom areas, and the Collapse button. */
export function Rail({ areas }: { areas: Area[] }) {
  const shell = useShellStore();
  const areaId = useShell((s) => s.areaId);
  const collapsed = useShell((s) => s.columnState === "collapsed");
  const entry = (a: Area) => {
    const on = a.id === areaId;
    const Icon = a.icon;
    return (
      <button
        key={a.id}
        type="button"
        aria-current={on ? "true" : undefined}
        className={cx(
          item,
          on ? "bg-selected text-text shadow-[inset_3px_0_0_var(--color-accent)]" : "text-text/80 hover:bg-raised",
        )}
        onClick={() => shell.getState().selectArea(a.id)}
      >
        <Icon className="size-[22px]" strokeWidth={1.5} aria-hidden />
        <span>{a.label}</span>
      </button>
    );
  };
  return (
    <nav aria-label="Areas" className="flex w-[84px] flex-none flex-col border-r border-border bg-bg pt-2">
      {areas.filter((a) => a.position === "main").map(entry)}
      <div className="flex-1" />
      {areas.filter((a) => a.position === "bottom").map(entry)}
      <div className="mx-3 my-1 h-px bg-border" />
      <button
        type="button"
        aria-expanded={!collapsed}
        title="Collapse or expand the second column"
        className={cx(item, "text-text/80 hover:bg-raised")}
        onClick={() => shell.getState().toggleColumn()}
      >
        <PanelLeft className="size-[22px]" strokeWidth={1.5} aria-hidden />
        <span>{collapsed ? "Expand" : "Collapse"}</span>
      </button>
    </nav>
  );
}
