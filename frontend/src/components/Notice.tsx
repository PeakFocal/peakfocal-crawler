// SPDX-License-Identifier: Apache-2.0
import { CircleX, Info, X } from "lucide-react";
import { useApp } from "../store/context";
import { cx } from "./ui";

/** The current error or information message, if any. */
export function Notice({ className }: { className?: string }) {
  const notice = useApp((s) => s.notice);
  const setNotice = useApp((s) => s.setNotice);
  if (!notice) return null;
  const Icon = notice.tone === "error" ? CircleX : Info;
  return (
    <div
      role={notice.tone === "error" ? "alert" : "status"}
      className={cx(
        "mt-6 flex items-start gap-3 rounded-md border px-4 py-3 text-sm",
        notice.tone === "error" ? "border-error/40 bg-error-soft text-text" : "border-border bg-surface text-text",
        className,
      )}
    >
      <Icon
        className={cx("mt-0.5 size-4 shrink-0", notice.tone === "error" ? "text-error" : "text-info")}
        aria-hidden
      />
      <span data-selectable className="min-w-0 flex-1 break-words">
        {notice.text}
      </span>
      <button type="button" aria-label="Dismiss" className="text-muted hover:text-text" onClick={() => setNotice(null)}>
        <X className="size-4" aria-hidden />
      </button>
    </div>
  );
}
