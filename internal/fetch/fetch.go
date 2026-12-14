// SPDX-License-Identifier: Apache-2.0

// Package fetch is the crawler's HTTP client (handoff section 7): it
// follows redirects by hand and records every hop, detects loops, stops
// after a hop limit, decompresses gzip, deflate, Brotli and zstd itself,
// decodes HTML to UTF-8 from its declared or detected charset, caps the
// response size and the time per request, and connects only through the
// network policy (internal/netpolicy), which also checks every redirect
// hop.
//
// Credentials and custom headers are sent only to hosts the caller marks
// private (the crawl's own scope), never to a redirect target or external
// link on another host. Credentials and the cookie jar live in memory only.
package fetch

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/publicsuffix"

	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// Defaults (handoff section 12).
const (
	DefaultMaxBytes     = 20 << 20
	DefaultTimeout      = 30 * time.Second
	DefaultMaxRedirects = 10
)

// Redirect outcomes recorded in Response.RedirectError.
const (
	RedirectLoop       = "redirect loop"
	RedirectTooMany    = "too many redirects"
	RedirectNoLocation = "redirect without a Location header"
	RedirectBadTarget  = "redirect to an invalid or unsupported URL"
)

// Options configure a Client.
type Options struct {
	UserAgent string
	// Headers are sent to private hosts only.
	Headers map[string]string
	// Timeout bounds each request, from connecting to the end of the body.
	Timeout time.Duration
	// MaxBytes caps the decoded body; longer bodies are cut and marked
	// Truncated. The compressed transfer is capped at the same size.
	MaxBytes     int64
	MaxRedirects int
	Policy       *netpolicy.Policy
	// BasicAuthUser and BasicAuthPassword are sent to private hosts only.
	BasicAuthUser     string
	BasicAuthPassword string
	// Proxy is an http, https or socks5 proxy URL; ProxyUser and
	// ProxyPassword authenticate to it.
	Proxy         string
	ProxyUser     string
	ProxyPassword string
	// Cookies keeps an in-memory cookie jar for the crawl.
	Cookies bool
	// Private reports whether a URL may receive credentials and custom
	// headers. Nil means no URL may.
	Private func(*url.URL) bool
	// MaxConnsPerHost sizes the idle connection pool per host.
	MaxConnsPerHost int
	// StripParams is passed to URL normalisation of Location headers.
	StripParams []string
	// RootCAs replaces the system certificate pool. It exists for tests
	// that serve the fixture site over https with a self-signed
	// certificate; no configuration file, flag or tool argument sets it.
	RootCAs *x509.CertPool
}

// Client fetches URLs. It is safe for concurrent use.
type Client struct {
	opts   Options
	client *http.Client
	tr     *http.Transport
}

// New builds a Client.
func New(opts Options) (*Client, error) {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxRedirects < 0 {
		opts.MaxRedirects = 0
	}
	if opts.Policy == nil {
		return nil, errors.New("fetch: a network policy is required")
	}
	if opts.MaxConnsPerHost <= 0 {
		opts.MaxConnsPerHost = 5
	}
	tr := &http.Transport{
		DialContext:           opts.Policy.DialContext,
		DisableCompression:    true, // every encoding is decoded here
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          256,
		MaxIdleConnsPerHost:   opts.MaxConnsPerHost + 2,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: opts.Timeout,
		ExpectContinueTimeout: time.Second,
	}
	if opts.RootCAs != nil {
		tr.TLSClientConfig = &tls.Config{RootCAs: opts.RootCAs, MinVersion: tls.VersionTLS12}
	}
	if opts.Proxy != "" {
		pu, err := url.Parse(opts.Proxy)
		if err != nil {
			return nil, fmt.Errorf("fetch: proxy: %w", err)
		}
		if opts.ProxyUser != "" {
			pu.User = url.UserPassword(opts.ProxyUser, opts.ProxyPassword)
		}
		tr.Proxy = http.ProxyURL(pu)
	}
	c := &http.Client{
		Transport: tr,
		// Redirects are followed by hand so every hop is recorded and
		// checked against the network policy.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if opts.Cookies {
		jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
		if err != nil {
			return nil, fmt.Errorf("fetch: cookie jar: %w", err)
		}
		c.Jar = jar
	}
	return &Client{opts: opts, client: c, tr: tr}, nil
}

// Close releases idle connections.
func (c *Client) Close() { c.tr.CloseIdleConnections() }

// Request is one fetch.
type Request struct {
	// URL is absolute and normalised.
	URL string
	// Method is GET (default) or HEAD.
	Method string
	// Accept overrides the Accept header.
	Accept string
	// NoBody skips reading the body (status checks).
	NoBody bool
	// BeforeHop, if set, is called before each redirect hop is requested;
	// an error stops the chain there and is recorded in RedirectError.
	// The crawler uses it to apply robots.txt and its rate cap to hops.
	BeforeHop func(ctx context.Context, next *url.URL) error
}

// Hop is one redirect.
type Hop struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
}

// Response is the outcome of one fetch. StatusCode, Header and Body
// belong to the requested URL's own response; when it redirects, Hops
// records the chain and FinalURL and FinalStatus its end.
type Response struct {
	URL        string
	StatusCode int
	Header     http.Header
	// ContentType is the Content-Type header as sent ("" if absent).
	ContentType string
	// MediaType is the lower-cased media type of ContentType, or the
	// sniffed type when the header is missing (Sniffed is then true).
	MediaType string
	Sniffed   bool
	// Charset is the canonical name of the encoding the HTML body was
	// decoded from; Body is then UTF-8.
	Charset string
	Body    []byte
	// ContentLength is the size of the decoded body read; TransferSize
	// the bytes received on the wire for the body.
	ContentLength int64
	TransferSize  int64
	Truncated     bool
	// Duration is the time from sending the request to the end of the
	// body (or of the headers when the body is not read).
	Duration  time.Duration
	FetchedAt time.Time

	Hops          []Hop
	FinalURL      string
	FinalStatus   int
	RedirectError string
	// RetryAfter is the parsed Retry-After header of a 429 or 503.
	RetryAfter    time.Duration
	HasRetryAfter bool
}

// IsHTML reports whether the response body is an HTML document.
func (r *Response) IsHTML() bool {
	return r.MediaType == "text/html" || r.MediaType == "application/xhtml+xml"
}

// IsRedirect reports whether status is a redirect the client follows.
func IsRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// Do fetches req.URL and follows its redirects. It returns an error only
// when the requested URL itself could not be fetched (network error,
// timeout, policy refusal, cancelled context); a failure later in a
// redirect chain is recorded in Response.RedirectError.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	start, err := url.Parse(req.URL)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", req.URL, err)
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	resp, err := c.one(ctx, method, start, req, !req.NoBody)
	if err != nil {
		return nil, err
	}
	resp.FinalURL, resp.FinalStatus = resp.URL, resp.StatusCode
	if !IsRedirect(resp.StatusCode) {
		return resp, nil
	}
	seen := map[string]bool{resp.URL: true}
	cur, curStatus, curHeader := start, resp.StatusCode, resp.Header
	for {
		loc := curHeader.Get("Location")
		if loc == "" {
			resp.RedirectError = RedirectNoLocation
			return resp, nil
		}
		next, err := urlx.Parse(loc, cur, urlx.Options{StripParams: c.opts.StripParams})
		if err != nil {
			resp.Hops = append(resp.Hops, Hop{From: cur.String(), To: loc, Status: curStatus})
			resp.FinalURL, resp.FinalStatus = "", 0
			resp.RedirectError = RedirectBadTarget
			return resp, nil
		}
		resp.Hops = append(resp.Hops, Hop{From: cur.String(), To: next.String(), Status: curStatus})
		resp.FinalURL, resp.FinalStatus = next.String(), 0
		if seen[next.String()] {
			resp.RedirectError = RedirectLoop
			return resp, nil
		}
		if len(resp.Hops) > c.opts.MaxRedirects {
			resp.RedirectError = RedirectTooMany
			return resp, nil
		}
		seen[next.String()] = true
		if req.BeforeHop != nil {
			if err := req.BeforeHop(ctx, next); err != nil {
				if ctx.Err() != nil {
					return nil, fmt.Errorf("fetch %s: %w", req.URL, ctx.Err())
				}
				resp.RedirectError = "redirect hop not followed: " + err.Error()
				return resp, nil
			}
		}
		// 303 turns any method into GET; other codes keep it.
		hopMethod := method
		if curStatus == http.StatusSeeOther {
			hopMethod = http.MethodGet
		}
		hop, err := c.one(ctx, hopMethod, next, req, false)
		if err != nil {
			if ctx.Err() != nil {
				return nil, fmt.Errorf("fetch %s: %w", req.URL, ctx.Err())
			}
			resp.RedirectError = "redirect target failed: " + err.Error()
			return resp, nil
		}
		resp.FinalStatus = hop.StatusCode
		if !IsRedirect(hop.StatusCode) {
			return resp, nil
		}
		cur, curStatus, curHeader = next, hop.StatusCode, hop.Header
	}
}

func (c *Client) private(u *url.URL) bool { return c.opts.Private != nil && c.opts.Private(u) }

// one performs a single request without following redirects.
func (c *Client) one(ctx context.Context, method string, u *url.URL, req Request, readBody bool) (*Response, error) {
	if err := c.opts.Policy.CheckURL(u); err != nil {
		return nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	hr.Header.Set("User-Agent", c.opts.UserAgent)
	hr.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	accept := req.Accept
	if accept == "" {
		accept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	}
	hr.Header.Set("Accept", accept)
	if c.private(u) {
		for k, v := range c.opts.Headers {
			hr.Header.Set(k, v)
		}
		if c.opts.BasicAuthUser != "" {
			hr.SetBasicAuth(c.opts.BasicAuthUser, c.opts.BasicAuthPassword)
		}
	}
	began := time.Now()
	hresp, err := c.client.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	defer hresp.Body.Close()
	r := &Response{
		URL: u.String(), StatusCode: hresp.StatusCode, Header: hresp.Header,
		ContentType: hresp.Header.Get("Content-Type"), FetchedAt: began,
	}
	if hresp.StatusCode == http.StatusTooManyRequests || hresp.StatusCode == http.StatusServiceUnavailable {
		r.RetryAfter, r.HasRetryAfter = ParseRetryAfter(hresp.Header.Get("Retry-After"), time.Now())
	}
	if mt, _, err := mime.ParseMediaType(r.ContentType); err == nil {
		r.MediaType = strings.ToLower(mt)
	}
	if !readBody || method == http.MethodHead || IsRedirect(hresp.StatusCode) {
		// Drain a little so the connection can be reused.
		_, _ = io.CopyN(io.Discard, hresp.Body, 64<<10)
		r.Duration = time.Since(began)
		return r, nil
	}
	if err := c.readBody(r, hresp); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("fetch %s: read body: %w", u, ctx.Err())
		}
		return nil, fmt.Errorf("fetch %s: read body: %w", u, err)
	}
	r.Duration = time.Since(began)
	return r, nil
}

// countingReader counts bytes read from the wire.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *Client) readBody(r *Response, hresp *http.Response) error {
	wire := &countingReader{r: io.LimitReader(hresp.Body, c.opts.MaxBytes+1)}
	body, closer, err := decoder(wire, hresp.Header.Get("Content-Encoding"))
	if err != nil {
		return err
	}
	defer closer()
	data, err := io.ReadAll(io.LimitReader(body, c.opts.MaxBytes+1))
	r.TransferSize = wire.n
	if err != nil && (wire.n <= c.opts.MaxBytes || !errors.Is(err, io.ErrUnexpectedEOF)) {
		// A compressed stream cut by the wire limit ends unexpectedly;
		// that is truncation, not an error.
		return err
	}
	if int64(len(data)) > c.opts.MaxBytes || wire.n > c.opts.MaxBytes {
		r.Truncated = true
		if int64(len(data)) > c.opts.MaxBytes {
			data = data[:c.opts.MaxBytes]
		}
	}
	r.ContentLength = int64(len(data))
	if r.ContentType == "" {
		r.MediaType = strings.ToLower(strings.SplitN(http.DetectContentType(data), ";", 2)[0])
		r.Sniffed = true
	}
	if r.IsHTML() {
		enc, name, _ := charset.DetermineEncoding(data, r.ContentType)
		r.Charset = name
		if name == "utf-8" {
			data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
		} else if dec, derr := enc.NewDecoder().Bytes(data); derr == nil {
			data = dec
		}
	}
	r.Body = data
	return nil
}

// decoder undoes Content-Encoding, applied in the reverse order of the
// listed codings.
func decoder(r io.Reader, encoding string) (io.Reader, func(), error) {
	var closers []func()
	closeAll := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	codings := strings.Split(encoding, ",")
	for i := len(codings) - 1; i >= 0; i-- {
		switch strings.ToLower(strings.TrimSpace(codings[i])) {
		case "", "identity":
		case "gzip", "x-gzip":
			zr, err := gzip.NewReader(r)
			if err != nil {
				closeAll()
				return nil, nil, fmt.Errorf("gzip: %w", err)
			}
			closers = append(closers, func() { _ = zr.Close() })
			r = zr
		case "deflate":
			// RFC 9110 "deflate" is zlib-wrapped, but some servers send
			// raw deflate; the zlib header tells them apart.
			br := bufio.NewReader(r)
			if h, err := br.Peek(2); err == nil && h[0]&0x0f == 8 && (uint16(h[0])<<8|uint16(h[1]))%31 == 0 {
				zr, err := zlib.NewReader(br)
				if err != nil {
					closeAll()
					return nil, nil, fmt.Errorf("deflate: %w", err)
				}
				closers = append(closers, func() { _ = zr.Close() })
				r = zr
			} else {
				fr := flate.NewReader(br)
				closers = append(closers, func() { _ = fr.Close() })
				r = fr
			}
		case "br":
			r = brotli.NewReader(r)
		case "zstd":
			zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20))
			if err != nil {
				closeAll()
				return nil, nil, fmt.Errorf("zstd: %w", err)
			}
			closers = append(closers, zr.Close)
			r = zr
		default:
			closeAll()
			return nil, nil, fmt.Errorf("unsupported Content-Encoding %q", strings.TrimSpace(codings[i]))
		}
	}
	return r, closeAll, nil
}

// ParseRetryAfter reads a Retry-After value: delay-seconds or an
// HTTP-date (RFC 9110 section 10.2.3,
// https://www.rfc-editor.org/rfc/rfc9110.html#name-retry-after). A date in
// the past gives 0.
func ParseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n < 0 {
			return 0, false
		}
		return time.Duration(n) * time.Second, true
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	if d := t.Sub(now); d > 0 {
		return d, true
	}
	return 0, true
}
