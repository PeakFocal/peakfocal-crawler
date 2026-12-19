// SPDX-License-Identifier: Apache-2.0
import { teaser } from "./proTeaser.strings";

/** The static page of the locked rail item. No request, no stored state, and it never reads the crawl. */
export function ProTeaser() {
  return (
    <section aria-labelledby="teaser-title" className="flex h-full flex-col gap-4 overflow-auto px-6 py-5">
      <h1 id="teaser-title" className="font-heading text-[22px] font-semibold tracking-tight">
        {teaser.title}
      </h1>
      <p className="max-w-[640px] text-[15px] leading-relaxed text-text-secondary">{teaser.lead}</p>
      <ul className="grid max-w-[900px] grid-cols-1 gap-3 md:grid-cols-3">
        {teaser.cards.map((c) => (
          <li key={c.title} className="rounded-xl border border-border bg-surface px-[18px] py-4">
            <h2 className="mb-1.5 text-sm font-semibold">{c.title}</h2>
            <p className="text-sm leading-normal text-text-secondary">{c.text}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}
