// SPDX-License-Identifier: Apache-2.0
// Copies a prompt for a coding assistant (Claude Code, ChatGPT) to paste
// together with the exported crawl report. The text is built in Go from the
// crawl, so the screens and any other interface give the same prompt.

import { ClipboardCopy } from "lucide-react";
import { Button } from "../components/ui";
import { errorText } from "../store/app";
import { useApi, useApp } from "../store/context";

export function CopyPromptButton({ variant }: { variant?: "primary" | "secondary" | "ghost" }) {
  const api = useApi();
  const crawlId = useApp((s) => s.crawl?.id ?? null);
  const setNotice = useApp((s) => s.setNotice);
  const copy = async () => {
    if (!crawlId) return;
    try {
      await api.copyText(await api.fixPrompt(crawlId));
      setNotice({
        tone: "info",
        text: "Copied the prompt. Paste it into Claude Code or ChatGPT and attach the exported report (HTML or Markdown).",
      });
    } catch (e) {
      setNotice({ tone: "error", text: errorText(e) });
    }
  };
  return (
    <Button
      variant={variant}
      title="Copy a prompt to paste into Claude Code or ChatGPT together with the exported report"
      onClick={() => void copy()}
    >
      <ClipboardCopy className="size-4" aria-hidden /> Copy AI prompt
    </Button>
  );
}
