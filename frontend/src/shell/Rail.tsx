// SPDX-License-Identifier: Apache-2.0
import { Lock, PanelLeft, Sparkles } from "lucide-react";
import type { FocusEvent } from "react";
import { cx } from "../components/ui";
import { useShell, useShellStore } from "../store/context";
import { columnOpen } from "../store/shell";
import type { Area } from "./areas";
import { CRAWLER_AREA_ID } from "./crawlerArea";
import { LOCKED_ID } from "./lockedItem";
import { teaser } from "./proTeaser.strings";
import { useOpenAreaId } from "./useOpenArea";

const item = "relative flex w-full flex-col items-center gap-1 py-2.5 text-[13px] font-medium";

/** What the rail needs from the shell to show its column over the page while the column is not pinned. */
export interface PeekHold {
  /** The pointer or focus is on the rail or the peek: keep it open. */
  hold(): void;
  /** The pointer left, or focus moved elsewhere: close it soon. */
  release(): void;
  /** Move focus without opening a peek: the shell does this when the control that had focus goes away. */
  focusQuietly(el: HTMLElement | null | undefined): void;
  /** True while focusQuietly is moving focus. */
  quiet(): boolean;
}

/** The rail of areas: an icon over a label for each, the bottom areas, and the Collapse button. */
export function Rail({ areas, peek, locked }: { areas: Area[]; peek: PeekHold; locked: boolean }) {
  const shell = useShellStore();
  const areaId = useOpenAreaId();
  const pinned = useShell((s) => columnOpen(s));
  const lockedOpen = areaId === LOCKED_ID;
  // The locked item has no column, so there is nothing to collapse while it is open.
  const dimCollapse = lockedOpen;
  const lockedItem = (
    <button
      key={LOCKED_ID}
      type="button"
      data-area={LOCKED_ID}
      aria-label={teaser.itemName}
      aria-current={lockedOpen ? "true" : undefined}
      className={cx(
        item,
        lockedOpen ? "bg-selected text-text shadow-[inset_3px_0_0_var(--color-accent)]" : "text-muted hover:bg-raised",
      )}
      onClick={() => shell.getState().selectArea(LOCKED_ID)}
      onPointerEnter={() => shell.getState().closePeek()}
      onFocus={() => shell.getState().closePeek()}
    >
      <Sparkles className="size-[22px]" strokeWidth={1.5} aria-hidden />
      <span aria-hidden>{teaser.label}</span>
      <Lock className="absolute right-3 top-1.5 size-[13px] text-muted" strokeWidth={1.5} aria-hidden />
    </button>
  );
  const entry = (a: Area) => {
    const on = a.id === areaId;
    const Icon = a.icon;
    const show = () => {
      if (peek.quiet()) return;
      peek.hold();
      shell.getState().openPeek(a.id);
    };
    return (
      <button
        key={a.id}
        type="button"
        data-area={a.id}
        aria-current={on ? "true" : undefined}
        className={cx(
          item,
          on ? "bg-selected text-text shadow-[inset_3px_0_0_var(--color-accent)]" : "text-text/80 hover:bg-raised",
        )}
        onClick={() => {
          shell.getState().selectArea(a.id);
          // An area of the wrapping build opens at the item the reader left it on, or its first.
          if (a.id !== CRAWLER_AREA_ID) a.select?.(shell.getState().items[a.id] ?? a.firstRoute);
        }}
        onPointerEnter={show}
        onFocus={show}
      >
        <Icon className="size-[22px]" strokeWidth={1.5} aria-hidden />
        <span>{a.label}</span>
      </button>
    );
  };
  const leave = (e: FocusEvent) => {
    const to = e.relatedTarget;
    if (!(to instanceof Node) || !(e.currentTarget.contains(to) || document.getElementById("shell-peek")?.contains(to)))
      peek.release();
  };
  return (
    <nav
      id="shell-rail"
      aria-label="Areas"
      className="flex w-[84px] flex-none flex-col border-r border-border bg-bg pt-2"
      onPointerEnter={peek.hold}
      onPointerLeave={peek.release}
      onBlur={leave}
    >
      {areas.filter((a) => a.position === "main").map(entry)}
      {locked ? (
        <>
          <div className="mx-3 my-1 h-px bg-border" />
          {lockedItem}
        </>
      ) : null}
      <div className="flex-1" />
      {areas.filter((a) => a.position === "bottom").map(entry)}
      <div className="mx-3 my-1 h-px bg-border" />
      <button
        type="button"
        aria-expanded={dimCollapse ? undefined : pinned}
        aria-disabled={dimCollapse || undefined}
        title={dimCollapse ? "This page has no second column" : "Show or hide the second column (Ctrl+B)"}
        className={cx(item, dimCollapse ? "cursor-default text-muted" : "text-text/80 hover:bg-raised")}
        onClick={() => {
          if (!dimCollapse) shell.getState().toggleColumn();
        }}
      >
        <PanelLeft className="size-[22px]" strokeWidth={1.5} aria-hidden />
        <span>{pinned ? "Collapse" : "Expand"}</span>
      </button>
    </nav>
  );
}
