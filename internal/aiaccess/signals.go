// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
)

// Usage-preference vocabularies (handoff section 9, G9).
//
// Content-Signal is Cloudflare's Content Signals Policy
// (https://blog.cloudflare.com/content-signals-policy/, 24 Sep 2025): a
// robots.txt line inside a user-agent group, "Content-Signal: search=yes,
// ai-train=no", with the keys search, ai-input and ai-train and the values
// yes and no; a key that is absent expresses no preference. Cloudflare's
// Markdown for Agents documentation also mentions a content-signal
// response header; that is a Cloudflare convention, not part of a
// standard.
//
// Content-Usage is the IETF AI Preferences working group's form, as of
// draft-ietf-aipref-vocab-08 (14 Sep 2026) and draft-ietf-aipref-attach-05
// (19 Aug 2026), the latest revisions on 22 Nov 2026: a Structured Fields
// Dictionary (RFC 9651, which the drafts cite) of the labels train-ai,
// ai-use and search with the
// token values y and n, sent as the Content-Usage HTTP header field or as
// a robots.txt rule "Content-Usage: [path] train-ai=n" inside a group.
// The vocabulary says unknown labels are ignored and values other than y
// or n, or a dictionary that fails to parse, leave the preference
// unknown; "all of these are not errors". So this package reports them as
// "not recognised" (the preference is unknown), not as syntax errors.
const (
	VocabContentSignal = "content-signal"
	VocabContentUsage  = "content-usage"

	// AIPrefDrafts names the drafts implemented.
	AIPrefDrafts = "draft-ietf-aipref-vocab-08, draft-ietf-aipref-attach-05"
)

// Signal sources.
const (
	SourceRobots = "robots"
	SourceHeader = "header"
)

// Preference is one key of a usage-preference line.
type Preference struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	// Allow is true for yes/y, false for no/n, nil when not recognised.
	Allow *bool `json:"allow,omitempty"`
}

// Signal is one usage-preference line or header value.
type Signal struct {
	Vocabulary string `json:"vocabulary"`
	Source     string `json:"source"`
	// Line is the robots.txt line number (0 for headers).
	Line int `json:"line,omitempty"`
	// Agents are the user agents of the robots.txt group the line is in.
	Agents []string `json:"agents,omitempty"`
	// Path is the path of a Content-Usage robots.txt rule ("" for all).
	Path  string       `json:"path,omitempty"`
	Raw   string       `json:"raw"`
	Prefs []Preference `json:"preferences,omitempty"`
	// Problems lists what was not recognised.
	Problems []string `json:"problems,omitempty"`
	// Ignored lists Content-Usage labels outside the vocabulary, which
	// draft-ietf-aipref-vocab-08 section 6.4 says to ignore (not an error).
	Ignored []string `json:"ignored,omitempty"`
}

// Content-Signal keys and Content-Usage labels.
var (
	contentSignalKeys = []string{"search", "ai-input", "ai-train"}
	contentUsageKeys  = []string{"train-ai", "ai-use", "search"}
)

func known(list []string, k string) bool {
	for _, s := range list {
		if s == k {
			return true
		}
	}
	return false
}

// ParseContentSignal parses the value of a Content-Signal line or header.
func ParseContentSignal(v string) ([]Preference, []string) {
	var prefs []Preference
	var problems []string
	if strings.TrimSpace(v) == "" {
		return nil, []string{"empty Content-Signal value"}
	}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			problems = append(problems, "empty entry between commas")
			continue
		}
		k, val, ok := strings.Cut(part, "=")
		k, val = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(val)
		if !ok {
			problems = append(problems, fmt.Sprintf("%q has no value (expected key=yes or key=no)", part))
			continue
		}
		p := Preference{Key: k, Value: val}
		switch strings.ToLower(val) {
		case "yes":
			p.Allow = ptr(true)
		case "no":
			p.Allow = ptr(false)
		default:
			problems = append(problems, fmt.Sprintf("%s=%s: the value must be yes or no", k, val))
		}
		if !known(contentSignalKeys, k) {
			problems = append(problems, fmt.Sprintf("%q is not a Content-Signal key (search, ai-input, ai-train)", k))
			p.Allow = nil
		}
		prefs = append(prefs, p)
	}
	return prefs, problems
}

// ParseContentUsage parses a Content-Usage header value (an RFC 9651
// dictionary). A dictionary that fails to parse leaves every preference
// unknown. Labels outside the vocabulary are returned as ignored, not as
// problems: draft-ietf-aipref-vocab-08 section 6.4 says they MUST be
// ignored and section 6.5 that such cases are not errors.
func ParseContentUsage(v string) (prefs []Preference, problems, ignored []string) {
	members, err := parseDictionary(v)
	if err != nil {
		return nil, []string{"not a valid Structured Fields dictionary (" + err.Error() + "), so every preference is unknown"}, nil
	}
	for _, m := range members {
		p := Preference{Key: m.key, Value: m.value}
		if !known(contentUsageKeys, m.key) {
			ignored = append(ignored, m.key)
			continue
		}
		switch {
		case m.token && m.value == "y":
			p.Allow = ptr(true)
		case m.token && m.value == "n":
			p.Allow = ptr(false)
		default:
			problems = append(problems, fmt.Sprintf("%s=%s: the value must be the token y or n; the preference is unknown", m.key, m.value))
		}
		prefs = append(prefs, p)
	}
	return prefs, problems, ignored
}

// ParseContentUsageRule parses the value of a robots.txt Content-Usage
// rule: an optional path pattern starting with "/" and then the
// preferences.
func ParseContentUsageRule(v string) (path string, prefs []Preference, problems, ignored []string) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "/") {
		i := strings.IndexAny(v, " \t")
		if i < 0 {
			return v, nil, []string{"a path with no preference after it"}, nil
		}
		path, v = v[:i], strings.TrimSpace(v[i:])
	}
	prefs, problems, ignored = ParseContentUsage(v)
	return path, prefs, problems, ignored
}

// RobotsSignals returns the usage-preference lines of a robots.txt file,
// in file order.
func RobotsSignals(f *robots.File) []Signal {
	var out []Signal
	for _, l := range f.Other {
		var s Signal
		switch l.Key {
		case VocabContentSignal:
			s = Signal{Vocabulary: VocabContentSignal, Raw: l.Value}
			s.Prefs, s.Problems = ParseContentSignal(l.Value)
		case VocabContentUsage:
			s = Signal{Vocabulary: VocabContentUsage, Raw: l.Value}
			s.Path, s.Prefs, s.Problems, s.Ignored = ParseContentUsageRule(l.Value)
		default:
			continue
		}
		s.Source, s.Line = SourceRobots, l.Line
		if l.Group >= 0 && l.Group < len(f.Groups) {
			s.Agents = f.Groups[l.Group].Agents
		} else {
			s.Problems = append(s.Problems, "outside any user-agent group, so it applies to no crawler")
		}
		out = append(out, s)
	}
	return out
}

// HeaderSignals parses usage-preference response headers.
func HeaderSignals(contentUsage, contentSignal string) []Signal {
	var out []Signal
	if contentUsage != "" {
		s := Signal{Vocabulary: VocabContentUsage, Source: SourceHeader, Raw: contentUsage}
		s.Prefs, s.Problems, s.Ignored = ParseContentUsage(contentUsage)
		out = append(out, s)
	}
	if contentSignal != "" {
		s := Signal{Vocabulary: VocabContentSignal, Source: SourceHeader, Raw: contentSignal}
		s.Prefs, s.Problems = ParseContentSignal(contentSignal)
		out = append(out, s)
	}
	return out
}

// Conflict is a contradiction among usage-preference lines.
type Conflict struct {
	Message string   `json:"message"`
	Lines   []int    `json:"lines"`
	Agents  []string `json:"agents,omitempty"`
}

// Conflicts finds contradictions among a robots.txt file's
// usage-preference lines:
//
//   - one group gives the same Content-Signal key different values;
//   - one group gives Content-Usage rules with the same path conflicting
//     values for a label (attach-05 says they apply separately, so under
//     vocab-08 section 5.1 the "n" wins; the file still contradicts
//     itself);
//   - a preference applies only to paths the same group disallows:
//     attach-05 says usage preferences apply only to resources that can
//     be crawled ("no preferences are implied for resources that are
//     disallowed"), so such a line has no effect.
func Conflicts(f *robots.File, signals []Signal) []Conflict {
	var out []Conflict
	type key struct {
		group int
		vocab string
		path  string
		label string
	}
	type seen struct {
		value string
		line  int
	}
	values := map[key]seen{}
	groupOf := map[int]int{}
	for _, l := range f.Other {
		groupOf[l.Line] = l.Group
	}
	reported := map[key]bool{}
	for _, s := range signals {
		if s.Source != SourceRobots {
			continue
		}
		g, ok := groupOf[s.Line]
		if !ok || g < 0 {
			continue
		}
		for _, p := range s.Prefs {
			if p.Allow == nil {
				continue
			}
			k := key{group: g, vocab: s.Vocabulary, path: s.Path, label: p.Key}
			prev, ok := values[k]
			if !ok {
				values[k] = seen{value: strings.ToLower(p.Value), line: s.Line}
				continue
			}
			if prev.value != strings.ToLower(p.Value) && !reported[k] {
				reported[k] = true
				msg := fmt.Sprintf("the group for %s gives %s both %s and %s", strings.Join(s.Agents, ", "), p.Key, prev.value, p.Value)
				if s.Vocabulary == VocabContentUsage {
					msg += " (draft-ietf-aipref-vocab-08 section 5.1 combines them as disallowed)"
				}
				out = append(out, Conflict{Message: msg, Lines: uniqueInts(prev.line, s.Line), Agents: s.Agents})
			}
		}
		if c, ok := noEffect(f, g, s); ok {
			out = append(out, c)
		}
	}
	return out
}

// noEffect reports a preference line whose group disallows every path it
// covers.
func noEffect(f *robots.File, g int, s Signal) (Conflict, bool) {
	grp := f.Groups[g]
	if len(grp.Agents) == 0 || len(s.Prefs) == 0 {
		return Conflict{}, false
	}
	token := strings.TrimSpace(grp.Agents[0])
	if j := strings.IndexByte(token, '/'); j >= 0 {
		token = token[:j]
	}
	path := s.Path
	what := "the whole site"
	if path == "" {
		// A line with no path covers every path; it has no effect only
		// when the group disallows everything ("/" or "/*") and allows
		// nothing.
		all := false
		for _, r := range grp.Rules {
			if r.Allow {
				return Conflict{}, false
			}
			if r.Pattern == "/" || r.Pattern == "/*" {
				all = true
			}
		}
		if !all {
			return Conflict{}, false
		}
		path = "/"
	} else {
		what = path
		// Only a plain Disallow prefix covers everything under the path;
		// a "$" or "*" rule may leave parts of it crawlable, and so may
		// any Allow rule that could match beneath it.
		prefix := strings.TrimSuffix(path, "*")
		covered := false
		for _, r := range grp.Rules {
			plain := !strings.ContainsAny(r.Pattern, "*$")
			switch {
			case !r.Allow && plain && strings.HasPrefix(prefix, r.Pattern):
				covered = true
			case r.Allow && (strings.Contains(r.Pattern, "*") || strings.HasPrefix(strings.TrimSuffix(r.Pattern, "$"), prefix) ||
				strings.HasPrefix(prefix, strings.TrimSuffix(r.Pattern, "$"))):
				return Conflict{}, false
			}
		}
		if !covered {
			return Conflict{}, false
		}
	}
	probe := strings.TrimSuffix(strings.ReplaceAll(path, "*", "x"), "$")
	u, err := url.Parse(probe)
	if err != nil {
		return Conflict{}, false
	}
	v := f.Match(token, &url.URL{Path: u.Path, RawQuery: u.RawQuery})
	if v.Allowed || v.Group == "" {
		return Conflict{}, false
	}
	return Conflict{Message: fmt.Sprintf("line %d gives a usage preference for %s, but the same group disallows it (%s); "+
		"usage preferences apply only to what may be crawled, so this line has no effect", s.Line, what, v.String()),
		Lines: uniqueInts(s.Line, v.Line), Agents: s.Agents}, true
}

func uniqueInts(xs ...int) []int {
	var out []int
	for _, x := range xs {
		if x > 0 && !containsInt(out, x) {
			out = append(out, x)
		}
	}
	sort.Ints(out)
	return out
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func ptr[T any](v T) *T { return &v }
