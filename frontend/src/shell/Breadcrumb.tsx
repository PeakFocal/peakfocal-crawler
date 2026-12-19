// SPDX-License-Identifier: Apache-2.0
import { useGrid, useShell } from "../store/context";
import type { Area } from "./areas";
import { CRAWLER_AREA_ID } from "./crawlerArea";

/** The place of the open page, for when the column that shows it is hidden: Area, group, item. */
export function Breadcrumb({ area }: { area: Area }) {
  const sections = useGrid((s) => s.sections);
  const counts = useGrid((s) => s.counts);
  const sectionId = useGrid((s) => s.sectionId);
  const itemOf = useShell((s) => s.items[area.id]);
  const parts = [area.label];
  const current = area.id === CRAWLER_AREA_ID ? sectionId : (itemOf ?? area.firstRoute);
  for (const g of area.tree({ sections, counts })) {
    const it = g.items.find((i) => i.id === current);
    if (!it) continue;
    if (g.title) parts.push(g.title);
    parts.push(it.label);
    break;
  }
  return (
    <nav aria-label="Breadcrumb" className="flex-none px-4 pt-2 text-[13px] text-muted">
      <ol className="flex flex-wrap gap-x-1.5">
        {parts.map((p, i) => (
          <li key={p} aria-current={i === parts.length - 1 ? "page" : undefined}>
            {i > 0 ? <span aria-hidden> › </span> : null}
            {p}
          </li>
        ))}
      </ol>
    </nav>
  );
}
