// SPDX-License-Identifier: Apache-2.0
import { Columns3, Search } from "lucide-react";
import { Popover } from "radix-ui";
import { useEffect, useState } from "react";
import { cx, TextInput } from "../components/ui";
import { count, fieldLabel } from "../lib/format";
import { useGrid } from "../store/context";
import { DataGrid } from "./DataGrid";

/** Debounce for the URL filter: the query runs when typing pauses. */
const SEARCH_MS = 300;

export function GridPane() {
  const sec = useGrid((s) => s.section());
  const typeFilters = useGrid((s) => s.typeFilters);
  const typeFilter = useGrid((s) => s.typeFilter);
  const setTypeFilter = useGrid((s) => s.setTypeFilter);
  const search = useGrid((s) => s.search);
  const setSearch = useGrid((s) => s.setSearch);
  const total = useGrid((s) => s.total);
  const sort = useGrid((s) => s.sort);
  const selected = useGrid((s) => s.selected);
  const error = useGrid((s) => s.error);
  const [text, setText] = useState(search);

  useEffect(() => setText(search), [search]);
  useEffect(() => {
    if (text === search) return;
    const t = setTimeout(() => setSearch(text), SEARCH_MS);
    return () => clearTimeout(t);
  }, [text, search, setSearch]);

  if (!sec) return <div className="h-full" />;
  if (sec.pending) {
    return (
      <div className="flex h-full items-center justify-center p-10 text-center text-sm text-muted">
        <p className="max-w-md">
          The {sec.label.toLowerCase()} screen arrives in the second part of the desktop app. Until then, the findings
          are in the exports (Findings as Markdown, or the AI Readiness Audit) and in the CLI.
        </p>
      </div>
    );
  }
  const sortLabel = sort[0]
    ? `sorted by ${fieldLabel(sort[0].field).toLowerCase()}${sort[0].desc ? ", descending" : ""}`
    : "in crawl order";

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col">
      <div className="flex items-center gap-2 border-b border-border px-4 py-2.5">
        {sec.type_filters ? (
          <div className="flex gap-2" role="toolbar" aria-label="Content type">
            {typeFilters.map((t) => (
              <button
                key={t.id}
                type="button"
                aria-pressed={typeFilter === t.id}
                className={cx(
                  "h-8 rounded-full border px-3.5 text-sm",
                  typeFilter === t.id
                    ? "border-accent bg-accent-soft text-accent"
                    : "border-border text-text hover:bg-raised",
                )}
                onClick={() => setTypeFilter(t.id)}
              >
                {t.label}
              </button>
            ))}
          </div>
        ) : (
          <h2 className="font-heading text-sm font-semibold">{sec.label}</h2>
        )}
        <div className="ml-auto flex items-center gap-2">
          {sec.inspect_field ? (
            <div className="relative w-72">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted" aria-hidden />
              <TextInput
                aria-label="Filter by URL"
                className="pl-8"
                placeholder="Filter by URL (contains)"
                value={text}
                onChange={(e) => setText(e.target.value)}
              />
            </div>
          ) : null}
          <ColumnChooser />
        </div>
      </div>
      {error ? (
        <p role="alert" className="border-b border-border bg-error/10 px-4 py-2 text-xs text-error">
          {error}
        </p>
      ) : null}
      <DataGrid />
      <div className="border-t border-border px-4 py-2 text-xs text-muted">
        {total < 0 ? "Counting…" : `Showing ${count(total)} rows · ${sortLabel}${selected ? " · 1 selected" : ""}`}
      </div>
    </div>
  );
}

function ColumnChooser() {
  const sec = useGrid((s) => s.section());
  const fields = useGrid((s) => s.fields);
  const chosen = useGrid((s) => s.chosen);
  const setColumns = useGrid((s) => s.setColumns);
  if (!sec) return null;
  const current = chosen[sec.id] ?? sec.columns ?? [];
  const toggle = (name: string, on: boolean) => {
    const next = on ? [...current, name] : current.filter((c) => c !== name);
    if (next.length > 0) setColumns(fields.map((f) => f.name).filter((n) => next.includes(n)));
  };
  return (
    <Popover.Root>
      <Popover.Trigger asChild>
        <button
          type="button"
          className="inline-flex h-9 items-center gap-2 rounded-md border border-border bg-raised px-3 text-sm hover:bg-selected"
        >
          <Columns3 className="size-4" aria-hidden /> Columns
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          align="end"
          sideOffset={6}
          className="z-50 max-h-[60vh] w-72 overflow-y-auto rounded-lg border border-border bg-surface p-2 shadow-xl"
        >
          <p className="px-2 pt-1 pb-2 text-xs text-muted">Columns of {sec.label.toLowerCase()}</p>
          {fields.map((f) => (
            <label
              key={f.name}
              className="flex cursor-pointer items-start gap-2 rounded px-2 py-1.5 hover:bg-raised"
              title={f.doc}
            >
              <input
                type="checkbox"
                className="mt-0.5 size-4 accent-[var(--color-accent)]"
                checked={current.includes(f.name)}
                onChange={(e) => toggle(f.name, e.target.checked)}
              />
              <span className="min-w-0">
                <span className="block text-sm">{fieldLabel(f.name)}</span>
                <span className="block truncate text-xs text-muted">{f.doc}</span>
              </span>
            </label>
          ))}
          <button
            type="button"
            className="mt-1 w-full rounded px-2 py-1.5 text-left text-xs text-muted hover:bg-raised hover:text-text"
            onClick={() => setColumns(sec.columns ?? [])}
          >
            Reset to the default columns
          </button>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
