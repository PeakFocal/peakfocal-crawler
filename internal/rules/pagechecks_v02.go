// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Page checks added in v0.2.0 (docs/MINOR_RELEASES.md). They read the
// stored page fields, headings and robots strings only.

func checkTitleMultiple(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw.TitleCount < 2 {
		return nil
	}
	return one(in, fmt.Sprintf("The page has %d <title> elements; the first is %s.", in.R.Raw.TitleCount, quote(deref(in.R.Raw.Title))),
		Evidence{Source: EvidenceRaw, Field: "title_count", Value: fmt.Sprint(in.R.Raw.TitleCount)})
}

func checkDescriptionMultiple(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw.DescriptionCount < 2 {
		return nil
	}
	return one(in, fmt.Sprintf("The page has %d meta descriptions; the first is %s.", in.R.Raw.DescriptionCount, quote(deref(in.R.Raw.MetaDescription))),
		Evidence{Source: EvidenceRaw, Field: "description_count", Value: fmt.Sprint(in.R.Raw.DescriptionCount)})
}

// checkHeadingSkipped reports the first heading of the raw HTML that is
// more than one level deeper than the heading before it. Going back up
// any number of levels is fine, and the first heading may be any level.
func checkHeadingSkipped(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	var hs []store.HeadingRow
	for _, h := range in.R.Headings {
		if h.Source == store.SourceRaw {
			hs = append(hs, h)
		}
	}
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].Ordinal < hs[j].Ordinal })
	var skips []Evidence
	for i := 1; i < len(hs); i++ {
		if hs[i].Level > hs[i-1].Level+1 {
			skips = append(skips, Evidence{Source: EvidenceRaw, Field: "heading",
				Value: fmt.Sprintf("h%d %s follows h%d %s", hs[i].Level, quote(hs[i].Text), hs[i-1].Level, quote(hs[i-1].Text))})
		}
	}
	if len(skips) == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("%d heading(s) skip a level; the first is %s.", len(skips), skips[0].Value), skips[:min(len(skips), maxEvidence)]...)
}

func checkCanonicalMissing(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.Status() != 200 || in.R.Indexable == nil || !*in.R.Indexable {
		return nil
	}
	f := in.R.Raw
	if f.CanonicalCount > 0 || len(canonicalTargets(f)) > 0 {
		return nil
	}
	// A canonical that JavaScript adds is one Google accepts, so a
	// rendered page that has one is not reported (CANONICAL_CHANGED_BY_JS
	// covers the change).
	if r := in.R.Rendered; r != nil && (r.CanonicalCount > 0 || len(canonicalTargets(r)) > 0) {
		return nil
	}
	return one(in, "The page names no canonical URL in its <head> or in a Link header.",
		Evidence{Source: EvidenceRaw, Field: "canonical", Value: "(none)"})
}

// bodyCanonicals returns the stored canonical links found in <body>, and
// whether the page records them (files before schema 7 do not).
func bodyCanonicals(f *store.PageFieldsRow) ([]string, bool) {
	if f.BodyCanonicals == nil {
		return nil, false
	}
	var out []string
	if err := json.Unmarshal([]byte(*f.BodyCanonicals), &out); err != nil {
		return nil, false
	}
	return out, true
}

func checkCanonicalOutsideHead(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	list, known := bodyCanonicals(in.R.Raw)
	if !known || len(list) == 0 {
		return nil
	}
	var ev []Evidence
	for _, c := range list[:min(len(list), maxEvidence)] {
		ev = append(ev, Evidence{Source: EvidenceRaw, Field: "body_canonical", Value: c})
	}
	return one(in, fmt.Sprintf("The page has %d rel=canonical link(s) in the <body>, which search engines ignore; the first is %s.", len(list), list[0]), ev...)
}

// checkCanonicalHTTPSToHTTP reports an https page whose head canonical is
// the http URL of the same host. An http page naming its https address is
// what Google prefers, so it is not reported.
func checkCanonicalHTTPSToHTTP(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw.Canonical == nil {
		return nil
	}
	page, err1 := url.Parse(in.URL)
	canon, err2 := url.Parse(*in.R.Raw.Canonical)
	if err1 != nil || err2 != nil || page.Scheme != "https" || canon.Scheme != "http" || !strings.EqualFold(page.Host, canon.Host) {
		return nil
	}
	return one(in, "The https page names the http URL "+*in.R.Raw.Canonical+" as its canonical.",
		Evidence{Source: EvidenceRaw, Field: "canonical", Value: *in.R.Raw.Canonical})
}

// robotsContents returns the content of every robots meta tag and
// X-Robots-Tag value that applies to Googlebot, in the order stored,
// lower-cased, without splitting at commas (a date can hold commas).
func robotsContents(f *store.PageFieldsRow) []string {
	var out []string
	for _, joined := range []string{deref(f.MetaRobots), deref(f.XRobotsTag)} {
		if strings.TrimSpace(joined) == "" {
			continue
		}
		for _, part := range strings.Split(joined, " | ") {
			name, rest, ok := strings.Cut(part, ":")
			name = strings.ToLower(strings.TrimSpace(name))
			if ok && !xrobotsRuleName(name) && !strings.Contains(name, ",") && !strings.Contains(name, " ") {
				if robotsApplies(name) {
					out = append(out, strings.ToLower(strings.TrimSpace(rest)))
				}
				continue
			}
			out = append(out, strings.ToLower(strings.TrimSpace(part)))
		}
	}
	return out
}

// robotsHas reports whether a content value holds a directive; match
// receives each comma-separated item, trimmed, with spaces around a
// colon removed.
func robotsHas(f *store.PageFieldsRow, match func(item string) bool) (string, bool) {
	for _, c := range robotsContents(f) {
		for _, item := range strings.Split(c, ",") {
			item = strings.TrimSpace(item)
			if name, val, ok := strings.Cut(item, ":"); ok {
				item = strings.TrimSpace(name) + ":" + strings.TrimSpace(val)
			}
			if match(item) {
				return item, true
			}
		}
	}
	return "", false
}

func robotsDirective(in PageInput, observed string, match func(string) bool) []Hit {
	if !in.IsHTML() {
		return nil
	}
	item, ok := robotsHas(in.R.Raw, match)
	if !ok {
		return nil
	}
	return one(in, fmt.Sprintf(observed, item), robotsEvidence(in)...)
}

func checkNofollow(in PageInput, _ Params) []Hit {
	return robotsDirective(in, "A robots rule that applies to Googlebot says %s.", func(i string) bool { return i == "nofollow" || i == "none" })
}

func checkSnippetRestricted(in PageInput, _ Params) []Hit {
	return robotsDirective(in, "A robots rule that applies to Googlebot says %s.", func(i string) bool {
		return i == "nosnippet" || i == "max-snippet:0"
	})
}

func checkPageExpiry(in PageInput, _ Params) []Hit {
	return robotsDirective(in, "A robots rule that applies to Googlebot says %s.", func(i string) bool {
		return strings.HasPrefix(i, "unavailable_after:") && len(i) > len("unavailable_after:")
	})
}

func checkNoImageIndex(in PageInput, _ Params) []Hit {
	return robotsDirective(in, "A robots rule that applies to Googlebot says %s.", func(i string) bool { return i == "noimageindex" })
}

func checkNoTranslate(in PageInput, _ Params) []Hit {
	return robotsDirective(in, "A robots rule that applies to Googlebot says %s.", func(i string) bool { return i == "notranslate" })
}

// metaRefreshTarget splits a meta refresh content value ("0; url=/x",
// "5;URL='/x'", "0 /x") into its delay and target, following the WHATWG
// HTML Standard's declarative refresh steps: a number, then separators
// (whitespace, ";" or ","), then an optional "url=" and the URL, which may
// be quoted. ok is false when the value names no URL (a plain reload).
func metaRefreshTarget(content string) (delay, target string, ok bool) {
	s := strings.TrimLeft(content, " \t\n\f\r")
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	if i == 0 {
		return "", "", false
	}
	delay = s[:i]
	if i < len(s) && !strings.ContainsRune(" \t\n\f\r;,", rune(s[i])) {
		return "", "", false
	}
	rest := strings.TrimLeft(s[i:], " \t\n\f\r;,")
	if len(rest) >= 3 && strings.EqualFold(rest[:3], "url") {
		after := strings.TrimLeft(rest[3:], " \t\n\f\r")
		if v, hasEq := strings.CutPrefix(after, "="); hasEq {
			rest = strings.TrimLeft(v, " \t\n\f\r")
		}
	}
	rest = strings.Trim(strings.TrimSpace(rest), `'"`)
	if rest == "" {
		return "", "", false
	}
	return delay, rest, true
}

func checkMetaRefreshRedirect(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw.MetaRefresh == nil {
		return nil
	}
	delay, target, ok := metaRefreshTarget(*in.R.Raw.MetaRefresh)
	if !ok {
		return nil
	}
	return one(in, fmt.Sprintf("The page redirects to %s with a meta refresh after %s second(s).", target, delay),
		Evidence{Source: EvidenceRaw, Field: "meta_refresh", Value: *in.R.Raw.MetaRefresh})
}
