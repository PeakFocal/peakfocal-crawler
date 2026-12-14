// SPDX-License-Identifier: Apache-2.0

// Package render runs pages in a separate headless Chromium over the
// DevTools Protocol with chromedp (ADR 0003, handoff section 8).
//
// Provisioner resolves the browser in the order of handoff section 8: a
// configured path, an installed Chrome, Chromium or Edge, a managed
// chrome-headless-shell in the cache, and a download from Chrome for
// Testing that needs consent.
//
// Pool is the Renderer: one browser process, a fixed number of tabs, a
// fresh browser context per page, the wait strategy of section 8 (load
// event, then at most two requests in flight for the idle time, capped
// after load, with a hard timeout), a mobile or desktop viewport, and
// request interception through the Fetch domain. Every request the page
// makes passes the resource-type filter (images, fonts and media are
// skipped by default), the network policy and robots.txt. The browser
// connects only through a local proxy that dials through the policy and
// accepts only hosts of requests interception let through, so the browser
// makes no connection of its own and, under the strict policy, a host
// name resolving to an internal address cannot be reached either. The page's own document is served
// from the bytes the crawler already fetched.
//
// Process lifetime, per operating system. The browser is driven over its
// DevTools pipe (--remote-debugging-pipe, chromedp's default).
//
// On Linux the browser shuts down when the pipe closes, which happens
// when the crawler exits for any reason, SIGKILL included; chromedp also
// sets PR_SET_PDEATHSIG to SIGKILL. This was observed with Pdeathsig
// disabled.
//
// On macOS, Chrome 158 does not exit when the pipe closes: its tabs go,
// but the main process and its gpu, network and storage helpers keep
// running under launchd (observed on a MacBook, still alive after 60
// seconds). So each browser start also starts a guard (startGuard): a
// separate process, in its own session, that waits on a pipe only the
// crawler holds and, when the crawler dies or stops the browser, kills
// every process started with the browser's throwaway profile. The next
// Start does the same for the profiles of crawlers that died without a
// guard. On Windows the pipe is relied on, and the kill test does not run
// there.
//
// Close (and cancelling the context given to Start) kills the process;
// on Linux and macOS it then kills any helper still started with the
// throwaway profile. Profiles left by a killed crawler are removed by the
// next Start. Tests behind the "chrome" build tag check stop, cancel and
// SIGKILL of the CLI.
package render
