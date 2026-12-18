// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/score"
)

func TestGroupURLs(t *testing.T) {
	got := GroupURLs([]string{
		"https://h.test/blog/a", "https://h.test/blog/b/c", "https://h.test/", "https://h.test/2024/05/x",
		"https://h.test/2023/01/y", "https://h.test/about", "https://h.test/shop/?page=2", "https://o.test/blog/a", "not a url",
	})
	assert.Equal(t, []Group{
		{Pattern: "https://h.test/blog/*", Count: 2, Example: "https://h.test/blog/a"},
		{Pattern: "https://h.test/{n}/*", Count: 2, Example: "https://h.test/2024/05/x"},
		{Pattern: "https://h.test/", Count: 1, Example: "https://h.test/"},
		{Pattern: "https://h.test/about", Count: 1, Example: "https://h.test/about"},
		{Pattern: "https://h.test/shop/?*", Count: 1, Example: "https://h.test/shop/?page=2"},
		{Pattern: "https://o.test/blog/*", Count: 1, Example: "https://o.test/blog/a"},
		{Pattern: "not a url", Count: 1, Example: "not a url"},
	}, got)
	assert.Empty(t, GroupURLs(nil))

	// Root-level slugs share a pattern; a plain page name keeps its own.
	got = GroupURLs([]string{"https://h.test/my-first-post", "https://h.test/about", "https://h.test/second-post/",
		"https://h.test/contact-us", "https://h.test/blog/my-first-post"})
	assert.Equal(t, []Group{
		{Pattern: "https://h.test/*", Count: 3, Example: "https://h.test/my-first-post"},
		{Pattern: "https://h.test/about", Count: 1, Example: "https://h.test/about"},
		{Pattern: "https://h.test/blog/*", Count: 1, Example: "https://h.test/blog/my-first-post"},
	}, got)
}

// TestPathPattern is the documented rule, case by case: what collapses
// (deeper paths, numeric and slug-like segments) and what stays (hosts,
// schemes, plain page names, files, trailing slashes, queries).
func TestPathPattern(t *testing.T) {
	for _, c := range []struct{ url, want string }{
		// Collapsed.
		{"https://h.test/blog/my-post", "https://h.test/blog/*"},
		{"https://h.test/blog/my-post/", "https://h.test/blog/*"},
		{"https://h.test/products/123", "https://h.test/products/*"},
		{"https://h.test/products/shoes/blue-shoe", "https://h.test/products/*"},
		{"https://h.test/2024/05/a-post", "https://h.test/{n}/*"},
		{"https://h.test/123", "https://h.test/{n}"},
		{"https://h.test/123/", "https://h.test/{n}/"},
		{"https://h.test/my-first-post", "https://h.test/*"},
		{"https://h.test/my_first_post/", "https://h.test/*"},
		{"https://h.test/item42", "https://h.test/*"},
		{"https://h.test/a3f9c2e1", "https://h.test/*"},
		{"https://h.test/my-post.html", "https://h.test/*"},
		{"https://h.test/12.html", "https://h.test/*"},
		{"https://h.test/500.html", "https://h.test/*"},
		{"https://h.test/%E6%97%A5%E6%9C%AC", "https://h.test/*"},
		// Kept.
		{"https://h.test/", "https://h.test/"},
		{"https://h.test", "https://h.test/"},
		{"https://h.test/about", "https://h.test/about"},
		{"https://h.test/About", "https://h.test/About"},
		{"https://h.test/shop/", "https://h.test/shop/"},
		{"https://h.test/robots.txt", "https://h.test/robots.txt"},
		{"https://h.test/-", "https://h.test/-"},
		{"https://h.test/blog", "https://h.test/blog"},
		{"https://h.test/blog/", "https://h.test/blog/"},
		{"http://h.test/about", "http://h.test/about"},
		{"https://h.test:8443/about", "https://h.test:8443/about"},
		{"https://o.test/blog/a", "https://o.test/blog/*"},
		// Queries.
		{"https://h.test/search?q=x", "https://h.test/search?*"},
		{"https://h.test/my-post?ref=1", "https://h.test/*?*"},
		{"https://h.test/?p=1", "https://h.test/?*"},
		// Not a URL with a host: its own pattern.
		{"not a url", "not a url"},
		{"/relative/path", "/relative/path"},
		{"", ""},
	} {
		assert.Equal(t, c.want, PathPattern(c.url), c.url)
		assert.Equal(t, PathPattern(c.url), PathPattern(c.url), "deterministic")
	}
}

const hostile = "<script>alert(1)</script> [x](http://evil.test) **bold** | pipe `tick` </code><img src=x onerror=alert(2)> @import url(http://evil.test/a.css)"

func input(t *testing.T) Input {
	t.Helper()
	rub, err := score.Default()
	require.NoError(t, err)
	facts := score.Facts{AnalysisDone: true, RobotsTxt: "available", Spider: true, SitemapURLs: 1,
		Populations: map[string]int64{score.PopPages: 10, score.PopHTMLPages: 10, score.PopIndexable: 10}}
	counts := []score.FindingCount{
		{RuleID: "TITLE_MISSING", Kind: rules.KindDeterministic, Severity: rules.SeverityWarning, URLCount: 2},
		{RuleID: "CLIENT_ERROR_4XX", Kind: rules.KindDeterministic, Severity: rules.SeverityError, URLCount: 1},
		{RuleID: "TITLE_TOO_LONG", Kind: rules.KindDeterministic, Severity: rules.SeverityNotice, URLCount: 1},
	}
	conf := 0.9
	link := []rules.Link{{Title: "Doc", URL: "https://developers.google.com/search/docs/appearance/title-link"}}
	mk := func(id string, sev rules.Severity, cat rules.Category, effort, impact rules.Level, urls ...string) Finding {
		return Finding{Finding: rules.Finding{ID: id, Category: cat, Severity: sev, Kind: rules.KindDeterministic, URLs: urls,
			URLCount: len(urls), Observed: hostile, Why: "why <b>", Fix: "fix", Validate: "validate",
			Evidence: []rules.Evidence{{URL: urls[0], Source: "raw", Field: "title", Value: hostile}}, Rule: rules.RuleRef{Rationale: link}},
			Title: id + " title", Effort: effort, Impact: impact, ScoreCategory: rub.CategoryOf(id), Groups: GroupURLs(urls), GroupedURLs: len(urls)}
	}
	inferred := mk("ENTITY_CLARITY", rules.SeverityWarning, rules.CategoryOnPage, rules.LevelLow, rules.LevelHigh, "https://h.test/")
	inferred.Kind, inferred.Confidence = rules.KindInferred, &conf
	return Input{
		GeneratedAt: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC),
		Tool:        Tool{Name: "Tool", Version: "v1"},
		Crawl: Crawl{Name: "crawl <img src=x onerror=alert(3)>", StartURL: "javascript:alert(4)//https://h.test/", Mode: "spider", State: "complete",
			RobotsMode: "respect", RenderMode: "off", Pages: 10, HTMLPages: 10, MarkdownProbe: true},
		Rubric: rub,
		Score:  score.Compute(rub, facts, counts),
		Findings: []Finding{
			mk("TITLE_TOO_LONG", rules.SeverityNotice, rules.CategoryOnPage, rules.LevelLow, rules.LevelLow, "https://h.test/long"),
			mk("TITLE_MISSING", rules.SeverityWarning, rules.CategoryOnPage, rules.LevelLow, rules.LevelHigh, "javascript:alert(5)", "https://h.test/a/b"),
			mk("CLIENT_ERROR_4XX", rules.SeverityError, rules.CategoryResponseLinks, rules.LevelMedium, rules.LevelHigh, "https://h.test/404"),
			inferred,
		},
	}
}

func TestBuild(t *testing.T) {
	rep := Build(input(t))
	require.Len(t, rep.Findings, 3, "inferred findings are never in the deterministic report")
	assert.Equal(t, "CLIENT_ERROR_4XX", rep.Findings[0].ID, "most severe first")
	require.Len(t, rep.Blockers, 1)
	assert.Equal(t, "CLIENT_ERROR_4XX", rep.Blockers[0].RuleID)
	require.Len(t, rep.QuickWins, 1)
	assert.Equal(t, "TITLE_MISSING", rep.QuickWins[0].RuleID)
	require.Len(t, rep.Actions, 3)
	assert.Equal(t, "TITLE_TOO_LONG", rep.Actions[2].RuleID)
	assert.False(t, rep.Actions[2].InScore)
	assert.Contains(t, strings.Join(rep.Limitations, " "), "JavaScript rendering was off")
	assert.NotContains(t, strings.Join(rep.Limitations, " "), "robots.txt was ignored")
}

func render(t *testing.T, in Input) (string, string) {
	t.Helper()
	rep := Build(in)
	var md, html bytes.Buffer
	require.NoError(t, WriteMarkdown(&md, &rep))
	require.NoError(t, WriteHTML(&html, &rep))
	return md.String(), html.String()
}

func TestHTMLIsSelfContainedAndEscaped(t *testing.T) {
	_, html := render(t, input(t))
	for _, bad := range []string{"<script", "<img", "<link", "href=\"javascript:", "href=\"http://", "<iframe", "<object", "<embed"} {
		assert.NotContains(t, html, bad)
	}
	// No tag loads anything: no src attribute, no stylesheet import.
	assert.NotRegexp(t, `<[a-zA-Z][^>]*\ssrc=`, html)
	style := html[strings.Index(html, "<style>"):strings.Index(html, "</style>")]
	assert.NotContains(t, style, "@import")
	assert.NotContains(t, style, "url(")
	assert.Equal(t, 1, strings.Count(html, "<style>"), "crawled text never opens a style element")
	assert.Contains(t, html, "&lt;script&gt;alert(1)&lt;/script&gt;")
	// The only links are in-page anchors and the catalogue's https
	// rationale pages; crawled URLs are text.
	for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		assert.True(t, strings.HasPrefix(m[1], "#") || strings.HasPrefix(m[1], "https://developers.google.com/"), m[1])
	}
	assert.Contains(t, html, "<html lang=\"en\">")
	assert.Contains(t, html, "<style>")
	assert.Contains(t, html, "Content-Security-Policy")
	assert.Contains(t, html, `<th scope="col">`)
	for _, s := range []string{"1. Crawl overview", "2. Summary and AI Readiness score", "3. Quick wins", "4. Blockers", "5. Findings by category", "6. Inferred assessments",
		"7. Prioritised action list", "8. Methodology and limitations"} {
		assert.Contains(t, html, s)
	}
}

func TestMarkdownEscapesCrawledText(t *testing.T) {
	md, _ := render(t, input(t))
	// Crawled text only ever appears inside code spans.
	assert.Contains(t, md, "`<script>alert(1)</script> [x](http://evil.test) **bold**")
	assert.NotContains(t, md, "tick`", "a backtick cannot close the code span")
	assert.Contains(t, md, "`javascript:alert(5)`")
	assert.Contains(t, md, "why &lt;b&gt;", "rule text is escaped too")
	for _, line := range strings.Split(md, "\n") {
		if strings.Contains(line, "evil.test") {
			assert.Contains(t, line, "`", "crawled text outside a code span: %s", line)
		}
	}
	assert.Contains(t, md, "\\| pipe", "pipes are escaped in table cells")
}

func TestEmptyReport(t *testing.T) {
	in := input(t)
	in.Findings = nil
	in.Score = score.Compute(in.Rubric, score.Facts{}, nil)
	md, html := render(t, in)
	for _, s := range []string{"No quick wins", "No blockers", "No findings.", "Nothing to do", "**AI Readiness score: not shown: too few checks"} {
		assert.Contains(t, md, s)
	}
	assert.Contains(t, html, "Score not shown.")
}

func TestRobotsIgnoredAndInferred(t *testing.T) {
	in := input(t)
	in.Crawl.RobotsIgnored, in.Crawl.RobotsMode = true, "ignore_report"
	in.Inferred = &Inferred{Provider: "p", Model: "m", PromptVersion: "1"}
	md, html := render(t, in)
	assert.Contains(t, md, "robots.txt was IGNORED for this crawl")
	assert.Contains(t, md, "provider p, model m, prompt version 1")
	assert.Contains(t, html, "robots.txt was IGNORED for this crawl")
	assert.NotContains(t, md, "No page content was sent to any LLM provider: inferred")
}

func TestDeterministicOutput(t *testing.T) {
	md1, html1 := render(t, input(t))
	md2, html2 := render(t, input(t))
	assert.Equal(t, md1, md2)
	assert.Equal(t, html1, html2)
}

func inferredInput(t *testing.T) Input {
	t.Helper()
	in := input(t)
	conf := 0.72
	link := []rules.Link{{Title: "Helpful content", URL: "https://developers.google.com/search/docs/fundamentals/creating-helpful-content"}}
	mk := func(id, url string, sev rules.Severity) rules.Finding {
		return rules.Finding{ID: id, Category: rules.CategoryOnPage, Severity: sev, Kind: rules.KindInferred, URLs: []string{url}, URLCount: 1,
			Observed: "rated weak: " + hostile, Evidence: []rules.Evidence{{URL: url, Source: "markdown", Field: "passage", Value: hostile}},
			Rule: rules.RuleRef{Rationale: link}, Why: "why", Fix: "Add [a link](javascript:alert(9)) " + hostile, Validate: "v", Confidence: &conf}
	}
	in.Inferred = &Inferred{Provider: "anthropic", Model: "claude-sonnet-5-5", PromptVersion: "v1",
		StartedAt: "2026-11-22T12:00:00Z", EndedAt: "2026-11-22T12:01:00Z", Settings: []string{"max_pages = 10"},
		Findings: []rules.Finding{mk("INFERRED_ENTITY_CLARITY", "https://h.test/b", rules.SeverityWarning), mk("INFERRED_CONTENT_USEFULNESS", "https://h.test/a", rules.SeverityNotice)},
		Runs:     1, KeptStatus: "complete",
		Sent: []ContentSent{{Run: "1 (complete)", Provider: "anthropic", URL: "https://h.test/a", What: "main-content Markdown, all 900 characters", InputHash: strings.Repeat("ab", 32),
			SentAt: "2026-11-22T12:00:10Z", Model: "claude-sonnet-5-5", Outcome: "assessed: 3 kept, 0 rejected"}}}
	return in
}

func TestInferredSection(t *testing.T) {
	in := inferredInput(t)
	rep := Build(in)
	require.Len(t, rep.Inferred.Findings, 2)
	assert.Equal(t, "https://h.test/a", rep.Inferred.Findings[0].URLs[0], "inferred findings in URL order")
	require.Len(t, rep.Findings, 3, "inferred findings never join the deterministic ones")
	assert.Equal(t, in.Score, rep.Score, "the score is what the caller computed")

	md, html := render(t, in)
	sec := md[strings.Index(md, "## 6. Inferred assessments"):strings.Index(md, "## 7. Prioritised action list")]
	for _, s := range []string{"provider anthropic, model claude-sonnet-5-5, prompt version v1", "never change the score",
		"### Content sent to the provider", strings.Repeat("ab", 32), "confidence 0.72", "INFERRED\\_ENTITY\\_CLARITY", "Limits: max\\_pages = 10."} {
		assert.Contains(t, sec, s)
	}
	assert.Contains(t, md, "Page content sent to anthropic: the main-content Markdown, URL and title of a page, 1 page request in 1 run")
	for _, line := range strings.Split(sec, "\n") {
		if strings.Contains(line, "evil.test") {
			assert.True(t, strings.Contains(line, "`") || strings.Contains(line, "\\["), "model text unescaped: %s", line)
		}
	}
	assert.NotRegexp(t, `[^\\]\]\(javascript:`, sec, "model text never becomes a link")
	assert.Contains(t, sec, `\[a link\](javascript:`, "brackets are escaped")
	assert.Contains(t, sec, `http:\/\/evil.test`, "a URL in model text cannot become an autolink")
	assert.Equal(t, "see https:\\/\\/x.test or www\\.x.test", ModelText("see https://x.test or www.x.test"))

	for _, bad := range []string{"<script", "<img", `href="javascript:`, `href="http://`} {
		assert.NotContains(t, html, bad)
	}
	for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		assert.True(t, strings.HasPrefix(m[1], "#") || strings.HasPrefix(m[1], "https://developers.google.com/"), m[1])
	}
	assert.Contains(t, html, "Content sent to the provider")
	assert.Contains(t, html, "confidence 0.72")

	md2, html2 := render(t, inferredInput(t))
	assert.Equal(t, md, md2)
	assert.Equal(t, html, html2)
}

func TestInferredStoredButLeftOut(t *testing.T) {
	in := input(t)
	in.InferredStored = "1 run that sent page content (2 page requests) to anthropic"
	md, html := render(t, in)
	assert.Contains(t, md, "The crawl file records 1 run that sent page content (2 page requests) to anthropic. This report leaves those")
	assert.Contains(t, html, "This report leaves those")
	assert.NotContains(t, md, "no page content was sent to any LLM provider", "content was sent in the stored run")
}
