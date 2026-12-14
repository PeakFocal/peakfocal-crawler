// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

// Statuses of a render (render_diag.status).
const (
	StatusOK      = "ok"
	StatusFailed  = "failed"
	StatusTimeout = "timeout"
)

// Outcomes of a subresource request in Result.Requests.
const (
	// OutcomeFailed: the request was made and failed (network error or an
	// HTTP status of 400 or more).
	OutcomeFailed = "failed"
	// OutcomeBlocked: the network policy or robots.txt refused the request.
	OutcomeBlocked = "blocked"
	// OutcomeSkipped: the resource type is not loaded by configuration
	// (images, fonts and media are blocked by default).
	OutcomeSkipped = "skipped"
)

// Block reasons.
const (
	ReasonNetworkPolicy = "network_policy"
	ReasonRobots        = "robots_txt"
	ReasonResourceType  = "resource_type"
	// ReasonNotIntercepted: the browser tried a connection that request
	// interception never saw (a WebSocket, a worker's request to a host
	// the page did not use), which the proxy refuses.
	ReasonNotIntercepted = "not_intercepted"
)

// Viewport is the emulated screen (handoff section 8: mobile 412 by 732
// by default, desktop as an option).
type Viewport struct {
	Name   string
	Width  int64
	Height int64
	Mobile bool
}

// MobileViewport is the default viewport.
func MobileViewport() Viewport {
	return Viewport{Name: "mobile", Width: 412, Height: 732, Mobile: true}
}

// DesktopViewport is the desktop option.
func DesktopViewport() Viewport { return Viewport{Name: "desktop", Width: 1366, Height: 768} }

// Allow decides whether a subresource may be requested under robots.txt.
// It returns false with the deciding line when the URL is disallowed.
type Allow func(ctx context.Context, u *url.URL) (bool, string)

// Options configure a Pool.
type Options struct {
	// BrowserPath is the browser binary (see Provisioner.Detect).
	BrowserPath string
	// Tabs is how many pages render at once (default 4).
	Tabs     int
	Viewport Viewport
	// BlockMedia skips images, fonts and media; CSS and scripts always load.
	BlockMedia bool
	// IdleWait is how long the network must stay quiet (at most
	// MaxIdleRequests in flight) after the load event; WaitCap caps waiting
	// after load; Timeout is the hard limit per page.
	IdleWait time.Duration
	WaitCap  time.Duration
	Timeout  time.Duration
	// NoSandbox passes --no-sandbox; only for CI running as root.
	NoSandbox bool
	// UserAgent overrides the browser's user agent when set.
	UserAgent string
	// Policy is consulted for every request the page makes. Under the
	// strict preset the browser also reaches the network only through a
	// local proxy that dials through the policy.
	Policy *netpolicy.Policy
	// Allow applies robots.txt to subresources; nil allows everything.
	Allow Allow
	// Screenshot captures a PNG of the viewport.
	Screenshot bool
	// TempDir holds the throwaway profile; empty means os.TempDir().
	TempDir string
	Logger  *slog.Logger

	// insecureTLS makes the browser accept any certificate; tests only
	// (their TLS servers use self-signed certificates).
	insecureTLS bool
}

// MaxIdleRequests is the in-flight request count that still counts as an
// idle network (handoff section 8).
const MaxIdleRequests = 2

func (o Options) withDefaults() Options {
	if o.Tabs <= 0 {
		o.Tabs = 4
	}
	if o.Viewport.Width == 0 {
		o.Viewport = MobileViewport()
	}
	if o.IdleWait <= 0 {
		o.IdleWait = 500 * time.Millisecond
	}
	if o.WaitCap <= 0 {
		o.WaitCap = 5 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return o
}

// Request is one page to render. Body, when set, is the raw HTML the
// crawler already fetched (decoded to UTF-8); the browser receives it for
// the page's own URL instead of requesting the page a second time, so the
// rendered DOM grows from the same bytes as the raw observation.
type Request struct {
	URL    string
	Status int
	Header http.Header
	Body   []byte
}

// ConsoleEntry is one console message or uncaught exception.
type ConsoleEntry struct {
	Type string `json:"type"`
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Line int64  `json:"line,omitempty"`
}

// RequestEntry is one subresource request that failed, was blocked or
// was skipped.
type RequestEntry struct {
	URL     string `json:"url"`
	Type    string `json:"type,omitempty"`
	Outcome string `json:"outcome"`
	Status  int    `json:"status,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Result is what one render produced. A failed render has Status failed
// or timeout and an Error; it never carries a page (handoff section 8: a
// render failure is never an empty page).
type Result struct {
	Status   string
	Error    string
	FinalURL string
	// HTML is the serialised rendered DOM, with its doctype.
	HTML      string
	StartedAt time.Time
	// LoadMS is the time to the load event; TotalMS the whole render.
	LoadMS  int64
	TotalMS int64
	// IdleCapped reports that the network was still busy when the wait
	// cap after load ran out.
	IdleCapped      bool
	Console         []ConsoleEntry
	Requests        []RequestEntry
	ConsoleErrors   int
	FailedRequests  int
	BlockedRequests int
	// AXTree is the accessibility tree as compact JSON (see AXTree).
	AXTree         []byte
	Screenshot     []byte
	BrowserVersion string
	Viewport       string
}

// OK reports whether the render produced a page.
func (r Result) OK() bool { return r.Status == StatusOK }

// Renderer renders pages in a browser.
type Renderer interface {
	// Render renders one page. It returns an error only when ctx ends; a
	// page that fails to render is a Result with a failed status.
	Render(ctx context.Context, req Request) (Result, error)
	// Close stops the browser. No browser process survives it.
	Close() error
}

// Caps on what one result keeps.
const (
	maxConsoleEntries = 200
	maxRequestEntries = 500
	maxEntryText      = 1000
)
