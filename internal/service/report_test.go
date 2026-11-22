// SPDX-License-Identifier: Apache-2.0

package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cnu/sitewise/internal/config"
	"github.com/cnu/sitewise/internal/fixturesite"
)

var fixedTime = time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

// crawlForReport runs the bounded golden crawl of the fixture site.
func crawlForReport(t *testing.T, mutate func(*config.CrawlConfig)) (*Local, CrawlID, *fixturesite.Site) {
	t.Helper()
	site := fixtureSite(t)
	l := newLocal(t)
	cfg := goldenConfig(site)
	if mutate != nil {
		mutate(&cfg)
	}
	id, err := l.Start(t.Context(), StartRequest{Config: cfg, Path: filepath.Join(t.TempDir(), "fixture.sitewise")})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	t.Cleanup(func() { _ = l.Close(t.Context(), id) })
	return l, id, site
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

var reportTimes = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ`)

// normaliseReport replaces what differs between two crawls of the
// fixture site: its ports and the crawl's own timestamps.
func normaliseReport(site *fixturesite.Site, s string) string {
	s = strings.NewReplacer(site.URL, "{{BASE}}", site.ExternalURL, "{{EXT}}",
		strings.TrimPrefix(site.URL, "http://"), "{{HOST}}", strings.TrimPrefix(site.ExternalURL, "http://"), "{{EXTHOST}}").Replace(s)
	return reportTimes.ReplaceAllString(s, "{{TIME}}")
}

// TestReportDeterministic is the Phase 4 exit criterion: two reports of
// one crawl file give the same score and byte-identical Markdown and HTML.
func TestReportDeterministic(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	dir := t.TempDir()
	run := func(n string) ReportResult {
		res, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, n+".md"), HTMLPath: filepath.Join(dir, n+".html"),
			Options: ReportOptions{GeneratedAt: fixedTime}})
		require.NoError(t, err)
		require.Len(t, res.Files, 2)
		return res
	}
	a, b := run("a"), run("b")
	assert.Equal(t, a.Score, b.Score)
	require.NotNil(t, a.Score.Score)
	assert.Equal(t, readFile(t, filepath.Join(dir, "a.md")), readFile(t, filepath.Join(dir, "b.md")))
	assert.Equal(t, readFile(t, filepath.Join(dir, "a.html")), readFile(t, filepath.Join(dir, "b.html")))

	// SOURCE_DATE_EPOCH fixes the time when the request does not.
	t.Setenv("SOURCE_DATE_EPOCH", "1795867200") // 2026-11-28T12:00:00Z
	_, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "c.md")})
	require.NoError(t, err)
	assert.Contains(t, readFile(t, filepath.Join(dir, "c.md")), "Generated at 2026-11-28T12:00:00Z")
	t.Setenv("SOURCE_DATE_EPOCH", "yesterday")
	_, err = l.Report(t.Context(), id, ReportRequest{})
	require.ErrorIs(t, err, ErrInvalid)
}

// TestReportGolden compares the report of a fresh fixture crawl with the
// golden files, after replacing ports and crawl timestamps. Run with
// -update to rewrite testdata/golden_report.md and .html.
func TestReportGolden(t *testing.T) {
	build := func() (string, string) {
		l, id, site := crawlForReport(t, nil)
		dir := t.TempDir()
		_, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "r.md"), HTMLPath: filepath.Join(dir, "r.html"),
			Options: ReportOptions{GeneratedAt: fixedTime}})
		require.NoError(t, err)
		return normaliseReport(site, readFile(t, filepath.Join(dir, "r.md"))), normaliseReport(site, readFile(t, filepath.Join(dir, "r.html")))
	}
	md, html := build()
	md2, html2 := build()
	require.Equal(t, md, md2, "two crawls of the fixture site give different reports")
	require.Equal(t, html, html2)
	for name, got := range map[string]string{"golden_report.md": md, "golden_report.html": html} {
		path := filepath.Join("testdata", name)
		if *update {
			require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		}
		want, err := os.ReadFile(path)
		require.NoError(t, err, "run go test ./internal/service -run TestReportGolden -update")
		assert.Equal(t, string(want), got, name)
	}
	for _, s := range []string{"## 1. Summary and score", "## 2. Quick wins", "## 3. Blockers", "## 4. Findings by category",
		"## 5. Inferred assessments", "## 6. Prioritised action list", "## 7. Methodology and limitations",
		"Proposed, pending owner approval", "predicts neither search rankings nor AI citations", "robots.txt was respected",
		"No page content was sent to any LLM provider", "### Checks not assessed", "JavaScript rendering was off"} {
		assert.Contains(t, md, s)
	}
	assert.Contains(t, html, "<html lang=\"en\">")
}

// TestReportWithoutAPIKey shows everything works with no LLM key: the
// inferred section says it is not enabled and nothing was sent.
func TestReportWithoutAPIKey(t *testing.T) {
	for _, k := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY", "MISTRAL_API_KEY"} {
		t.Setenv(k, "")
	}
	l, id, _ := crawlForReport(t, nil)
	dir := t.TempDir()
	res, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "r.md"), HTMLPath: filepath.Join(dir, "r.html")})
	require.NoError(t, err)
	require.NotNil(t, res.Score.Score)
	md := readFile(t, filepath.Join(dir, "r.md"))
	assert.Contains(t, md, "## 5. Inferred assessments\n\nNot enabled.")
	assert.Contains(t, md, "No page content was sent to any LLM provider")
	// Export serves the report formats too, with the score.
	er, err := l.Export(t.Context(), id, ExportRequest{Format: ExportReportHTML, Path: filepath.Join(dir, "e.html"),
		Report: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	require.NotNil(t, er.Score)
	assert.Equal(t, res.Score.Score, er.Score.Score)
	_, err = l.Export(t.Context(), id, ExportRequest{Format: ExportReportMarkdown, Path: filepath.Join(dir, "e.html")})
	require.ErrorIs(t, err, ErrInvalid, "an existing file needs overwrite")
}

// TestReportNotAssessed: with rendering off and the Markdown probe and
// llms.txt off, the checks that need them are not assessed (never
// failed), and ignoring robots.txt is recorded.
func TestReportNotAssessed(t *testing.T) {
	l, id, _ := crawlForReport(t, func(c *config.CrawlConfig) {
		c.Agent.MarkdownProbe = false
		c.Robots = config.RobotsIgnoreReport
		c.Rules.Disabled = []string{"TITLE_MISSING"}
	})
	dir := t.TempDir()
	res, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "r.md"), Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	reasons := map[string]string{}
	for _, ck := range res.Score.NotAssessed {
		reasons[ck.Rule] = ck.Reason
	}
	for _, rule := range []string{"BLOCKED_RESOURCES", "AX_UNNAMED_CONTROL", "MARKDOWN_PARITY_GAP", "LINKS_ONLY_AFTER_JS", "TITLE_MISSING", "MIXED_CONTENT"} {
		assert.Contains(t, reasons, rule)
	}
	md := readFile(t, filepath.Join(dir, "r.md"))
	assert.Contains(t, md, "robots.txt was IGNORED for this crawl")
	assert.Contains(t, md, "The Markdown negotiation probe was off")

	// A rubric override is recorded by file name; a bad one is refused.
	rub := filepath.Join(dir, "rubric.json")
	require.NoError(t, os.WriteFile(rub, []byte("{}"), 0o600))
	_, err = l.Report(t.Context(), id, ReportRequest{Options: ReportOptions{RubricFile: rub}})
	require.ErrorIs(t, err, ErrInvalid)
}
