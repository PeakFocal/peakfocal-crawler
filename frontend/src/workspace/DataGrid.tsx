// SPDX-License-Identifier: Apache-2.0
// The virtualised grid. TanStack Table models the columns (visibility,
// sizes, headers); TanStack Virtual positions the rows; the rows come
// from the grid store's window, fetched from Go in blocks around what is
// visible. Sorting is done by Go: a header click changes the query.

import {
  columnSizingFeature,
  columnVisibilityFeature,
  createColumnHelper,
  tableFeatures,
  useTable,
} from "@tanstack/react-table";
import { useVirtualizer } from "@tanstack/react-virtual";
import { ArrowDown, ArrowUp } from "lucide-react";
import { type KeyboardEvent, memo, useEffect, useMemo, useRef } from "react";
import { cx } from "../components/ui";
import type { Cells } from "../grid/windowing";
import { count, fieldLabel, originOf } from "../lib/format";
import { useApp, useGrid } from "../store/context";
import { grid as geometry } from "../theme/tokens";
import { Cell, columnWidth, isNumeric } from "./cells";

const features = tableFeatures({ columnVisibilityFeature, columnSizingFeature });

interface RowView {
  index: number;
  cells: Cells | undefined;
}

const helper = createColumnHelper<typeof features, RowView>();

/** A visible column as the body rows render it. */
interface ColView {
  index: number;
  name: string;
  type: string;
  width: number;
}

const noRows: RowView[] = [];

/**
 * One body row. It is memoised: when a block of rows arrives or the
 * window moves, only rows whose cells, selection or columns changed render
 * again, which keeps fast scrolling at the display's frame rate.
 */
const GridRow = memo(function GridRow({
  index,
  cells,
  selected,
  cols,
  names,
  origin,
  onSelect,
}: {
  index: number;
  cells: Cells | undefined;
  selected: boolean;
  cols: ColView[];
  names: string[];
  origin: string | undefined;
  onSelect: (i: number) => void;
}) {
  return (
    <tr
      aria-rowindex={index + 2}
      aria-selected={selected}
      className={cx(
        "absolute left-0 flex w-full cursor-default items-center border-b border-raised",
        selected ? "bg-accent-soft shadow-[inset_3px_0_0_var(--color-accent)]" : "hover:bg-surface",
      )}
      style={{ height: geometry.rowHeight, transform: `translateY(${index * geometry.rowHeight}px)` }}
      onClick={() => onSelect(index)}
    >
      {cells ? (
        cols.map((c) => (
          <td
            key={c.name}
            className={cx("shrink-0 truncate px-3", isNumeric(c.type) && "text-right")}
            style={{ width: c.width }}
          >
            <Cell
              name={c.name}
              type={c.type}
              value={cells[c.index] ?? null}
              origin={origin}
              row={cells}
              columns={names}
            />
          </td>
        ))
      ) : (
        <td className="px-3 text-muted">…</td>
      )}
    </tr>
  );
});

export function DataGrid() {
  const columns = useGrid((s) => s.columns);
  const fields = useGrid((s) => s.fields);
  const sort = useGrid((s) => s.sort);
  const toggleSort = useGrid((s) => s.toggleSort);
  // Subscribed so the grid renders again when a block of rows arrives.
  useGrid((s) => s.version);
  const total = useGrid((s) => s.total);
  const selected = useGrid((s) => s.selected);
  const select = useGrid((s) => s.select);
  const ensureRange = useGrid((s) => s.ensureRange);
  const rowAt = useGrid((s) => s.row);
  const scrollRows = useGrid((s) => s.scrollRows);
  const section = useGrid((s) => s.section);
  const chosen = useGrid((s) => s.chosen);
  const startURL = useApp((s) => s.crawl?.start_url);
  const origin = originOf(startURL);

  const sec = section();
  const names = useMemo(() => columns.map((c) => c.name), [columns]);
  const sortable = useMemo(() => new Set(fields.filter((f) => f.sortable).map((f) => f.name)), [fields]);

  const defs = useMemo(
    () =>
      helper.columns(
        columns.map((c, i) =>
          helper.accessor((r) => r.cells?.[i] ?? null, {
            id: c.name,
            header: fieldLabel(c.name),
            size: columnWidth(c.name, c.type),
            cell: (info) => {
              const r = info.row.original.cells;
              if (!r) return null;
              return <Cell name={c.name} type={c.type} value={r[i] ?? null} origin={origin} row={r} columns={names} />;
            },
          }),
        ),
      ),
    [columns, names, origin],
  );

  // The page-URL column is always fetched for the inspector; it is shown
  // only when it is one of the chosen columns.
  const visibility = useMemo(() => {
    const v: Record<string, boolean> = {};
    const wanted = sec ? (chosen[sec.id] ?? sec.columns ?? []) : [];
    if (sec?.inspect_field && !wanted.includes(sec.inspect_field)) v[sec.inspect_field] = false;
    return v;
  }, [sec, chosen]);

  const scrollRef = useRef<HTMLDivElement>(null);
  const rowCount = scrollRows();
  const virtualizer = useVirtualizer({
    count: rowCount,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => geometry.rowHeight,
    overscan: 12,
    // Before the first measurement (and in tests without layout).
    initialRect: { width: 1200, height: 800 },
  });
  const items = virtualizer.getVirtualItems();
  const first = items[0]?.index ?? 0;
  const last = items[items.length - 1]?.index ?? 0;

  useEffect(() => {
    ensureRange(first, Math.max(first, last));
  }, [first, last, ensureRange]);

  // The table models the header (labels, sizes, visibility); the body
  // rows render from the window cache through GridRow.
  const table = useTable({
    features,
    columns: defs,
    data: noRows,
    getRowId: (r) => String(r.index),
    state: { columnVisibility: visibility },
  });
  const cols = useMemo<ColView[]>(
    () =>
      columns
        .map((c, i) => ({ index: i, name: c.name, type: c.type, width: columnWidth(c.name, c.type) }))
        .filter((c) => visibility[c.name] !== false),
    [columns, visibility],
  );

  // Keyboard: arrows move the selection, Page keys a screen, Home and End
  // the ends; the selected row is scrolled into view.
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (rowCount === 0) return;
    const cur = selected?.index ?? -1;
    const page = Math.max(1, items.length - 2 * 12);
    const next =
      e.key === "ArrowDown"
        ? cur + 1
        : e.key === "ArrowUp"
          ? cur - 1
          : e.key === "PageDown"
            ? cur + page
            : e.key === "PageUp"
              ? cur - page
              : e.key === "Home"
                ? 0
                : e.key === "End"
                  ? rowCount - 1
                  : null;
    if (next === null) return;
    e.preventDefault();
    const i = Math.min(rowCount - 1, Math.max(0, next));
    virtualizer.scrollToIndex(i);
    select(i);
  };

  const width = table.getTotalSize();
  const headers = table.getHeaderGroups()[0]?.headers ?? [];
  const typeOf = (name: string) => columns.find((c) => c.name === name)?.type ?? "string";

  return (
    <div ref={scrollRef} className="relative min-h-0 flex-1 overflow-auto" data-testid="grid-scroll">
      <table
        // biome-ignore lint/a11y/noNoninteractiveElementToInteractiveRole: the WAI-ARIA data grid pattern puts role grid on a table that takes the keyboard
        role="grid"
        tabIndex={0}
        aria-label="Rows"
        aria-rowcount={rowCount}
        className="grid border-collapse text-sm focus:outline-none"
        style={{ width, minWidth: "100%" }}
        onKeyDown={onKey}
      >
        <thead className="sticky top-0 z-10 grid bg-surface">
          <tr
            className="flex border-b border-border text-xs font-medium tracking-wide text-muted uppercase"
            style={{ height: geometry.headerHeight }}
          >
            {headers.map((h) => {
              const s = sort[0]?.field === h.column.id ? sort[0] : undefined;
              const canSort = sortable.has(h.column.id);
              return (
                <th
                  key={h.id}
                  aria-sort={s ? (s.desc ? "descending" : "ascending") : "none"}
                  className="flex shrink-0 p-0 font-medium"
                  style={{ width: h.getSize() }}
                >
                  <button
                    type="button"
                    disabled={!canSort}
                    title={canSort ? "Sort the whole list" : "This column cannot be sorted"}
                    className={cx(
                      "flex w-full items-center gap-1 px-3 uppercase",
                      isNumeric(typeOf(h.column.id)) && "justify-end",
                      canSort && "hover:text-text",
                    )}
                    onClick={() => toggleSort(h.column.id)}
                  >
                    <span className="truncate">{h.isPlaceholder ? null : <table.FlexRender header={h} />}</span>
                    {s ? (
                      s.desc ? (
                        <ArrowDown className="size-3" aria-hidden />
                      ) : (
                        <ArrowUp className="size-3" aria-hidden />
                      )
                    ) : null}
                  </button>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody className="relative grid" style={{ height: virtualizer.getTotalSize() }}>
          {items.map((it) => (
            <GridRow
              key={it.index}
              index={it.index}
              cells={rowAt(it.index)}
              selected={selected?.index === it.index}
              cols={cols}
              names={names}
              origin={origin}
              onSelect={select}
            />
          ))}
        </tbody>
      </table>
      {total === 0 ? <p className="p-6 text-sm text-muted">No rows match.</p> : null}
      {total > rowCount ? (
        <p className="sticky bottom-0 bg-surface px-4 py-2 text-xs text-warn">
          The list scrolls to row {count(rowCount)} of {count(total)}; narrow it with a filter or sort to reach the
          rest.
        </p>
      ) : null}
    </div>
  );
}
