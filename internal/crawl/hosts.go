// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// hosts enforces the per-host concurrency slot and back-off (handoff
// section 12: five parallel requests per host, back-off on 429 and 503).
type hosts struct {
	per   int
	mu    sync.Mutex
	slots map[string]chan struct{}
	until map[string]time.Time
}

func newHosts(per int) *hosts {
	if per < 1 {
		per = 1
	}
	return &hosts{per: per, slots: map[string]chan struct{}{}, until: map[string]time.Time{}}
}

// acquire waits for the host's back-off to pass and a free slot. The
// returned function releases the slot.
func (h *hosts) acquire(ctx context.Context, host string) (func(), error) {
	for {
		h.mu.Lock()
		wait := time.Until(h.until[host])
		slot, ok := h.slots[host]
		if !ok {
			slot = make(chan struct{}, h.per)
			h.slots[host] = slot
		}
		h.mu.Unlock()
		if wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return nil, fmt.Errorf("host %s: %w", host, ctx.Err())
			case <-t.C:
			}
			continue
		}
		select {
		case slot <- struct{}{}:
			return func() { <-slot }, nil
		case <-ctx.Done():
			return nil, fmt.Errorf("host %s: %w", host, ctx.Err())
		}
	}
}

// waitBackoff waits until host's back-off has passed, for a caller that
// already holds one of its slots.
func (h *hosts) waitBackoff(ctx context.Context, host string) error {
	for {
		h.mu.Lock()
		wait := time.Until(h.until[host])
		h.mu.Unlock()
		if wait <= 0 {
			return nil
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("host %s: %w", host, ctx.Err())
		case <-t.C:
		}
	}
}

// backoff stops new requests to host until t.
func (h *hosts) backoff(host string, t time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t.After(h.until[host]) {
		h.until[host] = t
	}
}
