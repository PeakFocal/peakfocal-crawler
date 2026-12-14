// SPDX-License-Identifier: Apache-2.0
import { File, FolderOpen, Play, SlidersHorizontal, X } from "lucide-react";
import { type FormEvent, useState } from "react";
import { EmptyState } from "../components/EmptyState";
import { Logo } from "../components/Logo";
import { Notice } from "../components/Notice";
import { Button, cx, TextInput } from "../components/ui";
import { brand } from "../generated/brand";
import { count, when } from "../lib/format";
import { profileSummary } from "../lib/profile";
import { useApp } from "../store/context";

function hostOf(url: string | undefined): string {
  if (!url) return "";
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

export function StartScreen() {
  const [url, setUrl] = useState("");
  const info = useApp((s) => s.info);
  const active = useApp((s) => s.active);
  const recent = useApp((s) => s.recent);
  const busy = useApp((s) => s.busy);
  const quickStart = useApp((s) => s.quickStart);
  const configure = useApp((s) => s.configure);
  const openFile = useApp((s) => s.openFile);
  const forgetRecent = useApp((s) => s.forgetRecent);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void quickStart(url);
  };

  return (
    <main className="h-full overflow-y-auto">
      <div className="mx-auto max-w-[1080px] px-10 pt-24 pb-16">
        <Logo />
        <p className="mt-5 max-w-[760px] text-lg text-muted">
          Crawl a website the way a search engine does, scripts included, and see what needs fixing.
        </p>

        <form onSubmit={submit} className="mt-10">
          <label htmlFor="start-url" className="mb-2 block text-sm text-muted">
            Website to crawl
          </label>
          <div className="flex gap-3">
            <TextInput
              id="start-url"
              mono
              className="h-12 min-w-0 flex-1 text-base"
              placeholder="https://example.com"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              autoFocus
            />
            <Button type="submit" variant="primary" className="h-12 px-6 text-base" disabled={busy}>
              <Play className="size-4" aria-hidden /> Start crawl
            </Button>
            <Button className="h-12 px-5 text-base" onClick={() => void configure(url)} disabled={busy}>
              <SlidersHorizontal className="size-4" aria-hidden /> Configure
            </Button>
          </div>
          <p className="mt-3 text-sm text-muted">{active ? profileSummary(active.name, active.config) : " "}</p>
          {active?.note ? <p className="mt-1 text-xs text-warn">{active.note}</p> : null}
        </form>

        <Notice />

        <section className="mt-14">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="font-heading text-base font-semibold">Recent crawls</h2>
            <Button onClick={() => void openFile()} disabled={busy}>
              <FolderOpen className="size-4" aria-hidden /> Open crawl file
            </Button>
          </div>
          {recent.length === 0 ? (
            <EmptyState mood="calm" title="No crawls yet">
              Crawls you start or open appear here. Crawl files are saved in {info?.data_dir ?? "your documents folder"}
              .
            </EmptyState>
          ) : (
            <ul className="overflow-hidden rounded-lg border border-border bg-surface">
              {recent.map((r) => (
                <li key={r.path} className="group flex items-center border-b border-raised last:border-b-0">
                  <button
                    type="button"
                    className={cx(
                      "grid min-w-0 flex-1 grid-cols-[24px_minmax(0,2fr)_minmax(0,1.6fr)_120px_130px] items-center gap-4 px-5 py-3.5 text-left hover:bg-raised disabled:cursor-not-allowed",
                      r.missing && "opacity-50",
                    )}
                    disabled={busy || r.missing}
                    title={r.missing ? "This file no longer exists" : r.path}
                    onClick={() => void openFile(r.path)}
                  >
                    <File className="size-4 text-muted" aria-hidden />
                    <span className="truncate font-mono text-sm">{r.name}</span>
                    <span className="truncate text-sm text-muted">{hostOf(r.start_url)}</span>
                    <span className="font-mono text-sm text-muted">{count(r.urls)} URLs</span>
                    <span className="text-right text-sm text-muted">{when(r.opened_at)}</span>
                  </button>
                  <button
                    type="button"
                    className="mr-2 rounded p-1.5 text-muted opacity-0 group-hover:opacity-100 hover:bg-selected hover:text-text focus:opacity-100"
                    aria-label={`Remove ${r.name} from recent crawls`}
                    title="Remove from this list (the file stays)"
                    onClick={() => void forgetRecent(r.path)}
                  >
                    <X className="size-4" aria-hidden />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>

        <footer className="mt-12 flex gap-8 text-xs text-muted">
          <span>Version {info?.version ?? ""}</span>
          <span>{info?.licence ?? brand.licence}</span>
          <span>Everything stays on this computer</span>
        </footer>
      </div>
    </main>
  );
}
