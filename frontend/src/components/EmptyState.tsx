// SPDX-License-Identifier: Apache-2.0
import type { ReactNode } from "react";
import { Mascot, type Mood, type Motion } from "./Mascot";
import { cx } from "./ui";

/**
 * An empty or finished state: the chameleon beside the cause in one line, what
 * starts it, and at most one action. The mood must match the words (calm for
 * nothing yet, happy for nothing wrong, error for a failure).
 */
export function EmptyState({
  mood,
  title,
  children,
  action,
  motion = ["blink"],
  className,
}: {
  mood: Mood;
  title: string;
  children?: ReactNode;
  action?: ReactNode;
  motion?: Motion[];
  className?: string;
}) {
  return (
    <div className={cx("flex items-center gap-6 rounded-lg border border-border bg-surface px-6 py-5", className)}>
      <Mascot mood={mood} width={96} motion={motion} />
      <div className="min-w-0 flex-1">
        <h3 className="font-heading text-lg font-semibold text-text">{title}</h3>
        {children ? <div className="mt-1 text-sm text-text-secondary">{children}</div> : null}
        {action ? <div className="mt-3">{action}</div> : null}
      </div>
    </div>
  );
}
