// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"net"
	"net/netip"
)

// fakeNet resolves test names to chosen addresses and connects every dial
// to one real target (the fixture), so the strict policy can be tested
// on loopback: a name mapped to a public address reaches the fixture,
// a name mapped to a private address must be refused before any dial.
type fakeNet struct {
	names  map[string]string
	target string
}

func (f fakeNet) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	if a, ok := f.names[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (f fakeNet) DialContext(ctx context.Context, network, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, f.target)
}
