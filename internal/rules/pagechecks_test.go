// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// The table-driven harness: every catalogue rule has positive cases (the
// rule fires) and negative cases (it does not), built by hand from the
// data the crawl file keeps. TestEveryRuleHasCases fails when a rule has
// no case of either kind.

func p[T any](v T) *T { return &v }

const pageURL = "http://h.test/p"

// clean returns an internal HTML page that no page rule fires on.
func clean() *store.Result {
	return &store.Result{URLID: 1, State: store.StateDone, StatusCode: p(200), Indexable: p(true),
		Raw: &store.PageFieldsRow{Source: store.SourceRaw, Title: p("A descriptive page title"), TitleCount: 1,
			MetaDescription: p("A short summary of the page."), DescriptionCount: 1, H1: p("Main heading"), H1Count: 1,
			Canonical: p(pageURL), CanonicalCount: 1, Canonicals: p(`["` + pageURL + `"]`), MetaRobots: p("index, follow"), WordCount: p(600),
			Lang: p("en"), StructuredBlocks: 1},
		Headings:   []store.HeadingRow{{Source: store.SourceRaw, Level: 1, Text: "Main heading"}, {Source: store.SourceRaw, Level: 2, Text: "Sub"}},
		Images:     []store.ImageInput{{ImageRow: store.ImageRow{Src: "http://h.test/a.png", Source: store.SourceRaw, HasAlt: true, Alt: p("a")}}},
		Structured: []store.StructuredDataRow{{Source: store.SourceRaw, Format: "json-ld", ParseOK: true}},
	}
}

// rendered adds a successful render whose fields equal the raw ones.
func rendered(r *store.Result) *store.Result {
	f := *r.Raw
	f.Source = store.SourceRendered
	r.Rendered, r.RenderState = &f, store.RenderRendered
	r.RenderDiag = &store.RenderDiagRow{Status: store.RenderStatusOK, Console: p(`[{"type":"log","text":"hello"}]`), Requests: p(`[]`)}
	for _, field := range store.DiffFields() {
		r.Diffs = append(r.Diffs, store.RenderDiffRow{Field: field, Raw: p("x"), Rendered: p("x")})
	}
	return r
}

func setDiff(r *store.Result, field, raw, rend string) *store.Result {
	for i := range r.Diffs {
		if r.Diffs[i].Field == field {
			r.Diffs[i] = store.RenderDiffRow{Field: field, Raw: p(raw), Rendered: p(rend), Changed: raw != rend, OnlyRendered: raw == "" && rend != ""}
		}
	}
	return r
}

func with(mut func(r *store.Result)) PageInput {
	r := clean()
	mut(r)
	return PageInput{URL: pageURL, Internal: true, DiscoveredVia: "link", R: r}
}

type pageCase struct {
	name   string
	in     PageInput
	params Params // overrides of the defaults
	fires  bool
	// observed, when set, must appear in the observation.
	observed string
}

func pos(name string, in PageInput, observed string) pageCase {
	return pageCase{name: name, in: in, fires: true, observed: observed}
}
func neg(name string, in PageInput) pageCase { return pageCase{name: name, in: in} }

func pageCases() map[string][]pageCase {
	external := with(func(*store.Result) {})
	external.Internal = false
	image := with(func(r *store.Result) { r.Raw = nil })
	image.DiscoveredVia = "image"
	status := func(code int) PageInput {
		return with(func(r *store.Result) { r.StatusCode = p(code); r.Raw = nil })
	}
	extStatus := status(404)
	extStatus.Internal = false
	return map[string][]pageCase{
		"MIXED_CONTENT": {
			pos("script and stylesheet over http", with(func(r *store.Result) {
				r.Raw.InsecureSubresources = p(`[{"url":"http://cdn.test/a.js","element":"script","blockable":true},{"url":"http://cdn.test/a.css","element":"stylesheet","blockable":true},{"url":"http://cdn.test/i.png","element":"img","blockable":false}]`)
			}), "loads 2 blockable resource(s) over http, starting with the script \"http://cdn.test/a.js\""),
			neg("images only are upgraded by browsers", with(func(r *store.Result) {
				r.Raw.InsecureSubresources = p(`[{"url":"http://cdn.test/i.png","element":"img","blockable":false}]`)
			})),
			neg("https page with none", with(func(r *store.Result) { r.Raw.InsecureSubresources = p(`[]`) })),
			neg("http page (not recorded)", with(func(*store.Result) {})),
			neg("404 page", with(func(r *store.Result) {
				r.StatusCode = p(404)
				r.Raw.InsecureSubresources = p(`[{"url":"http://cdn.test/a.js","element":"script","blockable":true}]`)
			})),
		},
		"HTML_LANG_MISSING": {
			pos("no lang", with(func(r *store.Result) { r.Raw.Lang = nil }), "no lang attribute"),
			pos("blank lang", with(func(r *store.Result) { r.Raw.Lang = p("  ") }), "no lang attribute"),
			pos("rendered without lang", with(func(r *store.Result) {
				r.Raw.Lang = nil
				rendered(r)
			}), "no lang attribute"),
			neg("lang set", with(func(*store.Result) {})),
			neg("lang set by JavaScript", with(func(r *store.Result) {
				r.Raw.Lang = nil
				rendered(r)
				r.Rendered.Lang = p("fr")
			})),
			neg("not HTML", with(func(r *store.Result) { r.Raw = nil })),
		},
		"STRUCTURED_DATA_MISSING": {
			pos("none in raw HTML", with(func(r *store.Result) { r.Raw.StructuredBlocks = 0 }), "no JSON-LD"),
			pos("none after rendering either", with(func(r *store.Result) {
				r.Raw.StructuredBlocks = 0
				rendered(r)
			}), "no JSON-LD"),
			neg("has a block", with(func(*store.Result) {})),
			neg("added by JavaScript", with(func(r *store.Result) {
				r.Raw.StructuredBlocks = 0
				rendered(r)
				r.Rendered.StructuredBlocks = 1
			})),
			neg("noindex page", with(func(r *store.Result) { r.Raw.StructuredBlocks, r.Indexable = 0, p(false) })),
			neg("redirect target answers 204", with(func(r *store.Result) { r.Raw.StructuredBlocks, r.StatusCode = 0, p(204) })),
		},
		"CLIENT_ERROR_4XX": {
			pos("404", status(404), "answered 404"), pos("410", status(410), "410"),
			neg("200", status(200)), neg("429 is a server error", status(429)), neg("500", status(500)),
			neg("external", extStatus),
		},
		"SOFT_404": {
			pos("not-found title, short main content", soft404(func(r *store.Result) { r.Extraction.Words = p(12) }),
				`its title reads "Page not found", and its main content has 12 words (at most 100)`),
			pos("404 in the H1, whole page short, no extraction", soft404(func(r *store.Result) {
				r.Raw.Title, r.Raw.H1, r.Raw.WordCount, r.Extraction = p("Acme shop"), p("Error 404"), p(30), nil
			}), `its h1 reads "Error 404", and the whole page has 30 words of visible text`),
			pos("curly apostrophe, at the limit", soft404(func(r *store.Result) {
				r.Raw.Title, r.Raw.H1, r.Extraction.Words = p("Acme shop"), p("This page doesn\u2019t exist"), p(100)
			}), "main content has 100 words"),
			pos("one signal: no extraction stored", soft404(func(r *store.Result) { r.Extraction = nil }),
				"One signal only: no main-content extraction was stored for the page."),
			pos("one signal: the extraction found no words", soft404(func(r *store.Result) {
				r.Extraction.Words, r.Extraction.LowConfidence, r.Extraction.Warnings = p(0), true, p(`["no main content was found"]`)
			}), "One signal only: the main-content extraction found no words (no main content was found)."),
			pos("one signal: no word count in the crawl file", soft404(func(r *store.Result) { r.Extraction.Words = nil }),
				"the crawl file has no main-content word count"),
			pos("one signal: rendered title, raw extraction", soft404(func(r *store.Result) {
				r.Raw.Title = p("Acme shop")
				rendered(r)
				r.Rendered.Title = p("Not Found")
			}), "One signal only: the main content was extracted from the raw document, not the rendered one."),
			neg("clean page", with(func(*store.Result) {})),
			neg("not-found title, long main content", soft404(func(r *store.Result) { r.Extraction.Words = p(800) })),
			neg("long main content beats a short page count", soft404(func(r *store.Result) {
				r.Raw.WordCount, r.Extraction.Words = p(40), p(101)
			})),
			{name: "custom limit", in: soft404(func(r *store.Result) { r.Extraction.Words = p(80) }), params: Params{"max_main_words": 50}},
			neg("phrase inside other words", soft404(func(r *store.Result) {
				r.Raw.Title, r.Raw.H1 = p("Route 4040 timetable"), p("Not foundry work")
			})),
			neg("answers 404", soft404(func(r *store.Result) { r.StatusCode = p(404) })),
			neg("noindex", soft404(func(r *store.Result) { r.Indexable = p(false) })),
			neg("not HTML", soft404(func(r *store.Result) { r.Raw = nil })),
			pos("rendered page with the message in the raw HTML too", soft404(func(r *store.Result) { rendered(r) }),
				`its title reads "Page not found", and its main content has 20 words`),
			neg("rendered page with the message in the raw HTML too, long main content", soft404(func(r *store.Result) {
				rendered(r)
				r.Extraction.Words = p(800)
			})),
			pos("one signal: rendering added text to a short raw shell", soft404(func(r *store.Result) {
				r.Raw.WordCount = p(20)
				rendered(r)
				r.Rendered.WordCount = p(2000)
			}), "One signal only: the main content was extracted from the raw document, not the rendered one."),
			pos("message only after rendering, short rendered page", soft404(func(r *store.Result) {
				r.Raw.Title = p("Acme shop")
				rendered(r)
				r.Rendered.Title, r.Rendered.WordCount = p("Not Found"), p(30)
			}), `its title reads "Not Found", and the whole page has 30 words of visible text`),
			pos("extraction without a source is of the raw HTML", soft404(func(r *store.Result) { r.Extraction.Source = nil }),
				"main content has 20 words"),
			pos("one signal: no words and no warnings", soft404(func(r *store.Result) { r.Extraction.Words = p(0) }),
				"One signal only: the main-content extraction found no words."),
			neg("rendered title is fine", soft404(func(r *store.Result) {
				rendered(r)
				r.Rendered.Title, r.Rendered.H1 = p("Acme shop"), p("Welcome")
			})),
		},
		"SERVER_ERROR_5XX": {
			pos("500", status(500), "500"), pos("503", status(503), "503"), pos("429", status(429), "429"),
			neg("404", status(404)), neg("200", status(200)),
			neg("failed fetch", with(func(r *store.Result) { r.State, r.StatusCode = store.StateFailed, nil })),
		},
		"NOINDEX": {
			pos("meta", with(func(r *store.Result) {
				r.Indexable, r.IndexabilityReason, r.Raw.MetaRobots = p(false), p("noindex"), p("noindex")
			}), "noindex"),
			pos("header", with(func(r *store.Result) {
				r.Indexable, r.IndexabilityReason, r.Raw.MetaRobots, r.Raw.XRobotsTag = p(false), p("noindex"), nil, p("noindex")
			}), "noindex"),
			pos("header quoted, not an unrelated meta tag", with(func(r *store.Result) {
				r.Indexable, r.IndexabilityReason, r.Raw.MetaRobots, r.Raw.XRobotsTag = p(false), p("noindex"), p("max-image-preview:none"), p("noindex")
			}), "applies to Googlebot: noindex."),
			neg("indexable", with(func(*store.Result) {})),
			neg("canonicalised", with(func(r *store.Result) { r.IndexabilityReason = p("canonicalised") })),
		},
		"BLOCKED_BY_ROBOTS": {
			pos("disallowed", with(func(r *store.Result) {
				r.State, r.SkipReason, r.RobotsLine, r.StatusCode, r.Raw = store.StateSkipped, p("blocked_by_robots"), p("line 3: Disallow: /p"), nil, nil
			}), "Disallow: /p"),
			neg("fetched", with(func(*store.Result) {})),
			neg("robots unreachable", with(func(r *store.Result) {
				r.State, r.SkipReason, r.StatusCode, r.Raw = store.StateSkipped, p("robots_txt_unreachable"), nil, nil
			})),
			neg("external", func() PageInput {
				in := with(func(r *store.Result) { r.State, r.SkipReason, r.Raw = store.StateSkipped, p("blocked_by_robots"), nil })
				in.Internal = false
				return in
			}()),
		},
		"CANONICALISED": {
			pos("head", with(func(r *store.Result) {
				r.IndexabilityReason, r.Raw.Canonical, r.Raw.Canonicals = p("canonicalised"), p("http://h.test/other"), p(`["http://h.test/other"]`)
			}), "http://h.test/other"),
			neg("self", with(func(*store.Result) {})),
			neg("noindex wins", with(func(r *store.Result) { r.IndexabilityReason = p("noindex") })),
		},
		"CONFLICTING_CANONICALS": {
			pos("head and header", with(func(r *store.Result) {
				r.Raw.CanonicalHeader, r.Raw.Canonicals = p("http://h.test/b"), p(`["http://h.test/p","http://h.test/b"]`)
			}), "2 different canonical URLs"),
			pos("pre-schema-3 file", with(func(r *store.Result) {
				r.Raw.Canonicals, r.Raw.CanonicalHeader = nil, p("http://h.test/b")
			}), "2 different"),
			neg("one", with(func(*store.Result) {})),
			neg("same in head and header", with(func(r *store.Result) { r.Raw.CanonicalHeader = p(pageURL) })),
		},
		"CONFLICTING_ROBOTS_DIRECTIVES": {
			pos("index and noindex", with(func(r *store.Result) { r.Raw.MetaRobots = p("index | googlebot: noindex") }), "index and noindex"),
			pos("meta and header", with(func(r *store.Result) { r.Raw.MetaRobots, r.Raw.XRobotsTag = p("all"), p("none") }), "follow and nofollow"),
			neg("consistent", with(func(r *store.Result) { r.Raw.MetaRobots = p("noindex, nofollow") })),
			neg("other crawler", with(func(r *store.Result) { r.Raw.MetaRobots = p("index | otherbot: noindex") })),
			neg("max-snippet is not a user agent", with(func(r *store.Result) { r.Raw.XRobotsTag = p("max-snippet: 20") })),
		},
		"TITLE_MISSING": {
			pos("none", with(func(r *store.Result) { r.Raw.Title, r.Raw.TitleCount = nil, 0 }), "no <title>"),
			pos("empty", with(func(r *store.Result) { r.Raw.Title = p("  ") }), "empty"),
			pos("rendered has one", rin(rendered(with(func(r *store.Result) { r.Raw.Title, r.Raw.TitleCount = nil, 0 }).R), func(r *store.Result) {
				r.Rendered.Title = p("From JS")
			}), "From JS"),
			neg("present", with(func(*store.Result) {})),
			neg("first empty, second unknown", with(func(r *store.Result) { r.Raw.Title, r.Raw.TitleCount = p(""), 2 })),
			neg("error page", with(func(r *store.Result) { r.StatusCode = p(404); r.Raw.Title = nil })),
			neg("external", external),
			neg("image check", image),
		},
		"TITLE_TOO_LONG": {
			pos("61 characters", with(func(r *store.Result) { r.Raw.Title = p(repeat("a", 61)) }), "61 characters"),
			{name: "custom maximum", in: with(func(*store.Result) {}), params: Params{"max_chars": 10}, fires: true},
			neg("60 characters", with(func(r *store.Result) { r.Raw.Title = p(repeat("é", 60)) })),
		},
		"TITLE_TOO_SHORT": {
			pos("Home", with(func(r *store.Result) { r.Raw.Title = p("Home") }), "4 characters"),
			neg("long enough", with(func(*store.Result) {})),
			neg("missing is another rule", with(func(r *store.Result) { r.Raw.Title = nil })),
			{name: "custom minimum", in: with(func(r *store.Result) { r.Raw.Title = p("Home") }), params: Params{"min_chars": 4}},
		},
		"DESCRIPTION_MISSING": {
			pos("none", with(func(r *store.Result) { r.Raw.MetaDescription, r.Raw.DescriptionCount = nil, 0 }), "no meta description"),
			pos("empty", with(func(r *store.Result) { r.Raw.MetaDescription = p("") }), "empty"),
			neg("present", with(func(*store.Result) {})),
			neg("not 200", with(func(r *store.Result) { r.StatusCode = p(203); r.Raw.MetaDescription = nil })),
		},
		"DESCRIPTION_TOO_LONG": {
			pos("161", with(func(r *store.Result) { r.Raw.MetaDescription = p(repeat("d", 161)) }), "161 characters"),
			neg("160", with(func(r *store.Result) { r.Raw.MetaDescription = p(repeat("d", 160)) })),
			{name: "custom", in: with(func(r *store.Result) { r.Raw.MetaDescription = p(repeat("d", 161)) }), params: Params{"max_chars": 200}},
		},
		"H1_MISSING": {
			pos("none", with(func(r *store.Result) { r.Headings = r.Headings[1:] }), "no <h1>"),
			pos("empty", with(func(r *store.Result) { r.Headings[0].Text = "" }), "no text"),
			neg("present", with(func(*store.Result) {})),
			neg("rendered heading only counts raw", with(func(r *store.Result) {
				r.Headings = append(r.Headings, store.HeadingRow{Source: store.SourceRendered, Level: 1, Text: "x"})
			})),
		},
		"H1_MULTIPLE": {
			pos("two", with(func(r *store.Result) {
				r.Headings = append(r.Headings, store.HeadingRow{Source: store.SourceRaw, Level: 1, Text: "Second"})
			}), "2 <h1>"),
			neg("one", with(func(*store.Result) {})),
			neg("one raw and one rendered", with(func(r *store.Result) {
				r.Headings = append(r.Headings, store.HeadingRow{Source: store.SourceRendered, Level: 1, Text: "Main heading"})
			})),
		},
		"LOW_WORD_COUNT": {
			pos("thin", with(func(r *store.Result) { r.Raw.WordCount = p(40) }), "40 words"),
			pos("thin after rendering", rin(rendered(clean()), func(r *store.Result) { r.Rendered.WordCount = p(10) }), "10 words"),
			neg("enough", with(func(*store.Result) {})),
			neg("rendered has enough", rin(rendered(clean()), func(r *store.Result) { r.Raw.WordCount = p(3) })),
			neg("not indexable", with(func(r *store.Result) { r.Raw.WordCount, r.Indexable = p(3), p(false) })),
			{name: "custom", in: with(func(r *store.Result) { r.Raw.WordCount = p(40) }), params: Params{"min_words": 40}},
		},
		"IMAGE_MISSING_ALT": {
			pos("no alt", with(func(r *store.Result) {
				r.Images = append(r.Images, store.ImageInput{ImageRow: store.ImageRow{Src: "http://h.test/b.png", Source: store.SourceRaw}})
			}), "1 image"),
			pos("rendered only", with(func(r *store.Result) {
				r.Images = append(r.Images, store.ImageInput{ImageRow: store.ImageRow{Src: "http://h.test/c.png", Source: store.SourceRendered}})
			}), "1 image"),
			neg("alt present", with(func(*store.Result) {})),
			neg("empty alt is allowed", with(func(r *store.Result) { r.Images[0].Alt = p("") })),
		},
		"STRUCTURED_DATA_PARSE_ERROR": {
			pos("bad JSON-LD", with(func(r *store.Result) {
				r.Structured = append(r.Structured, store.StructuredDataRow{Source: store.SourceRaw, Format: "json-ld", ParseError: p("unexpected end of JSON input")})
			}), "unexpected end"),
			pos("counted past the evidence cap", with(func(r *store.Result) {
				for i := range 12 {
					r.Structured = append(r.Structured, store.StructuredDataRow{Source: store.SourceRaw, Format: "json-ld",
						ParseError: p("error " + string(rune('a'+i)))})
				}
			}), "12 structured data block(s)"),
			pos("rendered copy counts once", with(func(r *store.Result) {
				for _, src := range []store.Source{store.SourceRaw, store.SourceRendered} {
					r.Structured = append(r.Structured, store.StructuredDataRow{Source: src, Format: "json-ld", ParseError: p("bad")})
				}
			}), "1 structured data block(s)"),
			neg("valid", with(func(*store.Result) {})),
		},
		"TITLE_CHANGED_BY_JS": {
			pos("changed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffTitle, "Loading", "Product") }), "from \"Loading\" to \"Product\""),
			pos("only rendered", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffTitle, "", "Product") }), "only after"),
			neg("same", rin(rendered(clean()), func(*store.Result) {})),
			neg("not rendered", with(func(*store.Result) {})),
		},
		"CANONICAL_CHANGED_BY_JS": {
			pos("changed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffCanonical, "http://h.test/a", "http://h.test/b") }), "to http://h.test/b"),
			pos("removed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffCanonical, "http://h.test/a", "") }), "removes"),
			neg("added by JavaScript is allowed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffCanonical, "", "http://h.test/b") })),
			neg("same", rin(rendered(clean()), func(*store.Result) {})),
		},
		"ROBOTS_CHANGED_BY_JS": {
			pos("noindex removed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffMetaRobots, "noindex", "") }), "removes"),
			pos("changed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffMetaRobots, "index", "noindex") }), "to \"noindex\""),
			neg("injected noindex is Google's own technique", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffMetaRobots, "", "noindex") })),
			neg("same", rin(rendered(clean()), func(*store.Result) {})),
		},
		"H1_CHANGED_BY_JS": {
			pos("changed", rin(rendered(clean()), func(r *store.Result) { setDiff(r, store.DiffH1, "Loading", "Shoes") }), "h1"),
			neg("same", rin(rendered(clean()), func(*store.Result) {})),
		},
		"LINKS_ONLY_AFTER_JS": {
			pos("added", rin(rendered(clean()), func(r *store.Result) {
				setDiff(r, store.DiffLinks, "1", "3")
				r.Diffs[5].OnlyRendered = true
				r.Diffs[5].Detail = p(`{"added":["http://h.test/x","http://h.test/y"],"added_count":2,"removed_count":0}`)
			}), "2 link"),
			neg("removed only", rin(rendered(clean()), func(r *store.Result) {
				setDiff(r, store.DiffLinks, "3", "1")
				r.Diffs[5].Detail = p(`{"removed":["http://h.test/x"],"added_count":0,"removed_count":1}`)
			})),
			neg("same", rin(rendered(clean()), func(*store.Result) {})),
		},
		"JS_CONSOLE_ERRORS": {
			pos("error and exception", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Console = p(`[{"type":"error","text":"boom"},{"type":"exception","text":"TypeError","url":"http://h.test/app.js","line":3}]`)
			}), "2 JavaScript error"),
			neg("log and dialog", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Console = p(`[{"type":"log","text":"x"},{"type":"dialog","text":"alert: hi"},{"type":"warning","text":"w"}]`)
			})),
			neg("not rendered", with(func(*store.Result) {})),
		},
		"BLOCKED_RESOURCES": {
			pos("robots", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Requests = p(`[{"url":"http://h.test/private/t.js","outcome":"blocked","reason":"robots_txt"}]`)
			}), "private/t.js"),
			pos("robots with line", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Requests = p(`[{"url":"http://h.test/private/t.js","outcome":"blocked","reason":"robots_txt: line 12: Disallow: /private/"}]`)
			}), "Disallow: /private/"),
			neg("network policy is this tool's choice", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Requests = p(`[{"url":"http://10.0.0.1/x.js","outcome":"blocked","reason":"network_policy"},{"url":"http://h.test/i.png","outcome":"skipped","reason":"resource_type"}]`)
			})),
			neg("failed is not blocked", rin(rendered(clean()), func(r *store.Result) {
				r.RenderDiag.Requests = p(`[{"url":"http://h.test/x.js","outcome":"failed","status":404}]`)
			})),
		},
	}
}

// soft404 is an indexable 200 page titled "Page not found" with a raw
// main-content extraction of 20 words, which mut changes.
func soft404(mut func(r *store.Result)) PageInput {
	return with(func(r *store.Result) {
		r.Raw.Title, r.Raw.H1 = p("Page not found"), p("Sorry")
		r.Extraction = &store.ExtractionRow{Method: "readability", Version: "1", LowConfidence: true,
			Source: p(string(store.SourceRaw)), Words: p(20)}
		mut(r)
	})
}

// TestSoft404ConfidenceLabel: a hit that rests on one signal carries the
// "one signal" evidence label, a hit with both signals does not, and
// neither gives the deterministic finding a confidence number.
func TestSoft404ConfidenceLabel(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	r, ok := c.Get("SOFT_404")
	require.True(t, ok)
	pr, ok := r.(PageRule)
	require.True(t, ok)
	params := c.Params("SOFT_404", nil)
	label := func(h Hit) (string, bool) {
		for _, e := range h.Evidence {
			if e.Field == EvidenceConfidence {
				return e.Value, true
			}
		}
		return "", false
	}
	one := pr.CheckPage(t.Context(), soft404(func(r *store.Result) { r.Extraction = nil }), params)
	require.Len(t, one, 1)
	v, ok := label(one[0])
	require.True(t, ok)
	assert.Equal(t, ConfidenceOneSignal+": no main-content extraction was stored for the page", v)
	two := pr.CheckPage(t.Context(), soft404(func(*store.Result) {}), params)
	require.Len(t, two, 1)
	_, ok = label(two[0])
	assert.False(t, ok, "two signals need no label")
	for _, hits := range [][]Hit{one, two} {
		f := Build(r.Meta(), params, hits)
		require.NoError(t, f.Check())
		assert.Nil(t, f.Confidence, "deterministic findings carry no confidence number")
		assert.Equal(t, KindDeterministic, f.Kind)
	}
	assert.Equal(t, Evidence{URL: "u", Source: EvidenceRaw, Field: "confidence", Value: "one signal: why"},
		ConfidenceEvidence("u", EvidenceRaw, "why"))
}

func TestNotFoundPhrase(t *testing.T) {
	for s, want := range map[string]string{
		"404": "404", "Error 404 - Acme": "404", "PAGE NOT FOUND": "not found", "Not  found": "not found",
		"Sorry, this page doesn\u2019t exist": "page doesn't exist", "The page could not be found.": "page could not be found",
		"(404)": "404", "Page no longer exists": "page no longer exists", "Error 404.": "404", "404 | Acme": "404",
		"404, page missing": "404", "\u201c404\u201d": "404", "Oops \u2013 404": "404",
	} {
		got, ok := notFoundPhrase(s)
		assert.True(t, ok, s)
		assert.Equal(t, want, got, s)
	}
	for _, s := range []string{"", "Acme shop", "Route 4040", "Not foundry work", "A404B", "Found it", "Lost and found",
		"Notfound", "Café 404x", "1,404 results", "$404.00", "555-404-1234", "SKU-404-B", "Model 404.5", "404/500 errors"} {
		_, ok := notFoundPhrase(s)
		assert.False(t, ok, s)
	}
}

// rin applies mut to a result and wraps it as an internal page.
func rin(r *store.Result, mut func(*store.Result)) PageInput {
	mut(r)
	return PageInput{URL: pageURL, Internal: true, DiscoveredVia: "link", R: r}
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestPageRules(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	ctx := context.Background()
	for id, cases := range allPageCases() {
		r, ok := c.Get(id)
		require.True(t, ok, id)
		pr, ok := r.(PageRule)
		require.True(t, ok, "%s is a page rule", id)
		for _, tc := range cases {
			params := c.Params(id, nil)
			for k, v := range tc.params {
				params[k] = v
			}
			hits := pr.CheckPage(ctx, tc.in, params)
			if !tc.fires {
				assert.Empty(t, hits, "%s: %s", id, tc.name)
				continue
			}
			if assert.Len(t, hits, 1, "%s: %s", id, tc.name) {
				h := hits[0]
				assert.Equal(t, tc.in.URL, h.URL)
				assert.NotEmpty(t, h.Evidence, "%s: %s", id, tc.name)
				for _, e := range h.Evidence {
					assert.Equal(t, h.URL, e.URL, "%s: %s: evidence names the hit's URL", id, tc.name)
				}
				assert.Contains(t, h.Observed, tc.observed, "%s: %s", id, tc.name)
				f := Build(r.Meta(), params, hits)
				assert.NoError(t, f.Check(), "%s: %s", id, tc.name)
			}
		}
	}
}

// TestCleanPageFiresNoPageRule is the shared negative case.
func TestCleanPageFiresNoPageRule(t *testing.T) {
	run, err := NewRunner(configRules(nil, nil))
	require.NoError(t, err)
	for name, r := range map[string]*store.Result{"raw": clean(), "rendered": rendered(clean())} {
		pf := run.Page(context.Background(), 1, PageInput{URL: pageURL, Internal: true, DiscoveredVia: "link", R: r})
		assert.Empty(t, pf.Hits, name)
		assert.NotEmpty(t, pf.Rules)
	}
}
