// SPDX-License-Identifier: Apache-2.0
// The rows a side of the comparison shows: every line ("Full source"),
// or the changed lines with a little context and a marker for each run
// of unchanged lines left out ("Changes only").

import type { SideLine } from "../api/types";

export type PaneRow = { kind: "line"; line: SideLine } | { kind: "gap"; hidden: number };

/** Lines of context kept around each changed line. */
export const CONTEXT = 2;

export function paneRows(lines: SideLine[], changesOnly: boolean): PaneRow[] {
  if (!changesOnly) return lines.map((line) => ({ kind: "line", line }));
  const keep = new Array<boolean>(lines.length).fill(false);
  lines.forEach((l, i) => {
    if (!l.changed) return;
    for (let j = Math.max(0, i - CONTEXT); j <= Math.min(lines.length - 1, i + CONTEXT); j++) keep[j] = true;
  });
  const out: PaneRow[] = [];
  let hidden = 0;
  lines.forEach((line, i) => {
    if (keep[i]) {
      if (hidden > 0) out.push({ kind: "gap", hidden });
      hidden = 0;
      out.push({ kind: "line", line });
    } else {
      hidden++;
    }
  });
  if (hidden > 0) out.push({ kind: "gap", hidden });
  return out;
}

export function changedCount(lines: SideLine[]): number {
  return lines.reduce((n, l) => n + (l.changed ? 1 : 0), 0);
}
