// SPDX-License-Identifier: Apache-2.0
// How one grid cell shows its value. Every value is text from the crawl:
// it is rendered as a React text node, which escapes it.

import type { ReactNode } from "react";
import { cx } from "../components/ui";
import { count, displayUrl, indexability, kb, statusTone } from "../lib/format";

const toneClass = { ok: "text-ok", info: "text-info", error: "text-error", muted: "text-muted" } as const;

const numericTypes = new Set(["int", "float"]);

export function isNumeric(type: string): boolean {
  return numericTypes.has(type);
}

/** Default column width in pixels for a field. */
export function columnWidth(name: string, type: string): number {
  if (name === "url" || name.endsWith("_url") || name === "src" || name === "loc" || name === "href") return 340;
  if (name === "title" || name.includes("title") || name === "anchor" || name === "text" || name === "value")
    return 240;
  if (name === "meta_description" || name === "error" || name === "detail") return 280;
  if (name === "indexability_reason") return 150;
  if (name.startsWith("redirect_target_")) return 140;
  if (type === "bool") return 90;
  if (isNumeric(type)) return 96;
  return 170;
}

export function Cell({
  name,
  type,
  value,
  origin,
  row,
  columns,
}: {
  name: string;
  type: string;
  value: string | null;
  origin: string | undefined;
  row: (string | null)[];
  columns: string[];
}): ReactNode {
  if (value === null) {
    if (name === "title" || name === "meta_description" || name === "h1") {
      return <span className="text-error">Missing</span>;
    }
    return <span className="text-muted">–</span>;
  }
  if (name === "status_code" || name === "target_status" || name === "final_status") {
    return <span className={cx("font-mono", toneClass[statusTone(Number(value))])}>{value}</span>;
  }
  if (name === "indexability_reason") {
    const indexable = row[columns.indexOf("indexable")] ?? null;
    return <span className={value ? "text-warn" : undefined}>{indexability(value, indexable)}</span>;
  }
  if (name === "content_length" || name === "file_size") {
    return <span className="font-mono">{kb(Number(value))}</span>;
  }
  if (type === "bool") {
    return <span className={value === "true" ? undefined : "text-muted"}>{value === "true" ? "Yes" : "No"}</span>;
  }
  if (isNumeric(type)) {
    const n = Number(value);
    return <span className="font-mono">{Number.isInteger(n) ? count(n) : value}</span>;
  }
  if (name === "url" || name.endsWith("_url") || name === "src" || name === "loc" || name === "href") {
    return <span className="font-mono">{displayUrl(value, origin)}</span>;
  }
  return <>{value}</>;
}
