// SPDX-License-Identifier: Apache-2.0

// Package crawl is the crawl engine (handoff section 5): a frontier in the
// crawl file, a scheduler that claims queued URLs breadth-first, N workers
// that check robots.txt and fetch through per-host slots and an optional
// rate cap, an inline stage that parses each page and decides its
// indexability, and the single store writer that commits results in
// batches. Pause, stop and cancellation leave the frontier consistent, so
// a crawl resumes from its file after a pause, a restart or a crash.
package crawl

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/time/rate"

	"github.com/PeakFocal/peakfocal-crawler/internal/analyze"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fetch"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// Phase is what the engine is doing, reported in Stats.
type Phase string

// Phases. They map onto the service lifecycle states.
const (
	PhaseIdle      Phase = "idle"
	PhaseRunning   Phase = "running"
	PhasePausing   Phase = "pausing"
	PhaseStopping  Phase = "stopping"
	PhaseAnalysing Phase = "analysing"
)

// Outcome is how Run ended.
type Outcome string

// Outcomes.
const (
	// Completed: the frontier is exhausted (or limits reached) and the
	// analysis stage ran.
	Completed Outcome = "completed"
	// Paused: Pause was called; in-flight URLs finished, the rest stay
	// queued.
	Paused Outcome = "paused"
	// Stopped: Stop was called; in-flight URLs were returned to the queue
	// and the analysis stage ran on what was fetched.
	Stopped Outcome = "stopped"
	// Cancelled: the context ended; in-flight URLs were returned to the
	// queue and nothing else ran.
	Cancelled Outcome = "cancelled"
)

// Options configure an Engine.
type Options struct {
	Store  *store.Store
	Writer *store.Writer
	Config config.CrawlConfig
	Logger *slog.Logger
	// Net replaces the system resolver and dialer (tests).
	Net netpolicy.Options
	// NewRenderer starts the renderer when rendering is on; nil starts
	// the chromedp pool. Tests pass a fake.
	NewRenderer NewRendererFunc
	// BrowserPath skips browser discovery (tests); BrowserCacheDir is
	// where the managed browser lives (default render.DefaultCacheDir).
	BrowserPath     string
	BrowserCacheDir string
	// TLSRootCAs replaces the system certificate pool of the fetcher
	// (tests that crawl the https fixture host with its self-signed
	// certificate). It is a Go option only: no configuration file, flag
	// or tool argument sets it, and it is never stored.
	TLSRootCAs *x509.CertPool
}

// Stats is a snapshot of the engine's counters.
type Stats struct {
	Phase           Phase
	Discovered      int64
	Queued          int64
	InFlight        int64
	Done            int64
	Failed          int64
	Skipped         int64
	BytesDownloaded int64
	// Fetched counts responses received in this process, for rates.
	Fetched int64
	// Rendered and RenderFailed count pages rendered in this process.
	Rendered     int64
	RenderFailed int64
}

type counters struct {
	discovered, queued, inFlight, done, failed, skipped, bytes, fetched atomic.Int64
	rendered, renderFailed                                              atomic.Int64
}

// Engine runs one crawl. Run may be called again after it returns, to
// resume; it must not run twice at once.
type Engine struct {
	cfg     config.CrawlConfig
	st      *store.Store
	w       *store.Writer
	log     *slog.Logger
	policy  *netpolicy.Policy
	client  *fetch.Client
	robots  *robots.Cache
	scope   urlx.Scope
	seeds   map[string]bool // hosts of list and sitemap seeds
	follow  bool
	norm    urlx.Options
	include []*regexp.Regexp
	exclude []*regexp.Regexp
	token   string
	limiter *rate.Limiter
	hosts   *hosts
	zenc    *zstd.Encoder
	// zmd compresses extracted and served Markdown; twins counts .md
	// twin probes per host (Phase 3).
	zmd   *zstd.Encoder
	twins *twinStats
	// bigDoc lets one large document at a time through Markdown
	// extraction (extract).
	bigDoc chan struct{}
	// rules runs the page rules on each result before it is written.
	rules *rules.Runner

	// Rendering (Phase 2): the renderer lives for one Run.
	renderer     render.Renderer
	newRenderer  NewRendererFunc
	browserPath  string
	browserCache string
	goos, goarch string
	zrender      *zstd.Encoder

	c       counters
	phase   atomic.Value // Phase
	request atomic.Int32 // 0 none, 1 pause, 2 stop
	wake    chan struct{}
	running atomic.Bool
	// plainAuth allows credentials over http: the crawl itself started
	// on http, so the user chose a cleartext site.
	plainAuth bool

	fatalMu sync.Mutex
	fatal   error
}

const (
	reqNone int32 = iota
	reqPause
	reqStop
)

// New builds an engine for cfg, which must be valid.
func New(opts Options) (*Engine, error) {
	cfg := opts.Config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("crawl: %w", err)
	}
	if opts.Store == nil || opts.Writer == nil {
		return nil, errors.New("crawl: a store and its writer are required")
	}
	runner, err := rules.NewRunner(cfg.Rules)
	if err != nil {
		return nil, fmt.Errorf("crawl: %w", err)
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	e := &Engine{
		cfg: cfg, st: opts.Store, w: opts.Writer, log: log, rules: runner,
		norm:   urlx.Options{StripParams: cfg.Filters.StripParams},
		token:  cfg.RobotsToken(),
		hosts:  newHosts(cfg.Speed.PerHost),
		follow: cfg.Mode == config.ModeSpider,
		seeds:  map[string]bool{},
		wake:   make(chan struct{}, 1),

		newRenderer: opts.NewRenderer, browserPath: opts.BrowserPath, browserCache: opts.BrowserCacheDir,
		goos: runtime.GOOS, goarch: runtime.GOARCH,
	}
	if e.newRenderer == nil {
		e.newRenderer = defaultNewRenderer
	}
	e.phase.Store(PhaseIdle)
	for _, re := range cfg.Filters.Include {
		e.include = append(e.include, regexp.MustCompile(re))
	}
	for _, re := range cfg.Filters.Exclude {
		e.exclude = append(e.exclude, regexp.MustCompile(re))
	}
	if cfg.Speed.MaxURLsPerSecond > 0 {
		e.limiter = rate.NewLimiter(rate.Limit(cfg.Speed.MaxURLsPerSecond), 1)
	}
	if cfg.Mode == config.ModeSpider {
		start, err := urlx.Parse(cfg.StartURL, nil, e.norm)
		if err != nil {
			return nil, fmt.Errorf("crawl: start URL: %w", err)
		}
		e.scope = urlx.NewScope(start, cfg.Scope)
		e.plainAuth = start.Scheme == "http"
	} else {
		for _, s := range cfg.URLs {
			if u, err := urlx.Parse(s, nil, e.norm); err == nil {
				e.seeds[u.Host] = true
				e.plainAuth = e.plainAuth || u.Scheme == "http"
			}
		}
		if u, err := urlx.Parse(cfg.SitemapURL, nil, e.norm); err == nil && cfg.Mode == config.ModeSitemap {
			e.seeds[u.Host] = true
			e.plainAuth = e.plainAuth || u.Scheme == "http"
		}
	}
	e.policy = netpolicy.New(cfg.Network, opts.Net)
	client, err := fetch.New(fetch.Options{
		UserAgent: cfg.UserAgent(), Headers: cfg.Request.Headers, Timeout: cfg.Limits.RequestTimeout.D(),
		MaxBytes: cfg.Limits.MaxResponseBytes, MaxRedirects: cfg.Limits.MaxRedirects, Policy: e.policy,
		BasicAuthUser: cfg.Request.BasicAuth.Username, BasicAuthPassword: cfg.Request.BasicAuth.Password,
		Proxy: cfg.Request.Proxy, ProxyUser: cfg.Request.ProxyUsername, ProxyPassword: cfg.Request.ProxyPassword,
		Cookies: cfg.Request.Cookies, Private: e.private, MaxConnsPerHost: cfg.Speed.PerHost, StripParams: cfg.Filters.StripParams,
		RootCAs: opts.TLSRootCAs,
	})
	if err != nil {
		return nil, fmt.Errorf("crawl: %w", err)
	}
	e.client = client
	e.robots = robots.NewCache(e.fetchRobots)
	if cfg.Store.RawHTML {
		e.zenc, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
		if err != nil {
			return nil, fmt.Errorf("crawl: zstd: %w", err)
		}
	}
	e.twins = newTwinStats()
	e.bigDoc = make(chan struct{}, 1)
	if cfg.Store.Markdown || cfg.Agent.MarkdownProbe {
		e.zmd, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
		if err != nil {
			return nil, fmt.Errorf("crawl: zstd: %w", err)
		}
	}
	if cfg.Render.Mode != config.RenderOff {
		e.zrender, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
		if err != nil {
			return nil, fmt.Errorf("crawl: zstd: %w", err)
		}
	}
	return e, nil
}

// Close releases the engine's connections.
func (e *Engine) Close() {
	e.client.Close()
	if e.zenc != nil {
		_ = e.zenc.Close()
	}
	if e.zrender != nil {
		_ = e.zrender.Close()
	}
	if e.zmd != nil {
		_ = e.zmd.Close()
	}
}

// internal reports whether u belongs to the crawl: the scope in spider
// mode, the seed hosts in list and sitemap mode.
func (e *Engine) internal(u *url.URL) bool {
	if e.cfg.Mode == config.ModeSpider {
		return e.scope.Contains(u)
	}
	return e.seeds[u.Host]
}

// private reports whether u may receive credentials and custom headers:
// an internal URL, over https unless the crawl itself started on http, so
// an https crawl never sends them in cleartext after an http link.
func (e *Engine) private(u *url.URL) bool {
	return e.internal(u) && (u.Scheme == "https" || e.plainAuth)
}

// Stats returns the current counters.
func (e *Engine) Stats() Stats {
	p, _ := e.phase.Load().(Phase)
	return Stats{
		Phase: p, Discovered: e.c.discovered.Load(), Queued: e.c.queued.Load(), InFlight: e.c.inFlight.Load(),
		Done: e.c.done.Load(), Failed: e.c.failed.Load(), Skipped: e.c.skipped.Load(),
		BytesDownloaded: e.c.bytes.Load(), Fetched: e.c.fetched.Load(),
		Rendered: e.c.rendered.Load(), RenderFailed: e.c.renderFailed.Load(),
	}
}

// Pause asks a running crawl to stop claiming URLs; Run returns Paused
// once in-flight URLs finish.
func (e *Engine) Pause() { e.ask(reqPause) }

// Stop asks a running crawl to end: in-flight requests are cancelled and
// requeued, then the analysis stage runs and Run returns Stopped.
func (e *Engine) Stop() { e.ask(reqStop) }

// Prepare readies the engine for a new Seed and Run: it clears a pause
// or stop request left from an earlier run and drops the robots.txt
// cache, so a transient failure in an earlier run does not block a host
// for good. Call it before Seed or Run, never while Run is running.
func (e *Engine) Prepare() {
	if e.running.Load() {
		return
	}
	e.request.Store(reqNone)
	e.robots = robots.NewCache(e.fetchRobots)
}

func (e *Engine) ask(r int32) {
	for {
		cur := e.request.Load()
		if cur >= r || e.request.CompareAndSwap(cur, r) {
			break
		}
	}
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Engine) setFatal(err error) {
	e.fatalMu.Lock()
	defer e.fatalMu.Unlock()
	if e.fatal == nil {
		e.fatal = err
	}
}

func (e *Engine) fatalErr() error {
	e.fatalMu.Lock()
	defer e.fatalMu.Unlock()
	return e.fatal
}

// LoadCounts initialises the counters from the crawl file, for a resumed
// crawl.
func (e *Engine) LoadCounts(ctx context.Context) error {
	c, err := e.st.Counts(ctx)
	if err != nil {
		return err
	}
	e.c.discovered.Store(c.Total)
	e.c.queued.Store(c.Queued + c.Fetching)
	e.c.done.Store(c.Done)
	e.c.failed.Store(c.Failed)
	e.c.skipped.Store(c.Skipped)
	return nil
}

type finished struct {
	id       int64
	depth    int
	requeue  bool
	internal bool
	// fetched reports that the URL ended done or failed, which is what
	// max_urls counts.
	fetched bool
}

// Run crawls until the frontier is exhausted, Pause or Stop is called, or
// ctx ends. Store failures end it with an error; errors on single URLs
// are recorded on those URLs.
func (e *Engine) Run(ctx context.Context) (Outcome, error) {
	if !e.running.CompareAndSwap(false, true) {
		return "", errors.New("crawl: already running")
	}
	defer e.running.Store(false)
	// A pause or stop asked for before Run (during Seed) applies to this
	// run; the request is cleared when the run ends.
	defer e.request.Store(reqNone)
	e.c.fetched.Store(0)
	e.c.rendered.Store(0)
	e.c.renderFailed.Store(0)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	// The browser starts before anything is fetched and stops when the
	// run ends, whatever the outcome; cancelling ctx kills it.
	if err := e.startRenderer(runCtx); err != nil {
		return "", fmt.Errorf("crawl: %w", err)
	}
	defer e.stopRenderer()
	e.phase.Store(PhaseRunning)
	defer e.phase.Store(PhaseIdle)
	if err := e.w.Submit(ctx, store.SetMeta{Key: store.MetaState, Value: "running"}); err != nil {
		return "", fmt.Errorf("crawl: %w", err)
	}
	counts, err := e.st.Counts(ctx)
	if err != nil {
		return "", fmt.Errorf("crawl: %w", err)
	}
	fetchedInternal := counts.FetchedInternal

	workers := e.cfg.Speed.Workers
	work := make(chan store.Claimed)
	done := make(chan finished, workers*4)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for cl := range work {
				done <- e.work(runCtx, cl)
			}
		})
	}

	// llmsQueued: the URLs listed in llms.txt were queued once the
	// frontier ran dry (spider mode, Phase 3).
	llmsQueued := !e.follow || !e.cfg.Agent.LLMsTxt
	inflight := map[int64]int{} // claimed and not finished: id -> depth
	var pending []store.Claimed // claimed, not yet handed to a worker
	var requeue []int64
	lastCount := time.Time{}
	var deferredTimer *time.Timer
	outcome := Completed

	minInflight := func() int {
		m := -1
		for _, d := range inflight {
			if m < 0 || d < m {
				m = d
			}
		}
		return m
	}
	finish := func(f finished) {
		delete(inflight, f.id)
		e.c.inFlight.Add(-1)
		if f.requeue {
			requeue = append(requeue, f.id)
		}
		if f.internal && !f.fetched {
			// The claim reserved a place under max_urls; a skipped,
			// retried or requeued URL gives it back.
			fetchedInternal--
		}
	}

loop:
	for {
		if err := e.fatalErr(); err != nil {
			cancelRun()
			outcome = Cancelled
			break
		}
		switch e.request.Load() {
		case reqPause:
			outcome = Paused
			break loop
		case reqStop:
			outcome = Stopped
			break loop
		}
		if ctx.Err() != nil {
			outcome = Cancelled
			break
		}
		// Claim more when the local buffer runs low.
		var wait <-chan time.Time
		if len(pending) < workers {
			limit := 2*workers - len(pending)
			externalOnly := false
			if maxURLs := int64(e.cfg.Limits.MaxURLs); maxURLs > 0 {
				left := maxURLs - fetchedInternal
				if left <= 0 {
					externalOnly = true
				} else if int64(limit) > left {
					limit = int(left)
				}
			}
			var res store.ClaimResult
			count := time.Since(lastCount) > time.Second
			op := store.ClaimURLs{Limit: limit, MaxDepth: minInflight(), Now: time.Now().UnixMilli(), ExternalOnly: externalOnly, Count: count, Result: &res}
			if err := e.w.Exec(context.WithoutCancel(ctx), op); err != nil {
				e.setFatal(fmt.Errorf("claim: %w", err))
				continue
			}
			e.c.discovered.Store(res.MaxID)
			if count {
				e.c.queued.Store(res.Queued)
				lastCount = time.Now()
			}
			for _, cl := range res.URLs {
				inflight[cl.ID] = cl.Depth
				e.c.inFlight.Add(1)
				if countsTowardMax(cl) {
					fetchedInternal++
				}
			}
			pending = append(pending, res.URLs...)
			if len(res.URLs) > 0 {
				continue
			}
			if len(inflight) == 0 {
				switch {
				case res.MinDepth < 0 && !llmsQueued:
					llmsQueued = true
					if err := e.queueLLMsLinks(context.WithoutCancel(ctx)); err != nil {
						e.setFatal(err)
					}
					continue
				case res.MinDepth < 0:
					break loop
				case res.NextAt > 0:
					d := time.Until(time.UnixMilli(res.NextAt))
					if d < 0 {
						d = 0
					}
					if deferredTimer != nil {
						deferredTimer.Stop()
					}
					deferredTimer = time.NewTimer(d)
					wait = deferredTimer.C
				default:
					break loop
				}
			}
		}
		// Hand the next claimed URL to an idle worker, or wait for a
		// worker to finish, a pause or stop request, cancellation or the
		// end of a back-off. The send is part of the select so a worker
		// that becomes free is never missed.
		var out chan store.Claimed
		var next store.Claimed
		if len(pending) > 0 {
			out, next = work, pending[0]
		}
		select {
		case out <- next:
			pending = pending[1:]
		case f := <-done:
			finish(f)
		case <-e.wake:
		case <-ctx.Done():
		case <-wait:
		}
	}
	if deferredTimer != nil {
		deferredTimer.Stop()
	}
	switch outcome {
	case Stopped, Cancelled:
		e.phase.Store(PhaseStopping)
		cancelRun()
	case Paused:
		e.phase.Store(PhasePausing)
	}
	// Unclaimed buffer and everything in flight goes back to the queue or
	// finishes.
	for _, cl := range pending {
		finish(finished{id: cl.ID, depth: cl.Depth, requeue: true, internal: countsTowardMax(cl)})
	}
	close(work)
	go func() { wg.Wait(); close(done) }()
	for f := range done {
		finish(f)
	}
	// Every worker has returned: no page is rendering any more.
	e.stopRenderer()
	if outcome == Paused && e.request.Load() == reqStop {
		// A stop asked for while the pause wound down wins.
		outcome = Stopped
	}
	// The end of a run must finish even when ctx is cancelled: requeue,
	// analysis and the final state are what make the file resumable. The
	// writer has no deadline of its own, so neither does this.
	wctx := context.WithoutCancel(ctx)
	if len(requeue) > 0 {
		if err := e.w.Exec(wctx, store.Requeue{IDs: requeue}); err != nil {
			e.setFatal(err)
		}
	}
	if err := e.fatalErr(); err != nil {
		return Cancelled, fmt.Errorf("crawl: store failure: %w", err)
	}
	if outcome == Completed || outcome == Stopped {
		e.phase.Store(PhaseAnalysing)
		if err := e.w.Submit(wctx, store.SetMeta{Key: store.MetaState, Value: "analysing"}); err != nil {
			return outcome, fmt.Errorf("crawl: %w", err)
		}
		if err := analyze.Run(wctx, e.st, e.w, e.cfg, e.log); err != nil {
			return outcome, fmt.Errorf("crawl: %w", err)
		}
	}
	state := map[Outcome]string{Completed: "complete", Stopped: "complete", Paused: "paused", Cancelled: "interrupted"}[outcome]
	if err := e.w.Submit(wctx, store.SetMeta{Key: store.MetaState, Value: state}); err != nil {
		return outcome, fmt.Errorf("crawl: %w", err)
	}
	if outcome == Completed || outcome == Stopped {
		if err := e.w.Submit(wctx, store.SetMeta{Key: store.MetaEndedAt, Value: fmt.Sprint(time.Now().UnixMilli())}); err != nil {
			return outcome, fmt.Errorf("crawl: %w", err)
		}
	}
	if err := e.w.Flush(wctx); err != nil {
		return outcome, fmt.Errorf("crawl: %w", err)
	}
	if c, err := e.st.Counts(wctx); err == nil {
		// Skips decided at discovery (filters, depth, external) never
		// pass a worker; the file has the exact numbers.
		e.c.queued.Store(c.Queued)
		e.c.discovered.Store(c.Total)
		e.c.done.Store(c.Done)
		e.c.failed.Store(c.Failed)
		e.c.skipped.Store(c.Skipped)
	}
	return outcome, nil
}

// countsTowardMax reports whether a claimed URL counts toward max_urls:
// internal pages do, image checks do not.
func countsTowardMax(cl store.Claimed) bool {
	return cl.IsInternal && cl.DiscoveredVia != ViaImage
}

// work processes one claimed URL, renders it when rendering is on, and
// submits its result. Waiting for a free tab is the render pool's
// back-pressure on the fetch workers.
func (e *Engine) work(ctx context.Context, cl store.Claimed) finished {
	f := finished{id: cl.ID, depth: cl.Depth, internal: countsTowardMax(cl)}
	op, state, job := e.process(ctx, cl)
	if job != nil && e.renderer != nil {
		if !e.renderPage(ctx, job) {
			f.requeue = true
			return f
		}
	}
	if op == nil {
		f.requeue = true
		return f
	}
	// Inline checks (handoff section 5): the page rules run on the result
	// as it will be stored, and their findings are written with it.
	if res, ok := op.(*store.Result); ok {
		res.Findings = e.rules.Page(ctx, cl.ID, rules.PageInput{URL: cl.URL, Internal: cl.IsInternal,
			DiscoveredVia: cl.DiscoveredVia, R: res})
	}
	// The result must be written even if the crawl is being cancelled:
	// the work is done.
	if err := e.w.Submit(context.WithoutCancel(ctx), op); err != nil {
		e.setFatal(err)
		f.requeue = true
		return f
	}
	switch state {
	case store.StateDone:
		e.c.done.Add(1)
		f.fetched = true
	case store.StateFailed:
		e.c.failed.Add(1)
		f.fetched = true
	case store.StateSkipped:
		e.c.skipped.Add(1)
	}
	return f
}
