// SPDX-License-Identifier: Apache-2.0
// What the reader chose for the shell is kept on this computer: whether the
// second column and the rail are shown. Nothing else is stored, and nothing
// leaves the window.

import { brand } from "../generated/brand";
import type { ColumnState, ShellStore } from "./shell";

export const SHELL_KEY = `${brand.binary}.shell.v1`;

export interface ShellPrefs {
  columnState: ColumnState;
  railHidden: boolean;
}

const DEFAULTS: ShellPrefs = { columnState: "open", railHidden: false };

/** The saved choice, or the defaults when nothing valid is saved or storage is not available. */
export function loadShellPrefs(storage: Pick<Storage, "getItem"> | undefined = safeStorage()): ShellPrefs {
  try {
    const raw = storage?.getItem(SHELL_KEY);
    if (!raw) return { ...DEFAULTS };
    const v: unknown = JSON.parse(raw);
    if (typeof v !== "object" || v === null) return { ...DEFAULTS };
    const o = v as Record<string, unknown>;
    return { columnState: o.columnState === "collapsed" ? "collapsed" : "open", railHidden: o.railHidden === true };
  } catch {
    return { ...DEFAULTS };
  }
}

/** Save the choice whenever it changes. Returns the function that stops saving. */
export function persistShell(
  store: ShellStore,
  storage: Pick<Storage, "setItem"> | undefined = safeStorage(),
): () => void {
  return store.subscribe((s, prev) => {
    if (s.columnState === prev.columnState && s.railHidden === prev.railHidden) return;
    try {
      storage?.setItem(
        SHELL_KEY,
        JSON.stringify({ columnState: s.columnState, railHidden: s.railHidden } satisfies ShellPrefs),
      );
    } catch {
      /* not kept: it still applies now */
    }
  });
}

function safeStorage(): Storage | undefined {
  try {
    return typeof localStorage === "undefined" ? undefined : localStorage;
  } catch {
    return undefined;
  }
}
