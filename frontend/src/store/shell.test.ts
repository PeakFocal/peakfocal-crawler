// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createShellStore } from "./shell";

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
