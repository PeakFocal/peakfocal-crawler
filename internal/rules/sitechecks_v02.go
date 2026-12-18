// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/sitemap"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// Site checks added in v0.2.0 (docs/MINOR_RELEASES.md).

// checkNearDuplicate reports the members of the near-duplicate groups
// (SimHash distance within analysis.near_duplicate_distance). Exact
// duplicates are left to CONTENT_DUPLICATE.
func checkNearDuplicate(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachDuplicateMember(ctx, "near_content", func(m store.DuplicateMember) error {
		if m.Size < 2 {
			return nil
		}
		return emit(Hit{URLID: m.URLID, URL: m.URL,
			Observed: fmt.Sprintf("The visible text is nearly the same as that of %d other page(s).", m.Size-1),
			Evidence: []Evidence{{URL: m.URL, Source: EvidenceRaw, Field: "near_content_group", Value: strconv.FormatInt(m.GroupID, 10)}}})
	})
}

// checkCanonicalToNonIndexable reports a canonical URL whose own page is
// noindex or blocked by robots.txt. Targets that do not answer 200 are
// CANONICAL_TO_NON_200's, and targets that are themselves canonicalised
// are CANONICAL_CHAIN's.
func checkCanonicalToNonIndexable(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachCanonicalEdge(ctx, func(e store.CanonicalEdge) error {
		if e.TargetID == nil || e.TargetReason == nil {
			return nil
		}
		var got string
		switch *e.TargetReason {
		case "noindex":
			got = "has a noindex rule"
		case "blocked_by_robots":
			got = "is blocked by robots.txt"
		default:
			return nil
		}
		src := EvidenceRaw
		if e.FromHeader {
			src = EvidenceHeader
		}
		return emit(Hit{URLID: e.URLID, URL: e.URL, Observed: "The canonical URL " + e.Target + " " + got + ".",
			Evidence: []Evidence{{URL: e.URL, Source: src, Field: "canonical", Value: e.Target + " (" + got + ")"}}})
	})
}

func checkLinkToRedirect(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
		return fmt.Sprintf("The page links to %d internal URL(s) that redirect, first: %s.", n, e.Value)
	}}
	if err := data.EachLinkToRedirect(ctx, func(l store.LinkToRedirect) error {
		to := ""
		if l.FinalURL != nil && *l.FinalURL != "" {
			to = " (redirects to " + *l.FinalURL + ")"
		}
		return g.add(l.SourceID, l.SourceURL, l.TargetURL, Evidence{URL: l.SourceURL, Source: string(l.Source), Field: "link", Value: l.TargetURL + to})
	}); err != nil {
		return err
	}
	return g.flush()
}

// checkHreflangNoXDefault reports pages with at least two hreflang
// alternates in the HTML or HTTP headers and none of them x-default.
func checkHreflangNoXDefault(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	var (
		cur   store.HreflangFact
		seen  map[string]bool
		first string
		src   string
		xdef  bool
	)
	flush := func() error {
		defer func() { seen, xdef = nil, false }()
		if len(seen) < 2 || xdef {
			return nil
		}
		return emit(Hit{URLID: cur.URLID, URL: cur.URL,
			Observed: fmt.Sprintf("The page has %d hreflang alternates and none is x-default.", len(seen)),
			Evidence: []Evidence{{URL: cur.URL, Source: src, Field: "hreflang", Value: first}}})
	}
	if err := data.EachHreflang(ctx, func(h store.HreflangFact) error {
		if seen != nil && h.URLID != cur.URLID {
			if err := flush(); err != nil {
				return err
			}
		}
		if seen == nil {
			seen, first, src = map[string]bool{}, h.Lang+" "+h.Href, EvidenceRaw
			if h.Source == store.SourceSitemap {
				src = EvidenceSitemap
			}
		}
		cur = h
		seen[strings.ToLower(h.Lang)+" "+h.Href] = true
		if strings.EqualFold(strings.TrimSpace(h.Lang), "x-default") {
			xdef = true
		}
		return nil
	}); err != nil {
		return err
	}
	if seen != nil {
		return flush()
	}
	return nil
}

func checkRobotsUnreachable(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachRobots(ctx, data, func(row store.RobotsFileRow, _ *robots.File, id int64, page string) error {
		if row.Availability != string(robots.Unreachable) {
			return nil
		}
		got := deref(row.Error)
		if row.StatusCode != nil {
			got = "status " + strconv.Itoa(*row.StatusCode)
		}
		return emit(Hit{URLID: id, URL: page, Observed: "robots.txt could not be read (" + got + ").",
			Evidence: []Evidence{{URL: page, Source: EvidenceRobots, Field: row.URL, Value: got}}})
	})
}

var problemText = map[string]string{
	robots.ProblemNoSeparator:    "no colon between field and value",
	robots.ProblemRuleOutside:    "rule before any user-agent line",
	robots.ProblemEmptyAgent:     "user-agent line without a value",
	robots.ProblemPatternNoSlash: "path does not start with / or *",
}

func checkRobotsSyntax(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachRobots(ctx, data, func(row store.RobotsFileRow, f *robots.File, id int64, page string) error {
		if row.Availability != string(robots.Available) {
			return nil
		}
		var ev []Evidence
		for _, pr := range f.Problems {
			if len(ev) < maxEvidence {
				ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: row.URL,
					Value: fmt.Sprintf("line %d: %s (%s)", pr.Line, pr.Text, problemText[pr.Kind])})
			}
		}
		n := len(f.Problems)
		if f.Truncated {
			n++
			if len(ev) < maxEvidence {
				ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: row.URL,
					Value: fmt.Sprintf("the file is longer than %d KiB; the rest is ignored", robots.MaxBytes>>10)})
			}
		}
		if n == 0 {
			return nil
		}
		return emit(Hit{URLID: id, URL: page, Observed: fmt.Sprintf("robots.txt has %d line(s) or part(s) that are ignored, first: %s.", n, ev[0].Value), Evidence: ev})
	})
}

// sitemapRoot returns the page a finding about a sitemap file names: the
// root page of the sitemap's origin.
func sitemapRoot(ctx context.Context, data SiteData, sitemapURL string) (int64, string, bool, error) {
	d, ok := aiData(data)
	if !ok {
		return 0, "", false, nil
	}
	u, err := url.Parse(sitemapURL)
	if err != nil || u.Host == "" {
		return 0, "", false, nil
	}
	return d.RootPage(ctx, strings.ToLower(u.Scheme+"://"+u.Host), strings.ToLower(u.Host))
}

// eachSitemapFile calls fn for each stored sitemap file that has a page
// to name.
func eachSitemapFile(ctx context.Context, data SiteData, fn func(f store.SitemapFileFact, id int64, page string) error) error {
	return data.EachSitemapFile(ctx, func(f store.SitemapFileFact) error {
		id, page, ok, err := sitemapRoot(ctx, data, f.URL)
		if err != nil || !ok {
			return err
		}
		return fn(f, id, page)
	})
}

func sitemapEvidence(page string, f store.SitemapFileFact, value string) Evidence {
	return Evidence{URL: page, Source: EvidenceSitemap, Field: f.URL, Value: value}
}

func readOK(f store.SitemapFileFact) bool { return f.StatusCode != nil && *f.StatusCode == 200 }

func checkSitemapInvalid(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachSitemapFile(ctx, data, func(f store.SitemapFileFact, id int64, page string) error {
		if !readOK(f) || f.Error == nil {
			return nil
		}
		return emit(Hit{URLID: id, URL: page, Observed: "The sitemap " + f.URL + " could not be read: " + *f.Error + ".",
			Evidence: []Evidence{sitemapEvidence(page, f, *f.Error)}})
	})
}

func checkSitemapEmpty(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachSitemapFile(ctx, data, func(f store.SitemapFileFact, id int64, page string) error {
		if !readOK(f) || f.Error != nil || f.Kind != "urlset" || f.Entries != 0 {
			return nil
		}
		return emit(Hit{URLID: id, URL: page, Observed: "The sitemap " + f.URL + " lists no URLs.",
			Evidence: []Evidence{sitemapEvidence(page, f, "0 url entries")}})
	})
}

// checkSitemapNotInRobots reports top-level sitemap files that the
// robots.txt of their origin does not name. Origins without a readable
// robots.txt are not judged.
func checkSitemapNotInRobots(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	d, ok := aiData(data)
	if !ok {
		return nil
	}
	rows, err := d.RobotsFiles(ctx)
	if err != nil {
		return err
	}
	listed := map[string]map[string]bool{} // origin -> sitemap URLs named
	for _, row := range rows {
		if row.Availability != string(robots.Available) {
			continue
		}
		set := map[string]bool{}
		for _, s := range RobotsFileOf(row).Sitemaps {
			set[sitemapKey(s)] = true
		}
		listed[strings.ToLower(row.Origin)] = set
	}
	return eachSitemapFile(ctx, data, func(f store.SitemapFileFact, id int64, page string) error {
		if f.ParentID != nil || !readOK(f) {
			return nil
		}
		u, err := url.Parse(f.URL)
		if err != nil {
			return nil
		}
		set, known := listed[strings.ToLower(u.Scheme+"://"+u.Host)]
		if !known || set[sitemapKey(f.URL)] {
			return nil
		}
		return emit(Hit{URLID: id, URL: page, Observed: "robots.txt has no Sitemap line naming " + f.URL + ".",
			Evidence: []Evidence{sitemapEvidence(page, f, "not listed in robots.txt")}})
	})
}

// sitemapKey compares sitemap URLs written in robots.txt and stored by
// the crawl, which normalised them: default ports, empty paths, dot
// segments and percent-encoding are brought to one form on both sides.
func sitemapKey(s string) string {
	s = strings.TrimSpace(s)
	if n, err := urlx.Normalize(s, nil, urlx.Options{}); err == nil {
		return n
	}
	return s
}

// eachSitemapEntryGroup streams entries and calls hit for each sitemap
// file once, with the entries judged bad by bad.
func eachSitemapEntryGroup(ctx context.Context, data SiteData, bad func(e store.SitemapEntryFact) bool,
	hit func(sitemapURL string, n int, first store.SitemapEntryFact) error) error {
	var (
		cur   int64 = -1
		n     int
		first store.SitemapEntryFact
	)
	flush := func() error {
		if n == 0 {
			return nil
		}
		defer func() { n = 0 }()
		return hit(first.SitemapURL, n, first)
	}
	if err := data.EachSitemapEntry(ctx, func(e store.SitemapEntryFact) error {
		if e.SitemapID != cur {
			if err := flush(); err != nil {
				return err
			}
			cur = e.SitemapID
		}
		if bad(e) {
			if n == 0 {
				first = e
			}
			n++
		}
		return nil
	}); err != nil {
		return err
	}
	return flush()
}

func checkSitemapHTTPURLs(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachSitemapEntryGroup(ctx, data, func(e store.SitemapEntryFact) bool {
		return strings.HasPrefix(strings.ToLower(e.SitemapURL), "https://") && strings.HasPrefix(strings.ToLower(e.Loc), "http://")
	}, func(sm string, n int, first store.SitemapEntryFact) error {
		id, page, ok, err := sitemapRoot(ctx, data, sm)
		if err != nil || !ok {
			return err
		}
		f := store.SitemapFileFact{URL: sm}
		return emit(Hit{URLID: id, URL: page, Observed: fmt.Sprintf("The https sitemap %s lists %d http URL(s), first: %s.", sm, n, first.Loc),
			Evidence: []Evidence{sitemapEvidence(page, f, first.Loc)}})
	})
}

var w3cDatetime = regexp.MustCompile(`^(\d{4})(?:-(\d{2})(?:-(\d{2})(?:T(\d{2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?(Z|[+-](\d{2}):(\d{2})))?)?)?$`)

// validW3CDatetime reports whether s is a W3C Datetime (the profile of
// ISO 8601 that the sitemaps.org protocol names for lastmod): YYYY,
// YYYY-MM, YYYY-MM-DD, or a date with hh:mm or hh:mm:ss[.s] and a time
// zone designator.
func validW3CDatetime(s string) bool {
	m := w3cDatetime.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return false
	}
	atoi := func(v string) int { n, _ := strconv.Atoi(v); return n }
	if m[2] != "" {
		if mo := atoi(m[2]); mo < 1 || mo > 12 {
			return false
		}
	}
	if m[3] != "" {
		if _, err := time.Parse("2006-01-02", m[1]+"-"+m[2]+"-"+m[3]); err != nil {
			return false
		}
	}
	if m[4] != "" {
		if atoi(m[4]) > 23 || atoi(m[5]) > 59 || (m[6] != "" && atoi(m[6]) > 59) {
			return false
		}
	}
	if m[8] != "" && (atoi(m[8]) > 23 || atoi(m[9]) > 59) {
		return false
	}
	return true
}

func checkSitemapLastmod(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachSitemapEntryGroup(ctx, data, func(e store.SitemapEntryFact) bool {
		return e.Lastmod != nil && strings.TrimSpace(*e.Lastmod) != "" && !validW3CDatetime(*e.Lastmod)
	}, func(sm string, n int, first store.SitemapEntryFact) error {
		id, page, ok, err := sitemapRoot(ctx, data, sm)
		if err != nil || !ok {
			return err
		}
		f := store.SitemapFileFact{URL: sm}
		return emit(Hit{URLID: id, URL: page,
			Observed: fmt.Sprintf("The sitemap %s has %d entries with a lastmod that is not a W3C Datetime, first: %s on %s.", sm, n, quote(deref(first.Lastmod)), first.Loc),
			Evidence: []Evidence{sitemapEvidence(page, f, first.Loc+" lastmod "+quote(deref(first.Lastmod)))}})
	})
}

func checkSitemapTooManyURLs(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachSitemapFile(ctx, data, func(f store.SitemapFileFact, id int64, page string) error {
		if f.Truncated == nil || *f.Truncated != sitemap.TruncEntries {
			return nil
		}
		return emit(Hit{URLID: id, URL: page,
			Observed: fmt.Sprintf("The sitemap %s lists more than %d URLs; only the first %d were read.", f.URL, sitemap.MaxEntries, sitemap.MaxEntries),
			Evidence: []Evidence{sitemapEvidence(page, f, fmt.Sprintf("more than %d url entries", sitemap.MaxEntries))}})
	})
}
