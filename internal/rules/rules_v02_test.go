// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/PeakFocal/peakfocal-crawler/internal/sitemap"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Cases for the v0.2.0 rules, merged into the shared harness by
// allPageCases and allSiteCases.

func hd(level int, ordinal int, text string) store.HeadingRow {
	return store.HeadingRow{Source: store.SourceRaw, Level: level, Ordinal: ordinal, Text: text}
}

func v02PageCases() map[string][]pageCase {
	httpsPage := func(mut func(r *store.Result)) PageInput {
		in := with(mut)
		in.URL = "https://h.test/p"
		return in
	}
	return map[string][]pageCase{
		"TITLE_MULTIPLE": {
			pos("two titles", with(func(r *store.Result) { r.Raw.TitleCount = 2 }), "2 <title> elements"),
			neg("one title", with(func(*store.Result) {})),
			neg("not HTML", with(func(r *store.Result) { r.Raw = nil })),
		},
		"DESCRIPTION_MULTIPLE": {
			pos("three descriptions", with(func(r *store.Result) { r.Raw.DescriptionCount = 3 }), "3 meta descriptions"),
			neg("one description", with(func(*store.Result) {})),
			neg("none", with(func(r *store.Result) { r.Raw.DescriptionCount, r.Raw.MetaDescription = 0, nil })),
		},
		"HEADING_LEVEL_SKIPPED": {
			pos("h2 to h4", with(func(r *store.Result) {
				r.Headings = []store.HeadingRow{hd(1, 0, "Top"), hd(2, 1, "A"), hd(4, 2, "Deep")}
			}), `h4 "Deep" follows h2 "A"`),
			pos("h1 straight to h3, listed out of order", with(func(r *store.Result) {
				r.Headings = []store.HeadingRow{hd(3, 1, "Late"), hd(1, 0, "Top")}
			}), `h3 "Late" follows h1 "Top"`),
			neg("steps down one level at a time", with(func(r *store.Result) {
				r.Headings = []store.HeadingRow{hd(1, 0, "Top"), hd(2, 1, "A"), hd(3, 2, "B")}
			})),
			neg("jumping back up is fine", with(func(r *store.Result) {
				r.Headings = []store.HeadingRow{hd(1, 0, "Top"), hd(2, 1, "A"), hd(3, 2, "B"), hd(2, 3, "C")}
			})),
			neg("page starting at h2", with(func(r *store.Result) { r.Headings = []store.HeadingRow{hd(2, 0, "A"), hd(3, 1, "B")} })),
			neg("rendered headings are not judged", with(func(r *store.Result) {
				r.Headings = []store.HeadingRow{{Source: store.SourceRendered, Level: 1, Ordinal: 0, Text: "x"}, {Source: store.SourceRendered, Level: 4, Ordinal: 1, Text: "y"}}
			})),
		},
		"CANONICAL_MISSING": {
			pos("no canonical anywhere", with(func(r *store.Result) {
				r.Raw.Canonical, r.Raw.CanonicalCount, r.Raw.Canonicals = nil, 0, nil
			}), "no canonical URL"),
			neg("head canonical", with(func(*store.Result) {})),
			neg("canonical added by JavaScript", with(func(r *store.Result) {
				r.Raw.Canonical, r.Raw.CanonicalCount, r.Raw.Canonicals = nil, 0, nil
				r.Rendered = &store.PageFieldsRow{Canonical: p(pageURL), CanonicalCount: 1}
			})),
			neg("canonical only in a Link header", with(func(r *store.Result) {
				r.Raw.Canonical, r.Raw.CanonicalCount, r.Raw.CanonicalHeader = nil, 0, p(pageURL)
				r.Raw.Canonicals = p(`["` + pageURL + `"]`)
			})),
			neg("noindex page", with(func(r *store.Result) {
				r.Raw.Canonical, r.Raw.CanonicalCount, r.Raw.Canonicals = nil, 0, nil
				r.Indexable = p(false)
			})),
			neg("404", with(func(r *store.Result) { r.StatusCode = p(404) })),
		},
		"CANONICAL_OUTSIDE_HEAD": {
			pos("body canonical", with(func(r *store.Result) { r.Raw.BodyCanonicals = p(`["http://h.test/x"]`) }), "1 rel=canonical link(s) in the <body>"),
			neg("none in body", with(func(r *store.Result) { r.Raw.BodyCanonicals = p(`[]`) })),
			neg("file from before schema 7 (not assessed)", with(func(*store.Result) {})),
		},
		"CANONICAL_HTTPS_TO_HTTP": {
			pos("https page, http canonical", httpsPage(func(r *store.Result) { r.Raw.Canonical = p("http://h.test/p") }), "names the http URL"),
			neg("https page, https canonical", httpsPage(func(r *store.Result) { r.Raw.Canonical = p("https://h.test/p") })),
			neg("http page naming https is what Google prefers", with(func(r *store.Result) { r.Raw.Canonical = p("https://h.test/p") })),
			neg("another host is not a scheme question", httpsPage(func(r *store.Result) { r.Raw.Canonical = p("http://other.test/p") })),
			neg("no canonical", httpsPage(func(r *store.Result) { r.Raw.Canonical = nil })),
		},
		"NOFOLLOW": {
			pos("nofollow in meta", with(func(r *store.Result) { r.Raw.MetaRobots = p("index, nofollow") }), "nofollow"),
			pos("none in header", with(func(r *store.Result) { r.Raw.XRobotsTag = p("none") }), "none"),
			neg("follow", with(func(*store.Result) {})),
			neg("rule for another crawler", with(func(r *store.Result) { r.Raw.MetaRobots = p("bingbot: nofollow") })),
		},
		"SNIPPET_RESTRICTED": {
			pos("nosnippet", with(func(r *store.Result) { r.Raw.MetaRobots = p("nosnippet") }), "nosnippet"),
			pos("max-snippet: 0 with a space", with(func(r *store.Result) { r.Raw.XRobotsTag = p("googlebot: max-snippet: 0") }), "max-snippet:0"),
			neg("max-snippet above zero", with(func(r *store.Result) { r.Raw.MetaRobots = p("max-snippet:50") })),
			neg("rule for another crawler", with(func(r *store.Result) { r.Raw.MetaRobots = p("bingbot: nosnippet") })),
		},
		"PAGE_EXPIRY": {
			pos("unavailable_after with a comma in the date", with(func(r *store.Result) {
				r.Raw.MetaRobots = p("unavailable_after: Monday, 25-Jun-30 15:00:00 PST")
			}), "unavailable_after:"),
			pos("ISO date in a header", with(func(r *store.Result) { r.Raw.XRobotsTag = p("unavailable_after: 2030-01-01") }), "2030-01-01"),
			neg("no expiry", with(func(*store.Result) {})),
			neg("empty value", with(func(r *store.Result) { r.Raw.MetaRobots = p("unavailable_after:") })),
		},
		"NOIMAGEINDEX": {
			pos("noimageindex", with(func(r *store.Result) { r.Raw.MetaRobots = p("noindex, noimageindex") }), "noimageindex"),
			neg("not present", with(func(*store.Result) {})),
		},
		"NOTRANSLATE": {
			pos("notranslate for googlebot", with(func(r *store.Result) { r.Raw.MetaRobots = p("googlebot: notranslate") }), "notranslate"),
			neg("not present", with(func(*store.Result) {})),
		},
		"META_REFRESH_REDIRECT": {
			pos("instant", with(func(r *store.Result) { r.Raw.MetaRefresh = p("0; url=/new") }), "redirects to /new"),
			pos("delayed, upper case and quoted", with(func(r *store.Result) { r.Raw.MetaRefresh = p("5;URL='http://h.test/new'") }), "after 5 second"),
			neg("plain reload has no URL", with(func(r *store.Result) { r.Raw.MetaRefresh = p("30") })),
			neg("no meta refresh", with(func(*store.Result) {})),
			neg("empty URL", with(func(r *store.Result) { r.Raw.MetaRefresh = p("0; url=") })),
		},
	}
}

func sm(id int64, url string, mut func(*store.SitemapFileFact)) store.SitemapFileFact {
	f := store.SitemapFileFact{ID: id, URL: url, Kind: "urlset", StatusCode: p(200), Entries: 3, Truncated: p("")}
	if mut != nil {
		mut(&f)
	}
	return f
}

func smEntry(id int64, sitemapURL, loc string, lastmod *string) store.SitemapEntryFact {
	return store.SitemapEntryFact{SitemapID: id, SitemapURL: sitemapURL, Loc: loc, Lastmod: lastmod}
}

func v02SiteCases() map[string][]siteCase {
	const sitemapURL, secure = "http://h.test/sitemap.xml", "https://h.test/sitemap.xml"
	return map[string][]siteCase{
		"NEAR_DUPLICATE": {
			{name: "group of two", data: fakeData{dups: map[string][]store.DuplicateMember{"near_content": dup(1, "", 2, 1, 2)}}, want: []string{u(1), u(2)}},
			{name: "exact duplicates are another rule", data: fakeData{dups: map[string][]store.DuplicateMember{"content": dup(1, "", 2, 1, 2)}}},
			{name: "single member", data: fakeData{dups: map[string][]store.DuplicateMember{"near_content": dup(1, "", 1, 1)}}},
		},
		"CANONICAL_TO_NONINDEXABLE": {
			{name: "noindex and blocked targets", data: fakeData{edges: []store.CanonicalEdge{
				{URLID: 1, URL: u(1), Target: u(9), TargetID: p(int64(9)), TargetReason: p("noindex")},
				{URLID: 2, URL: u(2), Target: u(8), TargetID: p(int64(8)), TargetReason: p("blocked_by_robots")},
			}}, want: []string{u(1), u(2)}},
			{name: "indexable, canonicalised and uncrawled targets", data: fakeData{edges: []store.CanonicalEdge{
				{URLID: 1, URL: u(1), Target: u(9), TargetID: p(int64(9))},
				{URLID: 2, URL: u(2), Target: u(8), TargetID: p(int64(8)), TargetReason: p("canonicalised")},
				{URLID: 3, URL: u(3), Target: "http://x.test/"},
			}}},
		},
		"INTERNAL_LINK_TO_REDIRECT": {
			{name: "grouped per page", data: fakeData{redirectLinks: []store.LinkToRedirect{
				{SourceID: 1, SourceURL: u(1), TargetURL: u(5), Source: store.SourceRaw, Hops: 1, FinalURL: p(u(6))},
				{SourceID: 1, SourceURL: u(1), TargetURL: u(7), Source: store.SourceRaw, Hops: 1},
				{SourceID: 2, SourceURL: u(2), TargetURL: u(5), Source: store.SourceRaw, Hops: 2}}}, want: []string{u(1), u(2)}},
			{name: "no such links", data: fakeData{}},
		},
		"HREFLANG_NO_XDEFAULT": {
			{name: "two alternates, no x-default", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "fr", u(2), nil)}}, want: []string{u(1)}},
			{name: "the rendered copy of the same annotations counts once", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "fr", u(2), nil),
				hl(1, store.SourceRendered, "en", u(1), nil), hl(1, store.SourceRendered, "fr", u(2), nil)}}, want: []string{u(1)}},
			{name: "has x-default", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "x-default", u(2), nil)}}},
			{name: "a single self annotation", data: fakeData{hreflang: []store.HreflangFact{hl(1, store.SourceRaw, "en", u(1), nil)}}},
			{name: "sitemap alternates without x-default are judged too", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceSitemap, "en", u(1), nil), hl(1, store.SourceSitemap, "fr", u(2), nil)}}, want: []string{u(1)}},
			{name: "x-default declared only in the sitemap", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "fr", u(2), nil),
				hl(1, store.SourceSitemap, "x-default", u(3), nil)}}},
			{name: "two pages, one with x-default", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "fr", u(2), nil),
				hl(2, store.SourceRaw, "en", u(1), nil), hl(2, store.SourceRaw, "x-default", u(2), nil)}}, want: []string{u(1)}},
		},
		"ROBOTS_TXT_UNREACHABLE": {
			{name: "503", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test", URL: "http://h.test/robots.txt", StatusCode: p(503), Availability: "unreachable"}}},
				want: []string{u(0)}},
			{name: "network error", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test", URL: "http://h.test/robots.txt", Availability: "unreachable", Error: p("connection refused")}}},
				want: []string{u(0)}},
			{name: "404 means no restrictions", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test", URL: "http://h.test/robots.txt", StatusCode: p(404), Availability: "unavailable"}}}},
			{name: "available", data: fakeData{robots: []store.RobotsFileRow{robotsRow("User-agent: *\nDisallow:\n")}}},
		},
		"ROBOTS_TXT_SYNTAX": {
			{name: "ignored lines", data: fakeData{robots: []store.RobotsFileRow{robotsRow("Disallow: /x\nUser-agent: *\nDisallow private\n")}}, want: []string{u(0)}},
			{name: "well formed", data: fakeData{robots: []store.RobotsFileRow{robotsRow("User-agent: *\nDisallow: /private/\nSitemap: http://h.test/sitemap.xml\n")}}},
			{name: "unreachable files are another rule", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test", URL: "http://h.test/robots.txt", StatusCode: p(500), Availability: "unreachable"}}}},
		},
		"SITEMAP_INVALID": {
			{name: "200 but not a sitemap", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Error = p("not a sitemap") })}}, want: []string{u(0)}},
			{name: "fetch error is not a parse error", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.StatusCode, f.Error = p(404), p("status 404") })}}},
			{name: "valid", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
		},
		"SITEMAP_EMPTY": {
			{name: "urlset without entries", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Entries = 0 })}}, want: []string{u(0)}},
			{name: "index file", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Kind, f.Entries = "index", 0 })}}},
			{name: "unreadable file is another rule", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Entries, f.Error = 0, p("bad xml") })}}},
			{name: "has entries", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
		},
		"SITEMAP_NOT_IN_ROBOTS": {
			{name: "robots.txt names another sitemap", data: fakeData{robots: []store.RobotsFileRow{robotsRow("User-agent: *\nSitemap: http://h.test/other.xml\n")},
				sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}, want: []string{u(0)}},
			{name: "robots.txt has no Sitemap line", data: fakeData{robots: []store.RobotsFileRow{robotsRow("User-agent: *\nDisallow:\n")},
				sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}, want: []string{u(0)}},
			{name: "named, with a differently cased host", data: fakeData{robots: []store.RobotsFileRow{robotsRow("Sitemap: HTTP://H.test/sitemap.xml\n")},
				sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
			{name: "named with the default port and an unnormalised path", data: fakeData{robots: []store.RobotsFileRow{robotsRow("Sitemap: http://h.test:80/a/../sitemap.xml\n")},
				sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
			{name: "child sitemaps of an index are not judged", data: fakeData{robots: []store.RobotsFileRow{robotsRow("Sitemap: http://h.test/index.xml\n")},
				sitemapFiles: []store.SitemapFileFact{sm(2, sitemapURL, func(f *store.SitemapFileFact) { f.ParentID = p(int64(1)) })}}},
			{name: "no robots.txt to judge by", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
		},
		"SITEMAP_HTTP_URLS": {
			{name: "https sitemap lists http URLs", data: fakeData{sitemapRows: []store.SitemapEntryFact{
				smEntry(1, secure, "http://h.test/a", nil), smEntry(1, secure, "https://h.test/b", nil), smEntry(1, secure, "http://h.test/c", nil)}}, want: []string{u(0)}},
			{name: "https URLs only", data: fakeData{sitemapRows: []store.SitemapEntryFact{smEntry(1, secure, "https://h.test/a", nil)}}},
			{name: "an http sitemap may list http URLs", data: fakeData{sitemapRows: []store.SitemapEntryFact{smEntry(1, sitemapURL, "http://h.test/a", nil)}}},
		},
		"SITEMAP_LASTMOD_INVALID": {
			{name: "bad formats", data: fakeData{sitemapRows: []store.SitemapEntryFact{
				smEntry(1, sitemapURL, "http://h.test/a", p("2026-12-18")), smEntry(1, sitemapURL, "http://h.test/b", p("18/12/2026")),
				smEntry(1, sitemapURL, "http://h.test/c", p("2026-02-30"))}}, want: []string{u(0)}},
			{name: "a time without a zone", data: fakeData{sitemapRows: []store.SitemapEntryFact{smEntry(1, sitemapURL, "http://h.test/a", p("2026-12-18T09:30:00"))}}, want: []string{u(0)}},
			{name: "valid forms", data: fakeData{sitemapRows: []store.SitemapEntryFact{
				smEntry(1, sitemapURL, "http://h.test/a", p("2026")), smEntry(1, sitemapURL, "http://h.test/b", p("2026-12")),
				smEntry(1, sitemapURL, "http://h.test/c", p("2026-12-18")), smEntry(1, sitemapURL, "http://h.test/d", p("2026-12-18T09:30Z")),
				smEntry(1, sitemapURL, "http://h.test/e", p("2026-12-18T09:30:15.25+05:30"))}}},
			{name: "a missing lastmod is not a finding", data: fakeData{sitemapRows: []store.SitemapEntryFact{smEntry(1, sitemapURL, "http://h.test/a", nil)}}},
		},
		"SITEMAP_TOO_MANY_URLS": {
			{name: "cut at the entry limit", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Truncated = p(sitemap.TruncEntries) })}}, want: []string{u(0)}},
			{name: "cut at the byte limit is v0.3.0's", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Truncated = p(sitemap.TruncBytes) })}}},
			{name: "read whole", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, nil)}}},
			{name: "stored before schema 7 (not assessed)", data: fakeData{sitemapFiles: []store.SitemapFileFact{sm(1, sitemapURL, func(f *store.SitemapFileFact) { f.Truncated = nil })}}},
		},
	}
}

func TestValidW3CDatetime(t *testing.T) {
	for _, ok := range []string{"2026", "2026-12", "2026-12-18", "2026-12-18T09:30Z", "2026-12-18T09:30:00+01:00", "2026-12-18T23:59:59.999-08:00"} {
		assert.True(t, validW3CDatetime(ok), ok)
	}
	for _, bad := range []string{"", "26-12-18", "2026-13-01", "2026-12-32", "2026-02-30", "2026-12-18T09:30", "2026-12-18 09:30:00Z", "2026-12-18T24:00Z", "2026-12-18T09:30+99:99", "yesterday"} {
		assert.False(t, validW3CDatetime(bad), bad)
	}
}

func TestMetaRefreshTarget(t *testing.T) {
	for in, want := range map[string]string{"0; url=/a": "/a", "5;URL='/b'": "/b", `3; Url = "/c"`: "/c", "0,url=/d": "/d", "0; /e": "/e", "0 url=/f": "/f", "2 ; url = '/g'": "/g"} {
		_, got, ok := metaRefreshTarget(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "30", "0;", "0; url=", "0;  ", "url=/x", "soon", "5s", "5abc"} {
		_, _, ok := metaRefreshTarget(in)
		assert.False(t, ok, in)
	}
}
