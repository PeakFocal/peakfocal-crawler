// SPDX-License-Identifier: Apache-2.0
// The site-level AI access audit: what each crawled origin's robots.txt
// says to each AI user agent in the shipped list, grouped by purpose,
// with blocks that may be unintended; the usage-preference signals; the
// llms.txt check; and a draft llms.txt to save. robots.txt and the
// signals state the site owner's preferences: nothing here claims they
// guarantee inclusion, exclusion, training use or citation.

import { FileDown, Sparkles, TriangleAlert } from "lucide-react";
import { useState } from "react";
import type { AIAccessReport, AIAgentAccess, LLMsTxtDraft, OriginAccess } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, Code, cx, TextInput } from "../components/ui";
import { count } from "../lib/format";
import { errorText } from "../store/app";
import { useApi, useApp } from "../store/context";
import { Empty, Heading, ScreenHeader } from "./common";

const purposes: [string, string][] = [
  ["training", "Model training"],
  ["ai_search", "AI search indexing"],
  ["user_triggered", "User-triggered fetching"],
  ["search", "Search engine crawling"],
  ["other", "Other"],
];

/** What robots.txt can and cannot do, shown with the matrix. */
export const robotsNote =
  "robots.txt states which crawlers a site asks to stay out of which paths. Well-behaved crawlers follow it, but it does not guarantee that a crawler stays out, that content is or is not used for training, or that a page is cited by an AI system.";

export function AIAccessScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const d = useLoad<AIAccessReport>(crawlId ? `${crawlId}|${crawlState}` : null, () => api.aiAccess(crawlId ?? ""));
  return (
    <div className="flex h-full min-h-0 flex-col">
      <ScreenHeader
        title="AI access audit"
        subtitle={
          d?.state === "ready"
            ? `${count(d.value.agent_list.agents)} AI user agents from ${d.value.agent_list.source}, checked ${d.value.agent_list.checked}`
            : undefined
        }
      />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <p className="mb-4 max-w-4xl text-xs text-muted">{robotsNote}</p>
        <Pending d={d}>
          {(r) => (
            <>
              {(r.origins ?? []).length === 0 ? <Empty>No robots.txt was fetched in this crawl.</Empty> : null}
              {(r.origins ?? []).map((o) => (
                <OriginMatrix key={o.origin} o={o} />
              ))}
              <Heading>Pages that send usage-preference headers</Heading>
              {(r.headers ?? []).length === 0 ? (
                <p className="text-sm text-muted">No crawled page sends a Content-Usage or Content-Signal header.</p>
              ) : (
                <ul className="space-y-1">
                  {(r.headers ?? []).map((h) => (
                    <li key={h.url} className="text-xs">
                      <span data-selectable className="font-mono">
                        {h.url}
                      </span>{" "}
                      <span className="text-muted">{(h.signals ?? []).map((s) => s.raw).join(" · ")}</span>
                    </li>
                  ))}
                </ul>
              )}
              <LLMsTxtCheck r={r} />
              {crawlId ? <Draft crawlId={crawlId} /> : null}
              {(r.notes ?? []).length > 0 ? (
                <>
                  <Heading>Notes</Heading>
                  <ul className="list-disc space-y-1 pl-5 text-xs text-muted">
                    {(r.notes ?? []).map((n) => (
                      <li key={n}>{n}</li>
                    ))}
                  </ul>
                </>
              ) : null}
            </>
          )}
        </Pending>
      </div>
    </div>
  );
}

function OriginMatrix({ o }: { o: OriginAccess }) {
  const agents = o.agents ?? [];
  return (
    <section className="mb-8">
      <h3 className="font-heading text-base font-semibold">
        <span data-selectable className="font-mono">
          {o.origin}
        </span>
      </h3>
      <p className="mt-0.5 text-xs text-muted">
        <span data-selectable className="font-mono">
          {o.robots_url}
        </span>{" "}
        · {o.availability}
        {o.status_code ? ` (${o.status_code})` : ""}
      </p>
      {(o.flags ?? []).map((f) => (
        <div
          key={`${f.kind}|${(f.tokens ?? []).join(",")}`}
          role="note"
          className="mt-3 flex gap-2 rounded-md border border-warn/40 bg-warn/10 px-3 py-2 text-sm"
        >
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden />
          <div>
            <p>{f.message}</p>
            {(f.lines ?? []).length > 0 ? (
              <p data-selectable className="mt-1 font-mono text-xs text-muted">
                {(f.lines ?? []).join(" · ")}
              </p>
            ) : null}
          </div>
        </div>
      ))}
      {purposes.map(([p, label]) => {
        const group = agents.filter((a) => a.purpose === p);
        if (group.length === 0) return null;
        return (
          <div key={p} className="mt-4">
            <h4 className="mb-1.5 text-xs font-semibold tracking-wider text-muted uppercase">{label}</h4>
            <table className="w-full text-sm">
              <thead className="text-left text-xs text-muted">
                <tr className="border-b border-border">
                  <th className="py-1.5 pr-3 font-medium">User agent</th>
                  <th className="py-1.5 pr-3 font-medium">Vendor</th>
                  <th className="py-1.5 pr-3 font-medium">Site root</th>
                  <th className="py-1.5 pr-3 font-medium">Rule that decided</th>
                  <th className="py-1.5 text-right font-medium">Crawled paths disallowed</th>
                </tr>
              </thead>
              <tbody>
                {group.map((a) => (
                  <AgentRow key={a.token} a={a} />
                ))}
              </tbody>
            </table>
          </div>
        );
      })}
      {(o.signals ?? []).length > 0 ? (
        <>
          <Heading>Usage-preference lines in robots.txt</Heading>
          <ul className="space-y-1.5">
            {(o.signals ?? []).map((s, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: lines have no id; their order is fixed
              <li key={i} className="text-sm">
                <span className="text-muted">
                  {s.vocabulary}
                  {s.line ? ` · line ${s.line}` : ""}
                  {(s.agents ?? []).length > 0 ? ` · ${(s.agents ?? []).join(", ")}` : ""}
                </span>{" "}
                <span data-selectable className="font-mono text-xs">
                  {s.raw}
                </span>
                {(s.problems ?? []).length > 0 ? (
                  <p className="text-xs text-warn">{(s.problems ?? []).join("; ")}</p>
                ) : null}
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {(o.conflicts ?? []).length > 0 ? (
        <ul className="mt-2 space-y-1">
          {(o.conflicts ?? []).map((c) => (
            <li key={c.message} className="text-xs text-warn">
              {c.message} {(c.lines ?? []).length > 0 ? `(lines ${(c.lines ?? []).join(", ")})` : ""}
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}

function AgentRow({ a }: { a: AIAgentAccess }) {
  return (
    <tr className="border-b border-raised" title={a.description}>
      <td className="py-1.5 pr-3 font-mono text-xs">{a.token}</td>
      <td className="py-1.5 pr-3 text-xs text-muted">{a.vendor}</td>
      <td className={cx("py-1.5 pr-3 text-xs", a.root_allowed ? "text-ok" : "text-error")}>
        {a.root_allowed ? "Allowed" : "Disallowed"}
      </td>
      <td data-selectable className="py-1.5 pr-3 font-mono text-xs text-muted">
        {a.root_rule || "no rule"}
        {a.group ? ` (group ${a.own_group ? "of its own" : `“${a.group}”`})` : " (no group applies)"}
      </td>
      <td className="py-1.5 text-right font-mono text-xs">
        {count(a.paths_blocked)} of {count(a.paths_checked)}
      </td>
    </tr>
  );
}

function LLMsTxtCheck({ r }: { r: AIAccessReport }) {
  const list = r.llms_txt ?? [];
  return (
    <>
      <Heading>llms.txt</Heading>
      {list.length === 0 ? (
        <p className="text-sm text-muted">No llms.txt was checked (the check is off for this crawl).</p>
      ) : null}
      {list.map((l) => (
        <div key={l.url} className="mb-4">
          <p className="text-sm">
            <span data-selectable className="font-mono text-xs">
              {l.url}
            </span>{" "}
            ·{" "}
            {l.exists ? (
              <span className={l.well_formed ? "text-ok" : "text-warn"}>
                {l.well_formed ? "present and follows the format" : "present, departs from the format"}
              </span>
            ) : (
              <span className="text-muted">not found{l.status_code ? ` (${l.status_code})` : ""}</span>
            )}
          </p>
          {(l.problems ?? []).length > 0 ? (
            <ul className="mt-1 space-y-0.5">
              {(l.problems ?? []).map((p, i) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: problems have no id; their order is fixed
                <li key={i} className="text-xs text-warn">
                  {p.line ? `Line ${p.line}: ` : ""}
                  {p.message}
                </li>
              ))}
            </ul>
          ) : null}
          {(l.links ?? []).length > 0 ? (
            <table className="mt-2 w-full text-xs">
              <thead className="text-left text-muted">
                <tr className="border-b border-border">
                  <th className="py-1 pr-3 font-medium">Section</th>
                  <th className="py-1 pr-3 font-medium">Link</th>
                  <th className="py-1 pr-3 font-medium">Crawled</th>
                  <th className="py-1 font-medium">Note</th>
                </tr>
              </thead>
              <tbody>
                {(l.links ?? []).map((k, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: one URL can be listed twice
                  <tr key={i} className="border-b border-raised">
                    <td className="py-1 pr-3 text-muted">{k.section || "–"}</td>
                    <td data-selectable className="py-1 pr-3 font-mono break-all">
                      {k.url}
                    </td>
                    <td className="py-1 pr-3">
                      {k.crawled ? `${k.status_code ?? ""}${k.indexable === false ? " · not indexable" : ""}` : "no"}
                    </td>
                    <td className="py-1 text-muted">{k.note ?? ""}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : null}
          {l.note ? <p className="mt-1 text-xs text-muted">{l.note}</p> : null}
        </div>
      ))}
    </>
  );
}

function Draft({ crawlId }: { crawlId: string }) {
  const api = useApi();
  const setNotice = useApp((s) => s.setNotice);
  const [max, setMax] = useState("100");
  const [draft, setDraft] = useState<LLMsTxtDraft | null>(null);
  const [error, setError] = useState<string | null>(null);
  const links = () => Math.max(1, Math.min(1000, Number.parseInt(max, 10) || 100));
  const generate = async () => {
    setError(null);
    try {
      setDraft(await api.draftLLMsTxt(crawlId, links()));
    } catch (e) {
      setError(errorText(e));
    }
  };
  const save = async () => {
    try {
      const path = await api.pickSavePath("Save the draft llms.txt", "llms.txt");
      if (!path) return;
      const written = await api.saveLLMsTxt(crawlId, links(), path);
      setNotice({ tone: "info", text: `Saved ${written}. Review it before publishing it on the site.` });
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <>
      <Heading>Draft llms.txt</Heading>
      <p className="mb-2 max-w-3xl text-xs text-muted">
        A starting point built from the crawl's indexable pages, grouped by section. It is a draft to edit: llms.txt is
        a proposal that some tools read, and publishing one does not make any AI system use or cite the site.
      </p>
      <div className="flex items-center gap-2">
        <label htmlFor="llms-max" className="text-sm text-muted">
          Pages at most
        </label>
        <TextInput
          id="llms-max"
          className="w-24"
          inputMode="numeric"
          value={max}
          onChange={(e) => setMax(e.target.value)}
        />
        <Button onClick={() => void generate()}>
          <Sparkles className="size-4" aria-hidden /> Generate draft
        </Button>
        <Button onClick={() => void save()} disabled={!draft}>
          <FileDown className="size-4" aria-hidden /> Save as…
        </Button>
      </div>
      {error ? (
        <p role="alert" className="mt-2 text-sm text-error">
          {error}
        </p>
      ) : null}
      {draft ? (
        <>
          <p className="mt-2 text-xs text-muted">
            {count(draft.links)} pages listed
            {draft.omitted > 0 ? `, ${count(draft.omitted)} left out by the limit` : ""}.
          </p>
          <Code className="mt-2 max-h-[480px] overflow-auto rounded-md border border-border bg-bg p-3">
            {draft.text}
          </Code>
        </>
      ) : null}
    </>
  );
}
