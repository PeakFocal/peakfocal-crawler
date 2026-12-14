// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// CrawlAPI is the crawl lifecycle the interface calls: start, open,
// pause, resume, stop and close, plus status.
type CrawlAPI struct{ app *App }

// NewCrawlAPI returns the lifecycle service of a.
func NewCrawlAPI(a *App) *CrawlAPI { return &CrawlAPI{app: a} }

// Start validates cfg, creates a crawl file in the data directory and
// starts crawling. Events for the crawl start at once.
func (c *CrawlAPI) Start(ctx context.Context, cfg config.CrawlConfig) (service.Status, error) {
	id, err := c.app.svc.Start(ctx, service.StartRequest{Config: cfg})
	if err != nil {
		return service.Status{}, fmt.Errorf("start crawl: %w", err)
	}
	return c.opened(ctx, id)
}

// Secrets are the credentials and sensitive headers of a crawl. They are
// held in memory for the crawl only: never written to the crawl file, a
// profile or the app's state file, and never sent back to the interface.
type Secrets struct {
	BasicAuthPassword string `json:"basic_auth_password,omitempty"`
	ProxyUsername     string `json:"proxy_username,omitempty"`
	ProxyPassword     string `json:"proxy_password,omitempty"`
	// Headers are request headers whose names look sensitive (they
	// carry a token, a key, a cookie or a password); headers that do not
	// can be part of the crawl settings.
	Headers map[string]string `json:"headers,omitempty"`
}

func (s Secrets) empty() bool {
	return s.BasicAuthPassword == "" && s.ProxyUsername == "" && s.ProxyPassword == "" && len(s.Headers) == 0
}

// StartWith starts a crawl like Start, with secrets added to the
// settings in memory.
func (c *CrawlAPI) StartWith(ctx context.Context, cfg config.CrawlConfig, s Secrets) (service.Status, error) {
	if s.BasicAuthPassword != "" {
		cfg.Request.BasicAuth.Password = s.BasicAuthPassword
	}
	if s.ProxyUsername != "" || s.ProxyPassword != "" {
		cfg.Request.ProxyUsername, cfg.Request.ProxyPassword = s.ProxyUsername, s.ProxyPassword
	}
	if len(s.Headers) > 0 {
		h := make(map[string]string, len(cfg.Request.Headers)+len(s.Headers))
		for k, v := range cfg.Request.Headers {
			h[k] = v
		}
		for k, v := range s.Headers {
			h[k] = v
		}
		cfg.Request.Headers = h
	}
	return c.Start(ctx, cfg)
}

// ResumeWith gives a reopened crawl its secrets again (they were never
// stored) and resumes it.
func (c *CrawlAPI) ResumeWith(ctx context.Context, id service.CrawlID, s Secrets) error {
	if !s.empty() {
		if err := c.app.svc.SetSecrets(id, service.Secrets{BasicAuthPassword: s.BasicAuthPassword,
			ProxyUsername: s.ProxyUsername, ProxyPassword: s.ProxyPassword, Headers: s.Headers}); err != nil {
			return fmt.Errorf("resume: %w", err)
		}
	}
	return c.Resume(ctx, id)
}

// errStopping marks a second Stop of a crawl whose analysis job runs.
var errStopping = errors.New("the crawl is already stopping")

// Open opens a crawl file. It opens read-write so an interrupted crawl
// can be resumed, and falls back to read-only when the file cannot be
// opened for writing (another process holds it, or it is on read-only
// media). A file opened read-only by an older build must be opened
// read-write once first; that error is passed on.
func (c *CrawlAPI) Open(ctx context.Context, path string) (service.Status, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return service.Status{}, fmt.Errorf("open: no file chosen: %w", service.ErrInvalid)
	}
	path = filepath.Clean(path)
	id, err := c.app.svc.Open(ctx, path, service.OpenReadWrite)
	if err != nil && !errors.Is(err, service.ErrNotFound) && !errors.Is(err, service.ErrState) && !errors.Is(err, service.ErrInvalid) {
		id, err = c.app.svc.Open(ctx, path, service.OpenReadOnly)
	}
	if err != nil {
		return service.Status{}, fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	return c.opened(ctx, id)
}

// opened records the crawl as recent and starts its events. If that
// fails the crawl is closed again: the interface reports the error and
// stays on the start screen, so nothing may be left open behind it.
func (c *CrawlAPI) opened(ctx context.Context, id service.CrawlID) (service.Status, error) {
	st, err := c.app.svc.Status(ctx, id)
	if err == nil {
		err = c.app.watch(id)
	}
	if err != nil {
		c.app.unwatch(id)
		if cerr := c.app.svc.Close(context.WithoutCancel(ctx), id); cerr != nil {
			err = errors.Join(err, cerr)
		}
		return service.Status{}, fmt.Errorf("open crawl: %w", err)
	}
	c.app.rememberCount(ctx, st)
	return st, nil
}

// rememberCount writes the crawl to the recent list with its URL count.
// A failure to save is logged: the crawl itself is fine.
func (a *App) rememberCount(_ context.Context, st service.Status) {
	if st.Path == "" {
		return
	}
	r := Recent{Path: st.Path, Name: filepath.Base(st.Path), StartURL: st.StartURL,
		URLs: st.Counters.Done + st.Counters.Failed, OpenedAt: time.Now().UTC().Truncate(time.Second)}
	if err := a.state.update(func(s *appState) { s.Recent = touch(s.Recent, r) }); err != nil {
		a.log.Warn("recent crawls not saved", "err", err)
	}
}

// Status returns the current status of an open crawl.
func (c *CrawlAPI) Status(ctx context.Context, id service.CrawlID) (service.Status, error) {
	st, err := c.app.svc.Status(ctx, id)
	if err != nil {
		return service.Status{}, fmt.Errorf("status: %w", err)
	}
	return st, nil
}

// List returns the open crawls.
func (c *CrawlAPI) List(ctx context.Context) ([]service.Status, error) {
	l, err := c.app.svc.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list crawls: %w", err)
	}
	return l, nil
}

// Pause stops taking new URLs; in-flight requests finish.
func (c *CrawlAPI) Pause(ctx context.Context, id service.CrawlID) error {
	if err := c.app.svc.Pause(ctx, id); err != nil {
		return fmt.Errorf("pause: %w", err)
	}
	return nil
}

// Resume continues a paused or interrupted crawl (or a complete one with
// raised limits) and restarts its events.
func (c *CrawlAPI) Resume(ctx context.Context, id service.CrawlID) error {
	if err := c.app.svc.Resume(ctx, id); err != nil {
		return fmt.Errorf("resume: %w", err)
	}
	return c.app.watch(id)
}

// Stop ends the crawl and runs the analysis pass in the background; the
// job's progress arrives as events and the state as crawl:state events.
// It returns the job id.
// A second Stop while the first one's job runs is refused.
func (c *CrawlAPI) Stop(_ context.Context, id service.CrawlID) (string, error) {
	a := c.app
	a.mu.Lock()
	if _, ok := a.stopping[id]; ok {
		a.mu.Unlock()
		return "", fmt.Errorf("stop %s: %w: %w", id, errStopping, service.ErrState)
	}
	a.stopping[id] = true
	a.mu.Unlock()
	done := func() {
		a.mu.Lock()
		delete(a.stopping, id)
		a.mu.Unlock()
	}
	job, ctx := a.newJob(JobAnalysis)
	if !a.spawn(func() {
		defer done()
		defer a.endJob(job)
		a.emitJob(JobProgress{JobID: job, Kind: JobAnalysis, Stage: StageRunning, Total: -1, CrawlID: id})
		p := JobProgress{JobID: job, Kind: JobAnalysis, Stage: StageDone, Total: -1, CrawlID: id}
		if err := a.svc.Stop(ctx, id); err != nil {
			p.Stage, p.Error = StageFailed, err.Error()
		}
		a.emitJob(p)
	}) {
		done()
		a.endJob(job)
		return "", fmt.Errorf("stop: %w", errClosed)
	}
	return job, nil
}

// Close releases the crawl file (stopping a running crawl first) and
// records its final URL count in the recent list.
func (c *CrawlAPI) Close(ctx context.Context, id service.CrawlID) error {
	if st, err := c.app.svc.Status(ctx, id); err == nil {
		c.app.rememberCount(ctx, st)
	}
	c.app.unwatch(id)
	if err := c.app.svc.Close(ctx, id); err != nil && !errors.Is(err, service.ErrNotFound) {
		return fmt.Errorf("close: %w", err)
	}
	return nil
}
