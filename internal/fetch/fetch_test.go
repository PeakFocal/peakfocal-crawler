// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

func newClient(t *testing.T, mod func(*Options)) *Client {
	t.Helper()
	o := Options{UserAgent: "TestBot/1.0", Policy: netpolicy.New(config.PolicyLocal, netpolicy.Options{}), MaxRedirects: 10}
	if mod != nil {
		mod(&o)
	}
	c, err := New(o)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	return c
}

func TestRedirects(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	c := newClient(t, nil)
	ctx := t.Context()

	r, err := c.Do(ctx, Request{URL: site.URL + "/redirect/chain-1"})
	require.NoError(t, err)
	assert.Equal(t, 301, r.StatusCode)
	assert.Equal(t, []Hop{
		{From: site.URL + "/redirect/chain-1", To: site.URL + "/redirect/chain-2", Status: 301},
		{From: site.URL + "/redirect/chain-2", To: site.URL + "/redirect/chain-3", Status: 302},
		{From: site.URL + "/redirect/chain-3", To: site.URL + "/redirect/final", Status: 301},
	}, r.Hops)
	assert.Equal(t, site.URL+"/redirect/final", r.FinalURL)
	assert.Equal(t, 200, r.FinalStatus)
	assert.Empty(t, r.RedirectError)
	assert.Nil(t, r.Body, "a redirect's body is not kept")

	for path, want := range map[string]string{
		"/redirect/loop-a": RedirectLoop, "/redirect/self": RedirectLoop,
		"/redirect/too-many": RedirectTooMany, "/redirect/no-location": RedirectNoLocation,
	} {
		r, err := c.Do(ctx, Request{URL: site.URL + path})
		require.NoError(t, err, path)
		assert.Equal(t, want, r.RedirectError, path)
	}
	r, _ = c.Do(ctx, Request{URL: site.URL + "/redirect/loop-a"})
	assert.Len(t, r.Hops, 2)
	r, _ = c.Do(ctx, Request{URL: site.URL + "/redirect/too-many"})
	assert.Len(t, r.Hops, 11, "stops after the eleventh hop exceeds the limit of 10")

	r, err = c.Do(ctx, Request{URL: site.URL + "/redirect/relative"})
	require.NoError(t, err)
	assert.Equal(t, site.URL+"/about", r.FinalURL)
	r, err = c.Do(ctx, Request{URL: site.URL + "/redirect/external"})
	require.NoError(t, err)
	assert.Equal(t, site.ExternalURL+"/ok", r.FinalURL)
	assert.Equal(t, 200, r.FinalStatus)

	short := newClient(t, func(o *Options) { o.MaxRedirects = 2 })
	r, err = short.Do(ctx, Request{URL: site.URL + "/redirect/chain-1"})
	require.NoError(t, err)
	assert.Equal(t, RedirectTooMany, r.RedirectError)
}

func TestCharsets(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	c := newClient(t, nil)
	cases := map[string]struct{ charset, contains string }{
		"/charset/latin1":       {"windows-1252", "<title>Café crème brûlée</title>"},
		"/charset/windows-1252": {"windows-1252", "“quoted” €5 – dash"},
		"/charset/http-equiv":   {"windows-1252", "<title>Señor niño</title>"},
		"/charset/header-wins":  {"utf-8", "café"},
		"/charset/utf8-bom":     {"utf-8", "Zürich"},
		"/charset/shift-jis":    {"shift_jis", "<title>日本語</title>"},
		"/about":                {"utf-8", "About Acme Widgets"},
	}
	for path, want := range cases {
		r, err := c.Do(t.Context(), Request{URL: site.URL + path})
		require.NoError(t, err, path)
		assert.True(t, r.IsHTML(), path)
		assert.Equal(t, want.charset, r.Charset, path)
		assert.Contains(t, string(r.Body), want.contains, path)
		assert.False(t, bytes.HasPrefix(r.Body, []byte("\xef\xbb\xbf")), "BOM removed: %s", path)
	}
	r, err := c.Do(t.Context(), Request{URL: site.URL + "/malformed/no-content-type"})
	require.NoError(t, err)
	assert.Empty(t, r.ContentType)
	assert.True(t, r.Sniffed)
	assert.True(t, r.IsHTML(), "HTML without a Content-Type is sniffed")
	r, err = c.Do(t.Context(), Request{URL: site.URL + "/malformed/text-plain"})
	require.NoError(t, err)
	assert.False(t, r.IsHTML(), "the declared type wins over the content")
}

func TestSizeLimit(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{OversizeBytes: 300 << 10})
	c := newClient(t, func(o *Options) { o.MaxBytes = 100 << 10 })
	for _, p := range []string{"/large/oversized", "/large/chunked"} {
		r, err := c.Do(t.Context(), Request{URL: site.URL + p})
		require.NoError(t, err, p)
		assert.True(t, r.Truncated, p)
		assert.Equal(t, int64(100<<10), r.ContentLength, p)
		assert.Len(t, r.Body, 100<<10, p)
	}
	r, err := c.Do(t.Context(), Request{URL: site.URL + "/about"})
	require.NoError(t, err)
	assert.False(t, r.Truncated)
}

// encodedServer serves one page in the Content-Encoding named by the
// request path, and a gzip bomb.
func encodedServer(t *testing.T, page []byte) *httptest.Server {
	t.Helper()
	enc := func(name string) []byte {
		var buf bytes.Buffer
		switch name {
		case "gzip":
			w := gzip.NewWriter(&buf)
			_, _ = w.Write(page)
			_ = w.Close()
		case "deflate":
			w := zlib.NewWriter(&buf)
			_, _ = w.Write(page)
			_ = w.Close()
		case "rawdeflate":
			w, _ := flate.NewWriter(&buf, flate.BestSpeed)
			_, _ = w.Write(page)
			_ = w.Close()
		case "br":
			w := brotli.NewWriter(&buf)
			_, _ = w.Write(page)
			_ = w.Close()
		case "zstd":
			w, _ := zstd.NewWriter(&buf)
			_, _ = w.Write(page)
			_ = w.Close()
		case "gzip-br":
			var inner bytes.Buffer
			gw := gzip.NewWriter(&inner)
			_, _ = gw.Write(page)
			_ = gw.Close()
			bw := brotli.NewWriter(&buf)
			_, _ = bw.Write(inner.Bytes())
			_ = bw.Close()
		}
		return buf.Bytes()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "gzip, deflate, br, zstd", r.Header.Get("Accept-Encoding"))
		name := strings.TrimPrefix(r.URL.Path, "/")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch name {
		case "rawdeflate":
			w.Header().Set("Content-Encoding", "deflate")
		case "gzip-br":
			w.Header().Set("Content-Encoding", "gzip, br")
		case "bomb":
			w.Header().Set("Content-Encoding", "gzip")
			var buf bytes.Buffer
			gw := gzip.NewWriter(&buf)
			_, _ = gw.Write(make([]byte, 50<<20)) // 50 MB of zeros, about 50 KB compressed
			_ = gw.Close()
			_, _ = w.Write(buf.Bytes())
			return
		case "unknown":
			w.Header().Set("Content-Encoding", "compress")
			_, _ = w.Write(page)
			return
		default:
			w.Header().Set("Content-Encoding", name)
		}
		_, _ = w.Write(enc(name))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDecompression(t *testing.T) {
	page := []byte("<!DOCTYPE html><title>Compressed</title><p>" + strings.Repeat("compressible text ", 500) + "</p>")
	srv := encodedServer(t, page)
	c := newClient(t, func(o *Options) { o.MaxBytes = 1 << 20 })
	for _, name := range []string{"gzip", "deflate", "rawdeflate", "br", "zstd", "gzip-br"} {
		r, err := c.Do(t.Context(), Request{URL: srv.URL + "/" + name})
		require.NoError(t, err, name)
		assert.Equal(t, page, r.Body, name)
		assert.Equal(t, int64(len(page)), r.ContentLength, name)
		assert.Less(t, r.TransferSize, int64(len(page)), "%s: wire size is the compressed size", name)
	}
	r, err := c.Do(t.Context(), Request{URL: srv.URL + "/bomb"})
	require.NoError(t, err)
	assert.True(t, r.Truncated, "a decompression bomb stops at the size limit")
	assert.Equal(t, int64(1<<20), r.ContentLength)
	_, err = c.Do(t.Context(), Request{URL: srv.URL + "/unknown"})
	assert.ErrorContains(t, err, "unsupported Content-Encoding")
}

func TestTimeoutAndCancel(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 2 * time.Second, HangDelay: time.Minute})
	c := newClient(t, func(o *Options) { o.Timeout = 300 * time.Millisecond })
	start := time.Now()
	_, err := c.Do(t.Context(), Request{URL: site.URL + "/slow/hang"})
	require.Error(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
	_, err = c.Do(t.Context(), Request{URL: site.URL + "/slow/trickle"})
	require.Error(t, err, "the timeout covers the body, not only the headers")

	long := newClient(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	start = time.Now()
	_, err = long.Do(ctx, Request{URL: site.URL + "/slow/hang"})
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	d, ok := ParseRetryAfter("120", now)
	assert.True(t, ok)
	assert.Equal(t, 2*time.Minute, d)
	d, ok = ParseRetryAfter("Sun, 22 Nov 2026 12:00:30 GMT", now)
	assert.True(t, ok)
	assert.Equal(t, 30*time.Second, d)
	d, ok = ParseRetryAfter("Wed, 21 Oct 2015 07:28:00 GMT", now)
	assert.True(t, ok)
	assert.Zero(t, d)
	for _, bad := range []string{"", "soon", "-5"} {
		_, ok = ParseRetryAfter(bad, now)
		assert.False(t, ok, bad)
	}

	site := fixturesite.NewServer(t, nil)
	c := newClient(t, nil)
	r, err := c.Do(t.Context(), Request{URL: site.URL + "/ratelimit/always"})
	require.NoError(t, err)
	assert.Equal(t, 429, r.StatusCode)
	assert.True(t, r.HasRetryAfter)
	assert.Equal(t, time.Second, r.RetryAfter)
}

func TestCredentialsStayOnPrivateHosts(t *testing.T) {
	type seen struct{ auth, custom, ua string }
	var mu sync.Mutex
	got := map[string]seen{}
	record := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			got[name+r.URL.Path] = seen{r.Header.Get("Authorization"), r.Header.Get("X-Custom"), r.Header.Get("User-Agent")}
			mu.Unlock()
			_, _ = w.Write([]byte("<title>ok</title>"))
		}
	}
	other := httptest.NewServer(record("other"))
	t.Cleanup(other.Close)
	mux := http.NewServeMux()
	mux.HandleFunc("/page", record("own"))
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/landing", http.StatusFound)
	})
	own := httptest.NewServer(mux)
	t.Cleanup(own.Close)
	ownURL, _ := url.Parse(own.URL)

	c := newClient(t, func(o *Options) {
		o.BasicAuthUser, o.BasicAuthPassword = "alice", "s3cret"
		o.Headers = map[string]string{"X-Custom": "yes"}
		o.Private = func(u *url.URL) bool { return u.Host == ownURL.Host }
	})
	_, err := c.Do(t.Context(), Request{URL: own.URL + "/page"})
	require.NoError(t, err)
	_, err = c.Do(t.Context(), Request{URL: own.URL + "/away"})
	require.NoError(t, err)
	_, err = c.Do(t.Context(), Request{URL: other.URL + "/direct"})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	assert.NotEmpty(t, got["own/page"].auth)
	assert.Equal(t, "yes", got["own/page"].custom)
	assert.Equal(t, "TestBot/1.0", got["own/page"].ua)
	for _, k := range []string{"other/landing", "other/direct"} {
		assert.Empty(t, got[k].auth, k)
		assert.Empty(t, got[k].custom, k)
		assert.Equal(t, "TestBot/1.0", got[k].ua, k)
	}
}

func TestHEADAndCookies(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "s", Value: "1", Path: "/"})
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("s"); err == nil {
			_, _ = w.Write([]byte("cookie"))
			return
		}
		_, _ = w.Write([]byte("none"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	for _, on := range []bool{true, false} {
		c := newClient(t, func(o *Options) { o.Cookies = on })
		_, err := c.Do(t.Context(), Request{URL: srv.URL + "/set"})
		require.NoError(t, err)
		r, err := c.Do(t.Context(), Request{URL: srv.URL + "/check"})
		require.NoError(t, err)
		want := "none"
		if on {
			want = "cookie"
		}
		assert.Equal(t, want, string(r.Body))
	}
	site := fixturesite.NewServer(t, nil)
	r, err := newClient(t, nil).Do(t.Context(), Request{URL: site.URL + "/about", Method: http.MethodHead})
	require.NoError(t, err)
	assert.Equal(t, 200, r.StatusCode)
	assert.Empty(t, r.Body)
}

// fakeNet resolves names from a table and connects every dial to one
// local server, standing in for public hosts.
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

// TestStrictPolicyRevalidatesRedirects follows a redirect from a public
// host to a host that resolves to loopback and to a metadata address
// literal: the strict policy refuses the hop.
func TestStrictPolicyRevalidatesRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/to-internal", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://internal.test/admin", http.StatusFound)
	})
	mux.HandleFunc("/to-metadata", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	})
	mux.HandleFunc("/to-public", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://other-public.test/ok", http.StatusFound)
	})
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	fn := fakeNet{target: srv.Listener.Addr().String(), names: map[string]string{
		"public.test": "93.184.215.14", "other-public.test": "93.184.215.15", "internal.test": "10.0.0.7",
	}}
	strict := netpolicy.New(config.PolicyStrict, netpolicy.Options{Resolver: fn, Dialer: fn})
	c := newClient(t, func(o *Options) { o.Policy = strict })

	r, err := c.Do(t.Context(), Request{URL: "http://public.test/to-public"})
	require.NoError(t, err)
	assert.Equal(t, 200, r.FinalStatus)
	assert.Empty(t, r.RedirectError)

	for _, p := range []string{"/to-internal", "/to-metadata"} {
		r, err := c.Do(t.Context(), Request{URL: "http://public.test" + p})
		require.NoError(t, err, p)
		assert.Equal(t, 302, r.StatusCode)
		assert.Contains(t, r.RedirectError, "blocked by network policy", p)
		assert.Zero(t, r.FinalStatus, p)
	}
	_, err = c.Do(t.Context(), Request{URL: "http://internal.test/"})
	assert.ErrorIs(t, err, netpolicy.ErrBlocked)
	site := fixturesite.NewServer(t, nil)
	_, err = newClient(t, func(o *Options) { o.Policy = netpolicy.New(config.PolicyStrict, netpolicy.Options{}) }).
		Do(t.Context(), Request{URL: site.URL + "/"})
	assert.ErrorIs(t, err, netpolicy.ErrBlocked, "strict refuses the loopback fixture")
}

func TestBeforeHop(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	c := newClient(t, nil)
	var seen []string
	r, err := c.Do(t.Context(), Request{URL: site.URL + "/redirect/chain-1", BeforeHop: func(_ context.Context, next *url.URL) error {
		seen = append(seen, next.Path)
		if next.Path == "/redirect/final" {
			return errors.New("not allowed")
		}
		return nil
	}})
	require.NoError(t, err)
	assert.Equal(t, []string{"/redirect/chain-2", "/redirect/chain-3", "/redirect/final"}, seen)
	assert.Equal(t, "redirect hop not followed: not allowed", r.RedirectError)
	assert.Len(t, r.Hops, 3, "the refused hop is still recorded")
	assert.Zero(t, r.FinalStatus, "the refused hop is not requested")
}
