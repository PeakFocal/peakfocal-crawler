// SPDX-License-Identifier: Apache-2.0

package parse

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// ApplyHeaders records what the HTTP response headers say about a
// document: rel=canonical and hreflang alternates sent as Link headers
// (RFC 8288, https://www.rfc-editor.org/rfc/rfc8288.html; Google:
// https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls
// and https://developers.google.com/search/docs/specialty/international/localized-versions)
// and every X-Robots-Tag value
// (https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag).
// It works for non-HTML responses too, with p holding only the URL.
func ApplyHeaders(p *PageData, h http.Header, base *url.URL) {
	for _, l := range ParseLinkHeader(h.Values("Link")) {
		abs := l.URL
		if base != nil {
			if u, err := base.Parse(l.URL); err == nil {
				u.Fragment, u.RawFragment = "", ""
				abs = u.String()
			}
		}
		if slices.Contains(l.Rel, "canonical") {
			p.HeaderCanonicals = append(p.HeaderCanonicals, abs)
		}
		if slices.Contains(l.Rel, "alternate") {
			if hl, ok := l.Params["hreflang"]; ok {
				p.HeaderHreflang = append(p.HeaderHreflang, Hreflang{Lang: hl, Href: abs})
			}
		}
	}
	for _, v := range h.Values("X-Robots-Tag") {
		if v = strings.TrimSpace(v); v != "" {
			p.XRobotsTags = append(p.XRobotsTags, v)
		}
	}
}

// LinkValue is one link of a Link header.
type LinkValue struct {
	URL string
	// Rel holds the lower-cased relation types.
	Rel []string
	// Params holds the other parameters, keys lower-cased, quotes removed.
	Params map[string]string
}

// ParseLinkHeader parses Link header values (RFC 8288 section 3).
// Malformed links are skipped.
func ParseLinkHeader(values []string) []LinkValue {
	var out []LinkValue
	for _, v := range values {
		s := v
		for {
			s = strings.TrimLeft(s, " \t,")
			if s == "" || s[0] != '<' {
				break
			}
			end := strings.IndexByte(s, '>')
			if end < 0 {
				break
			}
			l := LinkValue{URL: strings.TrimSpace(s[1:end]), Params: map[string]string{}}
			s = s[end+1:]
			// Parameters until the next comma outside quotes.
			for {
				s = strings.TrimLeft(s, " \t")
				if s == "" || s[0] == ',' {
					break
				}
				if s[0] != ';' {
					// Junk: skip to the next link.
					if i := strings.IndexByte(s, ','); i >= 0 {
						s = s[i:]
					} else {
						s = ""
					}
					break
				}
				s = strings.TrimLeft(s[1:], " \t")
				i := strings.IndexAny(s, "=;,")
				var key, val string
				if i < 0 || s[i] != '=' {
					if i < 0 {
						i = len(s)
					}
					key, s = s[:i], s[i:]
				} else {
					key, s = s[:i], strings.TrimLeft(s[i+1:], " \t")
					if strings.HasPrefix(s, "\"") {
						j := 1
						var b strings.Builder
						for j < len(s) && s[j] != '"' {
							if s[j] == '\\' && j+1 < len(s) {
								j++
							}
							b.WriteByte(s[j])
							j++
						}
						val = b.String()
						s = s[min(j+1, len(s)):]
					} else {
						k := strings.IndexAny(s, ";,")
						if k < 0 {
							k = len(s)
						}
						val, s = strings.TrimSpace(s[:k]), s[k:]
					}
				}
				key = strings.ToLower(strings.TrimSpace(key))
				if key == "rel" {
					l.Rel = append(l.Rel, strings.Fields(strings.ToLower(val))...)
				} else if key != "" {
					if _, dup := l.Params[key]; !dup {
						l.Params[key] = val
					}
				}
			}
			if l.URL != "" {
				out = append(out, l)
			}
		}
	}
	return out
}

// Directives are the indexing rules that apply to a page.
type Directives struct {
	Noindex  bool `json:"noindex"`
	Nofollow bool `json:"nofollow"`
}

// xrobotsRules are X-Robots-Tag rules whose values contain a colon, so a
// "name:" prefix is a rule, not a user agent.
func xrobotsRule(name string) bool {
	switch name {
	case "unavailable_after", "max-snippet", "max-image-preview", "max-video-preview":
		return true
	}
	return false
}

// Directives returns the noindex and nofollow rules that apply to the
// crawlers named by agents (lower-case, for example "googlebot"): robots
// meta tags named "robots" or one of agents, and X-Robots-Tag values with
// no user-agent prefix or a prefix naming one of agents. "none" means
// noindex and nofollow. Rules for other crawlers do not apply.
func (p *PageData) Directives(agents ...string) Directives {
	var d Directives
	apply := func(list string) {
		for _, r := range strings.Split(list, ",") {
			switch strings.ToLower(strings.TrimSpace(r)) {
			case "noindex":
				d.Noindex = true
			case "nofollow":
				d.Nofollow = true
			case "none":
				d.Noindex, d.Nofollow = true, true
			}
		}
	}
	applies := func(name string) bool { return name == "robots" || slices.Contains(agents, name) }
	for _, m := range p.Robots {
		if applies(strings.ToLower(m.Name)) {
			apply(m.Content)
		}
	}
	for _, v := range p.XRobotsTags {
		name, rest, ok := strings.Cut(v, ":")
		name = strings.ToLower(strings.TrimSpace(name))
		if ok && !xrobotsRule(name) && !strings.Contains(name, ",") {
			if slices.Contains(agents, name) {
				apply(rest)
			}
			continue
		}
		apply(v)
	}
	return d
}

// ValidHreflang reports whether an hreflang value is x-default or a
// well-formed BCP 47 language tag (Google Search Central, "Tell Google
// about localized versions of your page": the value is a language code
// in ISO 639-1 format, optionally followed by a region in ISO 3166-1
// Alpha 2 format). Rules judge the value further.
func ValidHreflang(lang string) bool {
	lang = strings.TrimSpace(lang)
	if strings.EqualFold(lang, "x-default") {
		return true
	}
	_, err := language.Parse(lang)
	return err == nil
}
