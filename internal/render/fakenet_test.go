// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
)

// fakeNet resolves test names to chosen addresses and connects every dial
// to one real target (the fixture), so the strict policy can be tested
// on loopback: a name mapped to a public address reaches the fixture,
// a name mapped to a private address must be refused before any dial.
// It records every name it is asked to resolve.
type fakeNet struct {
	names  map[string]string
	target string
	log    *lookups
}

type lookups struct {
	mu    sync.Mutex
	names []string
}

func (l *lookups) add(n string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slices.Contains(l.names, n) {
		l.names = append(l.names, n)
	}
}

func (l *lookups) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.names)
}

func (f fakeNet) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	f.log.add(host)
	if a, ok := f.names[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (f fakeNet) DialContext(ctx context.Context, network, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, f.target)
}
