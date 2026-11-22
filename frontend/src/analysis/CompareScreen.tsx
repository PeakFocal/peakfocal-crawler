// SPDX-License-Identifier: Apache-2.0
// Raw HTML compared with the rendered page: the per-field diff the
// crawler stored, with a flag per row; the two documents side by side
// with changed lines marked (escaped text, never markup); and what
// rendering recorded: screenshot, timing, console errors, failed and
// blocked requests, and the accessibility tree.

import { useVirtualizer } from "@tanstack/react-virtual";
import { FolderDown } from "lucide-react";
import { useRef, useState } from "react";
import type { Comparison, FieldDiff, RenderInfo, SideLine, SourceComparison, SourceView } from "../api/types";
import { Representation } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, Code, cx } from "../components/ui";
import { count, kb } from "../lib/format";
import { errorText } from "../store/app";
import { useApi, useApp, useGrid } from "../store/context";
import { Chip, Empty, Heading, ScreenHeader, SeverityLabel, Stat, UrlTarget } from "./common";
import { changedCount, type PaneRow, paneRows } from "./lines";

const fieldNames: Record<string, string> = {
  title: "Title",
  description: "Meta description",
  canonical: "Canonical",
  meta_robots: "Meta robots",
  h1: "H1",
  links: "Internal links",
  word_count: "Word count",
};

/** The flag of one compared field: a fact about the change, not a severity. */
export function fieldFlag(d: FieldDiff): { label: string; tone: string } {
  if (d.only_rendered) return { label: "Only after JavaScript", tone: "text-warn" };
  if (d.changed && d.rendered === "") return { label: "Removed by JavaScript", tone: "text-warn" };
  if (d.changed) return { label: "Changed by JavaScript", tone: "text-info" };
  return { label: "Same", tone: "text-muted" };
}

export function CompareScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const url = useGrid((s) => s.selected?.url ?? null);
  const focus = useGrid((s) => s.focus);
  const setNotice = useApp((s) => s.setNotice);
  const [changesOnly, setChangesOnly] = useState(true);
  const key = crawlId && url ? `${crawlId}|${url}` : null;
  const cmp = useLoad<Comparison>(key, () => api.compare(crawlId ?? "", url ?? ""));
  const src = useLoad<SourceComparison>(key, () => api.compareSources(crawlId ?? "", url ?? ""));

  const saveBoth = async () => {
    if (!crawlId || !url) return;
    try {
      const dir = await api.pickDirectory("Choose a folder for the raw HTML and the rendered DOM");
      if (!dir) return;
      const files = await api.saveSources(crawlId, url, dir);
      setNotice({ tone: "info", text: `Saved ${files.join(" and ")}.` });
    } catch (e) {
      setNotice({ tone: "error", text: errorText(e) });
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ScreenHeader title="Raw HTML compared with the rendered page">
        <div role="toolbar" aria-label="Source view" className="flex gap-2">
          <Chip pressed={changesOnly} onClick={() => setChangesOnly(true)}>
            Changes only
          </Chip>
          <Chip pressed={!changesOnly} onClick={() => setChangesOnly(false)}>
            Full source
          </Chip>
        </div>
        <Button onClick={() => void saveBoth()} disabled={!url}>
          <FolderDown className="size-4" aria-hidden /> Save both
        </Button>
      </ScreenHeader>
      <div className="flex gap-3 border-b border-border px-5 py-2.5">
        <UrlTarget url={url} onUrl={focus} />
      </div>
      {!url ? (
        <div className="p-5">
          <Empty>
            Select a URL in one of the lists, or paste a crawled URL above, to compare its raw HTML with the rendered
            page.
          </Empty>
        </div>
      ) : (
        <div className="flex min-h-0 flex-1">
          <div className="flex min-w-0 flex-1 flex-col overflow-y-auto p-5">
            <Pending d={cmp}>{(c) => <FieldTable c={c} />}</Pending>
            <Pending d={src}>{(s) => <SidePanes s={s} changesOnly={changesOnly} />}</Pending>
          </div>
          <aside className="w-[300px] shrink-0 overflow-y-auto border-l border-border bg-surface p-5">
            <Pending d={cmp}>{(c) => <RenderPanel r={c.render} crawlId={crawlId ?? ""} url={url} />}</Pending>
          </aside>
        </div>
      )}
    </div>
  );
}

function FieldTable({ c }: { c: Comparison }) {
  const fields = c.fields ?? [];
  if (c.unavailable && fields.length === 0) return <Empty>{c.unavailable}</Empty>;
  return (
    <>
      <table className="w-full overflow-hidden rounded-lg border border-border text-sm">
        <thead className="bg-surface text-left text-xs tracking-wider text-muted uppercase">
          <tr>
            <th className="px-4 py-2 font-semibold">Element</th>
            <th className="px-4 py-2 font-semibold">Raw HTML</th>
            <th className="px-4 py-2 font-semibold">After rendering</th>
            <th className="px-4 py-2 font-semibold">Flag</th>
          </tr>
        </thead>
        <tbody>
          {fields.map((d) => {
            const flag = fieldFlag(d);
            return (
              <tr key={d.field} className="border-t border-raised">
                <td className="px-4 py-2">{fieldNames[d.field] ?? d.field}</td>
                <td data-selectable className="max-w-0 truncate px-4 py-2 text-text/90" title={d.raw}>
                  {d.raw === "" ? <span className="text-muted">Missing</span> : d.raw}
                </td>
                <td data-selectable className="max-w-0 truncate px-4 py-2" title={d.rendered}>
                  {d.rendered === "" ? <span className="text-muted">Missing</span> : d.rendered}
                </td>
                <td className={cx("px-4 py-2 text-xs", flag.tone)}>{flag.label}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {(c.findings ?? []).length > 0 ? (
        <ul className="mt-3 space-y-1 text-sm">
          {(c.findings ?? []).map((f) => (
            <li key={f.finding_id} className="flex items-center gap-2">
              <SeverityLabel severity={f.severity} className="text-xs" /> {f.title || f.rule_id}
            </li>
          ))}
        </ul>
      ) : null}
    </>
  );
}

function SidePanes({ s, changesOnly }: { s: SourceComparison; changesOnly: boolean }) {
  if (s.unavailable) return <p className="mt-5 text-sm text-muted">{s.unavailable}</p>;
  const raw = s.raw ?? [];
  const rendered = s.rendered ?? [];
  return (
    <>
      <div className="mt-5 grid min-h-[420px] flex-1 grid-cols-2 gap-4">
        <Pane
          title="Raw HTML"
          note={`server response · ${kb(s.raw_bytes)} KB · ${count(changedCount(raw))} lines only here`}
          lines={raw}
          side="raw"
          changesOnly={changesOnly}
        />
        <Pane
          title="Rendered DOM"
          note={`after scripts · ${kb(s.rendered_bytes)} KB · ${count(changedCount(rendered))} lines only here`}
          lines={rendered}
          side="rendered"
          changesOnly={changesOnly}
        />
      </div>
      {s.reformatted || s.truncated ? (
        <p className="mt-2 text-xs text-muted">
          {s.reformatted ? "Long lines were broken between tags to compare them. " : ""}
          {s.truncated ? "The documents were cut to compare them; Save both writes them whole." : ""}
        </p>
      ) : null}
    </>
  );
}

const LINE_HEIGHT = 20;

function Pane({
  title,
  note,
  lines,
  side,
  changesOnly,
}: {
  title: string;
  note: string;
  lines: SideLine[];
  side: "raw" | "rendered";
  changesOnly: boolean;
}) {
  const rows = paneRows(lines, changesOnly);
  const ref = useRef<HTMLDivElement>(null);
  const v = useVirtualizer({
    count: rows.length,
    getScrollElement: () => ref.current,
    estimateSize: () => LINE_HEIGHT,
    overscan: 30,
  });
  return (
    <section className="flex min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border border-border bg-surface">
      <header className="flex items-baseline justify-between gap-2 border-b border-border px-4 py-2.5">
        <h3 className="font-heading text-sm font-semibold">{title}</h3>
        <span className="truncate text-xs text-muted">{note}</span>
      </header>
      {rows.length === 0 ? (
        <p className="p-4 text-xs text-muted">{changesOnly ? "No lines differ." : "Empty document."}</p>
      ) : (
        <div ref={ref} className="min-h-0 flex-1 overflow-auto" data-testid={`pane-${side}`}>
          <div style={{ height: v.getTotalSize(), position: "relative", minWidth: "100%" }}>
            {v.getVirtualItems().map((it) => {
              const r = rows[it.index] as PaneRow;
              return (
                <div
                  key={it.key}
                  className="absolute left-0 w-max min-w-full"
                  style={{ top: it.start, height: LINE_HEIGHT }}
                >
                  <PaneLine row={r} side={side} />
                </div>
              );
            })}
          </div>
        </div>
      )}
    </section>
  );
}

function PaneLine({ row, side }: { row: PaneRow; side: "raw" | "rendered" }) {
  if (row.kind === "gap") {
    return (
      <div className="flex h-5 items-center px-3 font-mono text-[11px] text-muted">
        ⋯ {count(row.hidden)} unchanged {row.hidden === 1 ? "line" : "lines"}
      </div>
    );
  }
  const l = row.line;
  const mark = l.changed ? (side === "raw" ? "-" : "+") : " ";
  return (
    <div
      data-changed={l.changed ? "true" : undefined}
      className={cx(
        "flex h-5 items-center font-mono text-xs leading-5 whitespace-pre",
        l.changed && side === "raw" && "bg-error/15 text-error",
        l.changed && side === "rendered" && "bg-ok/15 text-ok",
      )}
    >
      <span className="w-12 shrink-0 pr-2 text-right text-muted select-none">{l.no}</span>
      <span className="w-4 shrink-0 select-none">{mark}</span>
      <span data-selectable>{l.text}</span>
    </div>
  );
}

/** A screenshot is shown only when its bytes are a PNG. */
function isPng(b64: string): boolean {
  return b64.startsWith("iVBORw0KGgo");
}

function RenderPanel({ r, crawlId, url }: { r: RenderInfo; crawlId: string; url: string }) {
  const [ax, setAx] = useState(false);
  if (r.unavailable && !r.status) {
    return <p className="text-sm text-muted">{r.unavailable}</p>;
  }
  const entries = r.console ?? [];
  const errors = entries.filter((c) => c.type === "error" || c.type === "exception");
  const requests = r.requests ?? [];
  return (
    <>
      <Heading>Screenshot</Heading>
      {r.screenshot && isPng(r.screenshot) ? (
        <img
          src={`data:image/png;base64,${r.screenshot}`}
          alt={`Screenshot of the rendered page${r.viewport ? ` at ${r.viewport}` : ""}`}
          className="w-full rounded-md border border-border"
        />
      ) : (
        <p className="rounded-md border border-dashed border-border px-3 py-6 text-center text-xs text-muted">
          No screenshot was kept{r.viewport ? ` (viewport ${r.viewport})` : ""}. Turn on screenshots in the crawl
          settings to keep one per rendered page.
        </p>
      )}
      <Heading>Render timing</Heading>
      <dl>
        <Stat label="Result">{r.rendered ? "Rendered" : (r.status ?? "–")}</Stat>
        {r.error ? <Stat label="Error">{r.error}</Stat> : null}
        <Stat label="Load event">{r.load_ms != null ? `${(r.load_ms / 1000).toFixed(1)} s` : "–"}</Stat>
        <Stat label="Whole render">{r.total_ms != null ? `${(r.total_ms / 1000).toFixed(1)} s` : "–"}</Stat>
        <Stat label="Failed requests">{count(r.failed_requests)}</Stat>
        <Stat label="Blocked requests">{count(r.blocked_requests)}</Stat>
        {r.browser_version ? <Stat label="Browser">{r.browser_version}</Stat> : null}
      </dl>
      <Heading>Console · {count(r.console_errors)} errors</Heading>
      {errors.length === 0 ? (
        <p className="text-xs text-muted">No console errors.</p>
      ) : (
        <ul className="space-y-1.5">
          {errors.map((c, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: console entries have no id; their order is fixed
            <li key={i} data-selectable className="font-mono text-xs break-all text-error">
              {c.text}
              {c.url ? (
                <span className="text-muted">
                  {" "}
                  ({c.url}
                  {c.line ? `:${c.line}` : ""})
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {requests.length > 0 ? (
        <>
          <Heading>Failed, blocked and skipped requests</Heading>
          <ul className="space-y-1.5">
            {requests.slice(0, 100).map((q, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: requests have no id; their order is fixed
              <li key={i} className="text-xs">
                <span className={q.outcome === "blocked" ? "text-warn" : "text-error"}>{q.outcome}</span>
                {q.reason ? <span className="text-muted"> · {q.reason}</span> : null}
                <p data-selectable className="font-mono break-all text-muted">
                  {q.url}
                </p>
              </li>
            ))}
          </ul>
        </>
      ) : null}
      <Heading>Accessibility tree</Heading>
      <Button className="h-7 px-3 text-xs" onClick={() => setAx(!ax)}>
        {ax ? "Hide" : "Show"} the tree
      </Button>
      {ax ? <AxTree crawlId={crawlId} url={url} /> : null}
    </>
  );
}

function AxTree({ crawlId, url }: { crawlId: string; url: string }) {
  const api = useApi();
  const d = useLoad<SourceView>(`${crawlId}|${url}|ax`, () =>
    api.source(crawlId, url, Representation.RepAccessibilityTree, 0),
  );
  return (
    <div className="mt-2">
      <Pending d={d}>
        {(s) =>
          s.unavailable ? (
            <p className="text-xs text-muted">{s.unavailable}</p>
          ) : (
            <Code className="max-h-96 overflow-auto rounded-md border border-border bg-bg p-2">{s.content}</Code>
          )
        }
      </Pending>
    </div>
  );
}
