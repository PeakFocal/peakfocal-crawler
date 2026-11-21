// SPDX-License-Identifier: Apache-2.0

// Package urlx parses, normalises, scopes and hashes URLs (handoff
// section 7, "URL normalisation"; PRD C11). Normalisation decides what the
// crawler treats as one URL, so every rule is listed here and each has a
// test in urlx_test.go:
//
//  1. Leading and trailing whitespace is trimmed, and tabs and line breaks
//     inside the reference are removed, as browsers do
//     (https://url.spec.whatwg.org/#concept-basic-url-parser).
//  2. A relative reference is resolved against the base URL
//     (RFC 3986 section 5.2, https://www.rfc-editor.org/rfc/rfc3986.html#section-5.2).
//  3. Only http and https URLs are accepted; other schemes return
//     ErrScheme.
//  4. The scheme and host are lower-cased (RFC 3986 section 6.2.2.1).
//  5. Internationalised host names are converted to punycode with IDNA
//     lookup rules (RFC 5891, via golang.org/x/net/idna).
//  6. The default port (80 for http, 443 for https) and an empty port are
//     removed (RFC 3986 section 6.2.3).
//  7. The fragment is removed: it never reaches the server.
//  8. User information (user:password@) is removed, so credentials never
//     enter a crawl file (handoff section 12).
//  9. An empty path becomes "/" (RFC 3986 section 6.2.3).
//  10. Percent-encoding is normalised in the path and query: hex digits
//     are upper-cased (section 6.2.2.1), encoded unreserved characters
//     (A-Z a-z 0-9 - . _ ~) are decoded (section 6.2.2.2), and characters
//     that may not appear literally (spaces, non-ASCII bytes, a stray %)
//     are percent-encoded as UTF-8.
//  11. Dot segments ("." and "..") are removed from the path
//     (section 5.2.4), after step 10 so "%2E" counts as a dot.
//  12. The query string is otherwise kept as-is: parameter order and
//     values are unchanged. An empty query ("?" alone) is removed.
//  13. Optionally, named query parameters (for example utm_source) are
//     removed; the rest keep their order (Options.StripParams).
//
// Normalisation is idempotent: Normalize(Normalize(u)) == Normalize(u).
package urlx

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/cespare/xxhash/v2"
	"golang.org/x/net/idna"
)

// Errors returned by Normalize.
var (
	ErrScheme = errors.New("unsupported URL scheme")
	ErrURL    = errors.New("invalid URL")
)

// Options tune normalisation.
type Options struct {
	// StripParams names query parameters to remove. Names match exactly
	// (case-sensitive) after percent-decoding.
	StripParams []string
}

// Normalize returns the normalised absolute form of ref, resolved against
// base when ref is relative. base may be nil for an absolute ref.
func Normalize(ref string, base *url.URL, opts Options) (string, error) {
	u, err := Parse(ref, base, opts)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// Parse is Normalize returning a *url.URL whose String() is the normalised
// form.
func Parse(ref string, base *url.URL, opts Options) (*url.URL, error) {
	ref = cleanRef(ref)
	r, err := url.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrURL, ref, err)
	}
	if base != nil {
		r = base.ResolveReference(r)
	}
	scheme := strings.ToLower(r.Scheme)
	if scheme != "http" && scheme != "https" {
		if scheme == "" {
			return nil, fmt.Errorf("%w: %q is not absolute", ErrURL, ref)
		}
		return nil, fmt.Errorf("%w: %q", ErrScheme, scheme)
	}
	host, err := normHost(r.Hostname())
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrURL, ref, err)
	}
	if host == "" {
		return nil, fmt.Errorf("%w: %q has no host", ErrURL, ref)
	}
	port := r.Port()
	if port == defaultPort(scheme) {
		port = ""
	}
	hostport := host
	if strings.Contains(host, ":") { // IPv6 literal
		hostport = "[" + host + "]"
	}
	if port != "" {
		hostport += ":" + port
	}

	path := removeDotSegments(normPercent(r.EscapedPath(), pathChars))
	if path == "" {
		path = "/"
	}
	query := normPercent(r.RawQuery, queryChars)
	if len(opts.StripParams) > 0 && query != "" {
		query = stripParams(query, opts.StripParams)
	}
	out := &url.URL{Scheme: scheme, Host: hostport, Path: mustUnescapePath(path), RawPath: path, RawQuery: query}
	if out.EscapedPath() != path {
		// url.URL could not represent the path through RawPath; fall
		// back to Opaque so String() keeps our exact bytes.
		out = &url.URL{Scheme: scheme, Opaque: "//" + hostport + path, RawQuery: query}
	}
	return out, nil
}

// cleanRef applies rule 1.
func cleanRef(s string) string {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "\t\n\r") {
		s = strings.Map(func(r rune) rune {
			if r == '\t' || r == '\n' || r == '\r' {
				return -1
			}
			return r
		}, s)
	}
	return s
}

func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}

func normHost(h string) (string, error) {
	h = strings.ToLower(h)
	if h == "" {
		return "", nil
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String(), nil
	}
	isASCII := true
	for i := range len(h) {
		if h[i] >= 0x80 {
			isASCII = false
			break
		}
	}
	if isASCII {
		return h, nil
	}
	a, err := idna.Lookup.ToASCII(h)
	if err != nil {
		return "", fmt.Errorf("host %q: %w", h, err)
	}
	return strings.ToLower(a), nil
}

// Characters allowed literally (RFC 3986 section 3.3 and 3.4), besides
// unreserved characters and percent triplets.
const (
	pathChars  = "!$&'()*+,;=:@/"
	queryChars = "!$&'()*+,;=:@/?"
)

func isUnreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~'
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}

const upperHex = "0123456789ABCDEF"

// normPercent applies rule 10 to one component.
func normPercent(s, allowed string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			v := unhex(s[i+1])<<4 | unhex(s[i+2])
			if isUnreserved(v) {
				b.WriteByte(v)
			} else {
				b.WriteByte('%')
				b.WriteByte(upperHex[v>>4])
				b.WriteByte(upperHex[v&15])
			}
			i += 2
		case isUnreserved(c) || strings.IndexByte(allowed, c) >= 0:
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		}
	}
	return b.String()
}

// removeDotSegments is RFC 3986 section 5.2.4.
func removeDotSegments(p string) string {
	if !strings.Contains(p, ".") {
		return p
	}
	in := p
	var out []string
	for in != "" {
		switch {
		case strings.HasPrefix(in, "../"):
			in = in[3:]
		case strings.HasPrefix(in, "./"):
			in = in[2:]
		case strings.HasPrefix(in, "/./"):
			in = in[2:]
		case in == "/.":
			in = "/"
		case strings.HasPrefix(in, "/../"):
			in = in[3:]
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		case in == "/..":
			in = "/"
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		case in == "." || in == "..":
			in = ""
		default:
			start := 0
			if in[0] == '/' {
				start = 1
			}
			j := strings.IndexByte(in[start:], '/')
			if j < 0 {
				out = append(out, in)
				in = ""
			} else {
				out = append(out, in[:start+j])
				in = in[start+j:]
			}
		}
	}
	return strings.Join(out, "")
}

func mustUnescapePath(p string) string {
	s, err := url.PathUnescape(p)
	if err != nil {
		return p
	}
	return s
}

// stripParams applies rule 13.
func stripParams(q string, names []string) string {
	parts := strings.Split(q, "&")
	kept := parts[:0]
	for _, part := range parts {
		name, _, _ := strings.Cut(part, "=")
		if n, err := url.QueryUnescape(name); err == nil {
			name = n
		}
		if slices.Contains(names, name) {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "&")
}

// Hash returns the dedupe key of a normalised URL: xxhash64 as a signed
// 64-bit integer, the type of urls.url_hash (ADR 0021).
func Hash(normalised string) int64 {
	return int64(xxhash.Sum64String(normalised))
}
