// SPDX-License-Identifier: Apache-2.0
// Loading a value from the Go side for a screen: the last answer wins,
// and a pending or failed load has one presentation everywhere.

import { type ReactNode, useEffect, useState } from "react";
import { errorText } from "../store/app";
import { Mascot } from "./Mascot";

export type Loadable<T> = { state: "loading" } | { state: "error"; error: string } | { state: "ready"; value: T };

/** Loads f() whenever key changes (null loads nothing); the last answer wins. */
export function useLoad<T>(key: string | null, f: () => Promise<T>): Loadable<T> | null {
  const [v, setV] = useState<Loadable<T> | null>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: f is recreated each render; the key names what it loads
  useEffect(() => {
    if (key === null) {
      setV(null);
      return;
    }
    let live = true;
    setV({ state: "loading" });
    f().then(
      (value) => live && setV({ state: "ready", value }),
      (e: unknown) => live && setV({ state: "error", error: errorText(e) }),
    );
    return () => {
      live = false;
    };
  }, [key]);
  return v;
}

export function Pending<T>({ d, children }: { d: Loadable<T> | null; children: (v: T) => ReactNode }) {
  if (!d || d.state === "loading") return <p className="text-sm text-muted">Loading…</p>;
  if (d.state === "error")
    return (
      <div role="alert" className="flex items-center gap-4 rounded-lg border border-error/40 bg-error-soft px-4 py-3">
        <Mascot mood="error" width={72} />
        <p data-selectable className="min-w-0 flex-1 text-sm text-text break-words">
          {d.error}
        </p>
      </div>
    );
  return <>{children(d.value)}</>;
}
