// SPDX-License-Identifier: Apache-2.0
import { PanelLeftClose } from "lucide-react";
import { cx } from "../components/ui";
import { count } from "../lib/format";
import { useGrid, useGridStore, useShell, useShellStore } from "../store/context";
import type { Area } from "./areas";
import { CRAWLER_AREA_ID } from "./crawlerArea";
import { useOpenAreaId } from "./useOpenArea";

/**
 * The second column: the tree of one area. With no rail (one area only) the
 * Collapse button sits at the top of the column instead.
 */
export function Column({ area, withCollapse }: { area: Area; withCollapse: boolean }) {
  const shell = useShellStore();
  const grid = useGridStore();
  const sections = useGrid((s) => s.sections);
  const counts = useGrid((s) => s.counts);
  const sectionId = useGrid((s) => s.sectionId);
  const crawler = area.id === CRAWLER_AREA_ID;
  const open = useShell((s) => s.items[area.id]);
  const areaOpen = useOpenAreaId() === area.id;
  const tree = area.tree({ sections, counts });
  const choose = (id: string) => {
    // An item of a column shown over the page opens its area too, and the overlay closes.
    if (crawler) {
      shell.getState().selectArea(area.id);
      grid.getState().setSection(id);
    } else {
      shell.getState().selectItem(area.id, id);
      area.select?.(id);
    }
  };
  return (
    <nav aria-label={area.label} className="h-full overflow-y-auto bg-surface px-3 py-4">
      {withCollapse ? (
        <button
          type="button"
          title="Collapse the second column"
          id="shell-collapse"
          aria-label="Collapse"
          className="mb-3 flex items-center gap-2 rounded-md px-3 py-1.5 text-sm text-muted hover:bg-raised"
          onClick={() => shell.getState().toggleColumn()}
        >
          <PanelLeftClose className="size-4" aria-hidden /> Collapse
        </button>
      ) : null}
      {tree.map((g) => (
        <div key={g.id} className="mb-5">
          {g.title ? <h2 className="mb-2 px-3 text-xs font-semibold text-muted">{g.title}</h2> : null}
          <ul>
            {g.items.map((it) => {
              const active = areaOpen && it.id === (crawler ? sectionId : (open ?? area.firstRoute));
              return (
                <li key={it.id}>
                  <button
                    type="button"
                    aria-current={active ? "page" : undefined}
                    className={cx(
                      "flex w-full items-center justify-between rounded-md px-3 py-1.5 text-left text-sm",
                      active ? "bg-selected text-text" : "text-text/90 hover:bg-raised",
                    )}
                    onClick={() => choose(it.id)}
                  >
                    <span className="truncate">{it.label}</span>
                    {it.count !== undefined ? (
                      <span className={cx("ml-2 font-mono text-xs", active ? "text-accent" : "text-muted")}>
                        {count(it.count)}
                      </span>
                    ) : null}
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}
