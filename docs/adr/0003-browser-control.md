# ADR 0003: Browser control

Status: Accepted (handoff section 3, 20 Nov 2026)

## Decision

chromedp, driving headless Chromium over the DevTools Protocol

## Reason

Pure Go, actively maintained. Not Playwright (the Go port needs a bundled Node.js driver) and not Rod (no tagged release since v0.116.2).

## Consequences

Do not reopen without a concrete blocker. Phase 0 may add consequences and links to code as the decision is applied.
