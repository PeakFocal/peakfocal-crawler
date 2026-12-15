// SPDX-License-Identifier: Apache-2.0
// The URL inspector. Everything it shows comes from the crawl file and is
// rendered as text: crawled HTML appears in the Source tab as escaped
// text inside <pre>, never as markup.

import { Bot, CircleX, Columns2, Copy, Info, TriangleAlert } from "lucide-react";
import { Tabs } from "radix-ui";
import { type ReactNode, useEffect, useState } from "react";
import type { Api } from "../api/api";
import { type Link, LinkDirection, type PageDetails, Representation, type SourceView, type Window } from "../api/types";
import { type Loadable, Pending, useLoad } from "../components/load";
import { Button, Code, cx } from "../components/ui";
import { count, indexability, kb, statusTone } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";

const LINKS_PAGE = 100;

const reps = {
  raw: Representation.RepRaw,
  rendered: Representation.RepRendered,
  markdown: Representation.RepMarkdown,
} as const;

export function Inspector() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const url = useGrid((s) => s.selected?.url ?? null);
  // The analysis pass changes findings and inlinks: reload on state changes.
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const [tab, setTab] = useState("details");
  const open = useGrid((s) => s.open);
  const key = crawlId && url ? `${crawlId}|${url}|${crawlState}` : null;
  const details = useLoad<PageDetails>(key, () => api.details(crawlId ?? "", url ?? ""));

  if (!url || !crawlId) {
    return <div className="p-6 text-sm text-muted">Select a row to inspect its URL.</div>;
  }
  const v = details?.state === "ready" ? details.value.values : null;
  return (
    <div className="flex h-full min-h-0 flex-col bg-surface">
      <div className="px-5 pt-4">
        <h2 className="text-xs font-semibold text-muted">Selected URL</h2>
        <div className="mt-1 flex items-start gap-2">
          <p data-selectable className="min-w-0 flex-1 font-mono text-sm break-all">
            {url}
          </p>
          <button
            type="button"
            className="rounded p-1 text-muted hover:bg-raised hover:text-text"
            aria-label="Copy URL"
            onClick={() => void api.copyText(url)}
          >
            <Copy className="size-4" aria-hidden />
          </button>
        </div>
        <div className="mt-2 flex gap-2">
          <Button className="h-7 px-2.5 text-xs" onClick={() => open("compare")}>
            <Columns2 className="size-3.5" aria-hidden /> Raw vs rendered
          </Button>
          <Button className="h-7 px-2.5 text-xs" onClick={() => open("agent_view")}>
            <Bot className="size-3.5" aria-hidden /> Agent view
          </Button>
        </div>
      </div>
      <Tabs.Root value={tab} onValueChange={setTab} className="flex min-h-0 flex-1 flex-col">
        <Tabs.List className="mt-3 flex gap-1 border-b border-border px-3" aria-label="Inspector">
          {[
            ["details", "Details"],
            ["inlinks", `Inlinks${v?.inlinks ? ` ${count(Number(v.inlinks))}` : ""}`],
            ["outlinks", `Outlinks${v?.outlinks ? ` ${count(Number(v.outlinks))}` : ""}`],
            ["headers", "Headers"],
            ["source", "Source"],
          ].map(([id, label]) => (
            <Tabs.Trigger
              key={id}
              value={id ?? ""}
              className="-mb-px border-b-2 border-transparent px-2.5 py-2 text-sm text-muted hover:text-text data-[state=active]:border-accent data-[state=active]:text-text"
            >
              {label}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
          <Tabs.Content value="details">
            <DetailsTab d={details} />
          </Tabs.Content>
          <Tabs.Content value="inlinks">
            <LinksTab api={api} crawlId={crawlId} url={url} dir="in" version={crawlState} />
          </Tabs.Content>
          <Tabs.Content value="outlinks">
            <LinksTab api={api} crawlId={crawlId} url={url} dir="out" version={crawlState} />
          </Tabs.Content>
          <Tabs.Content value="headers">
            <HeadersTab d={details} />
          </Tabs.Content>
          <Tabs.Content value="source">
            <SourceTab api={api} crawlId={crawlId} url={url} />
          </Tabs.Content>
        </div>
      </Tabs.Root>
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[130px_minmax(0,1fr)] gap-3 border-b border-raised py-2 text-sm">
      <dt className="text-muted">{label}</dt>
      <dd data-selectable className="min-w-0 break-words">
        {children}
      </dd>
    </div>
  );
}

const toneText = { ok: "text-ok", info: "text-info", error: "text-error", muted: "text-muted" } as const;

export function DetailsTab({ d }: { d: Loadable<PageDetails> | null }) {
  return (
    <Pending d={d}>
      {(p) => {
        const v = p.values ?? {};
        const status = v.status_code ? Number(v.status_code) : null;
        const words = v.rendered_word_count
          ? `${count(Number(v.rendered_word_count))} rendered · ${count(Number(v.word_count ?? 0))} in raw HTML`
          : v.word_count
            ? count(Number(v.word_count))
            : "–";
        const canonical =
          v.canonical && v.canonical === p.url ? "Self-referencing" : (v.canonical ?? v.canonical_header ?? "None");
        // A redirect is a row of its own; the page it leads to is another row,
        // so its facts are shown here, and the page's own fields stay empty.
        const redirected = Number(v.redirect_count ?? 0) > 0 && !!v.final_url;
        const targetStatus = v.redirect_target_status ? Number(v.redirect_target_status) : null;
        return (
          <>
            <dl>
              <Row label="Status">
                <span className={toneText[statusTone(status)]}>
                  {v.status_code ?? v.error ?? v.skip_reason ?? v.state ?? "–"}
                </span>
              </Row>
              {redirected ? (
                <Row label="Redirects to">
                  <span className="font-mono text-xs">{v.final_url}</span>
                  <div className="mt-1 text-xs">
                    {targetStatus === null ? (
                      <span className="text-muted">Target not fetched in this crawl</span>
                    ) : (
                      <>
                        <span className={toneText[statusTone(targetStatus)]}>{targetStatus}</span>
                        {v.redirect_target_title ? (
                          <span className="text-muted"> · {v.redirect_target_title}</span>
                        ) : null}
                      </>
                    )}
                  </div>
                </Row>
              ) : null}
              <Row label="Indexability">{indexability(v.indexability_reason, v.indexable)}</Row>
              <Row label="Canonical">
                <span className="font-mono text-xs">{canonical}</span>
              </Row>
              <Row label="Title">
                {v.title ??
                  (redirected ? <span className="text-muted">–</span> : <span className="text-error">Missing</span>)}
              </Row>
              <Row label="Meta description">
                {v.description_length ? `${v.description_length} characters` : <span className="text-muted">None</span>}
              </Row>
              <Row label="H1">{v.h1 ?? v.rendered_h1 ?? <span className="text-muted">None</span>}</Row>
              <Row label="Word count">{words}</Row>
              <Row label="Crawl depth">{v.depth ?? "–"}</Row>
              <Row label="Response">
                {[
                  v.response_ms ? `${v.response_ms} ms` : null,
                  v.content_length ? `${kb(Number(v.content_length))} KB` : null,
                  v.content_type,
                ]
                  .filter(Boolean)
                  .join(" · ") || "–"}
              </Row>
              <Row label="Rendered">
                {v.render_state === "rendered" ? "Yes" : v.render_state === "failed" ? "Failed" : "No"}
              </Row>
              {p.redirects && p.redirects.length > 0 ? (
                <Row label="Redirects">
                  <ol className="font-mono text-xs">
                    {p.redirects.map((r) => (
                      <li key={`${r.from}>${r.to}`}>
                        {r.status} → {r.to}
                      </li>
                    ))}
                  </ol>
                </Row>
              ) : null}
            </dl>
            <h3 className="mt-6 mb-2 text-xs font-semibold text-muted">Issues on this URL</h3>
            {p.findings && p.findings.length > 0 ? (
              <ul className="space-y-2 text-sm">
                {p.findings.map((f) => {
                  const Icon = f.severity === "error" ? CircleX : f.severity === "warning" ? TriangleAlert : Info;
                  const tone =
                    f.severity === "error" ? "text-error" : f.severity === "warning" ? "text-warn" : "text-info";
                  return (
                    <li key={f.finding_id} className="flex items-start gap-2">
                      <Icon className={cx("mt-0.5 size-4 shrink-0", tone)} aria-hidden />
                      <span>
                        {f.title || f.rule_id} <span className="font-mono text-xs text-muted">{f.rule_id}</span>
                      </span>
                    </li>
                  );
                })}
                {p.findings_more ? <li className="text-xs text-muted">More findings name this URL.</li> : null}
              </ul>
            ) : (
              <p className="text-sm text-muted">No findings name this URL.</p>
            )}
            {p.provenance && p.provenance.length > 0 ? (
              <>
                <h3 className="mt-6 mb-2 text-xs font-semibold text-muted">Raw and rendered</h3>
                <dl>
                  {p.provenance.map((f) => (
                    <Row key={f.field} label={f.field}>
                      <span className="text-xs text-muted">{f.provenance.replaceAll("_", " ")}</span>
                    </Row>
                  ))}
                </dl>
              </>
            ) : null}
          </>
        );
      }}
    </Pending>
  );
}

function HeadersTab({ d }: { d: Loadable<PageDetails> | null }) {
  return (
    <Pending d={d}>
      {(p) => {
        const v = p.values ?? {};
        return (
          <>
            <dl>
              <Row label="Status">{v.status_code ?? "–"}</Row>
              <Row label="Content-Type">{v.content_type ?? "–"}</Row>
              <Row label="Body size">{v.content_length ? `${count(Number(v.content_length))} bytes` : "–"}</Row>
              <Row label="X-Robots-Tag">{v.x_robots_tag ?? "–"}</Row>
              <Row label="Link canonical">{v.canonical_header ?? "–"}</Row>
              <Row label="Final URL">
                <span className="font-mono text-xs">{v.final_url ?? "–"}</span>
              </Row>
              <Row label="Fetched">{v.fetched_at ?? "–"}</Row>
            </dl>
            <p className="mt-4 text-xs text-muted">
              The crawl file keeps the response fields the checks use, not every header line.
            </p>
          </>
        );
      }}
    </Pending>
  );
}

function LinksTab({
  api,
  crawlId,
  url,
  dir,
  version,
}: {
  api: Api;
  crawlId: string;
  url: string;
  dir: "in" | "out";
  version: string;
}) {
  const [offset, setOffset] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new URL starts at the first page
  useEffect(() => setOffset(0), [url]);
  const d = useLoad<Window<Link>>(`${crawlId}|${url}|${dir}|${offset}|${version}`, () =>
    api.links(crawlId, url, dir === "in" ? LinkDirection.LinksIn : LinkDirection.LinksOut, offset, LINKS_PAGE),
  );
  return (
    <Pending d={d}>
      {(w) => (
        <>
          <p className="mb-2 text-xs text-muted">
            {w.total >= 0 ? `${count(w.total)} links` : ""} {w.offset > 0 ? `· from ${count(w.offset + 1)}` : ""}
          </p>
          <ul className="space-y-1.5">
            {(w.items ?? []).map((l, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: links have no id; the window's position is the identity
              <li key={`${w.offset + i}`} className="border-b border-raised pb-1.5 text-xs">
                <p data-selectable className="font-mono break-all">
                  {dir === "in" ? l.source_url : l.target_url}
                </p>
                <p className="text-muted">
                  {[l.anchor ? `“${l.anchor}”` : "no anchor text", l.position, l.nofollow ? "nofollow" : null, l.source]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              </li>
            ))}
          </ul>
          <div className="mt-3 flex gap-2">
            <Button
              className="h-7 px-3 text-xs"
              disabled={w.offset === 0}
              onClick={() => setOffset(Math.max(0, w.offset - LINKS_PAGE))}
            >
              Previous
            </Button>
            <Button
              className="h-7 px-3 text-xs"
              disabled={!w.has_more}
              onClick={() => setOffset(w.offset + LINKS_PAGE)}
            >
              Next
            </Button>
          </div>
        </>
      )}
    </Pending>
  );
}

export function SourceTab({ api, crawlId, url }: { api: Api; crawlId: string; url: string }) {
  const [rep, setRep] = useState<"raw" | "rendered" | "markdown">("raw");
  const [offset, setOffset] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new URL or document starts at the beginning
  useEffect(() => setOffset(0), [url, rep]);
  const d = useLoad<SourceView>(`${crawlId}|${url}|${rep}|${offset}`, () =>
    api.source(crawlId, url, reps[rep], offset),
  );
  return (
    <>
      <div className="mb-3 flex gap-2" role="toolbar" aria-label="Document">
        {(
          [
            ["raw", "Raw HTML"],
            ["rendered", "Rendered DOM"],
            ["markdown", "Markdown"],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            aria-pressed={rep === id}
            className={cx(
              "h-7 rounded-full border px-3 text-xs",
              rep === id ? "border-accent bg-accent-soft text-accent" : "border-border hover:bg-raised",
            )}
            onClick={() => setRep(id)}
          >
            {label}
          </button>
        ))}
      </div>
      <Pending d={d}>
        {(s) =>
          s.unavailable ? (
            <p className="text-sm text-muted">{s.unavailable}</p>
          ) : (
            <>
              <Code className="rounded-md border border-border bg-bg p-3">{s.content}</Code>
              {s.truncated || s.offset > 0 ? (
                <div className="mt-3 flex items-center gap-2 text-xs text-muted">
                  <span>
                    Bytes {count(s.offset)} to {count(s.offset + new TextEncoder().encode(s.content).length)} of{" "}
                    {count(s.total_bytes)}
                  </span>
                  <Button className="h-7 px-3 text-xs" disabled={s.offset === 0} onClick={() => setOffset(0)}>
                    Start
                  </Button>
                  <Button className="h-7 px-3 text-xs" disabled={!s.truncated} onClick={() => setOffset(s.next_offset)}>
                    Next part
                  </Button>
                </div>
              ) : null}
            </>
          )
        }
      </Pending>
    </>
  );
}
