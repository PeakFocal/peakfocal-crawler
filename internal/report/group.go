// SPDX-License-Identifier: Apache-2.0

package report

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
)

// GroupURLs groups URLs by path pattern (PRD F12, Proposed): scheme and
// host, the first path segment (a numeric one as {n}), /* for a deeper
// path and ?* for a query. Groups come largest first, then by pattern;
// each keeps its first URL (in input order) as an example.
func GroupURLs(urls []string) []Group {
	idx := map[string]int{}
	var out []Group
	for _, raw := range urls {
		p := pattern(raw)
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

func pattern(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	base := u.Scheme + "://" + u.Host
	path := u.EscapedPath()
	segs := strings.Split(strings.Trim(path, "/"), "/")
	var p string
	switch {
	case strings.Trim(path, "/") == "":
		p = "/"
	default:
		first := segs[0]
		if strings.Trim(first, "0123456789") == "" {
			first = "{n}"
		}
		p = "/" + first
		if len(segs) > 1 {
			p += "/*"
		} else if strings.HasSuffix(path, "/") {
			p += "/"
		}
	}
	if u.RawQuery != "" {
		p += "?*"
	}
	return base + p
}
