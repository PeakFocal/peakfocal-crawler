// SPDX-License-Identifier: Apache-2.0
// Overview: the first screen of a crawl. How the crawl went, how the site is
// working and the issues to deal with first. It shows the same summary the
// report's first section holds (one Go call, service Overview), so the screen
// and the exported file agree. Every figure links to the screen that lists it,
// and Back returns here.

import { ArrowRight, CircleCheck, FileDown } from "lucide-react";
import type { ReactNode } from "react";
import type { Overview, OverviewIssue, ReportPreview, Status } from "../api/types";
import { ExportFormat } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { Pending, useLoad } from "../components/load";
import { Mascot } from "../components/Mascot";
import { Button, cx } from "../components/ui";
import { count, elapsed, megabytes, when } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";
import { CopyPromptButton } from "./CopyPromptButton";
import { asSeverity, Heading, ScreenHeader, SeverityLabel } from "./common";
import { CategoryRow } from "./ReportScreen";
import { useReportExport } from "./useReportExport";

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

type Loaded<T> = ReturnType<typeof useLoad<T>>;

export function OverviewScreen() {
  const api = useApi();
  const crawl = useApp((s) => s.crawl);
  const id = crawl?.id ?? null;
  const working = crawl ? busy.includes(crawl.state) : false;
  // The figures follow the crawl while it runs; the score waits for the end.
  const stamp = crawl ? `${crawl.state}|${crawl.counters.findings}|${crawl.counters.done}` : "";
  const overview = useLoad<Overview>(id ? `${id}|ov|${stamp}` : null, () => api.overview(id ?? ""));
  const report = useLoad<ReportPreview>(id && !working ? `${id}|ov-report|${stamp}` : null, () =>
    api.report(id ?? "", false),
  );
  if (!crawl || !id) return null;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <Header crawl={crawl} working={working} o={overview?.state === "ready" ? overview.value : null} />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <div className="mx-auto max-w-5xl space-y-6">
          {working ? (
            <div role="status" className="flex items-center gap-5 rounded-lg border border-border bg-surface px-5 py-3">
              <Mascot mood="crawling" width={88} motion={["swivel", "sway"]} />
              <p className="text-sm text-text-secondary">
                The crawl is still running, on this computer. These figures update as it goes; the score appears when it
                finishes.
              </p>
            </div>
          ) : null}
          <Pending d={overview}>
            {(o) => (
              <>
                <Cards o={o} report={report} working={working} />
                <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                  <TopIssues o={o} report={report} working={working} />
                  <div className="space-y-6">
                    <SiteHealth o={o} />
                    <Pending d={report}>{(r) => <Categories r={r} />}</Pending>
                  </div>
                </div>
                <div className="grid gap-6 lg:grid-cols-2">
                  <Depths o={o} />
                  <CrawlFacts crawl={crawl} />
                </div>
              </>
            )}
          </Pending>
        </div>
      </div>
    </div>
  );
}

function Header({ crawl, working, o }: { crawl: Status; working: boolean; o: Overview | null }) {
  const open = useGrid((s) => s.open);
  const exportReport = useReportExport();
  // The duration is the crawl's own: from its first request to its last, not
  // the time since the file was last touched.
  const ms = o?.started_at && o.ended_at ? Date.parse(o.ended_at) - Date.parse(o.started_at) : 0;
  const parts = [
    crawl.start_url,
    stateText[crawl.state] ?? crawl.state,
    o?.ended_at ? when(o.ended_at) : "",
    ms > 0 ? `took ${elapsed(ms)}` : "",
  ].filter(Boolean);
  return (
    <ScreenHeader title="Overview" subtitle={parts.join(" · ")}>
      <Button
        disabled={working}
        title={working ? "Available when the crawl is not running" : "Save the crawl report as an HTML file"}
        onClick={() => void exportReport(ExportFormat.ExportReportHTML, ".html")}
      >
        <FileDown className="size-4" aria-hidden /> Export HTML
      </Button>
      <Button
        disabled={working}
        title={working ? "Available when the crawl is not running" : "Save the crawl report as a Markdown file"}
        onClick={() => void exportReport(ExportFormat.ExportReportMarkdown, ".md")}
      >
        <FileDown className="size-4" aria-hidden /> Export Markdown
      </Button>
      <CopyPromptButton />
      <Button variant="ghost" onClick={() => open("report")}>
        Preview
      </Button>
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
      <p className="text-xs font-semibold text-muted">{label}</p>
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

function Cards({ o, report, working }: { o: Overview; report: Loaded<ReportPreview>; working: boolean }) {
  const open = useGrid((s) => s.open);
  const indexable = o.pages > 0 ? Math.round((o.indexable / o.pages) * 100) : null;
  const s = report?.state === "ready" ? report.value.score : null;
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Card
        label="AI readiness"
        value={s?.score != null ? Math.round(s.score) : "–"}
        note={s ? (s.score != null ? "out of 100" : s.withheld) : working ? "after the crawl" : "calculating"}
        onClick={() => open("report")}
      />
      <Card
        label="Pages crawled"
        value={count(o.pages)}
        note={`${count(o.urls)} URLs found, ${count(o.external)} external`}
        onClick={() => open("internal_html")}
      />
      <Card
        label="Broken URLs"
        value={count(o.broken)}
        note="4xx, 5xx and fetch errors"
        tone={o.broken > 0 ? "bad" : "good"}
        onClick={() =>
          open(
            o.client_errors + o.server_errors === 0
              ? "failed"
              : o.client_errors > 0
                ? "client_errors"
                : "server_errors",
          )
        }
      />
      <Card
        label="Indexable pages"
        value={indexable === null ? "–" : `${indexable}%`}
        note={`${count(o.not_indexable)} not indexable`}
        onClick={() => open("non_indexable")}
      />
    </div>
  );
}

function TopIssues({ o, report, working }: { o: Overview; report: Loaded<ReportPreview>; working: boolean }) {
  const open = useGrid((s) => s.open);
  const focusFinding = useGrid((s) => s.focusFinding);
  const go = (id: number | null) => {
    focusFinding(id);
    open("issues");
  };
  const r = report?.state === "ready" ? report.value : null;
  const top = o.top ?? [];
  // Only a finished crawl can say that nothing was found.
  const finished = useApp((s) => s.crawl?.state === "complete");
  return (
    <section>
      <Heading>Fix first</Heading>
      {top.length === 0 ? (
        finished && !working ? (
          <EmptyState mood="happy" title="No issues were found in this crawl">
            The rules flagged nothing on the pages they checked.
          </EmptyState>
        ) : (
          <p className="flex items-center gap-2 rounded-lg border border-border bg-surface p-4 text-sm">
            <CircleCheck className="size-4 text-muted" aria-hidden />{" "}
            {working ? "No issues so far." : "No issues in what was crawled. The crawl did not finish."}
          </p>
        )
      ) : (
        <div className="rounded-lg border border-border bg-surface">
          <p className="border-b border-border px-4 py-2.5 text-sm text-muted">
            {count(o.errors)} errors, {count(o.warnings)} warnings, {count(o.notices)} notices
            {r ? (
              <>
                {" "}
                · {count(r.blockers)} blockers and {count(r.quick_wins)} quick wins for AI readiness
              </>
            ) : null}
          </p>
          <ul>
            {top.map((f) => (
              <IssueLine key={f.finding_id} f={f} onOpen={() => go(f.finding_id)} />
            ))}
          </ul>
          <button
            type="button"
            onClick={() => go(null)}
            className="flex w-full items-center justify-between px-4 py-2.5 text-sm text-accent hover:bg-raised"
          >
            All {count(o.issue_types)} issues <ArrowRight className="size-4" aria-hidden />
          </button>
        </div>
      )}
    </section>
  );
}

function IssueLine({ f, onOpen }: { f: OverviewIssue; onOpen: () => void }) {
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

function SiteHealth({ o }: { o: Overview }) {
  const open = useGrid((s) => s.open);
  const rows: [string, string, number, boolean][] = [
    ["redirects_3xx", "Redirects (3xx)", o.redirects, false],
    ["client_errors", "Client errors (4xx)", o.client_errors, true],
    ["server_errors", "Server errors (5xx)", o.server_errors, true],
    ["failed", "Fetch errors", o.fetch_errors, true],
    ["non_indexable", "Not indexable", o.not_indexable, false],
  ];
  return (
    <section>
      <Heading>How the site is working</Heading>
      <ul className="rounded-lg border border-border bg-surface">
        {rows.map(([id, label, n, bad]) => (
          <li key={id} className="border-b border-border last:border-b-0">
            <button
              type="button"
              onClick={() => open(id)}
              className="flex w-full items-center justify-between px-4 py-2 text-sm hover:bg-raised"
            >
              <span>{label}</span>
              <span className={cx("font-mono text-xs", n ? (bad ? "text-error" : "text-warn") : "text-muted")}>
                {count(n)}
              </span>
            </button>
          </li>
        ))}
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

function Depths({ o }: { o: Overview }) {
  const list = (o.depths ?? []).filter((x) => x.pages > 0);
  const max = Math.max(1, ...list.map((x) => x.pages));
  return (
    <section>
      <Heading>Pages by click depth</Heading>
      {list.length === 0 ? (
        <p className="text-sm text-muted">No pages have a depth yet.</p>
      ) : (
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
      )}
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
