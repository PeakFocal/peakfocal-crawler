// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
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
	w := &watcher{cancel: cancel}
	a.watches[id] = w
	a.mu.Unlock()

	ch, err := a.svc.Watch(ctx, id)
	if err != nil {
		a.endWatch(id, w)
		return err
	}
	if !a.spawn(func() {
		// Only this pump's own entry is removed: after a close and a
		// quick reopen, the map may already hold the next pump.
		defer a.endWatch(id, w)
		a.pump(ctx, ch)
	}) {
		a.endWatch(id, w)
	}
	return nil
}

// watcher is one running pump; its address identifies it.
type watcher struct{ cancel context.CancelFunc }

// unwatch stops the pump of a crawl, whichever it is.
func (a *App) unwatch(id service.CrawlID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if w, ok := a.watches[id]; ok {
		w.cancel()
		delete(a.watches, id)
	}
}

// endWatch stops w and removes it if it is still the crawl's pump.
func (a *App) endWatch(id service.CrawlID, w *watcher) {
	w.cancel()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watches[id] == w {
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

// pump turns the status stream into events. A stats event goes out when
// the status changed and at least one interval has passed since the last
// one (a timer waits out the rest), so the bound holds exactly and a
// steadily changing crawl gets close to one event per interval. Elapsed
// time is the time this pump saw the crawl running: a crawl file reopened
// days later does not count the days in between.
func (a *App) pump(ctx context.Context, ch <-chan service.Status) {
	var (
		latest, sent service.Status
		have, dirty  bool
		lastData     DataChanged
		haveData     bool
		lastEmit     time.Time
		timer        *time.Timer
		due          <-chan time.Time
		ran          time.Duration
		runFrom      time.Time
	)
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	emit := func() {
		if !dirty {
			return
		}
		dirty = false
		sent = latest
		stats := CrawlStats{Status: latest, MemoryBytes: memory()}
		el := ran
		if !runFrom.IsZero() {
			el += time.Since(runFrom)
		}
		stats.ElapsedMs = el.Milliseconds()
		lastEmit = time.Now()
		a.em.Emit(EventCrawlStats, stats)
		if d := dataOf(latest); !haveData || d != lastData {
			lastData, haveData = d, true
			a.em.Emit(EventCrawlChanged, d)
		}
	}
	// schedule emits now when an interval has passed, or arms the timer
	// for the rest of it.
	schedule := func() {
		if !dirty || due != nil {
			return
		}
		wait := a.interval - time.Since(lastEmit)
		if lastEmit.IsZero() || wait <= 0 {
			emit()
			return
		}
		timer = time.NewTimer(wait)
		due = timer.C
	}
	for {
		select {
		case s, ok := <-ch:
			if !ok {
				// The stream ended: deliver the last status, still
				// keeping the interval.
				if due != nil {
					select {
					case <-due:
					case <-ctx.Done():
						return
					}
				} else if wait := a.interval - time.Since(lastEmit); dirty && !lastEmit.IsZero() && wait > 0 {
					select {
					case <-time.After(wait):
					case <-ctx.Done():
						return
					}
				}
				emit()
				return
			}
			if !have || latest.State != s.State {
				from := latest.State
				if !have {
					from = ""
				}
				a.em.Emit(EventCrawlState, StateChange{ID: s.ID, From: from, To: s.State, Error: s.Error})
				switch {
				case s.State == service.StateRunning && runFrom.IsZero():
					runFrom = time.Now()
				case s.State != service.StateRunning && !runFrom.IsZero():
					ran += time.Since(runFrom)
					runFrom = time.Time{}
				}
			}
			latest, have = s, true
			if !same(latest, sent) {
				dirty = true
			}
			schedule()
		case <-due:
			due = nil
			emit()
		case <-ctx.Done():
			return
		}
	}
}
