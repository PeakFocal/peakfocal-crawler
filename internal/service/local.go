// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/analyze"
	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/crawl"
	"github.com/PeakFocal/peakfocal-crawler/internal/export"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// ErrNeedsUpgrade is returned, wrapped, by a read-only Open of a crawl
// file made by an older build: it must be opened read-write once so its
// schema is migrated.
var ErrNeedsUpgrade = store.ErrNeedsUpgrade

// Options configure a Local service.
type Options struct {
	// DataDir is where Start creates crawl files when the request names
	// no path. Empty means the current directory.
	DataDir string
	// ProfileDir holds saved profiles. Empty means
	// config.DefaultProfileDir().
	ProfileDir string
	// Defaults returns the interface's default configuration: nil means
	// config.Default (CLI and desktop); MCP passes config.MCPDefaults.
	Defaults func() config.CrawlConfig
	Logger   *slog.Logger
	// Net replaces the resolver and dialer of the network policy (tests).
	Net netpolicy.Options
	// BrowserCacheDir holds the managed browser; empty means
	// render.DefaultCacheDir.
	BrowserCacheDir string
	// BrowserEndpoint replaces the Chrome for Testing endpoint and
	// BrowserClient its HTTP client (tests).
	BrowserEndpoint string
	BrowserClient   *http.Client
	// NewRenderer replaces the browser for crawls (tests).
	NewRenderer crawl.NewRendererFunc
	// TLSRootCAs replaces the system certificate pool of the fetcher
	// (tests that crawl the https fixture host). Go option only: never
	// set from a profile, flag or tool argument, never stored.
	TLSRootCAs *x509.CertPool
	// LLM configures the provider of the inferred assessments (Go
	// option only).
	LLM LLMOptions
	// UpdateClient replaces the HTTP client of CheckUpdate (tests).
	UpdateClient *http.Client
}

// Secrets are the settings never stored in a crawl file or profile. A
// resumed crawl gets them again through SetSecrets.
type Secrets struct {
	BasicAuthPassword string
	ProxyUsername     string
	ProxyPassword     string
	// Headers adds request headers that were dropped from the stored
	// configuration because their names look sensitive.
	Headers map[string]string
	// NoSandbox passes --no-sandbox to the browser (CI running as root
	// only); like the secrets, it is never stored.
	NoSandbox bool
	// BrowserPath names the browser for rendering; it is never stored.
	BrowserPath string
}

// Local is the in-process Service: the engine, the crawl files and the
// exports on this machine. Methods of later phases are inherited from
// Unimplemented.
type Local struct {
	Unimplemented
	opts Options

	mu     sync.Mutex
	crawls map[CrawlID]*handle
}

var _ Service = (*Local)(nil)

// New returns a Local service.
func New(opts Options) *Local {
	if opts.Defaults == nil {
		opts.Defaults = config.Default
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Local{opts: opts, crawls: map[CrawlID]*handle{}}
}

// handle is one open crawl file.
type handle struct {
	id       CrawlID
	path     string
	readOnly bool
	st       *store.Store
	w        *store.Writer

	mu        sync.Mutex
	cfg       config.CrawlConfig
	secrets   Secrets
	eng       *crawl.Engine
	state     State
	running   bool
	cancel    context.CancelFunc
	done      chan struct{}
	startedAt time.Time
	startURL  string
	err       string
	// rateFrom is when the current run started, for URLs per second.
	rateFrom time.Time
	// closing is set by Close; launch refuses to start afterwards.
	closing bool
	closed  chan struct{}
	// busy counts work that uses the store outside a run (Stop's analysis
	// pass, RerunRules, Assess); Close waits for it before closing the
	// store.
	busy sync.WaitGroup
	// assessing is set while Assess sends pages to a provider;
	// cancelAssess ends that run (Close).
	assessing    bool
	cancelAssess context.CancelFunc
}

func (l *Local) get(id CrawlID) (*handle, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, ok := l.crawls[id]
	if !ok {
		return nil, fmt.Errorf("crawl %q: %w", id, ErrNotFound)
	}
	return h, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9.-]+`)

// DefaultFileName is the crawl file name for a crawl started at t:
// <host>-<UTC timestamp><extension>, with the port joined by a dash.
func DefaultFileName(c config.CrawlConfig, t time.Time) string {
	target := c.StartURL
	switch c.Mode {
	case config.ModeSitemap:
		target = c.SitemapURL
	case config.ModeList:
		if len(c.URLs) > 0 {
			target = c.URLs[0]
		}
	}
	host := "crawl"
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		host = strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(u.Host), "-"), "-.")
	}
	return host + "-" + t.UTC().Format("20060102-150405") + brand.FileExt
}

func idOf(path string) CrawlID {
	return CrawlID(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

func (l *Local) register(h *handle) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.crawls[h.id]; ok {
		return fmt.Errorf("crawl %q is already open: %w", h.id, ErrState)
	}
	l.crawls[h.id] = h
	return nil
}

func targetOf(c config.CrawlConfig) string {
	switch c.Mode {
	case config.ModeSitemap:
		return c.SitemapURL
	case config.ModeList:
		if len(c.URLs) > 0 {
			return c.URLs[0]
		}
	}
	return c.StartURL
}

// checkTargets refuses, before a crawl file is created, an explicit target
// the network policy would refuse anyway: under strict, an address literal
// in a blocked range or a reserved name such as localhost. A host name
// that resolves to a blocked address is refused when the fetcher dials it
// (the policy pins the checked address), and the URL's error says so.
func (l *Local) checkTargets(cfg config.CrawlConfig) error {
	if cfg.Network != config.PolicyStrict {
		return nil
	}
	p := netpolicy.New(cfg.Network, l.opts.Net)
	targets := append([]string{cfg.StartURL, cfg.SitemapURL}, cfg.URLs...)
	for _, t := range targets {
		if t == "" {
			continue
		}
		u, err := url.Parse(t)
		if err != nil {
			return fmt.Errorf("%w: target %q: %w", ErrInvalid, t, err)
		}
		if err := p.CheckURL(u); err != nil {
			return fmt.Errorf("%w: target %s refused by the %s network policy: %w", ErrInvalid, u.Redacted(), cfg.Network, err)
		}
	}
	return nil
}

// Start implements Lifecycle.
func (l *Local) Start(ctx context.Context, req StartRequest) (CrawlID, error) {
	cfg := req.Config
	if err := cfg.Validate(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := validateRules(cfg.Rules); err != nil {
		return "", err
	}
	if err := l.checkTargets(cfg); err != nil {
		return "", err
	}
	path := req.Path
	if path == "" {
		path = filepath.Join(l.opts.DataDir, DefaultFileName(cfg, time.Now()))
	}
	id := idOf(path)
	if _, err := l.get(id); err == nil {
		return "", fmt.Errorf("crawl %q is already open: %w", id, ErrState)
	}
	st, err := store.Create(ctx, path, store.Options{})
	if err != nil {
		if errors.Is(err, store.ErrExists) {
			return "", fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return "", fmt.Errorf("start: %w", err)
	}
	w, err := st.NewWriter(store.WriterOptions{Logger: l.opts.Logger})
	if err != nil {
		_ = st.Close()
		return "", fmt.Errorf("start: %w", err)
	}
	h := &handle{id: id, path: path, st: st, w: w, cfg: cfg, state: StateIdle, startURL: targetOf(cfg), closed: make(chan struct{})}
	if err := l.writeMeta(ctx, h); err != nil {
		_ = w.Close()
		_ = st.Close()
		return "", err
	}
	if err := l.register(h); err != nil {
		_ = w.Close()
		_ = st.Close()
		return "", err
	}
	if err := l.launch(h, true); err != nil {
		l.mu.Lock()
		delete(l.crawls, id)
		l.mu.Unlock()
		h.mu.Lock()
		if h.eng != nil {
			h.eng.Close()
		}
		h.mu.Unlock()
		_ = w.Close()
		_ = st.Close()
		return "", err
	}
	return id, nil
}

func (l *Local) writeMeta(ctx context.Context, h *handle) error {
	stored := h.cfg.Persisted()
	// A browser path belongs to this machine: it is not stored in a file
	// that may be shared, and a crawl file must not choose which local
	// program a resume starts. A resume detects the browser again (or
	// gets one through Secrets.BrowserPath).
	stored.Render.BrowserPath = ""
	cfgJSON, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	env, _ := json.Marshal(map[string]string{"os": runtime.GOOS, "arch": runtime.GOARCH, "go": runtime.Version()})
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	for _, m := range []store.SetMeta{
		{Key: store.MetaToolName, Value: brand.ProductName},
		{Key: store.MetaToolVersion, Value: brand.Version},
		{Key: store.MetaCreatedAt, Value: now},
		{Key: store.MetaStartURL, Value: h.startURL},
		{Key: store.MetaConfig, Value: string(cfgJSON)},
		{Key: store.MetaEnvironment, Value: string(env)},
		{Key: store.MetaRobotsMode, Value: string(h.cfg.Robots)},
		{Key: store.MetaNetworkPolicy, Value: string(h.cfg.Network)},
		{Key: store.MetaState, Value: string(StateIdle)},
	} {
		if err := h.w.Submit(ctx, m); err != nil {
			return fmt.Errorf("start: %w", err)
		}
	}
	if err := h.w.Flush(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	return nil
}

// engineFor builds the engine with the stored configuration plus secrets.
func (l *Local) engineFor(h *handle) (*crawl.Engine, error) {
	cfg := h.cfg
	s := h.secrets
	if s.BasicAuthPassword != "" {
		cfg.Request.BasicAuth.Password = s.BasicAuthPassword
	}
	if s.ProxyUsername != "" || s.ProxyPassword != "" {
		cfg.Request.ProxyUsername, cfg.Request.ProxyPassword = s.ProxyUsername, s.ProxyPassword
	}
	if s.NoSandbox {
		cfg.Render.NoSandbox = true
	}
	if s.BrowserPath != "" {
		cfg.Render.BrowserPath = s.BrowserPath
	}
	if len(s.Headers) > 0 {
		hdr := map[string]string{}
		for k, v := range cfg.Request.Headers {
			hdr[k] = v
		}
		for k, v := range s.Headers {
			hdr[k] = v
		}
		cfg.Request.Headers = hdr
	}
	eng, err := crawl.New(crawl.Options{Store: h.st, Writer: h.w, Config: cfg, Logger: l.opts.Logger, Net: l.opts.Net,
		BrowserCacheDir: l.opts.BrowserCacheDir, NewRenderer: l.opts.NewRenderer, TLSRootCAs: l.opts.TLSRootCAs})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return eng, nil
}

// launch starts the engine in the background. Callers hold no lock.
func (l *Local) launch(h *handle, seed bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return fmt.Errorf("crawl %q is closing: %w", h.id, ErrState)
	}
	if h.running {
		return fmt.Errorf("crawl %q is running: %w", h.id, ErrState)
	}
	if h.assessing {
		return fmt.Errorf("crawl %q is being assessed; wait for the assessments to end: %w", h.id, ErrState)
	}
	// Checked again under the lock: the state may have changed since the
	// caller read it (a re-run of the rules shows as analysing).
	if !seed && !CanTransition(h.state, StateRunning) {
		return fmt.Errorf("crawl %q is %s: %w", h.id, h.state, ErrState)
	}
	if h.eng == nil {
		eng, err := l.engineFor(h)
		if err != nil {
			return err
		}
		h.eng = eng
	}
	if !seed {
		// A crawl interrupted while seeding is seeded again; seeding is
		// idempotent.
		meta, err := h.st.Meta(context.Background())
		if err != nil {
			return fmt.Errorf("resume: %w", err)
		}
		seed = meta[store.MetaSeeded] != "1"
		if err := h.eng.LoadCounts(context.Background()); err != nil {
			return fmt.Errorf("resume: %w", err)
		}
	}
	// Clear a pause or stop that reached the engine after its last run
	// ended, and refetch robots.txt, before seeding or crawling again.
	h.eng.Prepare()
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel, h.done, h.running, h.err = cancel, make(chan struct{}), true, ""
	h.state = StateRunning
	h.rateFrom = time.Now()
	firstStart := h.startedAt.IsZero()
	if firstStart {
		h.startedAt = h.rateFrom
	}
	eng, done := h.eng, h.done
	if seed && firstStart {
		if err := h.w.Submit(ctx, store.SetMeta{Key: store.MetaStartedAt, Value: strconv.FormatInt(h.startedAt.UnixMilli(), 10)}); err != nil {
			cancel()
			h.running, h.state, h.done, h.startedAt = false, StateIdle, nil, time.Time{}
			return fmt.Errorf("start: %w", err)
		}
	}
	go func() {
		defer close(done)
		defer cancel()
		var outcome crawl.Outcome
		var err error
		if seed {
			err = eng.Seed(ctx)
		}
		if err == nil {
			outcome, err = eng.Run(ctx)
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		h.running = false
		switch {
		case err != nil && ctx.Err() != nil:
			h.state = StateIdle
		case err != nil:
			h.state, h.err = StateIdle, err.Error()
			l.opts.Logger.Error("crawl failed", "crawl", h.id, "err", err)
		case outcome == crawl.Completed || outcome == crawl.Stopped:
			h.state = StateComplete
		case outcome == crawl.Paused:
			h.state = StatePaused
		default:
			h.state = StateIdle
		}
	}()
	return nil
}

// Open implements Lifecycle.
func (l *Local) Open(ctx context.Context, path string, mode OpenMode) (CrawlID, error) {
	id := idOf(path)
	if h, err := l.get(id); err == nil {
		if h.path == path && (mode == OpenReadOnly || !h.readOnly) {
			return id, nil
		}
		return "", fmt.Errorf("crawl %q is already open: %w", id, ErrState)
	}
	h := &handle{id: id, path: path, state: StateIdle, closed: make(chan struct{})}
	var err error
	switch mode {
	case OpenReadOnly:
		h.readOnly = true
		h.st, err = store.OpenReadOnly(ctx, path, store.Options{})
	case OpenReadWrite, "":
		h.st, err = store.Open(ctx, path, store.Options{})
	default:
		return "", fmt.Errorf("%w: open mode %q", ErrInvalid, mode)
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("open %s: %w", path, ErrNotFound)
		}
		return "", fmt.Errorf("open: %w", err)
	}
	meta, err := h.st.Meta(ctx)
	if err != nil {
		_ = h.st.Close()
		return "", fmt.Errorf("open: %w", err)
	}
	h.startURL = meta[store.MetaStartURL]
	if raw := meta[store.MetaConfig]; raw != "" {
		h.cfg = l.opts.Defaults()
		if err := json.Unmarshal([]byte(raw), &h.cfg); err != nil {
			_ = h.st.Close()
			return "", fmt.Errorf("open: stored configuration: %w", err)
		}
	}
	h.state = stateFromMeta(meta[store.MetaState])
	if ms, err := strconv.ParseInt(meta[store.MetaStartedAt], 10, 64); err == nil {
		h.startedAt = time.UnixMilli(ms)
	}
	if !h.readOnly {
		h.w, err = h.st.NewWriter(store.WriterOptions{Logger: l.opts.Logger})
		if err != nil {
			_ = h.st.Close()
			return "", fmt.Errorf("open: %w", err)
		}
	}
	if err := l.register(h); err != nil {
		if h.w != nil {
			_ = h.w.Close()
		}
		_ = h.st.Close()
		return "", err
	}
	return id, nil
}

// stateFromMeta maps the state recorded in a crawl file to the state of
// a crawl this process does not run.
func stateFromMeta(v string) State {
	switch v {
	case "complete":
		return StateComplete
	case "paused":
		return StatePaused
	}
	// "running", "analysing" and "interrupted": the process ended before
	// the run did (or another process is still running it); the crawl is
	// resumable (or can be stopped, which runs the analysis again).
	return StateIdle
}

// SetSecrets gives an open crawl the credentials its stored configuration
// lacks, before Resume.
func (l *Local) SetSecrets(id CrawlID, s Secrets) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.running || h.closing {
		return fmt.Errorf("crawl %q is running or closing: %w", id, ErrState)
	}
	h.secrets = s
	if h.eng != nil {
		h.eng.Close()
		h.eng = nil
	}
	return nil
}

// Resume implements Lifecycle.
func (l *Local) Resume(_ context.Context, id CrawlID) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	if h.readOnly {
		return fmt.Errorf("crawl %q is open read-only: %w", id, ErrState)
	}
	h.mu.Lock()
	state, ok := h.state, h.cfg.Mode != ""
	h.mu.Unlock()
	if !ok {
		return fmt.Errorf("crawl %q has no stored configuration: %w", id, ErrInvalid)
	}
	if !CanTransition(state, StateRunning) {
		return fmt.Errorf("crawl %q is %s: %w", id, state, ErrState)
	}
	return l.launch(h, false)
}

// Pause implements Lifecycle.
func (l *Local) Pause(_ context.Context, id CrawlID) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.running {
		return fmt.Errorf("crawl %q is not running: %w", id, ErrState)
	}
	h.eng.Pause()
	return nil
}

// Stop implements Lifecycle. A paused or interrupted crawl is finished
// without crawling more.
func (l *Local) Stop(ctx context.Context, id CrawlID) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		return fmt.Errorf("crawl %q is closing: %w", id, ErrState)
	}
	if h.running {
		h.eng.Stop()
		h.mu.Unlock()
		return nil
	}
	state := h.state
	if h.readOnly || (state != StatePaused && state != StateIdle) {
		h.mu.Unlock()
		return fmt.Errorf("crawl %q is %s: %w", id, state, ErrState)
	}
	if h.assessing {
		h.mu.Unlock()
		return fmt.Errorf("crawl %q is being assessed; wait for the assessments to end: %w", id, ErrState)
	}
	// Checked and set under one lock, so a second Stop or a Resume cannot
	// start while the analysis runs.
	h.state = StateAnalysing
	cfg := h.cfg
	h.busy.Add(1)
	defer h.busy.Done()
	h.mu.Unlock()
	if err := l.finish(ctx, h, cfg); err != nil {
		// Back to where it was, so the crawl can be stopped or resumed
		// again.
		prev := map[State]string{StatePaused: "paused", StateIdle: "interrupted"}[state]
		_ = h.w.Exec(context.WithoutCancel(ctx), store.SetMeta{Key: store.MetaState, Value: prev})
		h.mu.Lock()
		h.state = state
		h.mu.Unlock()
		return fmt.Errorf("stop: %w", err)
	}
	h.mu.Lock()
	h.state = StateComplete
	h.mu.Unlock()
	return nil
}

// finish runs the analysis pass on a crawl that is not running and marks
// it complete.
func (l *Local) finish(ctx context.Context, h *handle, cfg config.CrawlConfig) error {
	if err := h.w.Exec(ctx, store.SetMeta{Key: store.MetaState, Value: string(StateAnalysing)}); err != nil {
		return err
	}
	if err := analyze.Run(ctx, h.st, h.w, cfg, l.opts.Logger); err != nil {
		return err
	}
	return h.w.Exec(ctx, store.SetMeta{Key: store.MetaState, Value: string(StateComplete)})
}

// Wait blocks until the crawl's current run ends or ctx is done.
func (l *Local) Wait(ctx context.Context, id CrawlID) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	done := h.done
	h.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait: %w", ctx.Err())
	}
}

// Close implements Lifecycle. A running crawl is cancelled: URLs in flight
// go back to the queue, so the file can be resumed.
func (l *Local) Close(_ context.Context, id CrawlID) error {
	h, err := l.get(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		return fmt.Errorf("crawl %q is already closing: %w", id, ErrState)
	}
	h.closing = true
	cancel, done := h.cancel, h.done
	running := h.running
	if h.cancelAssess != nil {
		h.cancelAssess()
	}
	h.mu.Unlock()
	if running && cancel != nil {
		cancel()
		<-done
	}
	h.busy.Wait()
	l.mu.Lock()
	delete(l.crawls, id)
	l.mu.Unlock()
	close(h.closed)
	var errs []error
	h.mu.Lock()
	if h.eng != nil {
		h.eng.Close()
		h.eng = nil
	}
	h.mu.Unlock()
	if h.w != nil {
		errs = append(errs, h.w.Close())
	}
	errs = append(errs, h.st.Close())
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("close %s: %w", id, err)
	}
	return nil
}

// Status implements Lifecycle.
func (l *Local) Status(ctx context.Context, id CrawlID) (Status, error) {
	h, err := l.get(id)
	if err != nil {
		return Status{}, err
	}
	return l.status(ctx, h), nil
}

func (l *Local) status(ctx context.Context, h *handle) Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := Status{ID: h.id, Path: h.path, State: h.state, ReadOnly: h.readOnly, StartURL: h.startURL,
		StartedAt: h.startedAt, UpdatedAt: time.Now(), Error: h.err, Workers: h.cfg.Speed.Workers}
	if h.cfg.Render.Mode != "" && h.cfg.Render.Mode != config.RenderOff {
		s.RenderTabs = h.cfg.Render.Tabs
	}
	if h.eng != nil {
		st := h.eng.Stats()
		if h.running {
			switch st.Phase {
			case crawl.PhasePausing:
				s.State = StatePausing
			case crawl.PhaseStopping:
				s.State = StateStopping
			case crawl.PhaseAnalysing:
				s.State = StateAnalysing
			default:
				s.State = StateRunning
			}
		}
		s.Counters = Counters{Discovered: st.Discovered, Queued: st.Queued, InFlight: st.InFlight, Done: st.Done,
			Failed: st.Failed, Skipped: st.Skipped, BytesDownloaded: st.BytesDownloaded, Rendered: st.Rendered, RenderFailed: st.RenderFailed}
		if el := time.Since(h.rateFrom).Seconds(); h.running && el > 0 {
			s.URLsPerSecond = float64(st.Fetched) / el
		}
	} else if c, err := h.st.Counts(ctx); err == nil {
		s.Counters = Counters{Discovered: c.Total, Queued: c.Queued + c.Fetching, Done: c.Done, Failed: c.Failed, Skipped: c.Skipped}
	}
	if h.readOnly {
		// Another process may still be writing the file: read the
		// recorded state again rather than keep the one seen at Open.
		if v, err := h.st.MetaValue(ctx, store.MetaState); err == nil {
			s.State = stateFromMeta(v)
		}
	}
	if _, n, err := h.st.Findings(ctx, store.FindingQuery{Kind: "deterministic"}); err == nil {
		s.Counters.Findings = n
	}
	if v, err := h.st.MetaValue(ctx, store.MetaRulesState); err == nil && v == "running" && s.State != StateAnalysing {
		s.FindingsIncomplete = true
	}
	return s
}

// Watch implements Lifecycle: a status every 250 ms (at most four per
// second) until ctx ends or the crawl is closed.
func (l *Local) Watch(ctx context.Context, id CrawlID) (<-chan Status, error) {
	h, err := l.get(id)
	if err != nil {
		return nil, err
	}
	ch := make(chan Status, 1)
	go func() {
		defer close(ch)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case ch <- l.status(ctx, h):
			case <-ctx.Done():
				return
			case <-h.closed:
				return
			}
			select {
			case <-t.C:
			case <-ctx.Done():
				return
			case <-h.closed:
				return
			}
		}
	}()
	return ch, nil
}

// List implements Lifecycle.
func (l *Local) List(ctx context.Context) ([]Status, error) {
	l.mu.Lock()
	hs := make([]*handle, 0, len(l.crawls))
	for _, h := range l.crawls {
		hs = append(hs, h)
	}
	l.mu.Unlock()
	out := make([]Status, 0, len(hs))
	for _, h := range hs {
		out = append(out, l.status(ctx, h))
	}
	return out, nil
}

func wrapQuery(err error) error {
	if errors.Is(err, query.ErrInvalid) {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return err
}

// Rows implements Queries.
func (l *Local) Rows(ctx context.Context, id CrawlID, req query.Request) (query.Result, error) {
	h, err := l.get(id)
	if err != nil {
		return query.Result{}, err
	}
	res, err := h.st.Query(ctx, req)
	if err != nil {
		return query.Result{}, wrapQuery(err)
	}
	return res, nil
}

// Counts implements Queries.
func (l *Local) Counts(ctx context.Context, id CrawlID, view query.View, filters []query.Filter) ([]int64, error) {
	h, err := l.get(id)
	if err != nil {
		return nil, err
	}
	n, err := h.st.CountMany(ctx, view, filters)
	if err != nil {
		return nil, wrapQuery(err)
	}
	return n, nil
}

// Export implements Exports: CSV, NDJSON, XLSX, the Markdown corpus,
// page records, the findings Markdown and the AI Readiness report.
func (l *Local) Export(ctx context.Context, id CrawlID, req ExportRequest) (ExportResult, error) {
	h, err := l.get(id)
	if err != nil {
		return ExportResult{}, err
	}
	var f export.Format
	switch req.Format {
	case ExportCSV:
		f = export.CSV
	case ExportNDJSON:
		f = export.NDJSON
	case ExportXLSX:
		f = export.XLSX
	case ExportMarkdownCorpus, ExportPageRecords:
		return l.exportAgent(ctx, h, req)
	case ExportFindingsMarkdown:
		return l.exportFindingsMarkdown(ctx, h, req)
	case ExportReportMarkdown, ExportReportHTML:
		return l.exportReport(ctx, h, req)
	default:
		return ExportResult{}, fmt.Errorf("export %s: %w", req.Format, ErrNotImplemented)
	}
	if req.Path == "" {
		return ExportResult{}, fmt.Errorf("%w: export needs an output path", ErrInvalid)
	}
	q := req.Query
	if q.View == "" {
		q.View = query.ViewURLs
	}
	res, err := export.ToFile(ctx, h.st, q, f, req.Path, req.Overwrite)
	if err != nil {
		if errors.Is(err, export.ErrExists) {
			return ExportResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return ExportResult{}, wrapQuery(err)
	}
	return ExportResult{Path: res.Path, Format: req.Format, Items: res.Rows, Bytes: res.Bytes}, nil
}

// DefaultConfig implements Profiles.
func (l *Local) DefaultConfig(context.Context) config.CrawlConfig { return l.opts.Defaults() }

func (l *Local) profiles() (config.Profiles, error) {
	dir := l.opts.ProfileDir
	if dir == "" {
		d, err := config.DefaultProfileDir()
		if err != nil {
			return config.Profiles{}, err
		}
		dir = d
	}
	return config.Profiles{Dir: dir}, nil
}

// ListProfiles implements Profiles.
func (l *Local) ListProfiles(ctx context.Context) ([]string, error) {
	p, err := l.profiles()
	if err != nil {
		return nil, err
	}
	return p.List(ctx)
}

// LoadProfile implements Profiles.
func (l *Local) LoadProfile(ctx context.Context, name string) (config.CrawlConfig, error) {
	p, err := l.profiles()
	if err != nil {
		return config.CrawlConfig{}, err
	}
	c, err := p.Load(ctx, name)
	if errors.Is(err, os.ErrNotExist) {
		return config.CrawlConfig{}, fmt.Errorf("profile %q: %w", name, ErrNotFound)
	}
	if errors.Is(err, config.ErrInvalid) || errors.Is(err, config.ErrProfileName) {
		return config.CrawlConfig{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return c, err
}

// SaveProfile implements Profiles.
func (l *Local) SaveProfile(ctx context.Context, name string, c config.CrawlConfig) error {
	p, err := l.profiles()
	if err != nil {
		return err
	}
	if err := p.Save(ctx, name, c); err != nil {
		if errors.Is(err, config.ErrInvalid) || errors.Is(err, config.ErrProfileName) {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return err
	}
	return nil
}

// DeleteProfile implements Profiles.
func (l *Local) DeleteProfile(ctx context.Context, name string) error {
	p, err := l.profiles()
	if err != nil {
		return err
	}
	if err := p.Delete(ctx, name); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("profile %q: %w", name, ErrNotFound)
		}
		return err
	}
	return nil
}
