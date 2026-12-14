// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/domdebugger"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Pool renders pages in one headless browser process with up to Tabs
// pages at once, each in a fresh browser context (handoff section 8). The
// browser lives as long as the context given to Start, or until Close:
// cancelling that context kills it.
//
// No browser process outlives the crawler: the browser is driven over its
// DevTools pipe (--remote-debugging-pipe), and on Linux Chromium exits
// when the pipe closes, which happens when this process exits for any
// reason, SIGKILL included; chromedp also gives it PR_SET_PDEATHSIG
// (SIGKILL). Chrome on macOS does not exit then, so a guard process kills
// it when this one dies (doc.go). Close kills any helper process still
// using the throwaway profile. A profile left by a killed crawler is
// removed by the next Start.
type Pool struct {
	opts   Options
	sem    chan struct{}
	parent context.Context

	mu            sync.Mutex
	allocCancel   context.CancelFunc
	browserCtx    context.Context
	browserCancel context.CancelFunc
	profile       string
	stopGuard     func() // ends the process that kills the browser if this one dies
	version       string
	// proxy is set by Start and never changed, so event handlers may
	// read it without the lock; closeProxy closes it once.
	proxy      *policyProxy
	closeProxy sync.Once
	closed     bool
	starts     []time.Time
}

var _ Renderer = (*Pool)(nil)

// maxStarts bounds browser starts within startWindow: a browser that
// keeps crashing ends rendering instead of being started over and over,
// while a rare crash in a long crawl is recovered from.
const (
	maxStarts   = 3
	startWindow = 10 * time.Minute
)

// Start launches the browser. Cancelling ctx kills it.
func Start(ctx context.Context, opts Options) (*Pool, error) {
	opts = opts.withDefaults()
	if opts.BrowserPath == "" {
		return nil, fmt.Errorf("render: %w", ErrNoBrowser)
	}
	if opts.Policy == nil {
		return nil, errors.New("render: a network policy is required")
	}
	if n := sweepStaleProfiles(opts.TempDir); n > 0 {
		opts.Logger.Info("removed browser profiles left by killed crawls", "count", n)
	}
	p := &Pool{opts: opts, sem: make(chan struct{}, opts.Tabs), parent: ctx}
	px, err := startProxy(opts.Policy, opts.Logger)
	if err != nil {
		return nil, err
	}
	p.proxy = px
	p.mu.Lock()
	err = p.launchLocked(false)
	p.mu.Unlock()
	if err != nil {
		_ = p.Close()
		return nil, err
	}
	return p, nil
}

// execOptions builds the browser command line. --no-sandbox is set to an
// explicit value, because chromedp adds it on its own when running as
// root unless the flag is present.
func (p *Pool) execOptions(profile string) []chromedp.ExecAllocatorOption {
	o := p.opts
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(o.BrowserPath),
		chromedp.UserDataDir(profile),
		chromedp.Flag("no-sandbox", o.NoSandbox),
		chromedp.WindowSize(int(o.Viewport.Width), int(o.Viewport.Height)),
		// Keep cross-site frames in the page's process so request
		// interception sees their requests too, and turn off features
		// that make the browser contact its vendor (no calls home,
		// handoff section 12).
		chromedp.Flag("disable-features", "Translate,BlinkGenPropertyTrees,IsolateOrigins,site-per-process,"+
			"OptimizationHints,MediaRouter,DialMediaRouteProvider,AutofillServerCommunication,"+
			"CertificateTransparencyComponentUpdater,InterestFeedContentSuggestions,PrivacySandboxSettings4"),
		chromedp.Flag("disable-site-isolation-trials", true),
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-component-extensions-with-background-pages", true),
		chromedp.Flag("disable-domain-reliability", true),
		chromedp.Flag("disable-search-engine-choice-screen", true),
		chromedp.Flag("no-pings", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("disable-gpu", true),
	)
	if o.insecureTLS {
		opts = append(opts, chromedp.Flag("ignore-certificate-errors", true))
	}
	if p.proxy != nil {
		opts = append(opts,
			chromedp.Flag("proxy-server", p.proxy.URL()),
			// Send loopback traffic through the proxy too.
			chromedp.Flag("proxy-bypass-list", "<-loopback>"),
			chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
			chromedp.Flag("dns-prefetch-disable", true),
		)
	}
	return opts
}

// launchLocked starts the browser; restart marks a start after a crash,
// which counts toward maxStarts.
func (p *Pool) launchLocked(restart bool) error {
	if restart {
		now := time.Now()
		recent := p.starts[:0]
		for _, s := range p.starts {
			if now.Sub(s) < startWindow {
				recent = append(recent, s)
			}
		}
		p.starts = recent
		if len(p.starts) >= maxStarts {
			return fmt.Errorf("render: the browser stopped %d times within %s", maxStarts+1, startWindow)
		}
		p.starts = append(p.starts, now)
	}
	profile, err := newProfileDir(p.opts.TempDir)
	if err != nil {
		return err
	}
	stopGuard := guardBrowser(profile, p.opts.Logger)
	allocCtx, allocCancel := chromedp.NewExecAllocator(p.parent, p.execOptions(profile)...)
	bctx, bcancel := chromedp.NewContext(allocCtx)
	if err := chromedp.Do(bctx); err != nil {
		bcancel()
		allocCancel()
		removeProfile(profile)
		stopGuard()
		return fmt.Errorf("start browser %s: %w", p.opts.BrowserPath, err)
	}
	v, err := chromedp.CallBrowser(bctx, browser.GetVersion, cdp.Empty{})
	if err == nil {
		p.version = v.Product
	}
	p.allocCancel, p.browserCtx, p.browserCancel, p.profile, p.stopGuard = allocCancel, bctx, bcancel, profile, stopGuard
	return nil
}

func removeProfile(dir string) {
	killProfileProcesses(dir)
	_ = os.RemoveAll(dir)
}

// shutdownLocked closes the browser gracefully (3 s at most), then kills
// it and removes its profile.
func (p *Pool) shutdownLocked() {
	if p.browserCtx == nil {
		return
	}
	if p.browserCtx.Err() == nil {
		tctx, cancel := context.WithTimeout(p.browserCtx, 3*time.Second)
		_ = chromedp.Cancel(tctx)
		cancel()
	}
	p.browserCancel()
	p.allocCancel() // cancels the allocator and waits for the process
	removeProfile(p.profile)
	p.stopGuard()
	p.browserCtx, p.browserCancel, p.allocCancel, p.profile, p.stopGuard = nil, nil, nil, "", nil
}

// browser returns the running browser, starting it again after a crash.
func (p *Pool) browser() (context.Context, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, "", errors.New("render: pool closed")
	}
	if p.browserCtx != nil && p.browserCtx.Err() == nil {
		return p.browserCtx, p.version, nil
	}
	if err := p.parent.Err(); err != nil {
		return nil, "", fmt.Errorf("render: %w", err)
	}
	p.shutdownLocked()
	p.opts.Logger.Warn("browser stopped unexpectedly; starting it again")
	if err := p.launchLocked(true); err != nil {
		return nil, "", err
	}
	return p.browserCtx, p.version, nil
}

// Close stops the browser and removes its profile. It is safe to call
// more than once.
func (p *Pool) Close() error {
	p.mu.Lock()
	p.closed = true
	p.shutdownLocked()
	p.mu.Unlock()
	var err error
	if p.proxy != nil {
		p.closeProxy.Do(func() { err = p.proxy.Close() })
	}
	return err
}

// BrowserVersion returns the product string of the running browser.
func (p *Pool) BrowserVersion() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.version
}

// Render implements Renderer. It waits for a free tab, which is the pool's
// back-pressure on the crawler's workers.
func (p *Pool) Render(ctx context.Context, req Request) (Result, error) {
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return Result{}, fmt.Errorf("render: %w", ctx.Err())
	}
	defer func() { <-p.sem }()
	bctx, version, err := p.browser()
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("render: %w", ctx.Err())
		}
		return Result{Status: StatusFailed, Error: err.Error(), StartedAt: time.Now(), Viewport: p.opts.Viewport.Name}, nil
	}
	res := p.render(ctx, bctx, req)
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("render: %w", ctx.Err())
	}
	res.BrowserVersion, res.Viewport = version, p.opts.Viewport.Name
	return res, nil
}

// pageState collects what the events of one page report.
type pageState struct {
	mu            sync.Mutex
	navStarted    bool
	loadAt        time.Time
	inflight      map[network.RequestID]bool
	urls          map[network.RequestID]string
	handled       map[network.RequestID]bool
	mainServed    bool
	console       []ConsoleEntry
	consoleErrors int
	requests      []RequestEntry
	failed        int
	blocked       int
}

func newPageState() *pageState {
	return &pageState{inflight: map[network.RequestID]bool{}, urls: map[network.RequestID]string{},
		handled: map[network.RequestID]bool{}}
}

func clip(s string) string {
	if len(s) > maxEntryText {
		return s[:maxEntryText] + "…"
	}
	return s
}

func (s *pageState) addRequest(e RequestEntry) {
	switch e.Outcome {
	case OutcomeFailed:
		s.failed++
	case OutcomeBlocked:
		s.blocked++
	}
	if len(s.requests) < maxRequestEntries {
		e.URL = clip(e.URL)
		s.requests = append(s.requests, e)
	}
}

func (s *pageState) addConsole(e ConsoleEntry, isError bool) {
	if isError {
		s.consoleErrors++
	}
	if len(s.console) < maxConsoleEntries {
		e.Text, e.URL = clip(e.Text), clip(e.URL)
		s.console = append(s.console, e)
	}
}

func (s *pageState) inflightCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.inflight)
}

func (s *pageState) loaded() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadAt
}

// sameDocument reports whether two URLs name the same document (the
// fragment is ignored).
func sameDocument(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	ua.Fragment, ua.RawFragment, ub.Fragment, ub.RawFragment = "", "", "", ""
	return ua.String() == ub.String()
}

// onEvent runs in the tab's message loop: it records and returns at once;
// paused requests are answered from their own goroutine.
func (p *Pool) onEvent(tabCtx context.Context, st *pageState, req Request, ev any) {
	switch e := ev.(type) {
	case *fetch.EventRequestPaused:
		go p.paused(tabCtx, st, e, req)
		return
	case *page.EventJavascriptDialogOpening:
		// A dialog would stall the page until the hard timeout: dismiss
		// it and note it.
		go func() {
			_, _ = chromedp.Call(tabCtx, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: false})
		}()
		st.mu.Lock()
		st.addConsole(ConsoleEntry{Type: "dialog", Text: string(e.Type) + ": " + e.Message, URL: e.URL}, false)
		st.mu.Unlock()
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	switch e := ev.(type) {
	case *network.EventRequestWillBeSent:
		st.inflight[e.RequestID] = true
		if e.Request != nil {
			st.urls[e.RequestID] = e.Request.URL
		}
	case *network.EventLoadingFinished:
		delete(st.inflight, e.RequestID)
	case *network.EventLoadingFailed:
		delete(st.inflight, e.RequestID)
		if e.Canceled || st.handled[e.RequestID] {
			return
		}
		u := st.urls[e.RequestID]
		entry := RequestEntry{URL: u, Type: string(e.Type), Outcome: OutcomeFailed, Reason: e.ErrorText}
		if p.proxy != nil && u != "" {
			if pu, err := url.Parse(u); err == nil {
				hp := withPort(pu.Host, pu.Scheme)
				switch {
				case p.proxy.wasRefused(hp):
					entry.Outcome, entry.Reason = OutcomeBlocked, ReasonNetworkPolicy+": address refused by the strict policy"
				case p.proxy.wasUnapproved(hp):
					entry.Outcome, entry.Reason = OutcomeBlocked, ReasonNotIntercepted
				}
			}
		}
		st.addRequest(entry)
	case *network.EventResponseReceived:
		if e.Response == nil || e.Response.Status < 400 {
			return
		}
		if e.Type == network.ResourceTypeDocument && sameDocument(e.Response.URL, req.URL) {
			return
		}
		st.addRequest(RequestEntry{URL: e.Response.URL, Type: string(e.Type), Outcome: OutcomeFailed, Status: int(e.Response.Status)})
	case *page.EventLoadEventFired:
		if st.navStarted && st.loadAt.IsZero() {
			st.loadAt = time.Now()
		}
	case *runtime.EventConsoleAPICalled:
		ce := ConsoleEntry{Type: string(e.Type), Text: consoleText(e.Args)}
		if e.StackTrace != nil && len(e.StackTrace.CallFrames) > 0 && e.StackTrace.CallFrames[0] != nil {
			ce.URL, ce.Line = e.StackTrace.CallFrames[0].URL, e.StackTrace.CallFrames[0].LineNumber+1
		}
		st.addConsole(ce, e.Type == runtime.ConsoleAPICalledTypeError || e.Type == runtime.ConsoleAPICalledTypeAssert)
	case *runtime.EventExceptionThrown:
		if d := e.ExceptionDetails; d != nil {
			text := d.Text
			if d.Exception != nil && d.Exception.Description != "" {
				text = strings.TrimSpace(text + " " + d.Exception.Description)
			}
			st.addConsole(ConsoleEntry{Type: "exception", Text: text, URL: d.URL, Line: d.LineNumber + 1}, true)
		}
	}
}

func consoleText(args []*runtime.RemoteObject) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		if a == nil {
			continue
		}
		switch {
		case len(a.Value) > 0:
			var s string
			if json.Unmarshal([]byte(a.Value), &s) == nil {
				parts = append(parts, s)
			} else {
				parts = append(parts, string(a.Value))
			}
		case a.Description != "":
			parts = append(parts, a.Description)
		default:
			parts = append(parts, string(a.Type))
		}
	}
	return strings.Join(parts, " ")
}

// paused answers one intercepted request: the page's own document is
// served from the raw response; other requests pass the resource-type,
// network-policy and robots.txt checks or fail as blocked.
func (p *Pool) paused(ctx context.Context, st *pageState, ev *fetch.EventRequestPaused, req Request) {
	if ev.Request == nil {
		return
	}
	raw := ev.Request.URL
	if ev.ResourceType == network.ResourceTypeDocument && ev.RedirectedRequestID == "" && req.Body != nil {
		// The page's own navigation: the first document request of the
		// main frame (whose id is the target id), or one for the page's
		// URL in case the browser writes the frame differently.
		mainFrame := false
		if c := chromedp.FromContext(ctx); c != nil && c.Target != nil {
			mainFrame = string(ev.FrameID) == string(c.Target.TargetID)
		}
		st.mu.Lock()
		serve := !st.mainServed && (mainFrame || sameDocument(raw, req.URL))
		if serve {
			st.mainServed = true
		}
		st.mu.Unlock()
		if serve {
			// The crawler fetched this document under the policy, so
			// the page's own host is approved for what the page loads
			// outside interception (a WebSocket to the same host).
			if pu, err := url.Parse(req.URL); err == nil && p.proxy != nil {
				p.proxy.approve(withPort(pu.Host, pu.Scheme))
			}
			status := req.Status
			if status == 0 {
				status = http.StatusOK
			}
			if _, err := chromedp.Call(ctx, fetch.FulfillRequest, fetch.FulfillRequestParams{RequestID: ev.RequestID,
				ResponseCode: int64(status), ResponseHeaders: documentHeaders(req.Header), Body: req.Body}); err != nil {
				p.opts.Logger.Debug("fulfil document", "url", raw, "err", err)
			}
			return
		}
	}
	u, perr := url.Parse(raw)
	outcome, reason := p.decide(ctx, ev.ResourceType, u, perr)
	if outcome == "" {
		if p.proxy != nil && u != nil && (u.Scheme == "http" || u.Scheme == "https") {
			p.proxy.approve(withPort(u.Host, u.Scheme))
		}
		if _, err := chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: ev.RequestID}); err != nil {
			p.opts.Logger.Debug("continue request", "url", raw, "err", err)
		}
		return
	}
	id := network.RequestID(ev.RequestID)
	if ev.NetworkID != "" {
		id = ev.NetworkID
	}
	st.mu.Lock()
	st.handled[id] = true
	st.addRequest(RequestEntry{URL: raw, Type: string(ev.ResourceType), Outcome: outcome, Reason: reason})
	st.mu.Unlock()
	if _, err := chromedp.Call(ctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: ev.RequestID,
		ErrorReason: network.ErrorReasonBlockedByClient}); err != nil {
		p.opts.Logger.Debug("fail request", "url", raw, "err", err)
	}
}

// decide returns how a subresource request is treated: "" to let it
// through, or OutcomeSkipped or OutcomeBlocked with a reason.
func (p *Pool) decide(ctx context.Context, typ network.ResourceType, u *url.URL, perr error) (string, string) {
	if perr != nil {
		return OutcomeBlocked, ReasonNetworkPolicy + ": unparsable URL"
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", ""
	}
	if typ == network.ResourceTypeOther && strings.HasSuffix(u.Path, "/favicon.ico") {
		// The browser asks for a favicon in every fresh context; it is
		// not part of the page and would cost the site a request per
		// page.
		return OutcomeSkipped, ReasonResourceType
	}
	if p.opts.BlockMedia {
		switch typ {
		case network.ResourceTypeImage, network.ResourceTypeMedia, network.ResourceTypeFont:
			return OutcomeSkipped, ReasonResourceType
		}
	}
	if err := p.opts.Policy.CheckURL(u); err != nil {
		return OutcomeBlocked, ReasonNetworkPolicy + ": " + err.Error()
	}
	if p.opts.Allow != nil {
		if ok, line := p.opts.Allow(ctx, u); !ok {
			return OutcomeBlocked, ReasonRobots + ": " + line
		}
	}
	return "", ""
}

// documentHeaders turns the raw response's headers into the headers the
// browser gets with the stored body: the body is already decoded to
// UTF-8, so the charset is set to utf-8 and length and encoding headers
// are dropped.
func documentHeaders(h http.Header) []*fetch.HeaderEntry {
	var out []*fetch.HeaderEntry
	ctype := "text/html; charset=utf-8"
	for k, vs := range h {
		switch http.CanonicalHeaderKey(k) {
		case "Content-Length", "Content-Encoding", "Transfer-Encoding", "Connection", "Keep-Alive":
			continue
		case "Content-Type":
			if len(vs) > 0 {
				if mt, _, err := mime.ParseMediaType(vs[0]); err == nil {
					ctype = mt + "; charset=utf-8"
				}
			}
			continue
		}
		for _, v := range vs {
			out = append(out, &fetch.HeaderEntry{Name: k, Value: v})
		}
	}
	return append(out, &fetch.HeaderEntry{Name: "Content-Type", Value: ctype})
}

type snapshot struct {
	HTML string `json:"html"`
	URL  string `json:"url"`
}

const snapshotJS = `(() => {
  const d = document.doctype;
  let dt = "";
  if (d) {
    dt = "<!DOCTYPE " + d.name + (d.publicId ? ' PUBLIC "' + d.publicId + '"' : "") + (d.systemId ? ' "' + d.systemId + '"' : "") + ">\n";
  }
  return {html: dt + document.documentElement.outerHTML, url: location.href};
})()`

// render runs one page in a fresh browser context.
func (p *Pool) render(ctx, bctx context.Context, req Request) Result {
	start := time.Now()
	res := Result{StartedAt: start}
	fail := func(status, msg string) Result {
		res.Status, res.Error, res.TotalMS = status, msg, time.Since(start).Milliseconds()
		return res
	}
	tabCtx, cancelTab := chromedp.NewContext(bctx, chromedp.WithNewBrowserContext())
	defer cancelTab()
	stop := context.AfterFunc(ctx, cancelTab)
	defer stop()
	st := newPageState()
	if err := chromedp.Listen(tabCtx, func(ev any) { p.onEvent(tabCtx, st, req, ev) }); err != nil {
		return fail(StatusFailed, "open tab: "+err.Error())
	}
	hard, cancelHard := context.WithDeadline(tabCtx, start.Add(p.opts.Timeout))
	defer cancelHard()
	timedOut := func(err error) Result {
		if errors.Is(hard.Err(), context.DeadlineExceeded) {
			return fail(StatusTimeout, fmt.Sprintf("page did not finish rendering within %s", p.opts.Timeout))
		}
		return fail(StatusFailed, err.Error())
	}
	if err := p.setup(hard); err != nil {
		return timedOut(fmt.Errorf("set up tab: %w", err))
	}
	st.mu.Lock()
	st.navStarted = true
	st.mu.Unlock()
	nav, err := chromedp.Call(hard, page.Navigate, page.NavigateParams{URL: req.URL})
	if err != nil {
		return timedOut(fmt.Errorf("navigate: %w", err))
	}
	if nav.ErrorText != "" {
		return fail(StatusFailed, "navigation failed: "+nav.ErrorText)
	}
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for st.loaded().IsZero() {
		select {
		case <-hard.Done():
			return timedOut(hard.Err())
		case <-tick.C:
		}
	}
	loadAt := st.loaded()
	res.LoadMS = loadAt.Sub(start).Milliseconds()
	w := idleWaiter{idle: p.opts.IdleWait, waitCap: p.opts.WaitCap}
	for {
		done, capped := w.settled(time.Now(), loadAt, st.inflightCount())
		if done {
			res.IdleCapped = capped
			break
		}
		select {
		case <-hard.Done():
			return timedOut(hard.Err())
		case <-tick.C:
		}
	}
	snap, err := chromedp.Run(hard, chromedp.Evaluate[snapshot](snapshotJS))
	if err != nil {
		return timedOut(fmt.Errorf("read the rendered DOM: %w", err))
	}
	res.HTML, res.FinalURL = snap.HTML, snap.URL
	res.AXTree = p.axTree(hard)
	if p.opts.Screenshot {
		if shot, err := chromedp.Call(hard, page.CaptureScreenshot, page.CaptureScreenshotParams{Format: page.CaptureScreenshotFormatPng}); err == nil {
			res.Screenshot = shot.Data
		}
	}
	st.mu.Lock()
	res.Console, res.ConsoleErrors = st.console, st.consoleErrors
	res.Requests, res.FailedRequests, res.BlockedRequests = st.requests, st.failed, st.blocked
	st.mu.Unlock()
	res.Status, res.TotalMS = StatusOK, time.Since(start).Milliseconds()
	return res
}

// setup enables the domains, the viewport, the user agent and request
// interception for a new tab.
func (p *Pool) setup(ctx context.Context) error {
	vp := p.opts.Viewport
	scale := 1.0
	if vp.Mobile {
		scale = 2.625
	}
	if _, err := chromedp.Call(ctx, network.Enable, network.EnableParams{}); err != nil {
		return err
	}
	if _, err := chromedp.Call(ctx, page.Enable, page.EnableParams{}); err != nil {
		return err
	}
	// Service workers fetch from their own target, out of reach of the
	// page's interception: bypass them so every request is checked.
	if _, err := chromedp.Call(ctx, network.SetBypassServiceWorker, network.SetBypassServiceWorkerParams{Bypass: true}); err != nil {
		return err
	}
	if _, err := chromedp.Call(ctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
		Width: vp.Width, Height: vp.Height, DeviceScaleFactor: scale, Mobile: vp.Mobile}); err != nil {
		return err
	}
	if vp.Mobile {
		if _, err := chromedp.Call(ctx, emulation.SetTouchEmulationEnabled, emulation.SetTouchEmulationEnabledParams{Enabled: true}); err != nil {
			return err
		}
	}
	if p.opts.UserAgent != "" {
		if _, err := chromedp.Call(ctx, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: p.opts.UserAgent}); err != nil {
			return err
		}
	}
	_, err := chromedp.Call(ctx, fetch.Enable, fetch.EnableParams{
		Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}})
	return err
}

// axTree reads the accessibility tree and the click listeners; a failure
// leaves the tree empty rather than failing the render.
func (p *Pool) axTree(ctx context.Context) []byte {
	full, err := chromedp.Call(ctx, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	if err != nil {
		p.opts.Logger.Debug("accessibility tree", "err", err)
		return nil
	}
	var clicks []int64
	if doc, err := chromedp.Run(ctx, chromedp.Evaluate[*runtime.RemoteObject]("document")); err == nil && doc != nil && doc.ObjectID != "" {
		depth, pierce := int64(-1), true
		if ls, err := chromedp.Call(ctx, domdebugger.GetEventListeners, domdebugger.GetEventListenersParams{
			ObjectID: doc.ObjectID, Depth: &depth, Pierce: &pierce}); err == nil {
			for _, l := range ls.Listeners {
				if l != nil && l.Type == "click" && l.BackendNodeID != 0 {
					clicks = append(clicks, int64(l.BackendNodeID))
				}
			}
		}
	}
	b, err := json.Marshal(compactAXTree(full.Nodes, clicks, clickTags(ctx, clicks)))
	if err != nil {
		return nil
	}
	return b
}

// maxClickTags bounds the DOM lookups made to name click-listener nodes.
const maxClickTags = 500

// clickTags names the elements that have click listeners; a lookup that
// fails leaves the node unnamed.
func clickTags(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		if len(out) >= maxClickTags || ctx.Err() != nil {
			break
		}
		if _, ok := out[id]; ok {
			continue
		}
		res, err := chromedp.Call(ctx, dom.DescribeNode, dom.DescribeNodeParams{BackendNodeID: cdp.BackendNodeID(id)})
		if err != nil || res.Node == nil {
			continue
		}
		out[id] = res.Node.NodeName
	}
	return out
}
