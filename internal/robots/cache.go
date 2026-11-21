// SPDX-License-Identifier: Apache-2.0

package robots

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
)

// Fetcher retrieves robots.txt at robotsURL. It returns the status and
// body of the final response after redirects, or a transport error.
type Fetcher func(ctx context.Context, robotsURL string) (status int, body []byte, err error)

// Cache fetches each origin's robots.txt once per crawl and shares it
// between workers; concurrent requests for one origin wait for a single
// fetch. A crawl is shorter than the 24 hours RFC 9309 section 2.4 allows
// a cached copy to be used, so entries do not expire.
type Cache struct {
	fetch Fetcher
	mu    sync.Mutex
	files map[string]*entry
}

type entry struct {
	done chan struct{}
	file *File
}

// NewCache returns an empty cache that fetches with fetch.
func NewCache(fetch Fetcher) *Cache {
	return &Cache{fetch: fetch, files: map[string]*entry{}}
}

// Get returns the robots.txt that governs u. If ctx ends while the file
// is being fetched, Get returns the context error and caches nothing.
func (c *Cache) Get(ctx context.Context, u *url.URL) (*File, error) {
	origin := u.Scheme + "://" + u.Host
	c.mu.Lock()
	e, ok := c.files[origin]
	if !ok {
		e = &entry{done: make(chan struct{})}
		c.files[origin] = e
		c.mu.Unlock()
		status, body, err := c.fetch(ctx, origin+"/robots.txt")
		if err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && ctx.Err() != nil {
			c.mu.Lock()
			delete(c.files, origin)
			c.mu.Unlock()
			close(e.done)
			return nil, fmt.Errorf("robots.txt for %s: %w", origin, ctx.Err())
		}
		e.file = FromResponse(status, body, err)
		close(e.done)
		return e.file, nil
	}
	c.mu.Unlock()
	select {
	case <-e.done:
	case <-ctx.Done():
		return nil, fmt.Errorf("robots.txt for %s: %w", origin, ctx.Err())
	}
	if e.file == nil {
		// The fetching caller was cancelled; try again with this context.
		return c.Get(ctx, u)
	}
	return e.file, nil
}

// Files returns the origins fetched so far and their files.
func (c *Cache) Files() map[string]*File {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]*File{}
	for k, e := range c.files {
		select {
		case <-e.done:
			if e.file != nil {
				out[k] = e.file
			}
		default:
		}
	}
	return out
}
