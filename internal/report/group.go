// SPDX-License-Identifier: Apache-2.0

package report

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
)

// GroupURLs groups URLs by path pattern (PRD F12, Proposed), as a
// stand-in for the page template behind them. Groups come largest first,
// then by pattern; each keeps its first URL (in input order) as an
// example. The pattern of a URL depends on that URL alone (PathPattern),
// so grouping any subset of a finding's URLs gives the same patterns.
func GroupURLs(urls []string) []Group {
	idx := map[string]int{}
	var out []Group
	for _, raw := range urls {
		p := PathPattern(raw)
		i, ok := idx[p]
		if !ok {
			i = len(out)
			idx[p] = i
			out = append(out, Group{Pattern: p, Example: raw})
		}
		out[i].Count++
	}
	slices.SortStableFunc(out, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Pattern, b.Pattern))
	})
	return out
}

// PathPattern returns the path pattern of one URL:
//
//   - scheme and host as they are; a URL without a host is its own
//     pattern;
//   - the first path segment kept, or {n} when it is all digits;
//   - any deeper path collapsed to /* (/blog/a/b is /blog/*);
//   - a path of one segment that is slug-like collapsed to /* as well
//     (/my-first-post and /contact-us/ are /*), while a plain word stays
//     (/about); slug-like means, once a file extension is set aside,
//     words joined by "-" or "_", letters mixed with digits, or
//     percent-encoded characters;
//   - a trailing slash kept on a path that is not collapsed (/shop/);
//   - ?* added when the URL has a query.
//
// The rule is this tool's, not a standard; it reads each URL on its own
// and never the other URLs, so it is deterministic.
func PathPattern(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	base := u.Scheme + "://" + u.Host
	path := u.EscapedPath()
	trimmed := strings.Trim(path, "/")
	segs := strings.Split(trimmed, "/")
	slash := ""
	if strings.HasSuffix(path, "/") {
		slash = "/"
	}
	var p string
	switch {
	case trimmed == "":
		p = "/"
	case len(segs) > 1:
		p = "/" + numericOr(segs[0]) + "/*"
	case numeric(segs[0]):
		p = "/{n}" + slash
	case slugLike(segs[0]):
		p = "/*"
	default:
		p = "/" + segs[0] + slash
	}
	if u.RawQuery != "" {
		p += "?*"
	}
	return base + p
}

func numeric(seg string) bool {
	return seg != "" && strings.Trim(seg, "0123456789") == ""
}

func numericOr(seg string) string {
	if numeric(seg) {
		return "{n}"
	}
	return seg
}

// slugLike reports whether a path segment reads as one of many
// generated names (a post slug, an id) rather than a fixed page name.
func slugLike(seg string) bool {
	if i := strings.LastIndexByte(seg, '.'); i > 0 {
		seg = seg[:i]
	}
	if strings.Contains(seg, "%") {
		return true
	}
	var letters, digits, inWord bool
	words := 0
	for _, r := range seg {
		switch {
		case r == '-' || r == '_':
			inWord = false
			continue
		case r >= '0' && r <= '9':
			digits = true
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			letters = true
		}
		if !inWord {
			words++
			inWord = true
		}
	}
	return words > 1 || (letters && digits)
}
