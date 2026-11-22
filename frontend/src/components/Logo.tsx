// SPDX-License-Identifier: Apache-2.0
import { Radar } from "lucide-react";
import { brand } from "../generated/brand";

/** The product mark and name (the name comes from internal/brand). */
export function Logo({ size = "lg" }: { size?: "lg" | "sm" }) {
  const big = size === "lg";
  return (
    <span className="inline-flex items-center gap-3">
      <Radar className={big ? "size-9 text-accent" : "size-5 text-accent"} strokeWidth={2} aria-hidden />
      <span className={big ? "font-heading text-4xl font-semibold" : "font-heading text-base font-semibold"}>
        {brand.name}
      </span>
    </span>
  );
}
