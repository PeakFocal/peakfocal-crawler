// SPDX-License-Identifier: Apache-2.0
// The shell layout (ADR 0022): the rail, then the page area, where the
// second column is the first resizable panel. When the column is not pinned
// it can show over the page (peek), and the tab on the left edge brings back
// what is hidden.

import { ChevronRight } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { Panel } from "react-resizable-panels";
import { useShell, useShellStore } from "../store/context";
import { columnOpen } from "../store/shell";
import { Handle } from "../workspace/Handle";
import { type Area, areaRegistry } from "./areas";
import { Breadcrumb } from "./Breadcrumb";
import { Column } from "./Column";
import { LOCKED_ID } from "./lockedItem";
import { Rail } from "./Rail";
import { lockedItemShown, useOpenAreaId } from "./useOpenArea";

/** Below this window width the second column cannot be pinned beside the page (ADR 0022). */
export const NARROW_PX = 1100;

/** The rail is 84 px wide. */
const RAIL_PX = 84;

/** How long the peek stays after the pointer leaves, so a small slip does not close it. */
const PEEK_LINGER_MS = 300;

/** The areas for the rail. The registry closes at the first render, so nothing registers after it. */
function useAreas(): Area[] {
  useState(() => areaRegistry.seal());
  return areaRegistry.list();
}

function inTextField(t: EventTarget | null): boolean {
  return t instanceof HTMLElement && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName));
}

/** The shortcuts of the shell, the window width rule, and the peek's timer. */
function useShellBehaviour() {
  const shell = useShellStore();
  const timer = useRef<number | undefined>(undefined);
  const hold = useCallback(() => window.clearTimeout(timer.current), []);
  const release = useCallback(() => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => shell.getState().closePeek(), PEEK_LINGER_MS);
  }, [shell]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        shell.getState().closePeek();
        return;
      }
      if (!(e.metaKey || e.ctrlKey) || e.altKey || inTextField(e.target)) return;
      // The locked item has no column to show or hide; the rail can still be hidden.
      const lockedOpen = shell.getState().areaId === LOCKED_ID && lockedItemShown();
      // The letter the key types; the physical key only when the layout types no letter (other scripts).
      const isB = e.key.toLowerCase() === "b" || (!/^[a-z]$/i.test(e.key) && e.code === "KeyB");
      if (!isB) return;
      e.preventDefault();
      if (e.repeat) return;
      if (e.shiftKey) shell.getState().toggleRail();
      else if (!lockedOpen || shell.getState().railHidden) shell.getState().toggleColumn();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [shell]);

  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const mq = window.matchMedia(`(max-width: ${NARROW_PX - 0.02}px)`);
    const on = () => shell.getState().setNarrow(mq.matches);
    on();
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, [shell]);

  useEffect(() => () => window.clearTimeout(timer.current), []);
  const quietly = useRef(false);
  const focusQuietly = useCallback((el: HTMLElement | null | undefined) => {
    quietly.current = true;
    el?.focus();
    quietly.current = false;
  }, []);
  const quiet = useCallback(() => quietly.current, []);
  return { hold, release, focusQuietly, quiet };
}

/** The rail always has two or more items: the areas, or the Crawler and the locked item. */
export function Shell({ children }: { children: ReactNode }) {
  const areas = useAreas();
  const shell = useShellStore();
  const peek = useShellBehaviour();
  const areaId = useOpenAreaId();
  const railHidden = useShell((s) => s.railHidden);
  const pinned = useShell((s) => columnOpen(s));
  const peekId = useShell((s) => s.peekId);
  const locked = areas.length === 1;
  // No area while the locked item is open: it has no column.
  const area = areas.find((a) => a.id === areaId);
  const peeked = areas.find((a) => a.id === peekId);
  // When the control that had keyboard focus goes away (the column, the peek or the rail is hidden or shown), focus moves to the one that took its place.
  // Only when the element that had focus has left the page: with nothing focused (the window has just opened) focus stays where it is.
  const last = useRef({ pinned, railHidden, peekId });
  const focused = useRef<EventTarget | null>(null);
  useEffect(() => {
    const on = (e: FocusEvent) => {
      focused.current = e.target;
    };
    window.addEventListener("focusin", on);
    return () => window.removeEventListener("focusin", on);
  }, []);
  useEffect(() => {
    const p = last.current;
    last.current = { pinned, railHidden, peekId };
    if (p.pinned === pinned && p.railHidden === railHidden && p.peekId === peekId) return;
    const was = focused.current;
    if (!(was instanceof Node) || was.isConnected || document.activeElement !== document.body) return;
    const rail = (sel: string) => document.querySelector<HTMLElement>(`#shell-rail ${sel}`);
    const target = railHidden
      ? document.getElementById("shell-tab")
      : p.peekId && !peekId
        ? rail(`[data-area="${p.peekId}"]`)
        : (rail("[aria-current]") ?? rail("button"));
    peek.focusQuietly(target);
  }, [pinned, railHidden, peekId, peek]);
  // Document order is the tab order: the edge tab, the rail, the peek, then the page.
  return (
    <div className="relative flex min-h-0 flex-1">
      {railHidden ? (
        <button
          type="button"
          id="shell-tab"
          aria-label="Show the sidebar"
          title="Show the sidebar (Ctrl+Shift+B)"
          className="absolute left-0 top-1/2 z-30 flex h-14 w-[22px] -translate-y-1/2 items-center justify-center rounded-r-xl border border-l-0 border-line-strong bg-surface text-muted hover:text-text"
          onClick={() => shell.getState().showSidebar()}
        >
          <ChevronRight className="size-4" aria-hidden />
        </button>
      ) : null}
      {railHidden ? null : <Rail areas={areas} peek={peek} locked={locked} />}
      {peeked && !railHidden && !pinned ? (
        <aside
          id="shell-peek"
          aria-label="Second column"
          className="peek-in absolute inset-y-0 z-40 w-60 border-r border-line-strong bg-surface shadow-xl"
          style={{ left: RAIL_PX }}
          onPointerEnter={peek.hold}
          onPointerLeave={peek.release}
          onBlur={(e) => {
            const to = e.relatedTarget;
            if (
              !(to instanceof Node) ||
              !(e.currentTarget.contains(to) || document.getElementById("shell-rail")?.contains(to))
            )
              peek.release();
          }}
        >
          <Column area={peeked} />
        </aside>
      ) : null}
      {/* A press on the page closes the peek. */}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col" onPointerDownCapture={() => shell.getState().closePeek()}>
        {area && (railHidden || !pinned) ? <Breadcrumb area={area} /> : null}
        {children}
      </div>
    </div>
  );
}

/** The second column as the first panel of the page group. It leaves the layout while it is not pinned, and comes back at the width the reader gave it. */
export function ColumnPanel() {
  const areas = useAreas();
  const areaId = useOpenAreaId();
  const show = useShell((s) => columnOpen(s) && !s.railHidden);
  const width = useRef(16);
  const area = areas.find((a) => a.id === areaId);
  if (!area || !show) return null;
  return (
    <>
      <Panel
        id="column"
        defaultSize={`${width.current}%`}
        minSize="180px"
        maxSize="30%"
        className="h-full"
        onResize={(size) => {
          width.current = size.asPercentage;
        }}
      >
        <Column area={area} />
      </Panel>
      <Handle />
    </>
  );
}
