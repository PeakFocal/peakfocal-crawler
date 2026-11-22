// SPDX-License-Identifier: Apache-2.0
import type { config } from "../api/types";

/** The one-line summary of a profile shown under the URL field. */
export function profileSummary(name: string, c: config.CrawlConfig): string {
  const label = name === "" ? "the default settings" : `the “${name}” profile`;
  const workers = `${c.speed.workers} parallel request${c.speed.workers === 1 ? "" : "s"}`;
  const robots = c.robots === "respect" ? "robots.txt respected" : "robots.txt ignored but reported";
  const render =
    c.render.mode === "off"
      ? "JavaScript rendering off"
      : c.render.mode === "all"
        ? "every page rendered with JavaScript"
        : "JavaScript rendering where pages look script-built";
  return `Uses ${label}: ${workers}, ${robots}, ${render}.`;
}
