// SPDX-License-Identifier: Apache-2.0
// Duplicates: groups of URLs that share a title, description, H1 or main
// content (exact), or near-duplicate content, largest first; and the URLs
// of the selected group. Both are windows read from Go.

import { useState } from "react";
import type { DuplicateGroup, DuplicateGroups, Window } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { cx } from "../components/ui";
import { count } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";
import { Chip, Empty, Pager, ScreenHeader } from "./common";

const PAGE = 100;

const kinds: [string, string][] = [
  ["", "All"],
  ["title", "Titles"],
  ["description", "Descriptions"],
  ["h1", "H1"],
  ["content", "Content"],
  ["near_content", "Near-duplicate content"],
];

const kindLabel: Record<string, string> = {
  title: "Title",
  description: "Description",
  h1: "H1",
  content: "Content",
  near_content: "Near-duplicate",
};

export function DuplicatesScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const [kind, setKind] = useState("");
  const [offset, setOffset] = useState(0);
  const [group, setGroup] = useState<DuplicateGroup | null>(null);
  const d = useLoad<DuplicateGroups>(crawlId ? `${crawlId}|${kind}|${offset}|${crawlState}` : null, () =>
    api.duplicates(crawlId ?? "", kind, offset, PAGE),
  );
  const kc = d?.state === "ready" ? (d.value.kinds ?? []) : [];
  return (
    <div className="flex h-full min-h-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <ScreenHeader title="Duplicates">
          <div role="toolbar" aria-label="Kind" className="flex flex-wrap gap-2">
            {kinds.map(([k, label]) => {
              const n = kc.find((x) => x.kind === k)?.count;
              return (
                <Chip
                  key={k || "all"}
                  pressed={kind === k}
                  onClick={() => {
                    setKind(k);
                    setOffset(0);
                    setGroup(null);
                  }}
                >
                  {label} {n !== undefined ? count(n) : ""}
                </Chip>
              );
            })}
          </div>
        </ScreenHeader>
        <div className="min-h-0 flex-1 overflow-y-auto">
          <Pending d={d}>
            {(v) =>
              (v.items ?? []).length === 0 ? (
                <div className="p-5">
                  <Empty>No duplicate groups{kind ? " of this kind" : ""}.</Empty>
                </div>
              ) : (
                <table className="w-full table-fixed text-sm">
                  <thead className="sticky top-0 bg-bg text-left text-xs tracking-wider text-muted uppercase">
                    <tr className="border-b border-border">
                      <th className="w-40 px-5 py-2 font-semibold">Kind</th>
                      <th className="px-3 py-2 font-semibold">Shared value</th>
                      <th className="w-24 px-5 py-2 text-right font-semibold">URLs</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(v.items ?? []).map((g) => (
                      <tr
                        key={g.id}
                        tabIndex={0}
                        aria-selected={group?.id === g.id}
                        className={cx(
                          "cursor-pointer border-b border-raised hover:bg-raised",
                          group?.id === g.id && "bg-accent-soft",
                        )}
                        onClick={() => setGroup(g)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault();
                            setGroup(g);
                          }
                        }}
                      >
                        <td className="px-5 py-2 text-muted">{kindLabel[g.kind] ?? g.kind}</td>
                        <td data-selectable className="truncate px-3 py-2" title={g.value}>
                          {g.value || <span className="text-muted">(page content)</span>}
                        </td>
                        <td className="px-5 py-2 text-right font-mono text-xs">{count(g.size)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )
            }
          </Pending>
        </div>
        {d?.state === "ready" ? (
          <div className="border-t border-border px-5 py-2">
            <Pager
              offset={d.value.offset}
              limit={PAGE}
              total={d.value.total}
              hasMore={d.value.has_more}
              onOffset={setOffset}
            />
          </div>
        ) : null}
      </div>
      <aside className="w-[38%] min-w-[320px] overflow-y-auto border-l border-border bg-surface p-5">
        {group && crawlId ? (
          <Members crawlId={crawlId} group={group} />
        ) : (
          <p className="text-sm text-muted">Select a group to list its URLs.</p>
        )}
      </aside>
    </div>
  );
}

function Members({ crawlId, group }: { crawlId: string; group: DuplicateGroup }) {
  const api = useApi();
  const focus = useGrid((s) => s.focus);
  const setSection = useGrid((s) => s.setSection);
  const [offset, setOffset] = useState(0);
  const w = useLoad<Window<string>>(`${crawlId}|${group.id}|${offset}`, () =>
    api.duplicateMembers(crawlId, group.id, offset, PAGE),
  );
  return (
    <>
      <p className="text-xs font-semibold tracking-wider text-muted uppercase">{kindLabel[group.kind] ?? group.kind}</p>
      <p data-selectable className="mt-1 text-sm break-words">
        {group.value || "These pages share their main content."}
      </p>
      <div className="mt-4">
        <Pending d={w}>
          {(v) => (
            <>
              <Pager offset={v.offset} limit={PAGE} total={v.total} hasMore={v.has_more} onOffset={setOffset} />
              <ul className="mt-2">
                {(v.items ?? []).map((u) => (
                  <li key={u} className="flex items-start gap-2 border-b border-raised py-1.5">
                    <span data-selectable className="min-w-0 flex-1 font-mono text-xs break-all">
                      {u}
                    </span>
                    <button
                      type="button"
                      className="shrink-0 rounded px-1.5 py-0.5 text-xs text-muted hover:bg-raised hover:text-text"
                      onClick={() => {
                        focus(u);
                        setSection("agent_view");
                      }}
                    >
                      Agent view
                    </button>
                  </li>
                ))}
              </ul>
            </>
          )}
        </Pending>
      </div>
    </>
  );
}
