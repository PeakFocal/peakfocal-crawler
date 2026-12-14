// SPDX-License-Identifier: Apache-2.0

import mark from "../assets/peakfocal-mark-dark.svg";
import { brand } from "../generated/brand";

/**
 * The product mark (the chameleon's head, facing right toward the name) and
 * the name as live text: Space Grotesk 700, -0.02em (brand guideline section
 * 5). The name comes from internal/brand. The mark is decorative: the name
 * beside it is the label.
 */
export function Logo({ size = "lg" }: { size?: "lg" | "sm" }) {
  const big = size === "lg";
  return (
    <span className="inline-flex items-center gap-2.5">
      <img src={mark} alt="" aria-hidden className={big ? "size-10" : "size-5"} draggable={false} />
      <span
        className={
          big
            ? "font-heading text-4xl font-bold tracking-[-0.02em]"
            : "font-heading text-base font-bold tracking-[-0.02em]"
        }
      >
        {brand.name}
      </span>
    </span>
  );
}
