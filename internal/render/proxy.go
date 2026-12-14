// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

// policyProxy is a local HTTP proxy that reaches the network only through
// the network policy's dialer. The browser sends every connection through
// it (loopback included), so:
//
//   - a page cannot make the browser connect to an internal address under
//     the strict policy: names are resolved and checked by the policy, and
//     the checked address is the one dialled (handoff section 12); request
//     interception (see Pool) checks URLs first, and the proxy is the check
//     that a host name resolving to a private address cannot pass;
//   - the browser makes no connection of its own (component updates,
//     account and search services) to a host the crawl did not touch:
//     only hosts of the page's own document and of requests that request
//     interception let through are approved, for the pool's life, so a
//     connection to any other host is refused before its name is
//     resolved (no calls home). A later connection to an approved host
//     is not checked again.
type policyProxy struct {
	ln      net.Listener
	srv     *http.Server
	policy  *netpolicy.Policy
	tr      *http.Transport
	log     *slog.Logger
	refused sync.Map // "host:port" the policy refused
	// approved holds the "host:port" of requests interception let
	// through; other connections are refused.
	approved sync.Map
	// unapprovedHosts holds hosts refused for want of approval.
	unapprovedHosts sync.Map
	wg              sync.WaitGroup

	connMu sync.Mutex
	conns  map[net.Conn]struct{} // open tunnel ends, closed by Close
	closed bool
}

func startProxy(policy *netpolicy.Policy, log *slog.Logger) (*policyProxy, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("render proxy: %w", err)
	}
	p := &policyProxy{ln: ln, policy: policy, log: log, conns: map[net.Conn]struct{}{}}
	p.tr = &http.Transport{
		DialContext:           policy.DialContext,
		Proxy:                 nil,
		DisableCompression:    true,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
	}
	p.srv = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	p.wg.Go(func() { _ = p.srv.Serve(ln) })
	return p, nil
}

// URL is the proxy address for --proxy-server.
func (p *policyProxy) URL() string { return "http://" + p.ln.Addr().String() }

// track registers the ends of a new tunnel and counts its goroutine in
// wg, under the same lock Close takes, so a tunnel either starts before
// Close waits or not at all.
func (p *policyProxy) track(cs ...net.Conn) bool {
	p.connMu.Lock()
	defer p.connMu.Unlock()
	if p.closed {
		return false
	}
	for _, c := range cs {
		p.conns[c] = struct{}{}
	}
	p.wg.Add(1)
	return true
}

func (p *policyProxy) untrack(cs ...net.Conn) {
	p.connMu.Lock()
	defer p.connMu.Unlock()
	for _, c := range cs {
		delete(p.conns, c)
	}
}

// Close stops the proxy and its connections, tunnels included.
func (p *policyProxy) Close() error {
	p.connMu.Lock()
	p.closed = true
	for c := range p.conns {
		_ = c.Close()
	}
	p.connMu.Unlock()
	err := p.srv.Close()
	p.tr.CloseIdleConnections()
	p.wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// approve lets the browser connect to hostport, because a request the
// page made to it passed interception.
func (p *policyProxy) approve(hostport string) {
	p.approved.Store(strings.ToLower(hostport), struct{}{})
}

func (p *policyProxy) isApproved(hostport string) bool {
	_, ok := p.approved.Load(strings.ToLower(hostport))
	return ok
}

func (p *policyProxy) unapproved(w http.ResponseWriter, hostport string) {
	p.unapprovedHosts.Store(strings.ToLower(hostport), struct{}{})
	p.log.Debug("render proxy refused a connection the page did not request", "host", hostport)
	http.Error(w, "not requested by the page", http.StatusForbidden)
}

// wasUnapproved reports whether a connection to hostport was refused
// because interception had not approved it.
func (p *policyProxy) wasUnapproved(hostport string) bool {
	_, ok := p.unapprovedHosts.Load(strings.ToLower(hostport))
	return ok
}

// wasRefused reports whether the policy refused a connection to hostport.
func (p *policyProxy) wasRefused(hostport string) bool {
	_, ok := p.refused.Load(strings.ToLower(hostport))
	return ok
}

func (p *policyProxy) refuse(w http.ResponseWriter, hostport string, err error) {
	p.refused.Store(strings.ToLower(hostport), struct{}{})
	p.log.Debug("render proxy refused", "host", hostport, "err", err)
	http.Error(w, "blocked by network policy", http.StatusForbidden)
}

// hopHeaders are removed when forwarding (RFC 9110 section 7.6.1).
var hopHeaders = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

func (p *policyProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.connect(w, r)
		return
	}
	if !r.URL.IsAbs() {
		http.Error(w, "proxy needs an absolute URL", http.StatusBadRequest)
		return
	}
	hostport := withPort(r.URL.Host, r.URL.Scheme)
	if !p.isApproved(hostport) {
		p.unapproved(w, hostport)
		return
	}
	if err := p.policy.CheckURL(r.URL); err != nil {
		p.refuse(w, hostport, err)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range hopHeaders {
		out.Header.Del(h)
	}
	resp, err := p.tr.RoundTrip(out)
	if err != nil {
		if errors.Is(err, netpolicy.ErrBlocked) {
			p.refuse(w, hostport, err)
			return
		}
		http.Error(w, "proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, h := range hopHeaders {
		resp.Header.Del(h)
	}
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// connect tunnels a CONNECT request (HTTPS and WebSocket over TLS) to an
// address the policy allows.
func (p *policyProxy) connect(w http.ResponseWriter, r *http.Request) {
	hostport := r.Host
	if _, _, err := net.SplitHostPort(hostport); err != nil {
		http.Error(w, "bad CONNECT target", http.StatusBadRequest)
		return
	}
	if !p.isApproved(hostport) {
		p.unapproved(w, hostport)
		return
	}
	if err := p.policy.CheckURL(&url.URL{Scheme: "https", Host: hostport}); err != nil {
		p.refuse(w, hostport, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	upstream, err := p.policy.DialContext(ctx, "tcp", hostport)
	cancel()
	if err != nil {
		if errors.Is(err, netpolicy.ErrBlocked) {
			p.refuse(w, hostport, err)
			return
		}
		http.Error(w, "proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "proxy: hijacking unsupported", http.StatusInternalServerError)
		return
	}
	client, buf, err := hj.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	if !p.track(client, upstream) {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	if n := buf.Reader.Buffered(); n > 0 {
		pending, _ := buf.Peek(n)
		if _, err := upstream.Write(pending); err != nil {
			_ = client.Close()
			_ = upstream.Close()
			return
		}
	}
	go func() {
		defer p.wg.Done()
		done := make(chan struct{}, 2)
		go func() { _, _ = io.Copy(upstream, client); done <- struct{}{} }()
		go func() { _, _ = io.Copy(client, upstream); done <- struct{}{} }()
		<-done
		_ = client.Close()
		_ = upstream.Close()
		<-done
		p.untrack(client, upstream)
	}()
}

func withPort(host, scheme string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	if scheme == "https" || scheme == "wss" {
		return net.JoinHostPort(strings.Trim(host, "[]"), "443")
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), "80")
}
