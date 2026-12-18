// SPDX-License-Identifier: Apache-2.0

// Package robots parses robots.txt files and decides whether a URL may be
// crawled, following the Robots Exclusion Protocol, RFC 9309
// (https://www.rfc-editor.org/rfc/rfc9309.html), and Google's
// interpretation of it
// (https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec):
//
//   - The group whose user-agent line equals the crawler's product token,
//     compared case-insensitively, applies; all groups for that token are
//     combined. Without one, the "*" groups apply; without those, nothing
//     is disallowed (RFC 9309 section 2.2.1).
//   - A rule matches when its path pattern matches the start of the URL's
//     path and query. "*" matches any run of characters and a final "$"
//     anchors the pattern at the end of the URL (section 2.2.3).
//   - The most specific match wins: the matching rule with the most octets.
//     When an allow and a disallow rule are equally specific, the allow
//     rule wins (section 2.2.2).
//   - /robots.txt itself is always allowed (section 2.2.2).
//   - Only the first 500 KiB are parsed (section 2.5).
//   - A 4xx response other than 429 means there is no robots.txt: every URL
//     is allowed. A 5xx or 429 response, or a network error, means the
//     file is unreachable: every URL is disallowed (section 2.3.1.3 and
//     2.3.1.4; Google treats 429 as a server error,
//     https://developers.google.com/crawling/docs/troubleshooting/http-status-codes).
//
// Every verdict carries the line that decided it, which the crawl records
// as urls.robots_line. github.com/temoto/robotstxt (pinned in handoff
// section 6) is not used for matching: it matches wildcard patterns
// anywhere in the path rather than from the start, ranks wildcard rules by
// the length of their compiled regular expression, breaks equal-length
// ties by file order, and cannot report the matched line. robots_test.go
// shows each divergence.
package robots

import (
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// MaxBytes is how much of a robots.txt file is parsed.
const MaxBytes = 500 << 10

// Rule is one allow or disallow line.
type Rule struct {
	Allow   bool
	Pattern string
	// Line is the 1-based line number in the file.
	Line int
}

// Group is one group of rules with the user agents it names.
type Group struct {
	Agents []string
	Rules  []Rule
}

// Line is a line the matcher does not use (for example Content-Signal or
// Crawl-delay), kept for the AI-access checks of Phase 3. Group is the
// index into File.Groups, or -1 outside any group.
type Line struct {
	Key   string
	Value string
	Line  int
	Group int
}

// Availability says whether a robots.txt file could be read.
type Availability string

// Availability values (RFC 9309 section 2.3.1).
const (
	Available   Availability = "available"
	Unavailable Availability = "unavailable" // 4xx: no restrictions
	Unreachable Availability = "unreachable" // 5xx, 429 or network error: full disallow
)

// Problem kinds reported in File.Problems.
const (
	ProblemNoSeparator    = "no_separator"     // a line without a colon
	ProblemRuleOutside    = "rule_outside"     // allow or disallow before any user-agent line
	ProblemEmptyAgent     = "empty_user_agent" // a user-agent line with no value
	ProblemPatternNoSlash = "pattern_no_slash" // an allow or disallow path that does not start with / or *
)

// Problem is a line the parser could not use as written, for a linter.
// Collecting problems never changes a verdict: matching treats these
// lines as it did before (a slash-less pattern never matches a path, an
// empty user-agent never matches a crawler).
type Problem struct {
	Kind string
	Line int
	// Text is the line without its comment, trimmed.
	Text string
}

// File is a parsed robots.txt.
type File struct {
	Availability Availability
	StatusCode   int
	Groups       []Group
	Sitemaps     []string
	Other        []Line
	// Problems lists the lines that were ignored because they cannot be
	// read (see the Problem kinds), in file order.
	Problems []Problem
	// Truncated reports that the file exceeded MaxBytes.
	Truncated bool
	// Err describes why an unreachable file could not be read.
	Err string
}

// FromResponse builds the File for an HTTP response. err is a transport
// error (the file is then unreachable).
func FromResponse(status int, body []byte, err error) *File {
	switch {
	case err != nil:
		return &File{Availability: Unreachable, Err: err.Error()}
	case status >= 200 && status < 300:
		f := Parse(body)
		f.StatusCode = status
		return f
	case status == 429 || status >= 500:
		return &File{Availability: Unreachable, StatusCode: status, Err: "status " + strconv.Itoa(status)}
	default:
		// 4xx, and anything else a crawler cannot use (including
		// redirects beyond the follow limit), means no rules apply.
		return &File{Availability: Unavailable, StatusCode: status}
	}
}

// Parse reads a robots.txt body. It never fails: lines it cannot read
// are ignored, as RFC 9309 section 2.2 requires.
func Parse(body []byte) *File {
	f := &File{Availability: Available}
	if len(body) > MaxBytes {
		body = body[:MaxBytes]
		f.Truncated = true
	}
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	cur := -1         // current group
	inAgents := false // the previous meaningful line was a user-agent line
	for i, raw := range strings.Split(string(body), "\n") {
		lineNo := i + 1
		line := raw
		if j := strings.IndexByte(line, '#'); j >= 0 {
			line = line[:j]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			f.Problems = append(f.Problems, Problem{Kind: ProblemNoSeparator, Line: lineNo, Text: line})
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if value == "" {
				f.Problems = append(f.Problems, Problem{Kind: ProblemEmptyAgent, Line: lineNo, Text: line})
			}
			if !inAgents {
				f.Groups = append(f.Groups, Group{})
				cur = len(f.Groups) - 1
			}
			f.Groups[cur].Agents = append(f.Groups[cur].Agents, value)
			inAgents = true
			continue
		case "allow", "disallow":
			inAgents = false
			if cur < 0 {
				// Rules before any user-agent line are ignored.
				f.Problems = append(f.Problems, Problem{Kind: ProblemRuleOutside, Line: lineNo, Text: line})
				continue
			}
			if value == "" {
				// An empty rule matches nothing.
				continue
			}
			if value[0] != '/' && value[0] != '*' {
				f.Problems = append(f.Problems, Problem{Kind: ProblemPatternNoSlash, Line: lineNo, Text: line})
			}
			f.Groups[cur].Rules = append(f.Groups[cur].Rules, Rule{Allow: key == "allow", Pattern: value, Line: lineNo})
		case "sitemap":
			// Sitemap lines are not tied to a group. The value is a
			// URL and keeps its own case.
			f.Sitemaps = append(f.Sitemaps, value)
		default:
			inAgents = false
			f.Other = append(f.Other, Line{Key: key, Value: value, Line: lineNo, Group: cur})
		}
	}
	return f
}

// Verdict is the decision for one URL.
type Verdict struct {
	Allowed bool
	// Line is the deciding rule's line number, 0 when no rule matched.
	Line int
	// Rule is the deciding rule as written ("Disallow: /private/"), or a
	// note when no rule decided: "no matching rule", "robots.txt
	// unavailable (status 404)", "robots.txt unreachable (status 503)".
	Rule string
	// Group is the user agent of the group used, or "" when none applied.
	Group string
}

// String is the form stored in urls.robots_line.
func (v Verdict) String() string {
	if v.Line > 0 {
		return fmt.Sprintf("line %d: %s", v.Line, v.Rule)
	}
	return v.Rule
}

// Match decides whether the crawler with product token token may fetch u.
func (f *File) Match(token string, u *url.URL) Verdict {
	switch f.Availability {
	case Unavailable:
		return Verdict{Allowed: true, Rule: fmt.Sprintf("robots.txt unavailable (status %d): no restrictions", f.StatusCode)}
	case Unreachable:
		return Verdict{Allowed: false, Rule: "robots.txt unreachable (" + f.Err + "): full disallow"}
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	if path == "/robots.txt" {
		return Verdict{Allowed: true, Rule: "robots.txt is always allowed"}
	}
	rules, group := f.rulesFor(token)
	if group == "" {
		return Verdict{Allowed: true, Rule: "no group applies"}
	}
	path = normPercent(path)
	var best *Rule
	bestLen := -1
	for i := range rules {
		r := &rules[i]
		pat := normPercent(r.Pattern)
		if !match(pat, path) {
			continue
		}
		n := len(pat)
		if n > bestLen || (n == bestLen && r.Allow && !best.Allow) {
			best, bestLen = r, n
		}
	}
	if best == nil {
		return Verdict{Allowed: true, Rule: "no matching rule", Group: group}
	}
	kind := "Disallow"
	if best.Allow {
		kind = "Allow"
	}
	return Verdict{Allowed: best.Allow, Line: best.Line, Rule: kind + ": " + best.Pattern, Group: group}
}

// rulesFor returns the combined rules of the groups for token, or of the
// "*" groups, and the user agent that selected them.
func (f *File) rulesFor(token string) ([]Rule, string) {
	token = strings.ToLower(strings.TrimSpace(token))
	var exact, star []Rule
	foundExact, foundStar := false, false
	for _, g := range f.Groups {
		for _, a := range g.Agents {
			name := strings.ToLower(a)
			if j := strings.IndexByte(name, '/'); j >= 0 {
				name = name[:j] // "PeakFocal/1.0" names the product token
			}
			name = strings.TrimSpace(name)
			switch {
			case name == token && token != "":
				exact = append(exact, g.Rules...)
				foundExact = true
			case name == "*":
				star = append(star, g.Rules...)
				foundStar = true
			}
		}
	}
	switch {
	case foundExact:
		return exact, token
	case foundStar:
		return star, "*"
	}
	return nil, ""
}

// match reports whether pattern matches a prefix of path ("*" matches any
// run, a final "$" anchors at the end).
func match(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	if anchored {
		pattern = pattern[:len(pattern)-1]
	}
	// Iterative wildcard matching with backtracking to the last "*".
	p, s := 0, 0
	star, mark := -1, 0
	for s < len(path) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, s
			p++
		case p < len(pattern) && pattern[p] == path[s]:
			p++
			s++
		case p == len(pattern) && !anchored:
			return true
		case star >= 0:
			p = star + 1
			mark++
			s = mark
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

const upperHex = "0123456789ABCDEF"

// normPercent upper-cases percent-encoding hex digits and percent-encodes
// non-ASCII octets, so a pattern written with "é" matches a URL path that
// carries "%C3%A9" (RFC 9309 section 2.2.2).
func normPercent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			b.WriteByte('%')
			b.WriteString(strings.ToUpper(s[i+1 : i+3]))
			i += 2
		case c >= 0x80 || c <= ' ':
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}
