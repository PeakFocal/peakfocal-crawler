// SPDX-License-Identifier: Apache-2.0

// Package render runs pages in a separate headless Chromium over the
// DevTools Protocol with chromedp (ADR 0003, handoff section 8).
//
// Phase 0 holds browser discovery (provisioning steps 1 and 2) and a spike,
// behind the "chrome" build tag, that renders one fixture page and checks
// no browser process survives. Phase 2 adds the render pool, the managed
// chrome-headless-shell download, request interception and capture.
package render
