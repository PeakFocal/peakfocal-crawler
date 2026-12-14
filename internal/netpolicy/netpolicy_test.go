// SPDX-License-Identifier: Apache-2.0

package netpolicy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

func TestCheckAddrStrict(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.255.255.254", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"169.254.169.254", "169.254.0.1", "100.64.0.1", "100.127.255.255", "100.100.100.200", "0.0.0.0",
		"192.0.0.192", "192.0.2.1", "198.18.0.1", "198.51.100.7", "203.0.113.9", "224.0.0.1", "239.255.255.250",
		"240.0.0.1", "255.255.255.255", "168.63.129.16",
		"::", "::1", "fe80::1", "fc00::1", "fd00:ec2::254", "fec0::1", "ff02::1", "2001:db8::1", "2001::1",
		"100::1", "3fff::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", // IPv4-mapped
		"64:ff9b::7f00:1", "64:ff9b::a00:1", "64:ff9b:1::1", // NAT64
		"2002:7f00:1::1", "2002:a9fe:a9fe::1", // 6to4 embedding 127.0.0.1 and 169.254.169.254
		"fe80::1%eth0",
	}
	for _, s := range blocked {
		a, err := netip.ParseAddr(s)
		require.NoError(t, err, s)
		assert.ErrorIs(t, CheckAddr(a), ErrBlocked, s)
	}
	allowed := []string{
		"8.8.8.8", "1.1.1.1", "93.184.215.14", "172.32.0.1", "100.128.0.1", "169.253.255.255", "11.0.0.1",
		"2606:4700:4700::1111", "2a00:1450:4001::200e", "::ffff:8.8.8.8", "64:ff9b::808:808", "2002:808:808::1",
	}
	for _, s := range allowed {
		assert.NoError(t, CheckAddr(netip.MustParseAddr(s)), s)
	}
	assert.ErrorIs(t, CheckAddr(netip.Addr{}), ErrBlocked)
}

func TestCheckURL(t *testing.T) {
	strict := New(config.PolicyStrict, Options{})
	local := New(config.PolicyLocal, Options{})
	for _, s := range []string{"http://127.0.0.1/", "http://[::1]:8080/", "http://localhost/", "http://a.localhost/",
		"http://metadata.google.internal/computeMetadata/v1/", "http://169.254.169.254/latest/meta-data/", "http://10.0.0.1/",
		"ftp://example.com/", "file:///etc/passwd", "http:///nohost"} {
		u, err := url.Parse(s)
		require.NoError(t, err)
		assert.ErrorIs(t, strict.CheckURL(u), ErrBlocked, s)
	}
	for _, s := range []string{"http://example.com/", "https://8.8.8.8/", "http://[2606:4700:4700::1111]/"} {
		u, _ := url.Parse(s)
		assert.NoError(t, strict.CheckURL(u), s)
	}
	for _, s := range []string{"http://127.0.0.1/", "http://localhost:3000/", "http://10.0.0.1/"} {
		u, _ := url.Parse(s)
		assert.NoError(t, local.CheckURL(u), s)
	}
	u, _ := url.Parse("gopher://example.com/")
	assert.ErrorIs(t, local.CheckURL(u), ErrBlocked, "local still refuses non-HTTP schemes")
	assert.True(t, strict.Strict())
	assert.False(t, local.Strict())
	assert.True(t, New("bogus", Options{}).Strict(), "unknown presets fail safe")
}

// fakeResolver answers from a table and counts lookups; answers can
// change between lookups to simulate DNS rebinding.
type fakeResolver struct {
	mu      sync.Mutex
	answers map[string][][]string
	calls   map[string]int
}

func (r *fakeResolver) LookupNetIP(_ context.Context, _ string, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seq, ok := r.answers[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	i := min(r.calls[host], len(seq)-1)
	r.calls[host]++
	var out []netip.Addr
	for _, s := range seq[i] {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

// recordingDialer records the addresses dialled and connects every dial
// to a local test server, standing in for a public host.
type recordingDialer struct {
	mu     sync.Mutex
	dialed []string
	target string
}

func (d *recordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.dialed = append(d.dialed, address)
	d.mu.Unlock()
	var nd net.Dialer
	return nd.DialContext(ctx, network, d.target)
}

func (d *recordingDialer) addrs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.dialed...)
}

func TestStrictDialPinsResolvedAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	t.Cleanup(srv.Close)
	res := &fakeResolver{answers: map[string][][]string{
		"public.test":  {{"93.184.215.14"}},
		"mixed.test":   {{"127.0.0.1", "93.184.215.15"}},
		"private.test": {{"10.0.0.5"}},
		"v6only.test":  {{"fd00:ec2::254"}},
		// First answer public, every later answer loopback.
		"rebind.test": {{"93.184.215.16"}, {"127.0.0.1"}},
	}, calls: map[string]int{}}
	d := &recordingDialer{target: srv.Listener.Addr().String()}
	p := New(config.PolicyStrict, Options{Resolver: res, Dialer: d})
	ctx := t.Context()

	c, err := p.DialContext(ctx, "tcp", "public.test:80")
	require.NoError(t, err)
	_ = c.Close()
	assert.Equal(t, []string{"93.184.215.14:80"}, d.addrs(), "connects to the checked address literal, not the name")

	c, err = p.DialContext(ctx, "tcp", "mixed.test:443")
	require.NoError(t, err)
	_ = c.Close()
	assert.Equal(t, "93.184.215.15:443", d.addrs()[1], "refused addresses are skipped")

	for _, host := range []string{"private.test:80", "v6only.test:80", "127.0.0.1:80", "[::1]:80", "localhost:80"} {
		_, err = p.DialContext(ctx, "tcp", host)
		assert.ErrorIs(t, err, ErrBlocked, host)
	}
	assert.Len(t, d.addrs(), 2, "no connection is opened to a refused address")

	// DNS rebinding: the first resolution is public, the second loopback.
	c, err = p.DialContext(ctx, "tcp", "rebind.test:80")
	require.NoError(t, err)
	_ = c.Close()
	_, err = p.DialContext(ctx, "tcp", "rebind.test:80")
	assert.ErrorIs(t, err, ErrBlocked, "a rebinding answer is refused on the next connection")

	_, err = p.DialContext(ctx, "tcp", "unknown.test:80")
	require.Error(t, err)
	assert.False(t, errors.Is(err, ErrBlocked), "a lookup failure is a network error, not a policy refusal")
}

func TestStrictBlocksRealLoopbackServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	t.Cleanup(srv.Close)
	p := New(config.PolicyStrict, Options{})
	client := &http.Client{Transport: &http.Transport{DialContext: p.DialContext}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	assert.ErrorIs(t, err, ErrBlocked)

	local := New(config.PolicyLocal, Options{})
	client = &http.Client{Transport: &http.Transport{DialContext: local.DialContext}}
	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err = client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestControlCheck(t *testing.T) {
	assert.ErrorIs(t, controlCheck("tcp", "127.0.0.1:80", nil), ErrBlocked)
	assert.ErrorIs(t, controlCheck("tcp", "[::1]:443", nil), ErrBlocked)
	assert.ErrorIs(t, controlCheck("tcp", "garbage", nil), ErrBlocked)
	assert.NoError(t, controlCheck("tcp", "8.8.8.8:53", nil))
}
