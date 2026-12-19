// SPDX-License-Identifier: Apache-2.0
import { useShell } from "../store/context";
import { areaRegistry } from "./areas";
import { CRAWLER_AREA_ID } from "./crawlerArea";
import { LOCKED_ID } from "./lockedItem";

/** True while the Crawler is the only area, which is when the rail shows the locked item. */
export const lockedItemShown = (): boolean => areaRegistry.list().length === 1;

/**
 * The id of the open area, or the locked item's id while it is open. An id that is not
 * registered (an old saved value, a build that dropped an area) counts as the Crawler.
 */
export function useOpenAreaId(): string {
  return useShell((s) =>
    areaRegistry.get(s.areaId) || (s.areaId === LOCKED_ID && lockedItemShown()) ? s.areaId : CRAWLER_AREA_ID,
  );
}
