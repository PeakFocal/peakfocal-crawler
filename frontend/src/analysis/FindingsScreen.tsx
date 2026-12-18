// SPDX-License-Identifier: Apache-2.0
// Issues: the deterministic findings as issue types, most severe first,
// with severity chips, and on the right what was found, why it matters,
// how to fix and check it, and example URLs with their raw and rendered
// values. The list and a finding's URLs are windows read from Go.

import { ArrowRight, Download, ExternalLink } from "lucide-react";
import { useEffect, useState } from "react";
import type { FindingDetail, FindingRow, FindingsList, FindingURL, Window } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { Pending, useLoad } from "../components/load";
import { Button, cx } from "../components/ui";
import { count } from "../lib/format";
import { errorText } from "../store/app";
import { useApi, useApp, useGrid } from "../store/context";
import { Chip, Empty, Heading, Pager, percent, ScreenHeader, SeverityLabel } from "./common";

const PAGE = 100;
const URL_PAGE = 50;
/** Path patterns listed per finding, as many as the report lists (report.MaxGroups). */
const MAX_PATTERNS = 10;

export function FindingsScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const finished = crawlState === "complete";
  const [severity, setSeverity] = useState("");
  const [offset, setOffset] = useState(0);
  // An issue linked from the Overview opens selected.
  const focusId = useGrid((s) => s.findingFocus);
  const focusFinding = useGrid((s) => s.focusFinding);
  const [selected, setSelected] = useState<number | null>(focusId);
  useEffect(() => {
    if (focusId !== null) focusFinding(null);
  }, [focusId, focusFinding]);
  const key = crawlId ? `${crawlId}|${severity}|${offset}|${crawlState}` : null;
  const list = useLoad<FindingsList>(key, () => api.findings(crawlId ?? "", severity, offset, PAGE));
  const items = list?.state === "ready" ? (list.value.items ?? []) : [];
  // biome-ignore lint/correctness/useExhaustiveDependencies: select the first issue of a new list
  useEffect(() => {
    if (list?.state === "ready" && (selected === null || !items.some((i) => i.finding_id === selected))) {
      setSelected(items[0]?.finding_id ?? null);
    }
  }, [list]);

  const counts = list?.state === "ready" ? (list.value.counts ?? []) : [];
  const countOf = (s: string) => counts.find((c) => c.severity === s)?.count;
  const chips: [string, string][] = [
    ["", "All"],
    ["error", "Errors"],
    ["warning", "Warnings"],
    ["notice", "Notices"],
  ];
  return (
    <div className="flex h-full min-h-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <ScreenHeader
          title="Issues"
          subtitle={
            list?.state === "ready"
              ? `${count(countOf("") ?? 0)} types across ${count(list.value.pages)} crawled URLs`
              : undefined
          }
        >
          <div role="toolbar" aria-label="Severity" className="flex gap-2">
            {chips.map(([s, label]) => (
              <Chip
                key={s || "all"}
                pressed={severity === s}
                onClick={() => {
                  setSeverity(s);
                  setOffset(0);
                }}
              >
                {label} {countOf(s) !== undefined ? count(countOf(s)) : ""}
              </Chip>
            ))}
          </div>
        </ScreenHeader>
        {list?.state === "ready" && list.value.incomplete ? (
          <p role="status" className="border-b border-border bg-warn-soft px-5 py-2 text-xs text-warn">
            A re-run of the rules was interrupted: these findings are partial until one finishes.
          </p>
        ) : null}
        <div className="min-h-0 flex-1 overflow-y-auto">
          <Pending d={list}>
            {(l) =>
              (l.items ?? []).length === 0 ? (
                <div className="p-5">
                  {severity || !finished || l.incomplete ? (
                    <Empty>
                      No findings {severity ? "of this severity " : ""}
                      {finished && !l.incomplete ? "in this crawl." : "yet: the crawl or the rules have not finished."}
                    </Empty>
                  ) : (
                    <EmptyState mood="happy" title="No findings in this crawl">
                      The rules flagged nothing on the pages they checked.
                    </EmptyState>
                  )}
                </div>
              ) : (
                <table className="w-full table-fixed text-sm">
                  <thead className="sticky top-0 bg-bg text-left text-xs text-muted">
                    <tr className="border-b border-border">
                      <th className="w-32 px-5 py-2 font-semibold">Severity</th>
                      <th className="px-3 py-2 font-semibold">Issue</th>
                      <th className="w-20 px-3 py-2 text-right font-semibold">URLs</th>
                      <th
                        className="w-24 px-5 py-2 text-right font-semibold"
                        title="Share of the crawled internal URLs"
                      >
                        Share
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {(l.items ?? []).map((f) => (
                      <IssueRow key={f.finding_id} f={f} active={f.finding_id === selected} onSelect={setSelected} />
                    ))}
                  </tbody>
                </table>
              )
            }
          </Pending>
        </div>
        {list?.state === "ready" ? (
          <div className="border-t border-border px-5 py-2">
            <Pager
              offset={list.value.offset}
              limit={PAGE}
              total={list.value.total}
              hasMore={list.value.has_more}
              onOffset={setOffset}
            />
          </div>
        ) : null}
      </div>
      <aside className="w-[38%] min-w-[340px] max-w-[560px] overflow-y-auto border-l border-border bg-surface">
        {crawlId && selected !== null ? (
          <FindingPanel key={selected} crawlId={crawlId} findingId={selected} version={crawlState} />
        ) : (
          <p className="p-6 text-sm text-muted">Select an issue to see what was found and how to fix it.</p>
        )}
      </aside>
    </div>
  );
}

function IssueRow({ f, active, onSelect }: { f: FindingRow; active: boolean; onSelect: (id: number) => void }) {
  return (
    <tr
      aria-selected={active}
      tabIndex={0}
      className={cx(
        "cursor-pointer border-b border-raised hover:bg-raised",
        active && "bg-accent-soft shadow-[inset_3px_0_0_var(--color-accent)]",
      )}
      onClick={() => onSelect(f.finding_id)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onSelect(f.finding_id);
        }
      }}
    >
      <td className="px-5 py-2.5">
        <SeverityLabel severity={f.severity} />
      </td>
      <td className="truncate px-3 py-2.5" title={f.title || f.rule_id}>
        {f.title || f.rule_id}
      </td>
      <td className="px-3 py-2.5 text-right font-mono text-xs">{count(f.url_count)}</td>
      <td className="px-5 py-2.5 text-right font-mono text-xs">{percent(f.share)}</td>
    </tr>
  );
}

function FindingPanel({ crawlId, findingId, version }: { crawlId: string; findingId: number; version: string }) {
  const api = useApi();
  const setNotice = useApp((s) => s.setNotice);
  const [showUrls, setShowUrls] = useState(false);
  const d = useLoad<FindingDetail>(`${crawlId}|${findingId}|${version}`, () => api.finding(crawlId, findingId));
  const exportCsv = async (f: FindingDetail) => {
    try {
      const path = await api.pickSavePath("Export the URLs of this issue", `${crawlId}-${f.id.toLowerCase()}.csv`);
      if (path) await api.exportFindingURLs(crawlId, findingId, path);
    } catch (e) {
      setNotice({ tone: "error", text: errorText(e) });
    }
  };
  return (
    <div className="p-5">
      <Pending d={d}>
        {(f) => (
          <>
            <SeverityLabel severity={f.severity} className="text-sm" />
            <h2 className="mt-2 font-heading text-xl font-semibold">{f.title || f.id}</h2>
            <p className="mt-1 font-mono text-xs text-muted">{f.id}</p>
            <div className="mt-4 flex flex-wrap gap-2">
              <Button variant="primary" onClick={() => setShowUrls(!showUrls)}>
                {showUrls ? "Hide URLs" : `View ${count(f.url_count)} URLs`}{" "}
                <ArrowRight className="size-4" aria-hidden />
              </Button>
              <Button onClick={() => void exportCsv(f)}>
                <Download className="size-4" aria-hidden /> Export CSV
              </Button>
            </div>
            {showUrls ? <FindingUrls crawlId={crawlId} findingId={findingId} /> : <Explanation f={f} />}
          </>
        )}
      </Pending>
    </div>
  );
}

function Explanation({ f }: { f: FindingDetail }) {
  return (
    <>
      <Heading>What was found</Heading>
      <p data-selectable className="text-sm leading-6">
        {f.observed}
      </p>
      <Heading>Why it matters</Heading>
      <p data-selectable className="text-sm leading-6">
        {f.why}
      </p>
      <Heading>How to fix</Heading>
      <p data-selectable className="text-sm leading-6">
        {f.fix}
      </p>
      <Heading>How to check the fix</Heading>
      <p data-selectable className="text-sm leading-6">
        {f.validate}
      </p>
      {f.rule.threshold ? (
        <p className="mt-2 text-xs text-muted">
          Threshold in force: <span className="font-mono">{f.rule.threshold}</span> (a default you can change)
        </p>
      ) : null}
      {(f.rule.rationale ?? []).length > 0 ? (
        <>
          <Heading>Sources</Heading>
          <ul className="space-y-1 text-xs">
            {(f.rule.rationale ?? []).map((l) => (
              <li key={l.url} className="flex items-start gap-1.5">
                <ExternalLink className="mt-0.5 size-3.5 shrink-0 text-muted" aria-hidden />
                <span data-selectable>
                  {l.title} <span className="font-mono text-muted">{l.url}</span>
                </span>
              </li>
            ))}
          </ul>
        </>
      ) : null}
      <PathPatterns f={f} />
      <Heading>
        Examples · {count((f.examples ?? []).length)} of {count(f.examples_total)}
      </Heading>
      {(f.examples ?? []).map((ex) => (
        <Example key={ex.url} ex={ex} />
      ))}
    </>
  );
}

/**
 * The finding's URLs grouped by path pattern (Go derives the patterns),
 * listed as the report lists them: largest first, at most ten, and only
 * when the patterns cover more than one URL.
 */
function PathPatterns({ f }: { f: FindingDetail }) {
  const groups = f.patterns?.groups ?? [];
  const first = groups[0];
  if (!first || (groups.length === 1 && first.count < 2)) return null;
  return (
    <>
      <Heading>URLs by path pattern</Heading>
      <ul className="space-y-1 text-xs">
        {groups.slice(0, MAX_PATTERNS).map((g) => (
          <li key={g.pattern} className="flex items-baseline justify-between gap-3">
            <span data-selectable className="min-w-0 font-mono break-all">
              {g.pattern}
            </span>
            <span className="shrink-0 font-mono text-muted">{count(g.count)}</span>
          </li>
        ))}
      </ul>
      {groups.length > MAX_PATTERNS ? (
        <p className="mt-1 text-xs text-muted">{count(groups.length - MAX_PATTERNS)} more patterns</p>
      ) : null}
      {f.patterns.grouped < f.url_count ? (
        <p className="mt-1 text-xs text-muted">
          Grouped from the first {count(f.patterns.grouped)} of {count(f.url_count)} URLs.
        </p>
      ) : null}
    </>
  );
}

/** One affected URL with its evidence: raw and rendered values side by side as text. */
export function Example({ ex }: { ex: FindingURL }) {
  const focus = useGrid((s) => s.focus);
  const open = useGrid((s) => s.open);
  return (
    <div className="border-b border-raised py-2.5">
      <div className="flex items-start gap-2">
        <p data-selectable className="min-w-0 flex-1 font-mono text-xs break-all">
          {ex.url}
        </p>
        <button
          type="button"
          className="shrink-0 rounded px-1.5 py-0.5 text-xs text-muted hover:bg-raised hover:text-text"
          onClick={() => {
            focus(ex.url);
            open("compare");
          }}
        >
          Compare
        </button>
      </div>
      {ex.observed ? <p className="mt-1 text-xs text-muted">{ex.observed}</p> : null}
      {(ex.evidence ?? []).length > 0 ? (
        <dl className="mt-1 grid grid-cols-[72px_minmax(0,1fr)] gap-x-3 gap-y-0.5 font-mono text-xs">
          {(ex.evidence ?? []).map((e, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: evidence items have no id; their order is fixed
            <div key={i} className="contents">
              <dt className={e.source === "rendered" ? "text-warn" : "text-muted"}>{e.source}</dt>
              <dd data-selectable className={cx("break-all", e.source === "rendered" && "text-warn")}>
                {e.field ? `${e.field}: ` : ""}
                {e.value === "" ? "(none)" : e.value}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
    </div>
  );
}

function FindingUrls({ crawlId, findingId }: { crawlId: string; findingId: number }) {
  const api = useApi();
  const [offset, setOffset] = useState(0);
  const w = useLoad<Window<FindingURL>>(`${crawlId}|${findingId}|${offset}`, () =>
    api.findingURLs(crawlId, findingId, offset, URL_PAGE),
  );
  return (
    <div className="mt-4">
      <Pending d={w}>
        {(v) => (
          <>
            <Pager offset={v.offset} limit={URL_PAGE} total={v.total} hasMore={v.has_more} onOffset={setOffset} />
            {(v.items ?? []).map((ex) => (
              <Example key={ex.url} ex={ex} />
            ))}
          </>
        )}
      </Pending>
    </div>
  );
}
