// SPDX-License-Identifier: Apache-2.0
import { brand } from "../generated/brand";
import { Mascot } from "./Mascot";

/**
 * The window while the app opens (the first answer from the Go side has not
 * arrived). The bar has no length because the wait has none, and the text says
 * only what is true: the app is opening. The chameleon looks about, blinks and
 * curls its tail, and is the one lime item.
 */
export function Splash() {
  return (
    <main className="flex h-full items-center justify-center bg-bg p-8">
      <div
        role="status"
        aria-live="polite"
        className="flex w-[640px] max-w-full items-center gap-10 rounded-lg border border-border bg-surface px-10 py-10"
      >
        <Mascot width={200} motion={["swivel", "blink", "tail"]} />
        <div className="min-w-0 flex-1">
          <div className="font-heading text-3xl font-bold tracking-[-0.02em]">{brand.productName}</div>
          <p className="mt-3 text-base text-text-secondary">Opening</p>
          <div className="pf-bar mt-5" aria-hidden>
            <i />
          </div>
          <p className="mt-4 text-sm text-muted">Everything stays on this computer</p>
        </div>
      </div>
    </main>
  );
}
