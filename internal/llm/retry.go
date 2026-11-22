// SPDX-License-Identifier: Apache-2.0

package llm

import (
	"context"
	"time"
)

// Limits are the size caps of one request and one response.
type Limits struct {
	// MaxRequestBytes caps the encoded request body; default 1 MiB.
	MaxRequestBytes int64
	// MaxResponseBytes caps the response body read; default 1 MiB.
	MaxResponseBytes int64
}

// Default size caps.
const (
	DefaultMaxRequestBytes  = 1 << 20
	DefaultMaxResponseBytes = 1 << 20
)

func (l Limits) withDefaults() Limits {
	if l.MaxRequestBytes <= 0 {
		l.MaxRequestBytes = DefaultMaxRequestBytes
	}
	if l.MaxResponseBytes <= 0 {
		l.MaxResponseBytes = DefaultMaxResponseBytes
	}
	return l
}

// Retry is the retry policy shared by adapters: exponential back-off
// from Base, doubled per attempt and capped at Max; a provider's
// Retry-After is honoured up to Max. There is no jitter, so tests and
// runs are predictable; one process sends one request at a time.
type Retry struct {
	// MaxRetries is the number of retries after the first attempt;
	// 0 gives the default (2), a negative value none.
	MaxRetries int
	// Base is the first back-off; default 1 s.
	Base time.Duration
	// Max caps every wait; default 30 s.
	Max time.Duration
	// Sleep waits; nil uses a timer that stops when ctx ends. Tests set
	// it to record waits without sleeping.
	Sleep func(ctx context.Context, d time.Duration) error `json:"-"`
}

// Default retry settings.
const (
	DefaultMaxRetries = 2
	DefaultBackoff    = time.Second
	DefaultMaxBackoff = 30 * time.Second
)

func (r Retry) withDefaults() Retry {
	switch {
	case r.MaxRetries == 0:
		r.MaxRetries = DefaultMaxRetries
	case r.MaxRetries < 0:
		r.MaxRetries = 0
	}
	if r.Base <= 0 {
		r.Base = DefaultBackoff
	}
	if r.Max <= 0 {
		r.Max = DefaultMaxBackoff
	}
	if r.Sleep == nil {
		r.Sleep = sleepCtx
	}
	return r
}

// wait returns the back-off before retry number n (0-based), using the
// provider's hint when it gave one.
func (r Retry) wait(n int, hint time.Duration) time.Duration {
	if hint > 0 {
		return min(hint, r.Max)
	}
	d := r.Base
	for range n {
		d *= 2
		if d >= r.Max {
			return r.Max
		}
	}
	return min(d, r.Max)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
