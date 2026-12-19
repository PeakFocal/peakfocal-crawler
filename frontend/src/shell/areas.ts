// SPDX-License-Identifier: Apache-2.0
// The area registry (ADR 0022): the shell reads the areas it shows on the
// rail from here. The Crawler area is built in; a build that wraps this front
// end registers more before the first render.

import type { LucideIcon } from "lucide-react";
import type { ComponentType } from "react";
import type { Section } from "../api/types";
import { crawlerArea } from "./crawlerArea";

export interface TreeItem {
  id: string;
  label: string;
  /** Shown at the right of the item. Left out when there is nothing to count. */
  count?: number;
}

export interface TreeGroup {
  id: string;
  /** The group heading. Empty for a group without one. */
  title: string;
  items: TreeItem[];
}

export type AreaTree = TreeGroup[];

/** What an area may read to build its tree. */
export interface TreeState {
  sections: Section[];
  counts: Record<string, number>;
}

export interface Area {
  id: string;
  /** The rail label: at most 10 characters. */
  label: string;
  icon: LucideIcon;
  order: number;
  /** "bottom" areas sit under the others, above the Collapse button. */
  position: "main" | "bottom";
  /** The item the rail entry opens first: a section id for the Crawler, an item id of the column for others. */
  firstRoute: string;
  tree(state: TreeState): AreaTree;
  /** Called when the area is opened (with its open item) and when an item of its column is chosen. The Crawler area is handled by the shell (it selects a section). */
  select?(itemId: string): void;
  /** The screens of the area. Rendered in the page area while the area is open, with the id of the open item (`firstRoute` until one is chosen). The page scrolls inside its panel. */
  page?: ComponentType<{ itemId: string }>;
  /** Items for the right side of the top bar while the area is open. */
  topBar?: ComponentType;
}

export const MAX_LABEL = 10;

export interface AreaRegistry {
  /** Add areas. Throws for a duplicate id, a long label, or after the registry is sealed. */
  register(areas: Area[]): void;
  /** The areas in rail order: main areas by `order`, then bottom areas by `order`. */
  list(): Area[];
  get(id: string): Area | undefined;
  /** Close the registry. The shell calls it on its first render. */
  seal(): void;
}

export function createAreaRegistry(builtIn: Area[]): AreaRegistry {
  const all: Area[] = [];
  let sealed = false;
  const add = (a: Area) => {
    if (all.some((x) => x.id === a.id)) throw new Error(`area "${a.id}" is already registered`);
    if (a.label.trim().length === 0 || a.label.length > MAX_LABEL)
      throw new Error(`area "${a.id}": the label must be 1 to ${MAX_LABEL} characters`);
    if (!Number.isFinite(a.order)) throw new Error(`area "${a.id}": the order must be a number`);
    if (a.position !== "main" && a.position !== "bottom")
      throw new Error(`area "${a.id}": the position must be "main" or "bottom"`);
    all.push(a);
  };
  for (const a of builtIn) add(a);
  return {
    register(areas) {
      if (sealed) throw new Error("areas must be registered before the first render");
      // Validate the whole batch first, so a bad batch adds nothing.
      const before = all.length;
      try {
        for (const a of areas) add(a);
      } catch (e) {
        all.length = before;
        throw e;
      }
    },
    list() {
      const by = (pos: Area["position"]) =>
        all
          .map((a, i) => ({ a, i }))
          .filter((x) => x.a.position === pos)
          .sort((x, y) => x.a.order - y.a.order || x.i - y.i)
          .map((x) => x.a);
      return [...by("main"), ...by("bottom")];
    },
    get: (id) => all.find((a) => a.id === id),
    seal() {
      sealed = true;
    },
  };
}

/** The registry of this app. It holds the Crawler area. */
export const areaRegistry: AreaRegistry = createAreaRegistry([crawlerArea]);

/** Register extra areas. Call it before the first render. */
export function registerAreas(areas: Area[]): void {
  areaRegistry.register(areas);
}
