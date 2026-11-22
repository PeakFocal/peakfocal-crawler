// SPDX-License-Identifier: Apache-2.0
// Exporting the crawl report (Markdown or HTML) from a screen: the Report
// preview and the Overview share it, so both write the same files.

import type { ExportFormat } from "../api/types";
import { errorText } from "../store/app";
import { useApi, useApp } from "../store/context";

export function useReportExport(includeAssessments = false) {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const setNotice = useApp((s) => s.setNotice);
  return async (format: ExportFormat, ext: string) => {
    if (!crawlId) return;
    try {
      const path = await api.pickSavePath("Export the crawl report", `${crawlId}-report${ext}`);
      if (!path) return;
      await api.startExport({
        crawl_id: crawlId,
        format,
        path,
        overwrite: true,
        include_assessments: includeAssessments,
        grid: { crawl_id: crawlId, section: "all", offset: 0, limit: 0 },
      });
    } catch (e) {
      setNotice({ tone: "error", text: errorText(e) });
    }
  };
}
