// SPDX-License-Identifier: Apache-2.0
import { Download, KeyRound, Pause, Play, Square, X } from "lucide-react";
import { useEffect, useState } from "react";
import { Logo } from "../components/Logo";
import { Button } from "../components/ui";
import { brand } from "../generated/brand";
import { count } from "../lib/format";
import { areaRegistry } from "../shell/areas";
import { CRAWLER_AREA_ID } from "../shell/crawlerArea";
import { useOpenAreaId } from "../shell/useOpenArea";
import { useApp } from "../store/context";
import { ExportDialog } from "./ExportDialog";

/** The logo is the way home: it closes the crawl, like the Close button, and shows the start screen. */
function HomeLogo({ onHome, disabled }: { onHome: () => void; disabled: boolean }) {
  return (
    <button
      type="button"
      title="Close this crawl and go to the start screen"
      aria-label={`${brand.name}, close the crawl and go to the start screen`}
      className="rounded-md px-1 py-0.5 hover:bg-raised disabled:cursor-not-allowed disabled:opacity-50"
      onClick={onHome}
      disabled={disabled}
    >
      <Logo size="sm" />
    </button>
  );
}

export function TopBar() {
  const crawl = useApp((s) => s.crawl);
  const pause = useApp((s) => s.pause);
  const resume = useApp((s) => s.resume);
  const stop = useApp((s) => s.stop);
  const closeCrawl = useApp((s) => s.closeCrawl);
  const busy = useApp((s) => s.busy);
  const exporting = useApp((s) => s.dialog === "export");
  const setDialog = useApp((s) => s.setDialog);
  const setExporting = (v: boolean) => setDialog(v ? "export" : null);
  // Stop waits for the analysis pass; one click is enough.
  const [stopping, setStopping] = useState(false);
  const areaId = useOpenAreaId();
  const inCrawler = areaId === CRAWLER_AREA_ID;
  const state = crawl?.state;
  // biome-ignore lint/correctness/useExhaustiveDependencies: a state change ends the wait for Stop
  useEffect(() => setStopping(false), [state]);
  if (!crawl) return null;
  // The crawl controls belong to the Crawler area; another area has the logo and its own items.
  if (!inCrawler) {
    const Slot = areaRegistry.get(areaId)?.topBar;
    return (
      <header className="flex h-14 items-center gap-4 border-b border-border bg-surface px-4">
        <HomeLogo onHome={() => void closeCrawl()} disabled={busy} />
        <div className="ml-auto flex min-w-0 items-center gap-3">{Slot ? <Slot /> : null}</div>
      </header>
    );
  }
  const c = crawl.counters;
  const fetched = c.done + c.failed;
  const found = Math.max(c.discovered - c.skipped, fetched);
  const share = found > 0 ? Math.min(1, fetched / found) : 0;
  const running = state === "running";
  const canResume = !crawl.read_only && (state === "paused" || state === "idle");
  const canStop = !crawl.read_only && (running || state === "paused" || state === "pausing");

  return (
    <header className="flex h-14 items-center gap-4 border-b border-border bg-surface px-4">
      <HomeLogo onHome={() => void closeCrawl()} disabled={busy} />
      <div className="ml-6 flex min-w-0 flex-1 items-center gap-3">
        <span className="text-sm text-muted">Start URL</span>
        <span
          data-selectable
          className="min-w-0 flex-1 truncate rounded-md border border-border bg-bg px-3 py-1.5 font-mono text-sm"
          title={crawl.start_url}
        >
          {crawl.start_url ?? ""}
        </span>
      </div>
      {running ? (
        <Button onClick={() => void pause()}>
          <Pause className="size-4" aria-hidden /> Pause
        </Button>
      ) : (
        <Button onClick={() => void resume()} disabled={!canResume}>
          <Play className="size-4" aria-hidden /> {state === "idle" ? "Resume" : "Continue"}
        </Button>
      )}
      <Button
        onClick={() => {
          setStopping(true);
          void stop();
        }}
        disabled={!canStop || stopping}
      >
        <Square className="size-4" aria-hidden /> Stop
      </Button>
      <div className="w-56">
        <div className="flex justify-between text-xs">
          <span className="font-medium">{count(fetched)} crawled</span>
          <span className="text-muted">of about {count(found)} found</span>
        </div>
        <div
          className="mt-1.5 h-1.5 rounded-full bg-raised"
          role="progressbar"
          aria-label="Crawl progress"
          aria-valuenow={Math.round(share * 100)}
          aria-valuemin={0}
          aria-valuemax={100}
        >
          <div className="h-full rounded-full bg-accent" style={{ width: `${share * 100}%` }} />
        </div>
      </div>
      {canResume ? (
        <Button
          variant="ghost"
          aria-label="Credentials for this crawl"
          title="Passwords and secret headers are not saved: enter them again before resuming"
          onClick={() => setDialog("credentials")}
        >
          <KeyRound className="size-4" aria-hidden />
        </Button>
      ) : null}
      <Button onClick={() => setExporting(true)}>
        <Download className="size-4" aria-hidden /> Export
      </Button>
      <Button
        variant="ghost"
        aria-label="Close crawl"
        title="Close this crawl file"
        onClick={() => void closeCrawl()}
        disabled={busy}
      >
        <X className="size-4" aria-hidden />
      </Button>
      <ExportDialog open={exporting} onOpenChange={setExporting} />
    </header>
  );
}
