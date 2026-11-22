// SPDX-License-Identifier: Apache-2.0
// Report preview: the AI Readiness Audit of Phase 4 as the files would be
// written. The HTML report is a whole document: it is shown in a frame
// with an empty sandbox (no scripts, no same-origin access, no forms, no
// navigation of the app) and its own Content Security Policy, never in
// the app's page. The Markdown and the HTML source are shown as text.

import { FileDown } from "lucide-react";
import { useState } from "react";
import type { AssessmentStatus, CategoryResult, ReportPreview } from "../api/types";
import { ExportFormat } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, Checkbox, Code, cx } from "../components/ui";
import { brand } from "../generated/brand";
import { count } from "../lib/format";
import { errorText } from "../store/app";
import { useApi, useApp } from "../store/context";
import { Chip, Heading, ScreenHeader } from "./common";

/** The policy the report frame's document gets on top of the sandbox. */
export const reportFramePolicy =
  "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'";

/** The report document with its Content Security Policy as the first element of its head. */
export function sandboxedDoc(html: string): string {
  const meta = `<meta http-equiv="Content-Security-Policy" content="${reportFramePolicy}">`;
  const m = /<head[^>]*>/i.exec(html);
  if (!m) return meta + html;
  const at = m.index + m[0].length;
  return html.slice(0, at) + meta + html.slice(at);
}

/** The frame the HTML report is shown in: sandbox="" allows nothing. */
export function ReportFrame({ html }: { html: string }) {
  return (
    <iframe
      title="Report preview"
      sandbox=""
      referrerPolicy="no-referrer"
      srcDoc={sandboxedDoc(html)}
      className="h-full min-h-[600px] w-full rounded-lg border border-border bg-white"
    />
  );
}

type View = "html" | "markdown" | "source";

export function ReportScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const setNotice = useApp((s) => s.setNotice);
  const [include, setInclude] = useState(false);
  const [view, setView] = useState<View>("html");
  const status = useLoad<AssessmentStatus>(crawlId ? `${crawlId}|status` : null, () =>
    api.assessmentStatus(crawlId ?? ""),
  );
  const keyPresent = status?.state === "ready" && status.value.key_present;
  const d = useLoad<ReportPreview>(crawlId ? `${crawlId}|${include}|${crawlState}` : null, () =>
    api.report(crawlId ?? "", include && keyPresent),
  );

  const exportAs = async (format: ExportFormat, ext: string) => {
    if (!crawlId) return;
    try {
      const path = await api.pickSavePath("Export the report", `${crawlId}-report${ext}`);
      if (!path) return;
      await api.startExport({
        crawl_id: crawlId,
        format,
        path,
        overwrite: true,
        include_assessments: include && keyPresent,
        grid: { crawl_id: crawlId, section: "all", offset: 0, limit: 0 },
      });
    } catch (e) {
      setNotice({ tone: "error", text: errorText(e) });
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ScreenHeader title="AI Readiness Audit" subtitle="Preview of the report files, built from this crawl file only">
        <Button onClick={() => void exportAs(ExportFormat.ExportReportHTML, ".html")}>
          <FileDown className="size-4" aria-hidden /> Export HTML
        </Button>
        <Button onClick={() => void exportAs(ExportFormat.ExportReportMarkdown, ".md")}>
          <FileDown className="size-4" aria-hidden /> Export Markdown
        </Button>
      </ScreenHeader>
      <div className="flex min-h-0 flex-1">
        <aside className="w-[320px] shrink-0 overflow-y-auto border-r border-border bg-surface p-5">
          <Pending d={d}>{(r) => <ScoreSummary r={r} />}</Pending>
          <Heading>Inferred assessments</Heading>
          <Checkbox
            id="include-assessments"
            checked={include && keyPresent}
            onChange={setInclude}
            disabled={!keyPresent}
          >
            Include inferred assessments
          </Checkbox>
          <AssessmentNote s={status?.state === "ready" ? status.value : null} />
        </aside>
        <div className="flex min-w-0 flex-1 flex-col p-5">
          <div role="toolbar" aria-label="Report view" className="mb-3 flex gap-2">
            <Chip pressed={view === "html"} onClick={() => setView("html")}>
              HTML report
            </Chip>
            <Chip pressed={view === "markdown"} onClick={() => setView("markdown")}>
              Markdown
            </Chip>
            <Chip pressed={view === "source"} onClick={() => setView("source")}>
              HTML source
            </Chip>
          </div>
          <div className="min-h-0 flex-1 overflow-auto">
            <Pending d={d}>
              {(r) =>
                view === "html" ? (
                  <ReportFrame html={r.html} />
                ) : (
                  <Code className="rounded-lg border border-border bg-bg p-4">
                    {view === "markdown" ? r.markdown : r.html}
                  </Code>
                )
              }
            </Pending>
          </div>
        </div>
      </div>
    </div>
  );
}

function ScoreSummary({ r }: { r: ReportPreview }) {
  const s = r.score;
  const proposed = s.rubric_status.toLowerCase().includes("proposed");
  return (
    <>
      <p className="text-xs font-semibold tracking-wider text-muted uppercase">Score</p>
      <p className="mt-1 font-heading text-5xl font-semibold">
        {s.score != null ? Math.round(s.score) : "–"}
        <span className="text-xl text-muted"> / 100</span>
      </p>
      {s.withheld ? <p className="mt-1 text-xs text-warn">{s.withheld}</p> : null}
      <p className={cx("mt-2 text-xs", proposed ? "text-warn" : "text-muted")}>
        Rubric {s.rubric_version} · {proposed ? "Proposed, pending owner approval" : s.rubric_status}
      </p>
      <p className="mt-1 text-xs text-muted">Coverage {Math.round(s.coverage * 100)}% of the checks could run.</p>
      <Heading>Categories</Heading>
      <ul className="space-y-2">
        {(s.categories ?? []).map((c) => (
          <CategoryRow key={c.id} c={c} />
        ))}
      </ul>
      <Heading>Findings</Heading>
      <dl className="grid grid-cols-2 gap-y-1 text-sm">
        <dt className="text-muted">All findings</dt>
        <dd className="text-right font-mono text-xs">{count(r.findings)}</dd>
        <dt className="col-span-2 pt-1 text-xs text-muted">Technical findings outside the score:</dt>
        <dt className="text-muted">Errors</dt>
        <dd className="text-right font-mono text-xs">{count(s.technical.errors)}</dd>
        <dt className="text-muted">Warnings</dt>
        <dd className="text-right font-mono text-xs">{count(s.technical.warnings)}</dd>
        <dt className="text-muted">Notices</dt>
        <dd className="text-right font-mono text-xs">{count(s.technical.notices)}</dd>
        <dt className="text-muted">Blockers</dt>
        <dd className="text-right font-mono text-xs">{count(r.blockers)}</dd>
        <dt className="text-muted">Quick wins</dt>
        <dd className="text-right font-mono text-xs">{count(r.quick_wins)}</dd>
      </dl>
    </>
  );
}

export function CategoryRow({ c }: { c: CategoryResult }) {
  const pct = c.score != null ? Math.max(0, Math.min(100, c.score)) : 0;
  return (
    <li>
      <div className="flex justify-between text-sm">
        <span>{c.title}</span>
        <span className="font-mono text-xs">
          {c.score != null ? Math.round(c.score) : "–"} <span className="text-muted">· weight {c.weight}</span>
        </span>
      </div>
      <div className="mt-1 h-1.5 rounded-full bg-raised">
        <div className="h-full rounded-full bg-accent" style={{ width: `${pct}%` }} />
      </div>
      {c.withheld ? <p className="mt-0.5 text-xs text-muted">{c.withheld}</p> : null}
    </li>
  );
}

/** The disclosure next to the switch. */
export function AssessmentNote({ s }: { s: AssessmentStatus | null }) {
  return (
    <div className="mt-2 space-y-2 text-xs text-muted">
      <p>
        Inferred assessments are judgements an LLM made from page content sent to its provider. They are kept apart from
        the findings, are never part of the score, can be wrong, and the report says which pages were sent to which
        provider.
      </p>
      {!s ? null : !s.key_present ? (
        <p className="text-warn">
          {s.key_problem
            ? `Off: the API key could not be read (${s.key_problem}).`
            : `Off: no API key was found. Set ${s.key_env} or store the key in the system keychain to turn this on.`}
        </p>
      ) : s.stored ? (
        <p>
          This crawl file holds assessments by {s.provider} ({s.model}). The switch adds them to the preview and the
          exports; it sends nothing.
        </p>
      ) : (
        <p>
          This crawl file holds no assessments yet. Running them sends page content to the provider and is done with “
          {brand.binary} assess”; this screen only shows stored ones.
        </p>
      )}
    </div>
  );
}
