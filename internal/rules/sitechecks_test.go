// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// fakeData is a hand-built crawl for the site rules.
type fakeData struct {
	links     []store.LinkToError
	chains    map[string][]store.ChainFact
	redirects []store.RedirectFact
	edges     []store.CanonicalEdge
	dups      map[string][]store.DuplicateMember
	hreflang  []store.HreflangFact
	pages     []store.PageFact
	sitemap   []store.PageFact
	entries   int64
	images    []store.ImageFact
	// v0.2.0.
	redirectLinks []store.LinkToRedirect
	sitemapFiles  []store.SitemapFileFact
	sitemapRows   []store.SitemapEntryFact
	// AI access (Phase 3).
	robots    []store.RobotsFileRow
	llms      []store.LLMsTxtRow
	llmsLinks []store.LLMsLinkFact
	agents    *aiaccess.List
}

func each[T any](list []T, fn func(T) error) error {
	for _, v := range list {
		if err := fn(v); err != nil {
			return err
		}
	}
	return nil
}

func (d fakeData) EachLinkToRedirect(_ context.Context, fn func(store.LinkToRedirect) error) error {
	return each(d.redirectLinks, fn)
}
func (d fakeData) EachSitemapFile(_ context.Context, fn func(store.SitemapFileFact) error) error {
	return each(d.sitemapFiles, fn)
}
func (d fakeData) EachSitemapEntry(_ context.Context, fn func(store.SitemapEntryFact) error) error {
	return each(d.sitemapRows, fn)
}

func (d fakeData) EachLinkToError(_ context.Context, fn func(store.LinkToError) error) error {
	return each(d.links, fn)
}
func (d fakeData) EachChain(_ context.Context, kind string, fn func(store.ChainFact) error) error {
	return each(d.chains[kind], fn)
}
func (d fakeData) EachRedirect(_ context.Context, fn func(store.RedirectFact) error) error {
	return each(d.redirects, fn)
}
func (d fakeData) EachCanonicalEdge(_ context.Context, fn func(store.CanonicalEdge) error) error {
	return each(d.edges, fn)
}
func (d fakeData) EachDuplicateMember(_ context.Context, kind string, fn func(store.DuplicateMember) error) error {
	return each(d.dups[kind], fn)
}
func (d fakeData) EachHreflang(_ context.Context, fn func(store.HreflangFact) error) error {
	return each(d.hreflang, fn)
}
func (d fakeData) EachPage(_ context.Context, fn func(store.PageFact) error) error {
	return each(d.pages, fn)
}
func (d fakeData) EachSitemapPage(_ context.Context, fn func(store.PageFact) error) error {
	return each(d.sitemap, fn)
}
func (d fakeData) SitemapURLCount(context.Context) (int64, error) { return d.entries, nil }
func (d fakeData) EachCheckedImage(_ context.Context, fn func(store.ImageFact) error) error {
	return each(d.images, fn)
}

type siteCase struct {
	name   string
	data   fakeData
	params Params
	// want are the URLs the rule names; empty for a negative case.
	want []string
}

func u(i int) string { return "http://h.test/" + string(rune('a'+i)) }

func link(src int, target string, internal bool, state store.URLState, status int) store.LinkToError {
	l := store.LinkToError{SourceID: int64(src), SourceURL: u(src), TargetURL: target, TargetInternal: internal, Source: store.SourceRaw, TargetState: state}
	if status > 0 {
		l.TargetStatus = p(status)
	}
	return l
}

func pf(i int, mut func(*store.PageFact)) store.PageFact {
	f := store.PageFact{URLID: int64(i), URL: u(i), State: store.StateDone, Status: p(200), Indexable: p(true)}
	if mut != nil {
		mut(&f)
	}
	return f
}

func hl(i int, src store.Source, lang, href string, mut func(*store.HreflangFact)) store.HreflangFact {
	h := store.HreflangFact{URLID: int64(i), URL: u(i), Source: src, Lang: lang, Href: href, LangValid: true, HasReturn: p(true)}
	if mut != nil {
		mut(&h)
	}
	return h
}

func img(i int, src string, state store.URLState, status int, size int64) store.ImageFact {
	f := store.ImageFact{PageID: int64(i), PageURL: u(i), Src: src, Source: store.SourceRaw, SrcState: state}
	if status > 0 {
		f.SrcStatus = p(status)
	}
	if size > 0 {
		f.SrcBytes = p(size)
	}
	return f
}

func dup(group int64, value string, size int, ids ...int) []store.DuplicateMember {
	var out []store.DuplicateMember
	for _, i := range ids {
		out = append(out, store.DuplicateMember{GroupID: group, Value: p(value), Size: size, URLID: int64(i), URL: u(i)})
	}
	return out
}

func siteCases() map[string][]siteCase {
	done, failed := store.StateDone, store.StateFailed
	return map[string][]siteCase{
		"BROKEN_INTERNAL_LINK": {
			{name: "404 and failed, grouped per page", data: fakeData{links: []store.LinkToError{
				link(1, u(5), true, done, 404), link(1, u(6), true, failed, 0), link(2, u(5), true, done, 500)}},
				want: []string{u(1), u(2)}},
			{name: "external targets are another rule", data: fakeData{links: []store.LinkToError{link(1, "http://x.test/", false, done, 404)}}},
			{name: "a 3xx target is not broken", data: fakeData{links: []store.LinkToError{link(1, u(5), true, done, 301)}}},
		},
		"BROKEN_EXTERNAL_LINK": {
			{name: "404", data: fakeData{links: []store.LinkToError{link(1, "http://x.test/404", false, done, 404)}}, want: []string{u(1)}},
			{name: "internal", data: fakeData{links: []store.LinkToError{link(1, u(5), true, done, 404)}}},
		},
		"REDIRECT_CHAIN": {
			{name: "two hops", data: fakeData{redirects: []store.RedirectFact{{URLID: 1, URL: u(1), Hops: 2, FinalURL: p(u(9))},
				{URLID: 2, URL: u(2), Hops: 1, FinalURL: p(u(9))}}}, want: []string{u(1)}},
			{name: "custom maximum", params: Params{"max_hops": 0}, data: fakeData{redirects: []store.RedirectFact{{URLID: 2, URL: u(2), Hops: 1}}},
				want: []string{u(2)}},
			{name: "one hop", data: fakeData{redirects: []store.RedirectFact{{URLID: 2, URL: u(2), Hops: 1}}}},
			{name: "loops are another rule", data: fakeData{redirects: []store.RedirectFact{{URLID: 1, URL: u(1), Hops: 3, Error: p("redirect loop at x")}}}},
		},
		"REDIRECT_LOOP": {
			{name: "loop", data: fakeData{chains: map[string][]store.ChainFact{"redirect": {{URLID: 1, URL: u(1), IsLoop: true, Path: `["a","b","a"]`}}}},
				want: []string{u(1)}},
			{name: "chain without loop", data: fakeData{chains: map[string][]store.ChainFact{"redirect": {{URLID: 1, URL: u(1), Length: 3, Path: `["a","b","c"]`}}}}},
		},
		"REDIRECT_TO_ERROR": {
			{name: "to 404, to a failure, broken redirect", data: fakeData{redirects: []store.RedirectFact{
				{URLID: 1, URL: u(1), Hops: 1, FinalURL: p(u(9)), FinalState: p(done), FinalStatus: p(404)},
				{URLID: 2, URL: u(2), Hops: 1, FinalURL: p(u(8)), FinalState: p(failed)},
				{URLID: 3, URL: u(3), Hops: 1, Error: p("redirect without a Location header")},
			}}, want: []string{u(1), u(2), u(3)}},
			{name: "chain stopped at the hop limit, whose end is another redirect", data: fakeData{redirects: []store.RedirectFact{
				{URLID: 4, URL: u(4), Hops: 11, FinalURL: p(u(9)), FinalState: p(done), FinalStatus: p(302), Error: p("too many redirects")},
			}}, want: []string{u(4)}},
			{name: "to 200, not crawled, loop", data: fakeData{redirects: []store.RedirectFact{
				{URLID: 1, URL: u(1), Hops: 1, FinalURL: p(u(9)), FinalState: p(done), FinalStatus: p(200)},
				{URLID: 2, URL: u(2), Hops: 1, FinalURL: p("http://x.test/")},
				{URLID: 3, URL: u(3), Hops: 2, Error: p("redirect loop at a")},
			}}},
		},
		"CANONICAL_TO_NON_200": {
			{name: "404 and failed", data: fakeData{edges: []store.CanonicalEdge{
				{URLID: 1, URL: u(1), Target: u(9), TargetID: p(int64(9)), TargetState: p("done"), TargetCode: p(404)},
				{URLID: 2, URL: u(2), Target: u(8), TargetID: p(int64(8)), TargetState: p("failed")},
			}}, want: []string{u(1), u(2)}},
			{name: "200 and not crawled", data: fakeData{edges: []store.CanonicalEdge{
				{URLID: 1, URL: u(1), Target: u(9), TargetID: p(int64(9)), TargetState: p("done"), TargetCode: p(200)},
				{URLID: 2, URL: u(2), Target: "http://x.test/"},
			}}},
		},
		"TITLE_DUPLICATE": {
			{name: "group", data: fakeData{dups: map[string][]store.DuplicateMember{"title": dup(1, "Shop", 2, 1, 2)}}, want: []string{u(1), u(2)}},
			{name: "other kinds", data: fakeData{dups: map[string][]store.DuplicateMember{"description": dup(1, "d", 2, 1, 2)}}},
		},
		"DESCRIPTION_DUPLICATE": {
			{name: "group", data: fakeData{dups: map[string][]store.DuplicateMember{"description": dup(1, "d", 2, 1, 2)}}, want: []string{u(1), u(2)}},
			{name: "single member", data: fakeData{dups: map[string][]store.DuplicateMember{"description": dup(1, "d", 1, 1)}}},
		},
		"CONTENT_DUPLICATE": {
			{name: "group", data: fakeData{dups: map[string][]store.DuplicateMember{"content": dup(4, "", 3, 1, 2, 3)}}, want: []string{u(1), u(2), u(3)}},
			{name: "near duplicates are not exact", data: fakeData{dups: map[string][]store.DuplicateMember{"near_content": dup(4, "", 2, 1, 2)}}},
		},
		"CANONICAL_CHAIN": {
			{name: "chain and loop", data: fakeData{chains: map[string][]store.ChainFact{"canonical": {
				{URLID: 1, URL: u(1), Length: 2, Path: `["a","b","c"]`}, {URLID: 2, URL: u(2), Length: 2, IsLoop: true, Path: `["b","c","b"]`}}}},
				want: []string{u(1), u(2)}},
			{name: "redirect chains are another rule", data: fakeData{chains: map[string][]store.ChainFact{"redirect": {{URLID: 1, URL: u(1), Length: 2, Path: "[]"}}}}},
		},
		"HREFLANG_NO_RETURN": {
			{name: "no return", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "en", u(1), nil), hl(1, store.SourceRaw, "de", u(3), func(h *store.HreflangFact) { h.HasReturn = p(false) })}},
				want: []string{u(1)}},
			{name: "returned or unknown", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "fr", u(2), nil), hl(1, store.SourceRaw, "de", u(3), func(h *store.HreflangFact) { h.HasReturn = nil })}}},
		},
		"HREFLANG_INVALID_LANG": {
			{name: "invalid", data: fakeData{hreflang: []store.HreflangFact{hl(2, store.SourceSitemap, "english", u(1), func(h *store.HreflangFact) { h.LangValid = false })}},
				want: []string{u(2)}},
			{name: "well-formed BCP 47 that Google does not support", data: fakeData{hreflang: []store.HreflangFact{hl(3, store.SourceRaw, "es-419", u(1), nil)}},
				want: []string{u(3)}},
			{name: "valid", data: fakeData{hreflang: []store.HreflangFact{hl(2, store.SourceRaw, "en-GB", u(1), nil), hl(2, store.SourceRaw, "x-default", u(4), nil)}}},
		},
		"HREFLANG_MISSING_SELF": {
			{name: "html without self, header with self", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "fr", u(2), nil), hl(1, store.SourceHeader, "en", u(1), nil),
				hl(2, store.SourceRaw, "fr", u(2), nil)}}, want: []string{u(1)}},
			{name: "self by target id", data: fakeData{hreflang: []store.HreflangFact{
				hl(1, store.SourceRaw, "fr", u(2), nil), hl(1, store.SourceRendered, "en", "http://h.test/A", func(h *store.HreflangFact) { h.TargetID = p(int64(1)) })}}},
		},
		"IMAGE_OVERSIZED": {
			{name: "large", data: fakeData{images: []store.ImageFact{img(1, "http://h.test/big.png", done, 200, 300*1024), img(1, "http://h.test/s.png", done, 200, 10)}},
				want: []string{u(1)}},
			{name: "at the limit or size unknown", data: fakeData{images: []store.ImageFact{img(1, "http://h.test/x.png", done, 200, 200*1024), img(2, "http://h.test/y.png", done, 200, 0)}}},
			{name: "custom", params: Params{"max_kb": 400}, data: fakeData{images: []store.ImageFact{img(1, "http://h.test/big.png", done, 200, 300*1024)}}},
		},
		"IMAGE_BROKEN": {
			{name: "404 and failed", data: fakeData{images: []store.ImageFact{img(1, "http://h.test/m.png", done, 404, 0), img(2, "http://h.test/n.png", failed, 0, 0)}},
				want: []string{u(1), u(2)}},
			{name: "200", data: fakeData{images: []store.ImageFact{img(1, "http://h.test/ok.png", done, 200, 5)}}},
		},
		"SITEMAP_NON_200": {
			{name: "redirect, 404, failed", data: fakeData{sitemap: []store.PageFact{
				pf(1, func(f *store.PageFact) { f.Status = p(301) }), pf(2, func(f *store.PageFact) { f.Status = p(404) }),
				pf(3, func(f *store.PageFact) { f.State, f.Status = store.StateFailed, nil })}}, want: []string{u(1), u(2), u(3)}},
			{name: "200", data: fakeData{sitemap: []store.PageFact{pf(1, nil)}}},
		},
		"SITEMAP_NON_INDEXABLE": {
			{name: "noindex and canonicalised", data: fakeData{sitemap: []store.PageFact{
				pf(1, func(f *store.PageFact) { f.Indexable, f.IndexabilityReason = p(false), p("noindex") }),
				pf(2, func(f *store.PageFact) { f.Indexable, f.IndexabilityReason = p(false), p("canonicalised") })}}, want: []string{u(1), u(2)}},
			{name: "indexable or an error", data: fakeData{sitemap: []store.PageFact{pf(1, nil),
				pf(2, func(f *store.PageFact) {
					f.Status, f.Indexable, f.IndexabilityReason = p(404), p(false), p("client_error")
				})}}},
		},
		"ORPHAN_PAGE": {
			{name: "orphan", data: fakeData{pages: []store.PageFact{pf(1, func(f *store.PageFact) { f.Orphan = true }), pf(2, nil)}}, want: []string{u(1)}},
			{name: "linked", data: fakeData{pages: []store.PageFact{pf(2, nil)}}},
		},
		"NOT_IN_SITEMAP": {
			{name: "missing", data: fakeData{entries: 3, pages: []store.PageFact{pf(1, nil), pf(2, func(f *store.PageFact) { f.InSitemap = true }),
				pf(3, func(f *store.PageFact) { f.Indexable = p(false) })}}, want: []string{u(1)}},
			{name: "no sitemap at all", data: fakeData{pages: []store.PageFact{pf(1, nil)}}},
		},
	}
}

func TestSiteRules(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	ctx := context.Background()
	for id, cases := range allSiteCases() {
		r, ok := c.Get(id)
		require.True(t, ok, id)
		sr, ok := r.(SiteRule)
		require.True(t, ok, "%s is a site rule", id)
		for _, tc := range cases {
			params := c.Params(id, nil)
			for k, v := range tc.params {
				params[k] = v
			}
			var hits []Hit
			require.NoError(t, sr.CheckSite(ctx, tc.data, params, func(h Hit) error { hits = append(hits, h); return nil }))
			var got []string
			for _, h := range hits {
				got = append(got, h.URL)
				assert.Positive(t, h.URLID, "%s: %s", id, tc.name)
				assert.NotEmpty(t, h.Observed, "%s: %s", id, tc.name)
				assert.NotEmpty(t, h.Evidence, "%s: %s", id, tc.name)
				for _, e := range h.Evidence {
					assert.Equal(t, h.URL, e.URL, "%s: %s: evidence names the hit's URL", id, tc.name)
				}
			}
			assert.Equal(t, tc.want, got, "%s: %s", id, tc.name)
			if len(hits) > 0 {
				assert.NoError(t, Build(r.Meta(), params, hits).Check(), "%s: %s", id, tc.name)
			}
		}
	}
}

func TestGoogleHreflang(t *testing.T) {
	for _, v := range []string{"en", "en-GB", "EN-gb", "de", "x-default", "X-Default", "fr-CA", "zh-TW", "zh-Hant", "zh-Hans-US", "ZH-HANT-tw"} {
		assert.True(t, googleHreflang(v), v)
	}
	for _, v := range []string{"", "english", "eng", "es-419", "en-GBR", "gb", "en_GB", "xx", "en-ZZ", "en-", "en-UK", "en-EU", "de-UN",
		"sr-CS", "sq-XK", "iw", "in", "ji", "zh-Hant-TW-x", "zh-Abcd", "en-US-GB"} {
		assert.False(t, googleHreflang(v), v)
	}
}

// TestGroupedFactsCountOnce: the rendered copy of a raw link, image or
// hreflang annotation is not counted again, and counting goes on past
// the evidence cap.
func TestGroupedFactsCountOnce(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	run := func(id string, d fakeData) []Hit {
		r, _ := c.Get(id)
		sr, ok := r.(SiteRule)
		require.True(t, ok)
		var hits []Hit
		require.NoError(t, sr.CheckSite(context.Background(), d, c.Params(id, nil), func(h Hit) error { hits = append(hits, h); return nil }))
		return hits
	}
	raw, rend := link(1, u(5), true, store.StateDone, 404), link(1, u(5), true, store.StateDone, 404)
	rend.Source = store.SourceRendered
	hits := run("BROKEN_INTERNAL_LINK", fakeData{links: []store.LinkToError{raw, rend}})
	require.Len(t, hits, 1)
	assert.Contains(t, hits[0].Observed, "links to 1 URL(s)")
	require.Len(t, hits[0].Evidence, 1)
	assert.Equal(t, "raw", hits[0].Evidence[0].Source)

	var many []store.LinkToError
	for i := range 15 {
		many = append(many, link(1, u(5)+string(rune('a'+i)), true, store.StateDone, 404))
	}
	hits = run("BROKEN_INTERNAL_LINK", fakeData{links: many})
	require.Len(t, hits, 1)
	assert.Contains(t, hits[0].Observed, "links to 15 URL(s)")
	assert.Len(t, hits[0].Evidence, maxEvidence)

	a, b := img(1, "http://h.test/m.png", store.StateDone, 404, 0), img(1, "http://h.test/m.png", store.StateDone, 404, 0)
	b.Source = store.SourceRendered
	hits = run("IMAGE_BROKEN", fakeData{images: []store.ImageFact{a, b}})
	require.Len(t, hits, 1)
	assert.Contains(t, hits[0].Observed, "1 image(s)")

	h1 := hl(1, store.SourceRaw, "de", u(3), func(h *store.HreflangFact) { h.HasReturn = p(false) })
	h2 := hl(1, store.SourceRendered, "de", u(3), func(h *store.HreflangFact) { h.HasReturn = p(false) })
	hits = run("HREFLANG_NO_RETURN", fakeData{hreflang: []store.HreflangFact{h1, h2}})
	require.Len(t, hits, 1)
	assert.Contains(t, hits[0].Observed, "1 hreflang")
}

func TestSiteRuleErrorsStop(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	r, _ := c.Get("ORPHAN_PAGE")
	boom := errors.New("boom")
	sr, ok := r.(SiteRule)
	require.True(t, ok)
	err = sr.CheckSite(context.Background(), fakeData{pages: []store.PageFact{pf(1, func(f *store.PageFact) { f.Orphan = true })}},
		nil, func(Hit) error { return boom })
	require.ErrorIs(t, err, boom)
}

// TestEveryRuleHasCases: every catalogue rule has at least one positive
// and one negative case in the harness.
func TestEveryRuleHasCases(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	pc, sc := allPageCases(), allSiteCases()
	for _, r := range c.Rules() {
		id := r.Meta().ID
		var positive, negative bool
		for _, tc := range pc[id] {
			positive, negative = positive || tc.fires, negative || !tc.fires
		}
		for _, tc := range sc[id] {
			positive, negative = positive || len(tc.want) > 0, negative || len(tc.want) == 0
		}
		assert.True(t, positive, "%s has no positive case", id)
		assert.True(t, negative, "%s has no negative case", id)
	}
	for id := range pc {
		_, ok := c.Get(id)
		assert.True(t, ok, "cases for unknown rule %s", id)
	}
	for id := range sc {
		_, ok := c.Get(id)
		assert.True(t, ok, "cases for unknown rule %s", id)
	}
}

func TestCatalogueSize(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(c.Rules()), 58, "Phase 2 shipped 43 rules (PRD F2); Phase 3 adds the AI access rules")
	ai := 0
	for _, r := range c.Rules() {
		m := r.Meta()
		assert.Equal(t, KindDeterministic, m.Kind, m.ID)
		if m.Category == CategoryAIAccess {
			ai++
		}
	}
	assert.Equal(t, 15, ai, "AI access rules (Phase 3)")
	assert.Len(t, c.Rules(), 86, "61 rules of v0.1.0, the 24 of v0.2.0 and SOFT_404")
}

// TestRationaleLinksVerified: every rationale link is one of the links
// fetched on RationaleCheckedOn. The tests never fetch them.
func TestRationaleLinksVerified(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	verified := verifiedLinks()
	for _, r := range c.Rules() {
		for _, l := range r.Meta().Rationale {
			assert.True(t, slices.Contains(verified, l), "%s: rationale %s is not in verifiedLinks", r.Meta().ID, l.URL)
		}
	}
}

// TestNoRobotsGuarantees: no wording claims a robots.txt setting
// guarantees anything about AI inclusion, exclusion, training or
// citation (handoff section 10).
func TestNoRobotsGuarantees(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	for _, r := range c.Rules() {
		m := r.Meta()
		for _, s := range []string{m.Title, m.Why, m.Fix, m.Validate} {
			for _, bad := range []string{"guarantee", "AI training", "citation", "will rank", "ranking boost"} {
				if bad == "guarantee" && m.ID == "NOT_IN_SITEMAP" {
					continue // "does not guarantee crawling or indexing" is Google's own caveat
				}
				assert.NotContains(t, s, bad, m.ID)
			}
		}
	}
}

func configRules(disabled []string, thresholds map[string]float64) config.RulesConfig {
	return config.RulesConfig{Disabled: disabled, Thresholds: thresholds}
}

func TestRulesConfigValidation(t *testing.T) {
	require.NoError(t, ValidateConfig(configRules([]string{"NOINDEX"}, map[string]float64{"TITLE_TOO_LONG.max_chars": 70})))
	for name, c := range map[string]config.RulesConfig{
		"unknown disabled":  configRules([]string{"NOPE"}, nil),
		"unknown rule":      configRules(nil, map[string]float64{"NOPE.max_chars": 1}),
		"unknown threshold": configRules(nil, map[string]float64{"TITLE_TOO_LONG.min_chars": 1}),
		"negative":          configRules(nil, map[string]float64{"TITLE_TOO_LONG.max_chars": -1}),
		"NaN":               configRules(nil, map[string]float64{"TITLE_TOO_LONG.max_chars": math.NaN()}),
	} {
		require.ErrorIs(t, ValidateConfig(c), ErrConfig, name)
		_, err := NewRunner(c)
		require.ErrorIs(t, err, ErrConfig, name)
	}
}

func TestRunnerAppliesSettings(t *testing.T) {
	long := clean()
	long.Raw.Title = p(repeat("t", 65))
	in := PageInput{URL: pageURL, Internal: true, DiscoveredVia: "link", R: long}
	ids := func(pf *store.PageFindings) []string {
		var out []string
		for _, h := range pf.Hits {
			out = append(out, h.Spec.RuleID)
			assert.Equal(t, int64(7), h.Hits[0].URLID)
			assert.Contains(t, h.Hits[0].Evidence, "raw")
		}
		return out
	}
	r, err := NewRunner(configRules(nil, nil))
	require.NoError(t, err)
	pf := r.Page(context.Background(), 7, in)
	assert.Equal(t, []string{"TITLE_TOO_LONG"}, ids(pf))
	assert.Equal(t, "max_chars = 60 characters", pf.Hits[0].Spec.Threshold)

	r, err = NewRunner(configRules(nil, map[string]float64{"TITLE_TOO_LONG.max_chars": 70}))
	require.NoError(t, err)
	assert.Empty(t, ids(r.Page(context.Background(), 7, in)), "threshold raised")

	r, err = NewRunner(configRules([]string{"TITLE_TOO_LONG"}, nil))
	require.NoError(t, err)
	pf = r.Page(context.Background(), 7, in)
	assert.Empty(t, ids(pf), "disabled")
	assert.Contains(t, pf.Rules, "TITLE_TOO_LONG", "a disabled rule's old findings are still cleared")
}

func TestFromStored(t *testing.T) {
	row := store.FindingRow{ID: 3, RuleID: "NOINDEX", Category: "indexability", Severity: "notice", Kind: "deterministic",
		Observed: "Page has a noindex rule (2 URLs)", Rationale: `[{"title":"Doc","url":"https://example.org/doc"}]`,
		Why: "w", Fix: "f", Validate: "v", URLCount: 2, RuleThreshold: p("")}
	ev := `{"observed":"o","evidence":[{"url":"http://h/a","source":"raw","field":"meta_robots","value":"noindex"}]}`
	f, err := FromStored(row, []store.FindingURL{{URL: "http://h/a", Evidence: &ev}, {URL: "http://h/b", Evidence: &ev}})
	require.NoError(t, err)
	require.NoError(t, f.Check())
	assert.Equal(t, []string{"http://h/a", "http://h/b"}, f.URLs)
	assert.Len(t, f.Evidence, 2)
	assert.Equal(t, "Page has a noindex rule (2 URLs)", f.Observed)
	o, e, err := URLEvidence(store.FindingURL{URL: "http://h/a", Evidence: &ev})
	require.NoError(t, err)
	assert.Equal(t, "o", o)
	assert.Len(t, e, 1)

	bad := row
	bad.Rationale = "{"
	_, err = FromStored(bad, nil)
	require.Error(t, err)
	broken := "{"
	_, err = FromStored(row, []store.FindingURL{{URL: "x", Evidence: &broken}})
	require.Error(t, err)
}
