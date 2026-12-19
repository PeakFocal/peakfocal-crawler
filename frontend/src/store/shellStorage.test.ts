// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createShellStore } from "./shell";
import { loadShellPrefs, persistShell, SHELL_KEY } from "./shellStorage";

function memory(initial?: string) {
  const data = new Map<string, string>();
  if (initial !== undefined) data.set(SHELL_KEY, initial);
  return { data, getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) };
}

describe("shell storage", () => {
  it("uses the defaults when nothing, nonsense or no storage is there", () => {
    const d = { columnState: "open", railHidden: false };
    expect(loadShellPrefs(memory())).toEqual(d);
    expect(loadShellPrefs(memory("{not json"))).toEqual(d);
    expect(loadShellPrefs(memory("42"))).toEqual(d);
    expect(loadShellPrefs(memory('{"columnState":"sideways","railHidden":"yes"}'))).toEqual(d);
    expect(loadShellPrefs(undefined)).toEqual(d);
    expect(
      loadShellPrefs({
        getItem: () => {
          throw new Error("blocked");
        },
      }),
    ).toEqual(d);
  });

  it("reads a saved choice", () => {
    expect(loadShellPrefs(memory('{"columnState":"collapsed","railHidden":true}'))).toEqual({
      columnState: "collapsed",
      railHidden: true,
    });
  });

  it("saves the choice when the column or the rail changes, and nothing else", () => {
    const m = memory();
    const s = createShellStore();
    const stop = persistShell(s, m);
    s.getState().selectArea("x");
    s.getState().openPeek("x");
    s.getState().setNarrow(true);
    expect(m.data.size).toBe(0);
    s.getState().setNarrow(false);
    s.getState().toggleColumn();
    expect(JSON.parse(m.data.get(SHELL_KEY) ?? "")).toEqual({ columnState: "collapsed", railHidden: false });
    s.getState().toggleRail();
    expect(JSON.parse(m.data.get(SHELL_KEY) ?? "")).toEqual({ columnState: "collapsed", railHidden: true });
    stop();
    s.getState().toggleRail();
    expect(JSON.parse(m.data.get(SHELL_KEY) ?? "").railHidden).toBe(true);
  });

  it("keeps going when saving fails", () => {
    const s = createShellStore();
    persistShell(s, {
      setItem: () => {
        throw new Error("full");
      },
    });
    expect(() => s.getState().toggleColumn()).not.toThrow();
    expect(s.getState().columnState).toBe("collapsed");
  });
});
