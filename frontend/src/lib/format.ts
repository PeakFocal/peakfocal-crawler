// SPDX-License-Identifier: Apache-2.0
// Display formatting. Pure functions, no locale surprises: numbers use
// en-GB grouping, dates the user's time zone.

const grouping = new Intl.NumberFormat("en-GB");

export function count(n: number | null | undefined): string {
  if (n === null || n === undefined || n < 0) return "–";
  return grouping.format(n);
}

/** Kilobytes with one decimal, as in the grid's size column. */
export function kb(bytes: number): string {
  return (bytes / 1024).toFixed(1);
}

export function megabytes(bytes: number): string {
  return `${Math.round(bytes / (1024 * 1024))} MB`;
}

/** Elapsed time as m:ss or h:mm:ss. */
export function elapsed(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (v: number) => String(v).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

const dayFormat = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" });
const timeFormat = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit" });

/** "Today, 21:40" for today, else "17 Nov 2026". */
export function when(iso: string, now: Date = new Date()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  if (d.toDateString() === now.toDateString()) return `Today, ${timeFormat.format(d)}`;
  return dayFormat.format(d);
}

/**
 * The URL as the grid shows it: the path and query when it is on the
 * crawl's start origin, else the whole URL.
 */
export function displayUrl(url: string, origin: string | undefined): string {
  if (!origin) return url;
  try {
    const u = new URL(url);
    if (u.origin === origin) return u.pathname + u.search;
  } catch {
    return url;
  }
  return url;
}

export function originOf(url: string | undefined): string | undefined {
  if (!url) return undefined;
  try {
    return new URL(url).origin;
  } catch {
    return undefined;
  }
}

/** Status-code class for colouring: ok, info (3xx), error, or muted. */
export function statusTone(code: number | null | undefined): "ok" | "info" | "error" | "muted" {
  if (code === null || code === undefined || Number.isNaN(code)) return "muted";
  if (code >= 200 && code < 300) return "ok";
  if (code >= 300 && code < 400) return "info";
  if (code >= 400) return "error";
  return "muted";
}

const reasonLabels: Record<string, string> = {
  blocked_by_robots: "Blocked by robots.txt",
  fetch_error: "Fetch error",
  redirected: "Redirected",
  client_error: "Client error",
  server_error: "Server error",
  non_200_status: "Not 200",
  noindex: "Noindex",
  canonicalised: "Canonicalised",
};

/** Indexability label of a URL row from its reason (empty: indexable). */
export function indexability(reason: string | null | undefined, indexable: string | null | undefined): string {
  if (reason) return reasonLabels[reason] ?? reason;
  if (indexable === "true") return "Indexable";
  if (indexable === "false") return "Not indexable";
  return "–";
}

/** Human label of a field name: "status_code" becomes "Status code". */
export function fieldLabel(name: string): string {
  const special: Record<string, string> = {
    url: "URL",
    status_code: "Status",
    title_length: "Len",
    description_length: "Len",
    indexability_reason: "Indexability",
    response_ms: "ms",
    content_length: "KB",
    h1: "H1",
    h1_count: "H1s",
    rendered_h1: "Rendered H1",
    load_ms: "Load ms",
    total_ms: "Total ms",
    loc: "URL",
    lastmod: "Last modified",
    md_status_code: "Markdown status",
    redirect_target_status: "Target status",
    redirect_target_title: "Target title",
    redirect_target_indexable: "Target indexable",
  };
  const s = special[name];
  if (s) return s;
  const words = name.split("_").join(" ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}
