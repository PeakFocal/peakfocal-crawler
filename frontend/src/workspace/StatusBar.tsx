// SPDX-License-Identifier: Apache-2.0
import { count, elapsed, megabytes } from "../lib/format";
import { useApp } from "../store/context";

const stateLabel: Record<string, string> = {
  idle: "Not running",
  running: "Crawling",
  pausing: "Pausing",
  paused: "Paused",
  stopping: "Stopping",
  analysing: "Analysing",
  complete: "Complete",
};

export function StatusBar() {
  const crawl = useApp((s) => s.crawl);
  const stats = useApp((s) => s.stats);
  if (!crawl) return null;
  const running = crawl.state === "running";
  // Elapsed time is known while the crawl works; a reopened crawl file
  // records when it started, not how long it ran.
  const active = running || crawl.state === "pausing" || crawl.state === "stopping" || crawl.state === "analysing";
  const items = [
    stateLabel[crawl.state] ?? crawl.state,
    crawl.workers ? `${crawl.workers} workers` : null,
    running ? `${crawl.urls_per_second.toFixed(0)} URLs/s` : null,
    crawl.render_tabs ? `Rendering: ${crawl.render_tabs} browser tabs` : "Rendering off",
    `Queue ${count(crawl.counters.queued)}`,
    active && stats && stats.elapsed_ms > 0 ? `Elapsed ${elapsed(stats.elapsed_ms)}` : null,
    stats ? `Memory ${megabytes(stats.memory_bytes)}` : null,
    crawl.read_only ? "Read-only" : null,
    crawl.findings_incomplete ? "Findings incomplete" : null,
  ].filter((x): x is string => x !== null);
  return (
    <footer className="flex h-8 items-center gap-8 border-t border-border bg-surface px-4 font-mono text-xs text-muted">
      {items.map((t) => (
        <span key={t}>{t}</span>
      ))}
      {crawl.error ? <span className="truncate text-error">{crawl.error}</span> : null}
    </footer>
  );
}
