// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"time"

	"github.com/cnu/sitewise/internal/service"
)

// watch starts the event pump of one crawl, unless one runs already. It
// reads the service's status stream and emits at most one stats event
// and one data-changed event per interval, and only when something
// changed; state changes are emitted as they are seen. The pump ends when
// the crawl is closed, unwatch is called or the app shuts down.
func (a *App) watch(id service.CrawlID) error {
	a.mu.Lock()
	if _, ok := a.watches[id]; ok {
		a.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.watches[id] = cancel
	a.mu.Unlock()

	ch, err := a.svc.Watch(ctx, id)
	if err != nil {
		a.unwatch(id)
		return err
	}
	a.spawn(func() {
		defer a.unwatch(id)
		a.pump(ctx, ch)
	})
	return nil
}

func (a *App) unwatch(id service.CrawlID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.watches[id]; ok {
		c()
		delete(a.watches, id)
	}
}

// same reports whether two statuses differ only in their timestamp.
func same(x, y service.Status) bool {
	x.UpdatedAt, y.UpdatedAt = time.Time{}, time.Time{}
	return x == y
}

func dataOf(s service.Status) DataChanged {
	return DataChanged{ID: s.ID, Discovered: s.Counters.Discovered, Done: s.Counters.Done, Findings: s.Counters.Findings}
}

func (a *App) pump(ctx context.Context, ch <-chan service.Status) {
	t := time.NewTicker(a.interval)
	defer t.Stop()
	var (
		latest, sent service.Status
		have, dirty  bool
		lastData     DataChanged
		haveData     bool
		lastEmit     time.Time
	)
	// flush emits the latest status if it is news and at least one
	// interval has passed since the last emit, so the bound holds exactly
	// whatever the ticker does.
	flush := func() {
		if !dirty || (!lastEmit.IsZero() && time.Since(lastEmit) < a.interval) {
			return
		}
		dirty = false
		sent = latest
		stats := CrawlStats{Status: latest, MemoryBytes: memory()}
		if !latest.StartedAt.IsZero() {
			stats.ElapsedMs = latest.UpdatedAt.Sub(latest.StartedAt).Milliseconds()
		}
		lastEmit = time.Now()
		a.em.Emit(EventCrawlStats, stats)
		if d := dataOf(latest); !haveData || d != lastData {
			lastData, haveData = d, true
			a.em.Emit(EventCrawlChanged, d)
		}
	}
	for {
		select {
		case s, ok := <-ch:
			if !ok {
				// The stream ended: deliver the last status, still
				// keeping the interval.
				if dirty && !lastEmit.IsZero() {
					if wait := a.interval - time.Since(lastEmit); wait > 0 {
						select {
						case <-time.After(wait):
						case <-ctx.Done():
							return
						}
					}
				}
				flush()
				return
			}
			if have && latest.State != s.State {
				a.em.Emit(EventCrawlState, StateChange{ID: s.ID, From: latest.State, To: s.State, Error: s.Error})
			}
			if !have {
				a.em.Emit(EventCrawlState, StateChange{ID: s.ID, To: s.State, Error: s.Error})
			}
			latest, have = s, true
			if !same(latest, sent) {
				dirty = true
			}
		case <-t.C:
			flush()
		case <-ctx.Done():
			return
		}
	}
}
