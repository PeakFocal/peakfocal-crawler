// SPDX-License-Identifier: Apache-2.0
import { useShell } from "../store/context";
import { areaRegistry } from "./areas";
import { CRAWLER_AREA_ID } from "./crawlerArea";

/** The id of the open area. An id that is not registered (an old saved value, a build that dropped an area) counts as the Crawler. */
export function useOpenAreaId(): string {
  return useShell((s) => (areaRegistry.get(s.areaId) ? s.areaId : CRAWLER_AREA_ID));
}
