// SPDX-License-Identifier: Apache-2.0
// The front end's extension point. An app that embeds this interface can
// register screens (routes), entries in the left navigation that open
// them, and actions shown with a finding on the Issues screen. The
// registry is a value passed in with the stores, never a module-level
// list, and this app registers nothing (noExtensions).

import type { ComponentType } from "react";
import type { CrawlID, FindingDetail } from "../api/types";

/** Groups of the left navigation; a registered entry joins one of them. */
export type NavGroup = "overview" | "crawl" | "analysis" | "page";

/** Screens of the workspace; a registered route may not reuse one. */
export const builtInScreens: readonly string[] = [
  "grid",
  "overview",
  "findings",
  "compare",
  "agent",
  "ai_access",
  "report",
  "structure",
  "duplicates",
];

/** A screen of the workspace, opened by a registered navigation entry. */
export interface RouteRegistration {
  /** Screen id, unique and not one of builtInScreens. */
  screen: string;
  Screen: ComponentType;
}

/** An entry of the left navigation. */
export interface NavRegistration {
  /** Section id, unique; a section Go lists under the same id wins. */
  id: string;
  label: string;
  group: NavGroup;
  /** The registered route the entry opens. */
  screen: string;
}

/** What a finding action is shown with. */
export interface FindingActionProps {
  crawlId: CrawlID;
  finding: FindingDetail;
}

/** An action on the selected finding, shown beside the Issues screen's own buttons. */
export interface FindingActionRegistration {
  id: string;
  Action: ComponentType<FindingActionProps>;
}

export interface Extensions {
  readonly routes: readonly RouteRegistration[];
  readonly nav: readonly NavRegistration[];
  readonly findingActions: readonly FindingActionRegistration[];
}

/** The free app's registry: empty. */
export const noExtensions: Extensions = Object.freeze({
  routes: Object.freeze([]),
  nav: Object.freeze([]),
  findingActions: Object.freeze([]),
});

/**
 * Builds a registry and checks it: ids are unique, routes do not reuse a
 * built-in screen, and every navigation entry opens a registered route.
 */
export function createExtensions(parts: Partial<Extensions> = {}): Extensions {
  const routes = [...(parts.routes ?? [])];
  const nav = [...(parts.nav ?? [])];
  const findingActions = [...(parts.findingActions ?? [])];
  const ids: [string, string[]][] = [
    ["route", routes.map((r) => r.screen)],
    ["navigation entry", nav.map((n) => n.id)],
    ["finding action", findingActions.map((a) => a.id)],
  ];
  for (const [what, list] of ids) {
    const seen = new Set<string>();
    for (const id of list) {
      if (id === "") throw new Error(`${what}: an empty id`);
      if (seen.has(id)) throw new Error(`${what}: ${id} is registered twice`);
      seen.add(id);
    }
  }
  for (const r of routes) {
    if (builtInScreens.includes(r.screen)) throw new Error(`route: ${r.screen} is a built-in screen`);
  }
  for (const n of nav) {
    if (!routes.some((r) => r.screen === n.screen)) throw new Error(`navigation entry ${n.id}: no route ${n.screen}`);
  }
  return Object.freeze({
    routes: Object.freeze(routes),
    nav: Object.freeze(nav),
    findingActions: Object.freeze(findingActions),
  });
}
