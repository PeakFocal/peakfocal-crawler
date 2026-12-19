// SPDX-License-Identifier: Apache-2.0
import { Separator } from "react-resizable-panels";

/** The thin line between two resizable panels. */
export function Handle() {
  return <Separator className="w-px bg-border transition-colors hover:bg-accent data-[separator=active]:bg-accent" />;
}
