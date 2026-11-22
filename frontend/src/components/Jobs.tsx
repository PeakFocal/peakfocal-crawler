// SPDX-License-Identifier: Apache-2.0
import { CircleCheck, CircleX, LoaderCircle, X } from "lucide-react";
import { count } from "../lib/format";
import { useApi, useApp } from "../store/context";

const kindLabel: Record<string, string> = {
  export: "Export",
  analysis: "Analysis after stopping",
  browser: "Browser download",
};

/** Background jobs: exports, the analysis pass, the browser download. */
export function Jobs() {
  const jobs = useApp((s) => s.jobs);
  const dismiss = useApp((s) => s.dismissJob);
  const api = useApi();
  const list = Object.values(jobs);
  if (list.length === 0) return null;
  return (
    <div className="fixed right-4 bottom-12 z-30 w-96 space-y-2" aria-live="polite">
      {list.map((j) => (
        <div
          key={j.job_id}
          className="flex items-start gap-3 rounded-lg border border-border bg-surface p-3 text-sm shadow-xl"
        >
          {j.stage === "running" ? (
            <LoaderCircle className="mt-0.5 size-4 shrink-0 animate-spin text-accent" aria-hidden />
          ) : j.stage === "done" ? (
            <CircleCheck className="mt-0.5 size-4 shrink-0 text-ok" aria-hidden />
          ) : (
            <CircleX className="mt-0.5 size-4 shrink-0 text-error" aria-hidden />
          )}
          <div className="min-w-0 flex-1">
            <p className="font-medium">
              {kindLabel[j.kind] ?? j.kind}
              {j.stage === "running" ? "…" : j.stage === "done" ? " finished" : " failed"}
            </p>
            {j.path ? (
              <p data-selectable className="truncate font-mono text-xs text-muted" title={j.path}>
                {j.path}
              </p>
            ) : null}
            {j.stage === "running" && j.total > 0 ? (
              <p className="text-xs text-muted">
                {count(j.done)} of {count(j.total)}
                {j.detail ? ` · ${j.detail}` : ""}
              </p>
            ) : null}
            {j.stage === "done" && j.items ? <p className="text-xs text-muted">{count(j.items)} items</p> : null}
            {j.error ? (
              <p data-selectable className="text-xs break-words text-error">
                {j.error}
              </p>
            ) : null}
          </div>
          {j.stage === "running" && j.kind !== "analysis" ? (
            <button
              type="button"
              className="text-xs text-muted hover:text-text"
              onClick={() => void api.cancelJob(j.job_id)}
            >
              Cancel
            </button>
          ) : null}
          {j.stage !== "running" ? (
            <button
              type="button"
              aria-label="Dismiss"
              className="text-muted hover:text-text"
              onClick={() => dismiss(j.job_id)}
            >
              <X className="size-4" aria-hidden />
            </button>
          ) : null}
        </div>
      ))}
    </div>
  );
}
