// SPDX-License-Identifier: Apache-2.0

package urlx

import (
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

// Scope decides which URLs are internal to a crawl (handoff section 7,
// PRD C2). Every comparison uses normalised URLs, so default ports are
// already gone; a non-default port is part of the site's identity, which
// makes http://127.0.0.1:8080 and http://127.0.0.1:8081 different sites.
// The scheme is ignored, so http and https of one host are one site.
type Scope struct {
	mode   config.Scope
	host   string // lower-case host name without port
	port   string // non-default port or ""
	site   string // registrable domain (eTLD+1), or the host for IPs and single labels
	folder string // path prefix for ScopeFolder, ending in "/"
}

// NewScope builds the scope of a crawl that starts at start, which must
// be normalised (see Parse).
//
//   - ScopeHost: the same host and port.
//   - ScopeSubdomains: the same registrable domain (public suffix list,
//     https://publicsuffix.org/) and port, so www.example.com and
//     blog.example.com are both in. An IP address or a name without a
//     registrable domain (localhost) falls back to the exact host.
//   - ScopeFolder: the same host and port, and a path under the start
//     URL's folder: the path up to and including its last "/". A start
//     URL of /blog/post-1 scopes the crawl to /blog/.
func NewScope(start *url.URL, mode config.Scope) Scope {
	s := Scope{mode: mode, host: strings.ToLower(start.Hostname()), port: start.Port()}
	s.site = registrable(s.host)
	p := start.EscapedPath()
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		s.folder = p[:i+1]
	} else {
		s.folder = "/"
	}
	return s
}

func registrable(host string) string {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return host
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	return d
}

// Contains reports whether the normalised URL u is internal.
func (s Scope) Contains(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if u.Port() != s.port {
		return false
	}
	switch s.mode {
	case config.ScopeSubdomains:
		return host == s.host || registrable(host) == s.site
	case config.ScopeFolder:
		return host == s.host && strings.HasPrefix(u.EscapedPath(), s.folder)
	default:
		return host == s.host
	}
}

// SameHost reports whether a and b have the same host and port. The
// fetcher uses it to keep credentials and custom headers on the start
// host.
func SameHost(a, b *url.URL) bool {
	return strings.EqualFold(a.Hostname(), b.Hostname()) && effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return defaultPort(strings.ToLower(u.Scheme))
}

// Origin returns scheme://host[:port] of u, the unit robots.txt applies
// to (RFC 9309 section 2.3).
func Origin(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}
