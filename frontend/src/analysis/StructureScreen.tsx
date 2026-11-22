// SPDX-License-Identifier: Apache-2.0
// Site structure: internal HTML pages per click depth, and the internal
// URLs as a tree of origins and folders. Each level is a window counted
// by Go; a folder's children load when it is opened.

import { ChevronDown, ChevronRight, List } from "lucide-react";
import { useState } from "react";
import type { DepthCount, FolderNode, Window } from "../api/types";
import { Pending, useLoad } from "../components/load";
import { Button, cx } from "../components/ui";
import { count } from "../lib/format";
import { useApi, useApp, useGrid } from "../store/context";
import { Empty, Heading, Pager, ScreenHeader } from "./common";

const PAGE = 100;

export function StructureScreen() {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const crawlState = useApp((s) => s.crawl?.state ?? "");
  const version = `${crawlId}|${crawlState}`;
  const depths = useLoad<DepthCount[]>(crawlId ? version : null, () => api.depths(crawlId ?? ""));
  return (
    <div className="flex h-full min-h-0 flex-col">
      <ScreenHeader title="Site structure" subtitle="Internal URLs by click depth and by folder" />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <Heading>HTML pages by click depth</Heading>
        <Pending d={depths}>{(d) => <DepthChart d={d} />}</Pending>
        <Heading>Folders</Heading>
        <div className="grid grid-cols-[minmax(0,1fr)_160px_70px_70px_70px_70px_auto] gap-3 border-b border-border pb-1.5 text-xs text-muted">
          <span>Origin or folder</span>
          <span>Share of the level</span>
          <span className="text-right">URLs</span>
          <span className="text-right">HTML</span>
          <span className="text-right">Errors</span>
          <span className="text-right">Depth</span>
          <span className="w-9" />
        </div>
        {crawlId ? <Level crawlId={crawlId} prefix="" version={version} depth={0} /> : null}
      </div>
    </div>
  );
}

function DepthChart({ d }: { d: DepthCount[] }) {
  if (d.length === 0) return <Empty>No internal HTML pages yet.</Empty>;
  const max = Math.max(...d.map((x) => x.pages));
  return (
    <ul className="max-w-2xl space-y-1.5">
      {d.map((x) => (
        <li key={x.depth} className="grid grid-cols-[110px_minmax(0,1fr)_90px] items-center gap-3 text-sm">
          <span className="text-muted">
            {x.depth < 0 ? "Deeper" : x.depth === 0 ? "Start page" : `${x.depth} clicks`}
          </span>
          <span className="h-2 rounded-full bg-raised">
            <span
              className="block h-full rounded-full bg-accent"
              style={{ width: `${Math.max(1, (x.pages / max) * 100)}%` }}
            />
          </span>
          <span className="text-right font-mono text-xs">{count(x.pages)}</span>
        </li>
      ))}
    </ul>
  );
}

/** The children of one node, in a window. */
function Level({
  crawlId,
  prefix,
  version,
  depth,
}: {
  crawlId: string;
  prefix: string;
  version: string;
  depth: number;
}) {
  const api = useApi();
  const [offset, setOffset] = useState(0);
  const w = useLoad<Window<FolderNode>>(`${version}|${prefix}|${offset}`, () =>
    api.structure(crawlId, prefix, offset, PAGE),
  );
  return (
    <Pending d={w}>
      {(v) => {
        const items = v.items ?? [];
        if (items.length === 0) return <p className="text-sm text-muted">No internal URLs.</p>;
        const max = Math.max(...items.map((f) => f.urls));
        return (
          <div className={cx(depth > 0 && "ml-5 border-l border-border pl-3")}>
            {items.map((f) => (
              <Node
                key={`${f.path}|${f.leaf ? "leaf" : "dir"}`}
                f={f}
                parent={prefix}
                max={max}
                crawlId={crawlId}
                version={version}
                depth={depth}
              />
            ))}
            <div className="py-1">
              <Pager offset={v.offset} limit={PAGE} total={v.total} hasMore={v.has_more} onOffset={setOffset} />
            </div>
          </div>
        );
      }}
    </Pending>
  );
}

function Node({
  f,
  parent,
  max,
  crawlId,
  version,
  depth,
}: {
  f: FolderNode;
  parent: string;
  max: number;
  crawlId: string;
  version: string;
  depth: number;
}) {
  const [open, setOpen] = useState(false);
  const setSection = useGrid((s) => s.setSection);
  const setSearch = useGrid((s) => s.setSearch);
  const label = f.leaf ? "Pages in this folder" : parent === "" ? f.path : f.path.slice(parent.length);
  const canOpen = !f.leaf;
  const list = () => {
    setSection("all");
    setSearch(f.path);
  };
  return (
    <div>
      <div className="grid grid-cols-[minmax(0,1fr)_160px_70px_70px_70px_70px_auto] items-center gap-3 border-b border-raised py-1.5 text-sm">
        <button
          type="button"
          className={cx("flex min-w-0 items-center gap-1.5 text-left", !canOpen && "cursor-default")}
          aria-expanded={canOpen ? open : undefined}
          onClick={() => canOpen && setOpen(!open)}
        >
          {canOpen ? (
            open ? (
              <ChevronDown className="size-4 shrink-0 text-muted" aria-hidden />
            ) : (
              <ChevronRight className="size-4 shrink-0 text-muted" aria-hidden />
            )
          ) : (
            <span className="w-4 shrink-0" />
          )}
          <span data-selectable className={cx("truncate", f.leaf ? "text-muted italic" : "font-mono text-xs")}>
            {label}
          </span>
        </button>
        <span className="h-1.5 rounded-full bg-raised">
          <span
            className="block h-full rounded-full bg-accent"
            style={{ width: `${Math.max(2, (f.urls / max) * 100)}%` }}
          />
        </span>
        <span className="text-right font-mono text-xs" title="Internal URLs">
          {count(f.urls)}
        </span>
        <span className="text-right font-mono text-xs text-muted" title="HTML pages">
          {count(f.html)}
        </span>
        <span
          className={cx("text-right font-mono text-xs", f.errors > 0 ? "text-error" : "text-muted")}
          title="4xx, 5xx or failed"
        >
          {count(f.errors)}
        </span>
        <span className="text-right font-mono text-xs text-muted" title="Click depth">
          {f.min_depth === f.max_depth ? f.min_depth : `${f.min_depth}–${f.max_depth}`}
        </span>
        <Button
          className="h-7 px-2 text-xs"
          title="List these URLs"
          aria-label={`List the URLs of ${label}`}
          onClick={list}
        >
          <List className="size-3.5" aria-hidden />
        </Button>
      </div>
      {open ? <Level crawlId={crawlId} prefix={f.path} version={version} depth={depth + 1} /> : null}
    </div>
  );
}
