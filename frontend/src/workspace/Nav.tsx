// SPDX-License-Identifier: Apache-2.0
import { cx } from "../components/ui";
import type { NavGroup } from "../extensions/registry";
import { count } from "../lib/format";
import { useExtensions, useGrid } from "../store/context";

export function Nav() {
  const sections = useGrid((s) => s.sections);
  const counts = useGrid((s) => s.counts);
  const current = useGrid((s) => s.sectionId);
  const setSection = useGrid((s) => s.setSection);
  // Registered entries follow Go's sections in their group; a section
  // Go lists under the same id wins.
  const registered = useExtensions().nav.filter((n) => !sections.some((s) => s.id === n.id));
  const entries: { id: string; label: string; group: string }[] = [...sections, ...registered];
  const groups: [NavGroup, string][] = [
    ["overview", ""],
    ["crawl", "Crawl data"],
    ["analysis", "Analysis"],
    ["page", "Selected page"],
  ];
  return (
    <nav aria-label="Views" className="h-full overflow-y-auto bg-surface px-3 py-4">
      {groups.map(([g, title]) => (
        <div key={g} className="mb-5">
          {title ? <h2 className="mb-2 px-3 text-xs font-semibold text-muted">{title}</h2> : null}
          <ul>
            {entries
              .filter((s) => s.group === g)
              .map((s) => {
                const n = counts[s.id];
                const active = s.id === current;
                return (
                  <li key={s.id}>
                    <button
                      type="button"
                      aria-current={active ? "page" : undefined}
                      className={cx(
                        "flex w-full items-center justify-between rounded-md px-3 py-1.5 text-left text-sm",
                        active ? "bg-selected text-text" : "text-text/90 hover:bg-raised",
                      )}
                      onClick={() => setSection(s.id)}
                    >
                      <span className="truncate">{s.label}</span>
                      {n !== undefined && n >= 0 ? (
                        <span className={cx("ml-2 font-mono text-xs", active ? "text-accent" : "text-muted")}>
                          {count(n)}
                        </span>
                      ) : null}
                    </button>
                  </li>
                );
              })}
          </ul>
        </div>
      ))}
    </nav>
  );
}
