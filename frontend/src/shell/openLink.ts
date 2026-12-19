// SPDX-License-Identifier: Apache-2.0
import { Browser } from "@wailsio/runtime";

/** Open a page in the system browser. The app itself makes no request; a failure is ignored. */
export function openLink(url: string): void {
  void Browser.OpenURL(url).catch(() => undefined);
}
