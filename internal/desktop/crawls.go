// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/cnu/sitewise/internal/config"
	"github.com/cnu/sitewise/internal/service"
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

// opened records the crawl as recent and starts its events.
func (c *CrawlAPI) opened(ctx context.Context, id service.CrawlID) (service.Status, error) {
	st, err := c.app.svc.Status(ctx, id)
	if err != nil {
		return service.Status{}, fmt.Errorf("status: %w", err)
	}
	c.app.rememberCount(ctx, st)
	if err := c.app.watch(id); err != nil {
		return st, fmt.Errorf("watch: %w", err)
	}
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
func (c *CrawlAPI) Stop(_ context.Context, id service.CrawlID) (string, error) {
	job, ctx := c.app.newJob(JobAnalysis)
	c.app.emitJob(JobProgress{JobID: job, Kind: JobAnalysis, Stage: StageRunning, Total: -1, CrawlID: id})
	c.app.spawn(func() {
		defer c.app.endJob(job)
		p := JobProgress{JobID: job, Kind: JobAnalysis, Stage: StageDone, Total: -1, CrawlID: id}
		if err := c.app.svc.Stop(ctx, id); err != nil {
			p.Stage, p.Error = StageFailed, err.Error()
		}
		c.app.emitJob(p)
	})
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
