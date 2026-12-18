// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Page checks (handoff section 10). Each reads only what the crawl file
// stores for one URL (PageInput), so an inline run and a re-run agree.

// pageRule is a catalogue entry checked one URL at a time.
type pageRule struct {
	m     Meta
	check func(in PageInput, p Params) []Hit
}

func (r pageRule) Meta() Meta { return r.m }

func (r pageRule) CheckPage(_ context.Context, in PageInput, p Params) []Hit {
	if in.R == nil {
		return nil
	}
	return r.check(in, p)
}

// page declares a page rule; the scope and kind are filled in.
func page(m Meta, check func(PageInput, Params) []Hit) Rule {
	m.Scope, m.Kind = ScopePage, KindDeterministic
	m.Effort, m.Impact = priorityOf(m.ID)
	return pageRule{m: m, check: check}
}

// maxEvidence caps the evidence items of one URL.
const maxEvidence = 10

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func quote(s string) string { return strconv.Quote(s) }

// one returns a single hit on the input's URL.
func one(in PageInput, observed string, ev ...Evidence) []Hit {
	for i := range ev {
		if ev[i].URL == "" {
			ev[i].URL = in.URL
		}
	}
	return []Hit{{URL: in.URL, Observed: observed, Evidence: ev}}
}

func checkClientError(in PageInput, _ Params) []Hit {
	s := in.Status()
	if !in.IsPage() || in.R.State != store.StateDone || s < 400 || s >= 500 || s == 429 {
		return nil
	}
	return one(in, fmt.Sprintf("The URL answered %d.", s), Evidence{Source: EvidenceResponse, Field: "status", Value: strconv.Itoa(s)})
}

// notFoundPhrases are the error messages SOFT_404 looks for in a title
// or H1, matched as whole words regardless of case. English only: the
// list is this tool's heuristic, not Google's.
func notFoundPhrases() []string {
	return []string{"404", "not found", "page does not exist", "page doesn't exist", "page cannot be found",
		"page can't be found", "page could not be found", "page no longer exists"}
}

// notFoundPhrase returns the first not-found phrase in s.
func notFoundPhrase(s string) (string, bool) {
	s = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "\u2019", "'")), " "))
	for _, ph := range notFoundPhrases() {
		for from := 0; from < len(s); {
			i := strings.Index(s[from:], ph)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(ph)
			if phraseEdges(s[:start], s[end:], ph == "404") {
				return ph, true
			}
			from = start + 1
		}
	}
	return "", false
}

// phraseEdges reports whether a phrase between head and tail stands as
// whole words. The bare number 404 also needs a space, the text's edge
// or bracketing punctuation on both sides, so that "1,404", "$404.00",
// "555-404-1234" and "SKU-404-B" do not count; a full stop or comma may
// follow it only at the end of a word ("Error 404.").
func phraseEdges(head, tail string, number bool) bool {
	before, _ := utf8.DecodeLastRuneInString(head)
	after, n := utf8.DecodeRuneInString(tail)
	if wordRune(before) || wordRune(after) {
		return false
	}
	if !number {
		return true
	}
	if head != "" && !unicode.IsSpace(before) && !strings.ContainsRune("([{|:\"'\u201c\u2018\u00ab\u2013\u2014", before) {
		return false
	}
	switch {
	case tail == "" || unicode.IsSpace(after) || strings.ContainsRune(")]}|:!?\"'\u201d\u2019\u00bb\u2013\u2014", after):
		return true
	case after == '.' || after == ',':
		next, _ := utf8.DecodeRuneInString(tail[n:])
		return len(tail) == n || unicode.IsSpace(next)
	}
	return false
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// checkSoft404 needs two signals: a not-found message in the title or
// H1, and a short main content. The main-content word count is
// the extraction's when one was made from the same document and found
// words; failing that, a whole page no longer than the limit confirms
// it too. When neither measures the main content, the URL is reported
// on the message alone with a confidence label; a measured main content
// over the limit means the page has real content and is not reported.
func checkSoft404(in PageInput, p Params) []Hit {
	if !in.IsHTML() || in.R.Indexable == nil || !*in.R.Indexable {
		return nil
	}
	f, src := in.R.Raw, EvidenceRaw
	field, text := notFoundField(f)
	if r := in.R.Rendered; r != nil {
		// The rendered page decides whether the message is there. The
		// raw document is still judged when it carries the message too,
		// because the main content is extracted from it.
		// When rendering added text, the raw extraction no longer
		// measures the page, so the rendered fields are judged.
		rfield, rtext := notFoundField(r)
		switch {
		case rfield == "":
			return nil
		case field == "" || grew(f, r):
			f, src, field, text = r, EvidenceRendered, rfield, rtext
		}
	}
	if field == "" {
		return nil
	}
	limit := int(p["max_main_words"])
	msg := fmt.Sprintf("The URL answered %d and its %s reads %s", in.Status(), field, quote(text))
	ev := []Evidence{{Source: src, Field: field, Value: quote(text)}}
	words, reason := mainWords(in.R, src)
	switch {
	case reason == "" && words > limit:
		return nil
	case reason == "":
		return one(in, fmt.Sprintf("%s, and its main content has %d words (at most %d).", msg, words, limit),
			append(ev, Evidence{Source: src, Field: "main_content_words", Value: strconv.Itoa(words)})...)
	case f.WordCount != nil && *f.WordCount <= limit:
		return one(in, fmt.Sprintf("%s, and the whole page has %d words of visible text (at most %d).", msg, *f.WordCount, limit),
			append(ev, Evidence{Source: src, Field: "word_count", Value: strconv.Itoa(*f.WordCount)})...)
	}
	return one(in, fmt.Sprintf("%s. One signal only: %s.", msg, reason),
		append(ev, ConfidenceEvidence(in.URL, src, reason))...)
}

// grew reports whether the rendered page has more words than the raw one.
func grew(raw, rendered *store.PageFieldsRow) bool {
	return rendered.WordCount != nil && (raw.WordCount == nil || *rendered.WordCount > *raw.WordCount)
}

// notFoundField returns the first of the title and H1 that carries a
// not-found phrase, and its text.
func notFoundField(f *store.PageFieldsRow) (field, text string) {
	for _, c := range []struct {
		field string
		v     *string
	}{{"title", f.Title}, {"h1", f.H1}} {
		if _, ok := notFoundPhrase(deref(c.v)); ok {
			return c.field, strings.TrimSpace(deref(c.v))
		}
	}
	return "", ""
}

// mainWords returns the main content's word count of the document src
// names, or why it was not measured.
func mainWords(r *store.Result, src string) (int, string) {
	e := r.Extraction
	if e == nil {
		return 0, "no main-content extraction was stored for the page"
	}
	from := string(store.SourceRaw) // the only document extracted
	if e.Source != nil {
		from = *e.Source
	}
	switch {
	case e.Words == nil:
		return 0, "the crawl file has no main-content word count"
	case from != src:
		return 0, fmt.Sprintf("the main content was extracted from the %s document, not the %s one", from, src)
	case *e.Words == 0:
		var warnings []string
		if e.Warnings != nil && json.Unmarshal([]byte(*e.Warnings), &warnings) == nil && len(warnings) > 0 {
			return 0, "the main-content extraction found no words (" + warnings[0] + ")"
		}
		return 0, "the main-content extraction found no words"
	}
	return *e.Words, ""
}

func checkServerError(in PageInput, _ Params) []Hit {
	s := in.Status()
	if !in.IsPage() || in.R.State != store.StateDone || (s < 500 && s != 429) {
		return nil
	}
	return one(in, fmt.Sprintf("The URL answered %d.", s), Evidence{Source: EvidenceResponse, Field: "status", Value: strconv.Itoa(s)})
}

// robotsEvidence returns the stored robots meta tags and X-Robots-Tag
// values of the raw page.
func robotsEvidence(in PageInput) []Evidence {
	var ev []Evidence
	if f := in.R.Raw; f != nil {
		if v := deref(f.MetaRobots); v != "" {
			ev = append(ev, Evidence{URL: in.URL, Source: EvidenceRaw, Field: "meta_robots", Value: v})
		}
		if v := deref(f.XRobotsTag); v != "" {
			ev = append(ev, Evidence{URL: in.URL, Source: EvidenceHeader, Field: "x_robots_tag", Value: v})
		}
	}
	return ev
}

func checkNoindex(in PageInput, _ Params) []Hit {
	if !in.IsPage() || deref(in.R.IndexabilityReason) != "noindex" {
		return nil
	}
	ev := robotsEvidence(in)
	if len(ev) == 0 {
		return nil
	}
	// Quote the value that holds the rule (meta tag or header).
	quoted := ev[0]
	for _, e := range ev {
		meta, header := e.Value, ""
		if e.Source == EvidenceHeader {
			meta, header = "", e.Value
		}
		r := robotsRules(meta, header)
		if slices.Contains(r, "noindex") || slices.Contains(r, "none") {
			quoted = e
			break
		}
	}
	return one(in, "The page has a noindex rule that applies to Googlebot: "+quoted.Value+".", ev...)
}

func checkBlockedByRobots(in PageInput, _ Params) []Hit {
	if !in.IsPage() || in.R.State != store.StateSkipped || deref(in.R.SkipReason) != "blocked_by_robots" {
		return nil
	}
	line := deref(in.R.RobotsLine)
	if line == "" {
		line = "(no line recorded)"
	}
	return one(in, "robots.txt disallows this URL for the crawl's user agent ("+line+").",
		Evidence{Source: EvidenceRobots, Field: "robots_line", Value: line})
}

// canonicalTargets returns the distinct canonical targets of the raw page:
// the stored list, or for files written before schema 3 the first head
// and header canonicals.
func canonicalTargets(f *store.PageFieldsRow) []string {
	var out []string
	if f.Canonicals != nil {
		if err := json.Unmarshal([]byte(*f.Canonicals), &out); err == nil {
			return out
		}
	}
	for _, c := range []string{deref(f.Canonical), deref(f.CanonicalHeader)} {
		if c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func checkCanonicalised(in PageInput, _ Params) []Hit {
	if !in.IsPage() || deref(in.R.IndexabilityReason) != "canonicalised" || in.R.Raw == nil {
		return nil
	}
	t := canonicalTargets(in.R.Raw)
	if len(t) != 1 {
		return nil
	}
	src := EvidenceRaw
	if deref(in.R.Raw.Canonical) == "" {
		src = EvidenceHeader
	}
	return one(in, "The page names "+t[0]+" as its canonical URL.", Evidence{Source: src, Field: "canonical", Value: t[0]})
}

func checkConflictingCanonicals(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	t := canonicalTargets(in.R.Raw)
	if len(t) < 2 {
		return nil
	}
	var ev []Evidence
	for _, c := range t {
		ev = append(ev, Evidence{Source: EvidenceRaw, Field: "canonical", Value: c})
	}
	if h := deref(in.R.Raw.CanonicalHeader); h != "" {
		for i := range ev {
			if ev[i].Value == h {
				ev[i].Source = EvidenceHeader
			}
		}
	}
	return one(in, fmt.Sprintf("The page names %d different canonical URLs: %s.", len(t), strings.Join(t, ", ")), ev...)
}

// robotsAgents are the robots meta names and X-Robots-Tag user agents
// whose rules apply when modelling Google Search (as indexability does).
func robotsApplies(name string) bool { return name == "robots" || name == "googlebot" }

// xrobotsRuleNames are rules whose values contain a colon.
func xrobotsRuleName(name string) bool {
	switch name {
	case "unavailable_after", "max-snippet", "max-image-preview", "max-video-preview":
		return true
	}
	return false
}

// robotsRules returns the rules that apply to Googlebot from the stored
// robots meta value ("content | name: content", as the crawl joins
// them) and X-Robots-Tag value ("value | value").
func robotsRules(meta, header string) []string {
	var out []string
	add := func(list string) {
		for _, r := range strings.Split(list, ",") {
			if r = strings.ToLower(strings.TrimSpace(r)); r != "" {
				out = append(out, r)
			}
		}
	}
	parts := func(s string) []string {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		return strings.Split(s, " | ")
	}
	for _, p := range append(parts(meta), parts(header)...) {
		name, rest, ok := strings.Cut(p, ":")
		name = strings.ToLower(strings.TrimSpace(name))
		if ok && !xrobotsRuleName(name) && !strings.Contains(name, ",") && !strings.Contains(name, " ") {
			if robotsApplies(name) {
				add(rest)
			}
			continue
		}
		add(p)
	}
	return out
}

func checkConflictingRobots(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	rules := robotsRules(deref(in.R.Raw.MetaRobots), deref(in.R.Raw.XRobotsTag))
	has := func(names ...string) bool {
		for _, n := range names {
			if slices.Contains(rules, n) {
				return true
			}
		}
		return false
	}
	var pairs []string
	if has("index", "all") && has("noindex", "none") {
		pairs = append(pairs, "index and noindex")
	}
	if has("follow", "all") && has("nofollow", "none") {
		pairs = append(pairs, "follow and nofollow")
	}
	if len(pairs) == 0 {
		return nil
	}
	return one(in, "The robots rules that apply to Googlebot say both "+strings.Join(pairs, ", and ")+".", robotsEvidence(in)...)
}

// title returns the raw title and whether the page's title is known:
// a file keeps the first title only, so a page whose first title is empty
// but has another is not judged.
func titleOf(f *store.PageFieldsRow) (string, bool) {
	t := strings.TrimSpace(deref(f.Title))
	if t == "" && f.TitleCount > 1 {
		return "", false
	}
	return t, true
}

func checkTitleMissing(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	t, known := titleOf(in.R.Raw)
	if !known || t != "" {
		return nil
	}
	observed, value := "The page has no <title> element.", "(none)"
	if in.R.Raw.TitleCount > 0 {
		observed, value = "The page's <title> element is empty.", quote(deref(in.R.Raw.Title))
	}
	ev := []Evidence{{Source: EvidenceRaw, Field: "title", Value: value}}
	if r := in.R.Rendered; r != nil && strings.TrimSpace(deref(r.Title)) != "" {
		observed += " The rendered page has the title " + quote(deref(r.Title)) + "."
		ev = append(ev, Evidence{Source: EvidenceRendered, Field: "title", Value: deref(r.Title)})
	}
	return one(in, observed, ev...)
}

func runes(s string) int { return len([]rune(s)) }

func checkTitleTooLong(in PageInput, p Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	t := strings.TrimSpace(deref(in.R.Raw.Title))
	n, limit := runes(t), int(p["max_chars"])
	if n <= limit {
		return nil
	}
	return one(in, fmt.Sprintf("The title has %d characters (maximum %d).", n, limit), Evidence{Source: EvidenceRaw, Field: "title", Value: t})
}

func checkTitleTooShort(in PageInput, p Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	t, known := titleOf(in.R.Raw)
	n, limit := runes(t), int(p["min_chars"])
	if !known || n == 0 || n >= limit {
		return nil
	}
	return one(in, fmt.Sprintf("The title %s has %d characters (minimum %d).", quote(t), n, limit),
		Evidence{Source: EvidenceRaw, Field: "title", Value: t})
}

func checkDescriptionMissing(in PageInput, _ Params) []Hit {
	f := in.R.Raw
	if !in.IsHTML() || in.Status() != 200 {
		return nil
	}
	d := strings.TrimSpace(deref(f.MetaDescription))
	if d != "" || f.DescriptionCount > 1 {
		return nil
	}
	observed, value := "The page has no meta description.", "(none)"
	if f.DescriptionCount > 0 {
		observed, value = "The page's meta description is empty.", quote(deref(f.MetaDescription))
	}
	return one(in, observed, Evidence{Source: EvidenceRaw, Field: "meta_description", Value: value})
}

func checkDescriptionTooLong(in PageInput, p Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	d := strings.TrimSpace(deref(in.R.Raw.MetaDescription))
	n, limit := runes(d), int(p["max_chars"])
	if n <= limit {
		return nil
	}
	return one(in, fmt.Sprintf("The meta description has %d characters (maximum %d).", n, limit),
		Evidence{Source: EvidenceRaw, Field: "meta_description", Value: d})
}

// h1s returns the text of the page's H1 headings from one source.
func h1s(in PageInput, src store.Source) []string {
	var out []string
	for _, h := range in.R.Headings {
		if h.Source == src && h.Level == 1 {
			out = append(out, h.Text)
		}
	}
	return out
}

func checkH1Missing(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	raw := h1s(in, store.SourceRaw)
	for _, h := range raw {
		if strings.TrimSpace(h) != "" {
			return nil
		}
	}
	observed, value := "The page has no <h1>.", "(none)"
	if len(raw) > 0 {
		observed, value = "The page's <h1> has no text.", quote(raw[0])
	}
	ev := []Evidence{{Source: EvidenceRaw, Field: "h1", Value: value}}
	for _, h := range h1s(in, store.SourceRendered) {
		if strings.TrimSpace(h) != "" {
			observed += " The rendered page has the H1 " + quote(h) + "."
			ev = append(ev, Evidence{Source: EvidenceRendered, Field: "h1", Value: h})
			break
		}
	}
	return one(in, observed, ev...)
}

func checkH1Multiple(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	raw := h1s(in, store.SourceRaw)
	if len(raw) < 2 {
		return nil
	}
	var ev []Evidence
	for _, h := range raw[:min(len(raw), maxEvidence)] {
		ev = append(ev, Evidence{Source: EvidenceRaw, Field: "h1", Value: h})
	}
	return one(in, fmt.Sprintf("The page has %d <h1> elements.", len(raw)), ev...)
}

func checkLowWordCount(in PageInput, p Params) []Hit {
	if !in.IsHTML() || in.Status() != 200 || in.R.Indexable == nil || !*in.R.Indexable {
		return nil
	}
	f, src := in.R.Raw, EvidenceRaw
	if r := in.R.Rendered; r != nil && r.WordCount != nil {
		f, src = r, EvidenceRendered
	}
	if f.WordCount == nil {
		return nil
	}
	n, limit := *f.WordCount, int(p["min_words"])
	if n >= limit {
		return nil
	}
	return one(in, fmt.Sprintf("The page has %d words of visible text (minimum %d).", n, limit),
		Evidence{Source: src, Field: "word_count", Value: strconv.Itoa(n)})
}

func checkImageMissingAlt(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	raw := map[string]bool{}
	for _, im := range in.R.Images {
		if im.Source == store.SourceRaw {
			raw[im.Src] = true
		}
	}
	var ev []Evidence
	seen := map[string]bool{}
	n := 0
	for _, im := range in.R.Images {
		if im.HasAlt || seen[string(im.Source)+im.Src] || (im.Source == store.SourceRendered && raw[im.Src]) {
			continue
		}
		seen[string(im.Source)+im.Src] = true
		n++
		if len(ev) < maxEvidence {
			ev = append(ev, Evidence{Source: string(im.Source), Field: "img_src", Value: im.Src})
		}
	}
	if n == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("%d image(s) on the page have no alt attribute.", n), ev...)
}

func checkStructuredParse(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	var ev []Evidence
	seen := map[string]bool{}
	n := 0
	for _, d := range in.R.Structured {
		if d.ParseOK {
			continue
		}
		v := d.Format + ": " + deref(d.ParseError)
		if seen[v] && d.Source == store.SourceRendered {
			continue // the rendered copy of a raw block
		}
		seen[v] = true
		n++
		if len(ev) < maxEvidence {
			ev = append(ev, Evidence{Source: string(d.Source), Field: "structured_data", Value: v})
		}
	}
	if n == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("%d structured data block(s) fail to parse, first: %s.", n, ev[0].Value), ev...)
}

// diff returns the stored render diff of one field.
func diffOf(in PageInput, field string) *store.RenderDiffRow {
	if in.R.RenderState != store.RenderRendered {
		return nil
	}
	for i := range in.R.Diffs {
		if in.R.Diffs[i].Field == field {
			return &in.R.Diffs[i]
		}
	}
	return nil
}

func diffEvidence(in PageInput, field string, d *store.RenderDiffRow) []Evidence {
	return []Evidence{
		{URL: in.URL, Source: EvidenceRaw, Field: field, Value: deref(d.Raw)},
		{URL: in.URL, Source: EvidenceRendered, Field: field, Value: deref(d.Rendered)},
	}
}

// checkChangedByJS fires when the raw and rendered values of a field
// differ.
func checkChangedByJS(field, label string) func(PageInput, Params) []Hit {
	return func(in PageInput, _ Params) []Hit {
		if !in.IsHTML() {
			return nil
		}
		d := diffOf(in, field)
		if d == nil || !d.Changed {
			return nil
		}
		observed := fmt.Sprintf("JavaScript changes the %s from %s to %s.", label, quote(deref(d.Raw)), quote(deref(d.Rendered)))
		if d.OnlyRendered {
			observed = fmt.Sprintf("The %s exists only after JavaScript runs: %s.", label, quote(deref(d.Rendered)))
		}
		return one(in, observed, diffEvidence(in, label, d)...)
	}
}

func checkCanonicalChangedByJS(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	d := diffOf(in, store.DiffCanonical)
	if d == nil || !d.Changed || deref(d.Raw) == "" {
		return nil
	}
	observed := "JavaScript changes the canonical URL from " + deref(d.Raw) + " to " + deref(d.Rendered) + "."
	if deref(d.Rendered) == "" {
		observed = "JavaScript removes the canonical URL " + deref(d.Raw) + "."
	}
	return one(in, observed, diffEvidence(in, "canonical", d)...)
}

func checkRobotsChangedByJS(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	d := diffOf(in, store.DiffMetaRobots)
	if d == nil || !d.Changed || deref(d.Raw) == "" {
		return nil
	}
	observed := fmt.Sprintf("JavaScript changes the robots meta tag from %s to %s.", quote(deref(d.Raw)), quote(deref(d.Rendered)))
	if deref(d.Rendered) == "" {
		observed = fmt.Sprintf("JavaScript removes the robots meta tag %s.", quote(deref(d.Raw)))
	}
	return one(in, observed, diffEvidence(in, "meta_robots", d)...)
}

func checkLinksOnlyAfterJS(in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	d := diffOf(in, store.DiffLinks)
	if d == nil || !d.OnlyRendered || d.Detail == nil {
		return nil
	}
	var detail struct {
		Added      []string `json:"added"`
		AddedCount int      `json:"added_count"`
	}
	if err := json.Unmarshal([]byte(*d.Detail), &detail); err != nil || detail.AddedCount == 0 {
		return nil
	}
	var ev []Evidence
	for _, l := range detail.Added[:min(len(detail.Added), maxEvidence)] {
		ev = append(ev, Evidence{URL: in.URL, Source: EvidenceRendered, Field: "link", Value: l})
	}
	return one(in, fmt.Sprintf("%d link(s) appear only after JavaScript runs.", detail.AddedCount), ev...)
}

// consoleEntry and requestEntry mirror the JSON the renderer stores in
// render_diag (render.ConsoleEntry, render.RequestEntry).
type consoleEntry struct {
	Type string `json:"type"`
	Text string `json:"text"`
	URL  string `json:"url"`
	Line int64  `json:"line"`
}

type requestEntry struct {
	URL     string `json:"url"`
	Type    string `json:"type"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

func checkConsoleErrors(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.RenderDiag == nil || in.R.RenderDiag.Console == nil {
		return nil
	}
	var entries []consoleEntry
	if err := json.Unmarshal([]byte(*in.R.RenderDiag.Console), &entries); err != nil {
		return nil
	}
	var ev []Evidence
	n := 0
	for _, e := range entries {
		// Dialogs are recorded as console entries but are not errors.
		if e.Type != "error" && e.Type != "assert" && e.Type != "exception" {
			continue
		}
		n++
		if len(ev) < maxEvidence {
			v := e.Type + ": " + e.Text
			if e.URL != "" {
				v += fmt.Sprintf(" (%s:%d)", e.URL, e.Line)
			}
			ev = append(ev, Evidence{URL: in.URL, Source: EvidenceRendered, Field: "console", Value: v})
		}
	}
	if n == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("The page logs %d JavaScript error(s) while rendering, first: %s.", n, ev[0].Value), ev...)
}

func checkBlockedResources(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.RenderDiag == nil || in.R.RenderDiag.Requests == nil {
		return nil
	}
	var entries []requestEntry
	if err := json.Unmarshal([]byte(*in.R.RenderDiag.Requests), &entries); err != nil {
		return nil
	}
	var ev []Evidence
	n := 0
	for _, e := range entries {
		// Only robots.txt blocks count: network-policy and other refusals
		// are this tool's own choices, not the site's.
		// The renderer records the reason as "robots_txt" followed by
		// the matching line.
		if e.Outcome != "blocked" || !strings.HasPrefix(e.Reason, "robots_txt") {
			continue
		}
		n++
		if len(ev) < maxEvidence {
			v := e.URL
			if line := strings.TrimPrefix(strings.TrimPrefix(e.Reason, "robots_txt"), ": "); line != "" {
				v += " (" + line + ")"
			}
			ev = append(ev, Evidence{URL: in.URL, Source: EvidenceRobots, Field: "blocked_request", Value: v})
		}
	}
	if n == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("robots.txt blocks %d resource(s) the page requests, first: %s.", n, ev[0].Value), ev...)
}

// insecureSub is one element of page_fields.insecure_subresources.
type insecureSub struct {
	URL       string `json:"url"`
	Element   string `json:"element"`
	Blockable bool   `json:"blockable"`
}

func checkMixedContent(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw == nil || in.R.Raw.InsecureSubresources == nil {
		return nil
	}
	var subs []insecureSub
	if err := json.Unmarshal([]byte(*in.R.Raw.InsecureSubresources), &subs); err != nil {
		return nil
	}
	var blockable, upgradeable []Evidence
	for _, s := range subs {
		ev := Evidence{Source: EvidenceRaw, Field: s.Element, Value: s.URL}
		if s.Blockable {
			blockable = append(blockable, ev)
		} else {
			upgradeable = append(upgradeable, ev)
		}
	}
	if len(blockable) == 0 {
		return nil
	}
	n := len(blockable)
	ev := slices.Concat(blockable, upgradeable)
	if len(ev) > maxEvidence {
		ev = ev[:maxEvidence]
	}
	return one(in, fmt.Sprintf("The https page loads %d blockable resource(s) over http, starting with the %s %s.", n,
		blockable[0].Field, quote(blockable[0].Value)), ev...)
}

func checkHTMLLangMissing(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Raw == nil || strings.TrimSpace(deref(in.R.Raw.Lang)) != "" {
		return nil
	}
	if in.R.Rendered != nil && strings.TrimSpace(deref(in.R.Rendered.Lang)) != "" {
		return nil
	}
	return one(in, "The html element has no lang attribute.", Evidence{Source: EvidenceRaw, Field: "html lang", Value: "absent"})
}

func checkStructuredDataMissing(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.Status() != 200 || in.R.Raw == nil || in.R.Indexable == nil || !*in.R.Indexable {
		return nil
	}
	if in.R.Raw.StructuredBlocks > 0 || (in.R.Rendered != nil && in.R.Rendered.StructuredBlocks > 0) {
		return nil
	}
	where := "raw HTML"
	if in.R.Rendered != nil {
		where = "raw HTML and rendered DOM"
	}
	return one(in, "The page has no JSON-LD, microdata or RDFa block.",
		Evidence{Source: EvidenceRaw, Field: "structured_data", Value: "0 blocks in the " + where})
}
