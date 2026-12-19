// SPDX-License-Identifier: Apache-2.0
// The built-in Crawler area. Its tree is the navigation of the crawl as
// `api.sections()` and `api.counts()` give it: four groups, always shown.

import { Globe } from "lucide-react";
import type { Section } from "../api/types";
import type { Area, AreaTree, TreeState } from "./areas";

/** The groups of a section list, in display order. An empty title has no heading. */
const GROUPS: [id: string, title: string][] = [
  ["overview", ""],
  ["crawl", "Crawl data"],
  ["analysis", "Analysis"],
  ["page", "Selected page"],
];

export function crawlerTree({ sections, counts }: TreeState): AreaTree {
  return GROUPS.map(([id, title]) => ({
    id,
    title,
    items: sections
      .filter((s: Section) => s.group === id)
      .map((s) => {
        const n = counts[s.id];
        return n !== undefined && n >= 0 ? { id: s.id, label: s.label, count: n } : { id: s.id, label: s.label };
      }),
  }));
}

export const CRAWLER_AREA_ID = "crawler";

export const crawlerArea: Area = {
  id: CRAWLER_AREA_ID,
  label: "Crawler",
  icon: Globe,
  order: 0,
  position: "main",
  firstRoute: "all",
  tree: crawlerTree,
};
