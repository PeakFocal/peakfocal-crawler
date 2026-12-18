// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Options tunes the parts of the site that cost time or memory.
type Options struct {
	// SlowDelay is how long /slow/page waits before answering.
	SlowDelay time.Duration
	// HangDelay is how long /slow/hang blocks (or until the client gives up).
	HangDelay time.Duration
	// OversizeBytes is the body size of /large/oversized and /large/chunked.
	// The default is just over the crawler's 20 MB response limit.
	OversizeBytes int64
	// GeneratedPages is the number of /gen/N pages, for throughput and
	// kill-and-resume tests.
	GeneratedPages int
	// Wrap, when set, wraps the main host's handler, so a test can change
	// pages between two crawls of one site (the findings diff).
	Wrap func(http.Handler) http.Handler
	// HugeSitemap lists /sitemaps/huge.xml.gz (50,001 entries) in the
	// sitemap index. It is off by default because parsing and storing that
	// many entries slows every crawl of the fixture, which most tests do
	// not want. The file itself is always served.
	HugeSitemap bool
}

// DefaultOptions returns the options NewServer uses when none are given.
func DefaultOptions() Options {
	return Options{
		SlowDelay:      1500 * time.Millisecond,
		HangDelay:      60 * time.Second,
		OversizeBytes:  21 << 20,
		GeneratedPages: 200,
	}
}

func (o Options) withDefaults() Options {
	d := DefaultOptions()
	if o.SlowDelay <= 0 {
		o.SlowDelay = d.SlowDelay
	}
	if o.HangDelay <= 0 {
		o.HangDelay = d.HangDelay
	}
	if o.OversizeBytes <= 0 {
		o.OversizeBytes = d.OversizeBytes
	}
	if o.GeneratedPages < 0 {
		o.GeneratedPages = 0
	}
	return o
}

// Site is a running fixture: a main host and an external host.
type Site struct {
	// URL is the main host's base URL, for example http://127.0.0.1:41234.
	URL string
	// ExternalURL is the external host's base URL.
	ExternalURL string

	main, external *httptest.Server
	handler        *handler
}

// Hits returns how many requests the main host received for a path
// (query strings ignored), so a test can prove a URL was never requested.
func (s *Site) Hits(path string) int { return s.handler.hitsOf(path) }

// Close shuts both hosts down.
func (s *Site) Close() {
	// Drop open connections first so a client stuck on /slow/hang cannot
	// hold up shutdown.
	s.main.CloseClientConnections()
	s.external.CloseClientConnections()
	s.main.Close()
	s.external.Close()
}

// NewServer starts the fixture site on two loopback ports for a test and
// closes it when the test ends. Pass nil for default options.
func NewServer(t testing.TB, opts *Options) *Site {
	t.Helper()
	o := Options{}
	if opts != nil {
		o = *opts
	}
	s, err := Start(t.Context(), o, "", "")
	if err != nil {
		t.Fatalf("start fixture site: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

// Start starts the fixture site. Empty addresses pick free loopback ports;
// the standalone command passes fixed ones.
func Start(ctx context.Context, opts Options, mainAddr, externalAddr string) (*Site, error) {
	opts = opts.withDefaults()
	ml, err := listen(ctx, mainAddr)
	if err != nil {
		return nil, err
	}
	el, err := listen(ctx, externalAddr)
	if err != nil {
		return nil, errors.Join(err, ml.Close())
	}
	base := "http://" + ml.Addr().String()
	ext := "http://" + el.Addr().String()

	mh := newHandler(base, ext, opts)
	var served http.Handler = mh
	if opts.Wrap != nil {
		served = opts.Wrap(mh)
	}
	main := &httptest.Server{Listener: ml, Config: &http.Server{
		Handler:           served,
		ReadHeaderTimeout: 10 * time.Second,
	}}
	external := &httptest.Server{Listener: el, Config: &http.Server{
		Handler:           NewExternalHandler(base, ext, opts),
		ReadHeaderTimeout: 10 * time.Second,
	}}
	main.Start()
	external.Start()
	return &Site{URL: base, ExternalURL: ext, main: main, external: external, handler: mh}, nil
}

func listen(ctx context.Context, addr string) (net.Listener, error) {
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("fixture listen on %s: %w", addr, err)
	}
	return l, nil
}
