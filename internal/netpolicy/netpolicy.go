// SPDX-License-Identifier: Apache-2.0

// Package netpolicy decides which network addresses a crawl may reach
// (handoff section 12). The HTTP fetcher dials through Policy.DialContext
// and checks every redirect hop with Policy.CheckURL; the renderer (Phase
// 2) applies the same Policy to every subresource request.
//
// Two presets exist. PolicyLocal, the default for the CLI and desktop app,
// allows every address, because users crawl staging servers and
// localhost. PolicyStrict, for hosted or multi-tenant use and the MCP
// default, blocks loopback, private, link-local, carrier-grade NAT,
// cloud metadata and other special-purpose addresses for IPv4 and IPv6
// (IANA special-purpose registries,
// https://www.iana.org/assignments/iana-ipv4-special-registry/ and
// https://www.iana.org/assignments/iana-ipv6-special-registry/). In strict
// mode the dialer resolves the host name itself, checks every resolved
// address, and connects to a checked address literal, so a DNS answer that
// changes between the check and the connection (DNS rebinding) cannot
// reach a blocked address. A Control hook re-checks the socket's actual
// remote address before connecting.
package netpolicy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

// ErrBlocked wraps every refusal, so the crawler can record it as the
// URL's error rather than a network failure.
var ErrBlocked = errors.New("blocked by network policy")

// Resolver looks up host names; *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Dialer opens connections; *net.Dialer satisfies it.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Options replace the system resolver and dialer, for tests.
type Options struct {
	Resolver Resolver
	Dialer   Dialer
	// DialTimeout bounds one connection attempt. Default 10 s.
	DialTimeout time.Duration
}

// Policy is one preset with its resolver and dialer. It is safe for
// concurrent use.
type Policy struct {
	preset   config.NetworkPolicy
	resolver Resolver
	dialer   Dialer
}

// New returns the policy for a preset. An unknown preset is treated as
// strict, which fails safe.
func New(preset config.NetworkPolicy, opts Options) *Policy {
	if preset != config.PolicyLocal {
		preset = config.PolicyStrict
	}
	p := &Policy{preset: preset, resolver: opts.Resolver, dialer: opts.Dialer}
	if p.resolver == nil {
		p.resolver = net.DefaultResolver
	}
	if p.dialer == nil {
		timeout := opts.DialTimeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
		if preset == config.PolicyStrict {
			d.Control = controlCheck
		}
		p.dialer = d
	}
	return p
}

// Preset returns the policy's preset.
func (p *Policy) Preset() config.NetworkPolicy { return p.preset }

// Strict reports whether the strict preset is active.
func (p *Policy) Strict() bool { return p.preset == config.PolicyStrict }

// CheckURL checks a URL before it is requested: the scheme must be http
// or https, and in strict mode an address literal or a reserved name
// (localhost, metadata host names) is refused. Host names are checked
// again, by address, when the dialer connects.
func (p *Policy) CheckURL(u *url.URL) error {
	if u == nil {
		return fmt.Errorf("%w: no URL", ErrBlocked)
	}
	if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return fmt.Errorf("%w: scheme %q", ErrBlocked, u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("%w: no host in %s", ErrBlocked, u.Redacted())
	}
	if !p.Strict() {
		return nil
	}
	if err := checkName(host); err != nil {
		return err
	}
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return CheckAddr(a)
	}
	return nil
}

// reservedNames are refused in strict mode before any lookup: localhost
// names (RFC 6761 section 6.3) and cloud metadata host names.
func checkName(host string) error {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	switch {
	case h == "localhost", strings.HasSuffix(h, ".localhost"),
		h == "metadata.google.internal", h == "metadata", h == "instance-data", strings.HasSuffix(h, ".internal"):
		return fmt.Errorf("%w: reserved host name %q", ErrBlocked, host)
	}
	return nil
}

// blockedPrefixes lists the special-purpose ranges strict mode refuses. It
// is a function so the package holds no mutable state.
func blockedPrefixes() []netip.Prefix {
	ps := []string{
		// IPv4
		"0.0.0.0/8",        // "this network"
		"10.0.0.0/8",       // private (RFC 1918)
		"100.64.0.0/10",    // carrier-grade NAT (RFC 6598); includes 100.100.100.200 (Alibaba metadata)
		"127.0.0.0/8",      // loopback
		"169.254.0.0/16",   // link-local; includes 169.254.169.254 (AWS, GCP, Azure, OCI metadata)
		"172.16.0.0/12",    // private
		"192.0.0.0/24",     // IETF protocol assignments; includes 192.0.0.192 (Oracle metadata)
		"192.0.2.0/24",     // documentation
		"192.88.99.0/24",   // 6to4 relay anycast (deprecated)
		"192.168.0.0/16",   // private
		"198.18.0.0/15",    // benchmarking
		"198.51.100.0/24",  // documentation
		"203.0.113.0/24",   // documentation
		"224.0.0.0/4",      // multicast
		"240.0.0.0/4",      // reserved, includes the limited broadcast address
		"168.63.129.16/32", // Azure platform (wireserver) endpoint
		// IPv6
		"::/128",        // unspecified
		"::1/128",       // loopback
		"100::/64",      // discard-only
		"2001::/23",     // IETF protocol assignments, includes Teredo
		"2001:db8::/32", // documentation
		"3fff::/20",     // documentation
		"5f00::/16",     // segment routing (SRv6) SIDs
		"fc00::/7",      // unique local; includes fd00:ec2::254 (AWS metadata over IPv6)
		"fe80::/10",     // link-local
		"fec0::/10",     // site-local (deprecated)
		"ff00::/8",      // multicast
	}
	out := make([]netip.Prefix, len(ps))
	for i, s := range ps {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Prefixes that embed an IPv4 address, which is then checked instead.
var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")   // RFC 6052
	nat64Local     = netip.MustParsePrefix("64:ff9b:1::/48") // RFC 8215
	sixToFour      = netip.MustParsePrefix("2002::/16")      // RFC 3056
)

// CheckAddr reports whether strict mode refuses an address. IPv4-mapped
// IPv6 addresses (::ffff:a.b.c.d), NAT64 addresses and 6to4 addresses are
// checked by the IPv4 address they carry.
func CheckAddr(a netip.Addr) error {
	if !a.IsValid() {
		return fmt.Errorf("%w: invalid address", ErrBlocked)
	}
	a = a.WithZone("")
	orig := a
	if a.Is4In6() {
		a = a.Unmap()
	}
	if a.Is6() {
		b := a.As16()
		switch {
		case nat64WellKnown.Contains(a):
			a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
		case nat64Local.Contains(a):
			// RFC 8215 prefixes are local-use: never public.
			return fmt.Errorf("%w: %s is a local-use NAT64 address", ErrBlocked, orig)
		case sixToFour.Contains(a):
			a = netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]})
		}
	}
	for _, p := range blockedPrefixes() {
		if p.Contains(a) {
			return fmt.Errorf("%w: %s is in %s", ErrBlocked, orig, p)
		}
	}
	return nil
}

// DialContext connects to address (host:port). In local mode it dials as
// given. In strict mode it resolves the host, drops refused addresses,
// and dials the remaining address literals in order; if none remain the
// dial fails with ErrBlocked.
func (p *Policy) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if !p.Strict() {
		c, err := p.dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, fmt.Errorf("dial %s: %w", address, err)
		}
		return c, nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	if err := checkName(host); err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		lookupNet := "ip"
		switch network {
		case "tcp4", "udp4":
			lookupNet = "ip4"
		case "tcp6", "udp6":
			lookupNet = "ip6"
		}
		addrs, err = p.resolver.LookupNetIP(ctx, lookupNet, host)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", host, err)
		}
	}
	var refused []error
	var dialErrs []error
	for _, a := range addrs {
		if err := CheckAddr(a); err != nil {
			refused = append(refused, err)
			continue
		}
		c, err := p.dialer.DialContext(ctx, network, net.JoinHostPort(a.Unmap().String(), port))
		if err == nil {
			return c, nil
		}
		dialErrs = append(dialErrs, err)
		if ctx.Err() != nil {
			break
		}
	}
	if len(dialErrs) > 0 {
		return nil, fmt.Errorf("dial %s: %w", address, errors.Join(dialErrs...))
	}
	if len(refused) > 0 {
		return nil, fmt.Errorf("dial %s: %w", host, errors.Join(refused...))
	}
	return nil, fmt.Errorf("dial %s: %w: no addresses", host, ErrBlocked)
}

// controlCheck runs just before connect(2) on the real socket and refuses
// a blocked remote address, in case anything reached the dialer without
// going through DialContext's checks.
func controlCheck(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: unparsable socket address %q", ErrBlocked, address)
	}
	return CheckAddr(ap.Addr())
}
