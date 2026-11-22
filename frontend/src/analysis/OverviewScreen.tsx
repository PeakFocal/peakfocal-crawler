// SPDX-License-Identifier: Apache-2.0
// Overview: the first screen of a crawl. How the crawl went, how the site is
// working, and the issues to deal with first. It only reads what the other
// screens read (counts, the issue list, the score); every figure links to the
// screen that lists it, and Back returns here.

import { ArrowRight, CircleCheck } from "lucide-react";
import type { ReactNode } from "react";
import type { DepthCount, FindingRow, FindingsList, ReportPreview, SectionCount, Status } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, cx } from "../components/ui";
import { count, elapsed, megabytes, when } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";
import { asSeverity, Heading, ScreenHeader, SeverityLabel } from "./common";
import { CategoryRow } from "./ReportScreen";

const busy = ["running", "pausing", "stopping", "analysing"];

const stateText: Record<string, string> = {
  complete: "Finished",
  idle: "Not finished",
  paused: "Paused",
  running: "Crawling",
  pausing: "Pausing",
  stopping: "Stopping",
  analysing: "Analysing",
};

export function OverviewScreen() {
  const api = useApi();
  const crawl = useApp((s) => s.crawl);
  const id = crawl?.id ?? null;
  const working = crawl ? busy.includes(crawl.state) : false;
  // The figures follow the crawl while it runs; the score waits for the end.
  const stamp = crawl ? `${crawl.state}|${crawl.counters.findings}|${crawl.counters.done}` : "";
  const counts = useLoad<SectionCount[]>(id ? `${id}|ov-counts|${stamp}` : null, () => api.counts(id ?? ""));
  const issues = useLoad<FindingsList>(id ? `${id}|ov-issues|${stamp}` : null, () => api.findings(id ?? "", "", 0, 5));
  const depths = useLoad<DepthCount[]>(id ? `${id}|ov-depths|${stamp}` : null, () => api.depths(id ?? ""));
  const report = useLoad<ReportPreview>(id && !working ? `${id}|ov-report|${stamp}` : null, () =>
    api.report(id ?? "", false),
  );
  if (!crawl || !id) return null;
  const n: Record<string, number> = {};
  if (counts?.state === "ready") for (const c of counts.value) n[c.id] = c.count;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <Header crawl={crawl} />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <div className="mx-auto max-w-5xl space-y-6">
          {working ? (
            <p role="status" className="rounded-lg border border-border bg-surface px-4 py-2.5 text-sm text-muted">
              The crawl is still running. These figures update as it goes; the score appears when it finishes.
            </p>
          ) : null}
          <Cards n={n} ready={counts?.state === "ready"} report={report} working={working} />
          <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
            <TopIssues list={issues} report={report} />
            <div className="space-y-6">
              <SiteHealth n={n} ready={counts?.state === "ready"} />
              <Pending d={report}>{(r) => <Categories r={r} />}</Pending>
            </div>
          </div>
          <div className="grid gap-6 lg:grid-cols-2">
            <Depths d={depths} />
            <CrawlFacts crawl={crawl} />
          </div>
        </div>
      </div>
    </div>
  );
}

function Header({ crawl }: { crawl: Status }) {
  const open = useGrid((s) => s.open);
  const ms = crawl.started_at && crawl.updated_at ? Date.parse(crawl.updated_at) - Date.parse(crawl.started_at) : 0;
  const parts = [
    crawl.start_url,
    stateText[crawl.state] ?? crawl.state,
    crawl.updated_at ? when(crawl.updated_at) : "",
    ms > 0 ? `took ${elapsed(ms)}` : "",
  ].filter(Boolean);
  return (
    <ScreenHeader title="Overview" subtitle={parts.join(" · ")}>
      <Button onClick={() => open("report")}>Full report</Button>
      <Button onClick={() => open("all")}>All URLs</Button>
    </ScreenHeader>
  );
}

function Card({
  label,
  value,
  note,
  onClick,
  tone,
}: {
  label: string;
  value: ReactNode;
  note?: ReactNode;
  onClick?: () => void;
  tone?: "bad" | "good";
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="rounded-lg border border-border bg-surface p-4 text-left transition-colors hover:bg-raised"
    >
      <p className="text-xs font-semibold tracking-wider text-muted uppercase">{label}</p>
      <p
        className={cx(
          "mt-1 font-heading text-3xl font-semibold",
          tone === "bad" && "text-error",
          tone === "good" && "text-accent",
        )}
      >
        {value}
      </p>
      {note ? <p className="mt-1 text-xs text-muted">{note}</p> : null}
    </button>
  );
}

function Cards({
  n,
  ready,
  report,
  working,
}: {
  n: Record<string, number>;
  ready: boolean;
  report: ReturnType<typeof useLoad<ReportPreview>>;
  working: boolean;
}) {
  const open = useGrid((s) => s.open);
  const num = (k: string) => (ready ? n[k] : undefined);
  const html = num("internal_html");
  const bad = ready ? (n.client_errors ?? 0) + (n.server_errors ?? 0) + (n.failed ?? 0) : undefined;
  const nonIndexable = num("non_indexable");
  const indexable =
    html !== undefined && nonIndexable !== undefined && html > 0
      ? Math.round(((html - nonIndexable) / html) * 100)
      : null;
  const s = report?.state === "ready" ? report.value.score : null;
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Card
        label="AI readiness"
        value={s ? (s.score != null ? `${Math.round(s.score)}` : "–") : "–"}
        note={s ? (s.score != null ? "out of 100" : s.withheld) : working ? "after the crawl" : "calculating"}
        onClick={() => open("report")}
      />
      <Card
        label="Pages crawled"
        value={count(html)}
        note={ready ? `${count(n.all)} URLs found, ${count(n.external)} external` : undefined}
        onClick={() => open("internal_html")}
      />
      <Card
        label="Broken URLs"
        value={count(bad)}
        note="4xx, 5xx and fetch errors"
        tone={bad === undefined ? undefined : bad > 0 ? "bad" : "good"}
        onClick={() =>
          open(bad && (n.client_errors ?? 0) === 0 && (n.server_errors ?? 0) === 0 ? "failed" : "client_errors")
        }
      />
      <Card
        label="Indexable pages"
        value={indexable === null ? "–" : `${indexable}%`}
        note={nonIndexable !== undefined ? `${count(nonIndexable)} not indexable` : undefined}
        onClick={() => open("non_indexable")}
      />
    </div>
  );
}

function TopIssues({
  list,
  report,
}: {
  list: ReturnType<typeof useLoad<FindingsList>>;
  report: ReturnType<typeof useLoad<ReportPreview>>;
}) {
  const open = useGrid((s) => s.open);
  const focusFinding = useGrid((s) => s.focusFinding);
  const go = (id: number | null) => {
    focusFinding(id);
    open("issues");
  };
  const counts = list?.state === "ready" ? (list.value.counts ?? []) : [];
  const of = (sev: string) => counts.find((c) => c.severity === sev)?.count ?? 0;
  const r = report?.state === "ready" ? report.value : null;
  return (
    <section>
      <Heading>Fix first</Heading>
      <Pending d={list}>
        {(l) =>
          (l.items ?? []).length === 0 ? (
            <p className="flex items-center gap-2 rounded-lg border border-border bg-surface p-4 text-sm">
              <CircleCheck className="size-4 text-accent" aria-hidden /> No issues were found in this crawl.
            </p>
          ) : (
            <div className="rounded-lg border border-border bg-surface">
              <p className="border-b border-border px-4 py-2.5 text-sm text-muted">
                {count(of("error"))} errors, {count(of("warning"))} warnings, {count(of("notice"))} notices
                {r ? (
                  <>
                    {" "}
                    · {count(r.blockers)} blockers and {count(r.quick_wins)} quick wins for AI readiness
                  </>
                ) : null}
              </p>
              <ul>
                {(l.items ?? []).map((f) => (
                  <IssueLine key={f.finding_id} f={f} onOpen={() => go(f.finding_id)} />
                ))}
              </ul>
              <button
                type="button"
                onClick={() => go(null)}
                className="flex w-full items-center justify-between px-4 py-2.5 text-sm text-accent hover:bg-raised"
              >
                All {count(of(""))} issues <ArrowRight className="size-4" aria-hidden />
              </button>
            </div>
          )
        }
      </Pending>
    </section>
  );
}

function IssueLine({ f, onOpen }: { f: FindingRow; onOpen: () => void }) {
  return (
    <li className="border-b border-border">
      <button
        type="button"
        onClick={onOpen}
        className="grid w-full grid-cols-[88px_minmax(0,1fr)_auto] items-center gap-3 px-4 py-2.5 text-left hover:bg-raised"
      >
        <SeverityLabel severity={asSeverity(f.severity)} />
        <span className="truncate text-sm">{f.title}</span>
        <span className="font-mono text-xs text-muted">
          {count(f.url_count)} URLs · {Math.round(f.share * 100)}%
        </span>
      </button>
    </li>
  );
}

function SiteHealth({ n, ready }: { n: Record<string, number>; ready: boolean }) {
  const open = useGrid((s) => s.open);
  const rows: [string, string, string][] = [
    ["redirects_3xx", "Redirects (3xx)", "notice"],
    ["client_errors", "Client errors (4xx)", "bad"],
    ["server_errors", "Server errors (5xx)", "bad"],
    ["failed", "Fetch errors", "bad"],
    ["non_indexable", "Not indexable", "notice"],
  ];
  return (
    <section>
      <Heading>How the site is working</Heading>
      <ul className="rounded-lg border border-border bg-surface">
        {rows.map(([id, label, kind]) => {
          const v = ready ? (n[id] ?? 0) : undefined;
          return (
            <li key={id} className="border-b border-border last:border-b-0">
              <button
                type="button"
                onClick={() => open(id)}
                className="flex w-full items-center justify-between px-4 py-2 text-sm hover:bg-raised"
              >
                <span>{label}</span>
                <span
                  className={cx("font-mono text-xs", v ? (kind === "bad" ? "text-error" : "text-warn") : "text-muted")}
                >
                  {count(v)}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Categories({ r }: { r: ReportPreview }) {
  const cats = r.score.categories ?? [];
  if (cats.length === 0) return null;
  return (
    <section>
      <Heading>AI readiness by category</Heading>
      <ul className="space-y-3 rounded-lg border border-border bg-surface p-4">
        {cats.map((c) => (
          <CategoryRow key={c.id} c={c} />
        ))}
      </ul>
    </section>
  );
}

function Depths({ d }: { d: ReturnType<typeof useLoad<DepthCount[]>> }) {
  return (
    <section>
      <Heading>Pages by click depth</Heading>
      <Pending d={d}>
        {(rows) => {
          const list = rows.filter((x) => x.pages > 0);
          const max = Math.max(1, ...list.map((x) => x.pages));
          if (list.length === 0) return <p className="text-sm text-muted">No pages have a depth yet.</p>;
          return (
            <ul className="space-y-1.5 rounded-lg border border-border bg-surface p-4">
              {list.map((x) => (
                <li key={x.depth} className="grid grid-cols-[56px_minmax(0,1fr)_56px] items-center gap-3 text-sm">
                  <span className="text-muted">{x.depth < 0 ? "Deeper" : `Depth ${x.depth}`}</span>
                  <span className="h-1.5 rounded-full bg-raised">
                    <span
                      className="block h-full rounded-full bg-accent"
                      style={{ width: `${Math.max(2, (x.pages / max) * 100)}%` }}
                    />
                  </span>
                  <span className="text-right font-mono text-xs">{count(x.pages)}</span>
                </li>
              ))}
            </ul>
          );
        }}
      </Pending>
    </section>
  );
}

function CrawlFacts({ crawl }: { crawl: Status }) {
  const c = crawl.counters;
  const rows: [string, string][] = [
    ["URLs discovered", count(c.discovered)],
    ["Fetched", count(c.done)],
    ["Failed", count(c.failed)],
    ["Skipped", count(c.skipped)],
    ["Rendered with a browser", count(c.rendered)],
    ["Data downloaded", megabytes(c.bytes_downloaded)],
  ];
  return (
    <section>
      <Heading>The crawl</Heading>
      <dl className="grid grid-cols-2 gap-y-1.5 rounded-lg border border-border bg-surface p-4 text-sm">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-muted">{k}</dt>
            <dd className="text-right font-mono text-xs">{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
