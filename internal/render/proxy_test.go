// SPDX-License-Identifier: Apache-2.0

package render

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

func TestPolicyProxy(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	host := strings.TrimPrefix(site.URL, "http://")
	_, port, _ := net.SplitHostPort(host)
	seen := &lookups{}
	fn := fakeNet{target: host, names: map[string]string{"public.test": "93.184.215.14", "internal.test": "10.1.2.3"}, log: seen}
	pol := netpolicy.New(config.PolicyStrict, netpolicy.Options{Resolver: fn, Dialer: fn})
	px, err := startProxy(pol, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = px.Close() })
	pu, err := url.Parse(px.URL())
	require.NoError(t, err)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}

	get := func(u string) (int, string) {
		f, err := httpGet(t, client, u)
		require.NoError(t, err)
		return f.status, string(f.body)
	}
	// Connections the page did not ask for (interception approves hosts)
	// are refused before any name is resolved.
	code, body := get("http://public.test:" + port + "/about")
	assert.Equal(t, http.StatusForbidden, code)
	assert.Contains(t, body, "not requested by the page")
	_, err = httpGet(t, client, "https://update.example.test/")
	require.Error(t, err)
	assert.Empty(t, seen.list(), "no lookup for an unapproved host")
	assert.True(t, px.wasUnapproved("public.test:"+port), "the refusal is remembered so the page's report can say why")
	assert.False(t, px.wasRefused("public.test:"+port), "not a policy refusal")

	for _, h := range []string{"public.test", "internal.test", "127.0.0.1", "localhost"} {
		px.approve(h + ":" + port)
	}
	code, body = get("http://public.test:" + port + "/about")
	assert.Equal(t, http.StatusOK, code, "a name resolving to a public address goes through")
	assert.Contains(t, body, "<title>")

	for _, u := range []string{
		"http://internal.test:" + port + "/static/private-probe.js", // resolves to 10.1.2.3
		"http://127.0.0.1:" + port + "/static/private-probe.js",     // loopback literal
		"http://localhost:" + port + "/static/private-probe.js",     // reserved name
	} {
		code, _ := get(u)
		assert.Equal(t, http.StatusForbidden, code, u)
		pu, _ := url.Parse(u)
		assert.True(t, px.wasRefused(pu.Host), u)
	}
	assert.Zero(t, site.Hits("/static/private-probe.js"), "the proxy never reached the fixture for a refused address")

	// CONNECT (HTTPS) to an internal name is refused too.
	_, err = httpGet(t, client, "https://internal.test:"+port+"/")
	require.Error(t, err)
	assert.True(t, px.wasRefused("internal.test:"+port))

	// A plain proxy request must use an absolute URL.
	f, err := httpGet(t, nil, px.URL()+"/relative")
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, f.status)
}

// TestProxyTunnelsHTTPS checks a CONNECT tunnel end to end: an approved
// https host answers through the proxy.
func TestProxyTunnelsHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("secret page")) }))
	t.Cleanup(srv.Close)
	px, err := startProxy(netpolicy.New(config.PolicyLocal, netpolicy.Options{}), slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = px.Close() })
	pu, err := url.Parse(px.URL())
	require.NoError(t, err)
	tr, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	tr = tr.Clone()
	tr.Proxy = http.ProxyURL(pu)
	client := &http.Client{Transport: tr}
	_, err = httpGet(t, client, srv.URL+"/")
	require.Error(t, err, "not approved yet")
	px.approve(strings.TrimPrefix(srv.URL, "https://"))
	f, err := httpGet(t, client, srv.URL+"/")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, f.status)
	assert.Equal(t, "secret page", string(f.body))
}

func TestWithPort(t *testing.T) {
	assert.Equal(t, "a:80", withPort("a", "http"))
	assert.Equal(t, "a:443", withPort("a", "https"))
	assert.Equal(t, "a:8080", withPort("a:8080", "http"))
	assert.Equal(t, "[::1]:443", withPort("[::1]", "https"))
}
