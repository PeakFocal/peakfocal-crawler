// SPDX-License-Identifier: Apache-2.0
import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useEffect, useState } from "react";
import type { ExportFormatInfo } from "../api/types";
import { Button } from "../components/ui";
import { errorText } from "../store/app";
import { useApi, useApp, useGridStore } from "../store/context";

export function ExportDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const api = useApi();
  const grid = useGridStore();
  const crawl = useApp((s) => s.crawl);
  const setNotice = useApp((s) => s.setNotice);
  const [formats, setFormats] = useState<ExportFormatInfo[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (open && formats.length === 0) api.exportFormats().then(setFormats, (e: unknown) => setError(errorText(e)));
  }, [open, formats.length, api]);

  const run = async (f: ExportFormatInfo) => {
    if (!crawl) return;
    setError(null);
    try {
      const sec = grid.getState().section();
      const base = `${crawl.id}${f.scoped && sec ? `-${sec.id}` : ""}`;
      const path = f.directory
        ? await api.pickDirectory("Choose a folder for the Markdown corpus")
        : await api.pickSavePath("Export", `${base}${f.ext ?? ""}`);
      if (!path) return;
      const g = grid.getState();
      await api.startExport({
        crawl_id: crawl.id,
        format: f.format,
        path,
        overwrite: !f.directory,
        grid: {
          crawl_id: crawl.id,
          section: g.sectionId,
          type_filter: sec?.type_filters ? g.typeFilter : "",
          search: g.search,
          sort: g.sort,
          fields: sec ? (g.chosen[sec.id] ?? []) : [],
          offset: 0,
          limit: 0,
        },
      });
      onOpenChange(false);
      setNotice(null);
    } catch (e) {
      setError(errorText(e));
    }
  };

  const sec = grid.getState().section();
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content className="fixed top-1/2 left-1/2 z-50 w-[480px] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-surface p-6 shadow-2xl">
          <div className="flex items-start justify-between">
            <Dialog.Title className="font-heading text-lg font-semibold">Export</Dialog.Title>
            <Dialog.Close className="text-muted hover:text-text" aria-label="Close">
              <X className="size-4" aria-hidden />
            </Dialog.Close>
          </div>
          <Dialog.Description className="mt-1 text-sm text-muted">
            The current view is {sec?.label.toLowerCase() ?? "the URL list"} with its filters and sort. Files are
            written on this computer only.
          </Dialog.Description>
          <ul className="mt-4 space-y-1.5">
            {formats.map((f) => (
              <li key={f.format}>
                <Button className="w-full justify-start" onClick={() => void run(f)}>
                  {f.label}
                </Button>
              </li>
            ))}
          </ul>
          {error ? (
            <p role="alert" className="mt-3 text-sm text-error">
              {error}
            </p>
          ) : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
