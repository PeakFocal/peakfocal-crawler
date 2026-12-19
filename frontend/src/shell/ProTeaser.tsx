// SPDX-License-Identifier: Apache-2.0
import { CalendarDays, ExternalLink, Telescope, Wrench } from "lucide-react";
import { openLink } from "./openLink";
import { teaser } from "./proTeaser.strings";

/** One icon for each card of the strings file, in the same order. */
const icons = [Telescope, CalendarDays, Wrench];

/** The static page of the locked rail item. No request, no stored state, and it never reads the crawl. */
export function ProTeaser() {
  return (
    <section
      aria-labelledby="teaser-title"
      className="flex h-full flex-col items-center justify-center gap-10 overflow-auto px-8 py-10"
    >
      <div className="flex max-w-[680px] flex-col items-center gap-3 text-center">
        <h1 id="teaser-title" className="font-heading text-[32px] font-semibold tracking-tight">
          {teaser.title}
        </h1>
        <p className="text-base leading-relaxed text-text-secondary">{teaser.lead}</p>
      </div>
      <ul className="grid w-full max-w-[1040px] grid-cols-1 gap-5 md:grid-cols-3">
        {teaser.cards.map((c, i) => {
          const Icon = icons[i];
          return (
            <li
              key={c.title}
              className="flex flex-col items-center gap-4 rounded-2xl border border-border bg-surface px-7 py-9 text-center"
            >
              <span className="flex size-16 items-center justify-center rounded-2xl bg-accent-soft text-accent">
                {Icon ? <Icon className="size-8" strokeWidth={1.5} aria-hidden /> : null}
              </span>
              <h2 className="font-heading text-xl font-semibold">{c.title}</h2>
              <p className="text-[15px] leading-relaxed text-text-secondary">{c.text}</p>
            </li>
          );
        })}
      </ul>
      <div className="flex flex-col items-center gap-3 text-center">
        <a
          href={teaser.url}
          onClick={(e) => {
            // The webview must not navigate away from the app: the system browser opens the page.
            e.preventDefault();
            openLink(teaser.url);
          }}
          className="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-accent px-6 text-base font-semibold text-accent-ink transition-colors hover:bg-accent-hover"
        >
          {teaser.cta}
          <ExternalLink className="size-4" aria-hidden />
        </a>
        <p className="text-[13px] text-muted">{teaser.note}</p>
      </div>
    </section>
  );
}
