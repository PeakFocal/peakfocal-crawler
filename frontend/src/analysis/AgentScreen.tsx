// SPDX-License-Identifier: Apache-2.0
// How the page looks to an AI crawler or browsing agent: what a fetcher
// that runs no JavaScript sees, the Markdown of the main content, token
// weights (estimates from a stated heuristic, never a tokenizer's count),
// the Markdown negotiation probe, usage-preference headers and the
// accessibility checks. Page content is shown as text only.

import { useState } from "react";
import type { PageRecord, SourceView } from "../api/types";
import { Representation } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, Code, cx } from "../components/ui";
import { count } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";
import { Empty, Heading, ScreenHeader, Stat, UrlTarget } from "./common";

export function AgentScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const url = useGrid((s) => s.selected?.url ?? null);
  const focus = useGrid((s) => s.focus);
  const key = crawlId && url ? `${crawlId}|${url}` : null;
  const rec = useLoad<PageRecord | null>(key, () => api.agentRecord(crawlId ?? "", url ?? ""));
  return (
    <div className="flex h-full min-h-0 flex-col">
      <ScreenHeader title="Agent view" subtitle="The page as an AI crawler or a browsing agent receives it" />
      <div className="border-b border-border px-5 py-2.5">
        <UrlTarget url={url} onUrl={focus} />
      </div>
      {!url || !crawlId ? (
        <div className="p-5">
          <Empty>Select a URL in one of the lists, or paste a crawled URL above.</Empty>
        </div>
      ) : (
        <div className="flex min-h-0 flex-1">
          <div className="min-w-0 flex-1 overflow-y-auto p-5">
            <Pending d={rec}>{(r) => (r ? <AgentFacts r={r} /> : <Empty>No record for this URL.</Empty>)}</Pending>
          </div>
          <aside className="flex w-[44%] min-w-[360px] flex-col border-l border-border bg-surface">
            <MarkdownPane crawlId={crawlId} url={url} rec={rec?.state === "ready" ? rec.value : null} />
          </aside>
        </div>
      )}
    </div>
  );
}

function Bar({ label, value, max }: { label: string; value: number | null | undefined; max: number }) {
  const w = value != null && max > 0 ? Math.max(1, Math.round((value / max) * 100)) : 0;
  return (
    <div className="py-1.5">
      <div className="flex justify-between text-sm">
        <span className="text-muted">{label}</span>
        <span className="font-mono text-xs">{value != null ? `≈ ${count(value)}` : "–"}</span>
      </div>
      <div className="mt-1 h-1.5 rounded-full bg-raised">
        <div className="h-full rounded-full bg-accent" style={{ width: `${w}%` }} />
      </div>
    </div>
  );
}

function yes(v: boolean | undefined | null): string {
  return v ? "Yes" : "No";
}

export function AgentFacts({ r }: { r: PageRecord }) {
  const nr = r.non_rendering;
  const t = r.agent?.tokens;
  const probe = r.agent?.markdown_probe;
  const ax = r.agent?.accessibility;
  const signals = r.agent?.usage_signals ?? [];
  const max = Math.max(t?.raw_html ?? 0, t?.raw_text ?? 0, t?.rendered_text ?? 0, t?.markdown ?? 0);
  return (
    <>
      <Heading>Without JavaScript</Heading>
      {nr ? (
        <>
          {!nr.rendered ? (
            <p className="mb-2 text-xs text-muted">
              {nr.note || "This page was not rendered, so only the raw HTML is known."}
            </p>
          ) : null}
          <dl>
            <Stat label="Fields that exist only after JavaScript">
              {(nr.only_after_js ?? []).length > 0 ? (nr.only_after_js ?? []).join(", ") : "None"}
            </Stat>
            <Stat label="Fields JavaScript changes">
              {(nr.changed_by_js ?? []).length > 0 ? (nr.changed_by_js ?? []).join(", ") : "None"}
            </Stat>
            <Stat label="Links found only after JavaScript">{count(nr.links_only_after_js)}</Stat>
            <Stat label="Reached only through links added by JavaScript">{yes(nr.linked_only_after_js)}</Stat>
          </dl>
        </>
      ) : (
        <p className="text-sm text-muted">Not known for this URL.</p>
      )}

      <Heading>Token weight (estimates)</Heading>
      {t ? (
        <>
          <p className="mb-1 text-xs text-muted">
            Estimated with “{t.heuristic}”, not counted by a model's tokenizer; use them to compare, not as exact
            numbers.
          </p>
          <Bar label="Raw HTML" value={t.raw_html} max={max} />
          <Bar label="Visible text of the raw HTML" value={t.raw_text} max={max} />
          <Bar label="Visible text after rendering" value={t.rendered_text} max={max} />
          <Bar label="Markdown of the main content" value={t.markdown} max={max} />
          <dl className="mt-2">
            <Stat label="Tokens before the main content">
              {t.main_start_tokens != null ? `≈ ${count(t.main_start_tokens)}` : "–"}
            </Stat>
            <Stat label="Share of the document before it">
              {t.main_start_ratio != null ? `${Math.round(t.main_start_ratio * 100)}%` : "–"}
            </Stat>
          </dl>
        </>
      ) : (
        <p className="text-sm text-muted">No estimates for this URL.</p>
      )}

      <Heading>Markdown negotiation</Heading>
      {probe ? (
        <dl>
          <Stat label="Serves Markdown for Accept: text/markdown">{yes(probe.negotiates_markdown)}</Stat>
          <Stat label="Answer">
            {[probe.status_code ?? "", probe.content_type ?? ""].filter((x) => x !== "").join(" · ") || "–"}
          </Stat>
          <Stat label="Vary: Accept">{yes(probe.vary_accept)}</Stat>
          {probe.token_header ? <Stat label="Token header">{probe.token_header}</Stat> : null}
          {probe.alternate_url ? (
            <Stat label="Declared Markdown alternate">
              {probe.alternate_url} {probe.alternate_status ? `(${probe.alternate_status})` : ""}
            </Stat>
          ) : null}
          {probe.twin_url ? (
            <Stat label=".md twin">
              {probe.twin_url} {probe.twin_status ? `(${probe.twin_status})` : ""}
            </Stat>
          ) : null}
          {probe.served_from ? <Stat label="Markdown served from">{probe.served_from}</Stat> : null}
          {probe.parity_coverage != null ? (
            <Stat label="Main-content coverage of the served Markdown">{Math.round(probe.parity_coverage * 100)}%</Stat>
          ) : null}
          {(probe.parity_missing_sections ?? []).length > 0 ? (
            <Stat label="Sections missing from it">{(probe.parity_missing_sections ?? []).join(", ")}</Stat>
          ) : null}
          {probe.parity_note || probe.notes ? (
            <p className="mt-2 text-xs text-muted">{[probe.parity_note, probe.notes].filter(Boolean).join(" ")}</p>
          ) : null}
        </dl>
      ) : (
        <p className="text-sm text-muted">The Markdown probe did not run for this URL.</p>
      )}

      <Heading>Usage-preference headers</Heading>
      {signals.length === 0 ? (
        <p className="text-sm text-muted">This response sends no Content-Usage or Content-Signal header.</p>
      ) : (
        <ul className="space-y-2">
          {signals.map((s, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: signals have no id; their order is fixed
            <li key={i} className="text-sm">
              <span className="text-muted">{s.vocabulary}</span>{" "}
              <span data-selectable className="font-mono text-xs">
                {s.raw}
              </span>
              {(s.problems ?? []).length > 0 ? (
                <p className="text-xs text-warn">{(s.problems ?? []).join("; ")}</p>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      <p className="mt-1 text-xs text-muted">
        Usage preferences state what the site owner asks for; they do not by themselves keep any agent from using the
        page.
      </p>

      <Heading>Accessibility checks (rendered page)</Heading>
      {ax ? (
        <>
          <dl>
            <Stat label="Controls without a name">{count(ax.unnamed_controls)}</Stat>
            <Stat label="Form fields without a label">{count(ax.unlabelled_fields)}</Stat>
            <Stat label="Click handlers on non-interactive elements">{count(ax.click_on_non_interactive)}</Stat>
          </dl>
          {(ax.issues ?? []).length > 0 ? (
            <ul className="mt-2 space-y-1">
              {(ax.issues ?? []).map((i, n) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: issues have no id; their order is fixed
                <li key={n} data-selectable className="font-mono text-xs">
                  {i.kind}: {[i.role, i.tag, i.name].filter(Boolean).join(" ")}
                </li>
              ))}
            </ul>
          ) : null}
        </>
      ) : (
        <p className="text-sm text-muted">The page was not rendered, so its accessibility tree was not checked.</p>
      )}

      {(r.fields ?? []).length > 0 ? (
        <>
          <Heading>Where each field comes from</Heading>
          <dl>
            {(r.fields ?? []).map((f) => (
              <Stat key={f.field} label={f.field}>
                {f.provenance.replaceAll("_", " ")}
              </Stat>
            ))}
          </dl>
        </>
      ) : null}
    </>
  );
}

function MarkdownPane({ crawlId, url, rec }: { crawlId: string; url: string; rec: PageRecord | null }) {
  const api = useApi();
  const [offset, setOffset] = useState(0);
  const d = useLoad<SourceView>(`${crawlId}|${url}|md|${offset}`, () =>
    api.source(crawlId, url, Representation.RepMarkdown, offset),
  );
  const m = rec?.markdown;
  return (
    <>
      <div className="border-b border-border px-5 py-3">
        <h3 className="font-heading text-sm font-semibold">Markdown of the main content</h3>
        {m ? (
          <p className={cx("mt-0.5 text-xs", m.low_confidence ? "text-warn" : "text-muted")}>
            {m.low_confidence ? "Low confidence · " : ""}
            {m.method} ({m.version}){m.words ? ` · ${count(m.words)} words` : ""}
            {(m.warnings ?? []).length > 0 ? ` · ${(m.warnings ?? []).join("; ")}` : ""}
          </p>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <Pending d={d}>
          {(s) =>
            s.unavailable ? (
              <p className="text-sm text-muted">{s.unavailable}</p>
            ) : (
              <>
                <Code className="rounded-md border border-border bg-bg p-3">{s.content}</Code>
                {s.truncated || s.offset > 0 ? (
                  <div className="mt-3 flex gap-2">
                    <Button className="h-7 px-3 text-xs" disabled={s.offset === 0} onClick={() => setOffset(0)}>
                      Start
                    </Button>
                    <Button
                      className="h-7 px-3 text-xs"
                      disabled={!s.truncated}
                      onClick={() => setOffset(s.next_offset)}
                    >
                      Next part
                    </Button>
                  </div>
                ) : null}
              </>
            )
          }
        </Pending>
      </div>
    </>
  );
}
