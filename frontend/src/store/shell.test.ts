// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { columnOpen, createShellStore } from "./shell";

describe("shell store", () => {
  it("starts on the Crawler area with the column open and the rail shown", () => {
    expect(createShellStore().getState()).toMatchObject({
      areaId: "crawler",
      columnState: "open",
      railHidden: false,
      peekId: null,
    });
  });

  it("takes initial values", () => {
    const s = createShellStore({ columnState: "collapsed", railHidden: true });
    expect(s.getState()).toMatchObject({ columnState: "collapsed", railHidden: true });
  });

  it("toggles the column and the rail", () => {
    const s = createShellStore();
    s.getState().toggleColumn();
    expect(s.getState().columnState).toBe("collapsed");
    s.getState().toggleColumn();
    expect(s.getState().columnState).toBe("open");
    s.getState().toggleRail();
    expect(s.getState().railHidden).toBe(true);
  });

  it("peeks only while the column is collapsed and the rail is shown", () => {
    const s = createShellStore();
    s.getState().openPeek("x");
    expect(s.getState().peekId).toBeNull();
    s.getState().toggleColumn();
    s.getState().openPeek("x");
    expect(s.getState().peekId).toBe("x");
    s.getState().closePeek();
    expect(s.getState().peekId).toBeNull();
    s.getState().toggleRail();
    s.getState().openPeek("x");
    expect(s.getState().peekId).toBeNull();
  });

  it("closes a peek when the area, the column or the rail changes", () => {
    const s = createShellStore({ columnState: "collapsed" });
    for (const act of [
      () => s.getState().selectArea("y"),
      () => s.getState().setColumnState("open"),
      () => s.getState().toggleRail(),
    ]) {
      s.getState().setColumnState("collapsed");
      if (s.getState().railHidden) s.getState().toggleRail();
      s.getState().openPeek("x");
      expect(s.getState().peekId).toBe("x");
      act();
      expect(s.getState().peekId).toBeNull();
    }
    expect(s.getState().areaId).toBe("y");
  });
});

describe("shell store, collapse levels", () => {
  it("a narrow window keeps the choice but does not pin the column", () => {
    const s = createShellStore();
    s.getState().setNarrow(true);
    expect(s.getState().columnState).toBe("open");
    expect(columnOpen(s.getState())).toBe(false);
    s.getState().setNarrow(false);
    expect(columnOpen(s.getState())).toBe(true);
  });

  it("toggleColumn: brings back the rail first, shows the peek when narrow, otherwise flips the choice", () => {
    const s = createShellStore({ railHidden: true });
    s.getState().toggleColumn();
    expect(s.getState().railHidden).toBe(false);
    s.getState().setNarrow(true);
    s.getState().toggleColumn();
    expect(s.getState().peekId).toBe("crawler");
    s.getState().toggleColumn();
    expect(s.getState().peekId).toBeNull();
    expect(s.getState().columnState).toBe("open");
  });

  it("showSidebar: rail first, then the peek when narrow, then the column when there is no rail", () => {
    const s = createShellStore({ railHidden: true });
    s.getState().showSidebar(true);
    expect(s.getState().railHidden).toBe(false);
    s.getState().setNarrow(true);
    s.getState().showSidebar(true);
    expect(s.getState().peekId).toBe("crawler");
    const t = createShellStore({ columnState: "collapsed" });
    t.getState().showSidebar(false);
    expect(t.getState().columnState).toBe("open");
  });
});
