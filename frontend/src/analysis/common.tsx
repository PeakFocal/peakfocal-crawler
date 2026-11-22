// SPDX-License-Identifier: Apache-2.0
// Pieces the analysis screens share. Everything shown is text: values
// from the crawl file are never rendered as markup.

import { ArrowLeft, ChevronLeft, ChevronRight, CircleX, Info, TriangleAlert } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";
import { Button, cx, TextInput } from "../components/ui";
import { count } from "../lib/format";
import { useGrid } from "../store/context";

export type Severity = "error" | "warning" | "notice";

const severityTone: Record<Severity, string> = { error: "text-error", warning: "text-warn", notice: "text-info" };
const severityLabel: Record<Severity, string> = { error: "Error", warning: "Warning", notice: "Notice" };

export function asSeverity(s: string): Severity {
  return s === "error" || s === "warning" ? s : "notice";
}

export function SeverityLabel({ severity, className }: { severity: string; className?: string }) {
  const s = asSeverity(severity);
  const Icon = s === "error" ? CircleX : s === "warning" ? TriangleAlert : Info;
  return (
    <span className={cx("inline-flex items-center gap-1.5", severityTone[s], className)}>
      <Icon className="size-4 shrink-0" aria-hidden /> {severityLabel[s]}
    </span>
  );
}

/**
 * The one way back. Shown at the start of a screen header, and only when the
 * screen was reached by a drill-in (a button or link inside another view);
 * it names the view it returns to. Alt+Left does the same (see Workspace).
 */
export function BackButton() {
  const trail = useGrid((s) => s.trail);
  const sections = useGrid((s) => s.sections);
  const back = useGrid((s) => s.back);
  const last = trail[trail.length - 1];
  if (!last) return null;
  const label = sections.find((s) => s.id === last.sectionId)?.label ?? "previous view";
  return (
    <Button
      variant="ghost"
      className="-ml-2 h-8 px-2.5"
      aria-label={`Back to ${label}`}
      title="Back (Alt+Left)"
      onClick={back}
    >
      <ArrowLeft className="size-4" aria-hidden /> Back to {label}
    </Button>
  );
}

export function ScreenHeader({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center gap-3 border-b border-border px-5 py-3.5">
      <BackButton />
      <div className="min-w-0">
        <h2 className="font-heading text-lg font-semibold">{title}</h2>
        {subtitle ? <div className="mt-0.5 text-sm text-muted">{subtitle}</div> : null}
      </div>
      <div className="ml-auto flex flex-wrap items-center gap-2">{children}</div>
    </div>
  );
}

export function Heading({ children }: { children: ReactNode }) {
  return <h3 className="mt-6 mb-2 text-xs font-semibold tracking-wider text-muted uppercase first:mt-0">{children}</h3>;
}

export function Chip({ pressed, onClick, children }: { pressed: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      className={cx(
        "h-8 rounded-full border px-3.5 text-sm whitespace-nowrap",
        pressed ? "border-accent bg-accent-soft text-accent" : "border-border text-text hover:bg-raised",
      )}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

/** A label and a value in a two-column list. */
export function Stat({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-raised py-1.5 text-sm">
      <dt className="text-muted">{label}</dt>
      <dd data-selectable className="min-w-0 text-right font-mono text-xs break-all">
        {children}
      </dd>
    </div>
  );
}

/** Previous and next buttons for a window of a list. */
export function Pager({
  offset,
  limit,
  total,
  hasMore,
  onOffset,
}: {
  offset: number;
  limit: number;
  total: number;
  hasMore: boolean;
  onOffset: (o: number) => void;
}) {
  if (offset === 0 && !hasMore) return null;
  const last = offset + limit;
  return (
    <div className="flex items-center gap-2 text-xs text-muted">
      <span>
        {count(offset + 1)}–{count(total >= 0 ? Math.min(last, total) : last)}
        {total >= 0 ? ` of ${count(total)}` : ""}
      </span>
      <Button
        className="h-7 px-2"
        aria-label="Previous"
        disabled={offset === 0}
        onClick={() => onOffset(Math.max(0, offset - limit))}
      >
        <ChevronLeft className="size-4" aria-hidden />
      </Button>
      <Button className="h-7 px-2" aria-label="Next" disabled={!hasMore} onClick={() => onOffset(offset + limit)}>
        <ChevronRight className="size-4" aria-hidden />
      </Button>
    </div>
  );
}

/** The URL a page screen shows, with a field to look at another one. */
export function UrlTarget({ url, onUrl }: { url: string | null; onUrl: (u: string) => void }) {
  const [text, setText] = useState(url ?? "");
  useEffect(() => setText(url ?? ""), [url]);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const t = text.trim();
    if (t) onUrl(t);
  };
  return (
    <form onSubmit={submit} className="flex min-w-0 flex-1 gap-2">
      <TextInput
        mono
        aria-label="Page URL"
        className="min-w-0 flex-1"
        placeholder="Select a row in a list, or paste a crawled URL"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <Button type="submit">Show</Button>
    </form>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="rounded-lg border border-border bg-surface px-5 py-6 text-sm text-muted">{children}</p>;
}

export function percent(share: number): string {
  if (share <= 0) return "0%";
  if (share < 0.001) return "<0.1%";
  return `${(share * 100).toFixed(1)}%`;
}

/** Whether a header name looks like it carries a secret (the Go side drops such headers from stored settings). */
export function isSensitiveHeader(name: string): boolean {
  const n = name.toLowerCase();
  return ["auth", "token", "key", "secret", "passw", "session", "cookie", "credential", "signature"].some((s) =>
    n.includes(s),
  );
}
