// SPDX-License-Identifier: Apache-2.0
// Every string of the locked rail item and its page. They are all here so that
// the rest of the code does not name the paid edition (REDESIGN.md, R5).

import { brand } from "../generated/brand";

export const teaser = {
  /** The rail label. */
  label: "Pro",
  /** The accessible name of the rail item. */
  itemName: "Pro, not part of this app",
  title: "What Pro adds",
  /** The button, and the page it opens in the system browser. */
  cta: "Get Pro",
  url: `https://${brand.domain}/pro`,
  note: `Opens ${brand.domain}/pro in your browser. This page itself makes no network request.`,
  lead: "Your crawler stays exactly as it is. Pro adds areas next to it on the rail.",
  cards: [
    { title: "Research", text: "Find the pages worth writing, with the evidence behind each one." },
    { title: "Plan", text: "Put the work in a calendar that respects your AI plan's quota." },
    { title: "Repair", text: "Fix issues in your own repository as a pull request you review." },
  ],
} as const;
