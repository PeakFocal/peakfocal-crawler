// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
)

var fixedTime = time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

// hermetic keeps the machine's own settings out of a crawl: the AI
// user-agent list comes from the embedded copy, never from the
// environment or the user's configuration directory.
func hermetic(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{aiaccess.EnvAgentsFile, "XDG_CONFIG_HOME", "HOME", "AppData"} {
		v := dir
		if k == aiaccess.EnvAgentsFile {
			v = ""
		}
		t.Setenv(k, v)
	}
}

// crawlForReport runs the bounded golden crawl of the fixture site.
func crawlForReport(t *testing.T, mutate func(*config.CrawlConfig)) (*Local, CrawlID, *fixturesite.Site) {
	t.Helper()
	return crawlForReportOn(t, fixtureSite(t), mutate)
}

// crawlForReportOn is crawlForReport on a site the caller made.
func crawlForReportOn(t *testing.T, site *fixturesite.Site, mutate func(*config.CrawlConfig)) (*Local, CrawlID, *fixturesite.Site) {
	t.Helper()
	hermetic(t)
	l := newLocal(t)
	cfg := goldenConfig(site)
	if mutate != nil {
		mutate(&cfg)
	}
	id, err := l.Start(t.Context(), StartRequest{Config: cfg, Path: filepath.Join(t.TempDir(), "fixture.peakfocal")})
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
		l, id, site := crawlForReportOn(t, goldenSite(t), nil)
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
	for _, s := range []string{"## 1. Crawl overview", "## 2. Summary and AI Readiness score", "## 3. Quick wins", "## 4. Blockers", "## 5. Findings by category",
		"## 6. Inferred assessments", "## 7. Prioritised action list", "## 8. Methodology and limitations",
		"predicts neither search rankings nor AI citations", "robots.txt was respected",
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
	assert.Contains(t, md, "## 6. Inferred assessments\n\nNot enabled.")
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

func TestOriginOf(t *testing.T) {
	for in, want := range map[string]string{
		"https://Example.COM/":        "https://example.com",
		"HTTPS://example.com:443/a?b": "https://example.com",
		"http://example.com:80":       "http://example.com",
		"http://example.com:8080/":    "http://example.com:8080",
		"http://127.0.0.1:41234/":     "http://127.0.0.1:41234",
		"http://[::1]:8080/":          "http://[::1]:8080",
		"https://[2001:db8::1]:443/x": "https://[2001:db8::1]",
		"not a url":                   "",
	} {
		assert.Equal(t, want, originOf(in), in)
	}
}

// TestReportPathsChecked: a refused request writes nothing, and no path
// may be the crawl file.
func TestReportPathsChecked(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	dir := t.TempDir()
	html := filepath.Join(dir, "r.html")
	require.NoError(t, os.WriteFile(html, []byte("old"), 0o600))
	_, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "r.md"), HTMLPath: html})
	require.ErrorIs(t, err, ErrInvalid)
	_, statErr := os.Stat(filepath.Join(dir, "r.md"))
	assert.True(t, os.IsNotExist(statErr), "the Markdown file was not written either")
	st, err := l.Status(t.Context(), id)
	require.NoError(t, err)
	for _, p := range []string{st.Path, st.Path + "-wal", st.Path + ".lock"} {
		_, err = l.Report(t.Context(), id, ReportRequest{MarkdownPath: p, Overwrite: true})
		require.ErrorIs(t, err, ErrInvalid, p)
		_, err = l.Export(t.Context(), id, ExportRequest{Format: ExportReportHTML, Path: p, Overwrite: true})
		require.ErrorIs(t, err, ErrInvalid, p)
	}
}

// TestReportHTTPS scores a crawl of the https fixture host end to end:
// mixed content is assessed against the https pages, and the
// robots.txt checks are assessed although the start URL is written with
// an upper-case scheme and the default port is absent.
func TestReportHTTPS(t *testing.T) {
	hermetic(t)
	site := fixtureSite(t)
	secure := fixturesite.NewTLSServer(t, site.URL)
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir(), TLSRootCAs: secure.CertPool()})
	cfg := config.Default()
	cfg.StartURL = "HTTPS" + strings.TrimPrefix(secure.URL, "https") + "/"
	id, err := l.Start(t.Context(), StartRequest{Config: cfg, Path: filepath.Join(t.TempDir(), "tls.peakfocal")})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	t.Cleanup(func() { _ = l.Close(t.Context(), id) })
	res, err := l.Report(t.Context(), id, ReportRequest{Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	ck, ok := res.Score.Check("MIXED_CONTENT")
	require.True(t, ok)
	assert.Equal(t, "partial", ck.Status)
	assert.EqualValues(t, 1, ck.Affected)
	assert.EqualValues(t, len(fixturesite.TLSPaths()), ck.Population)
	ai, _ := res.Score.Check("AI_BOT_BLOCKED_BY_WILDCARD")
	assert.NotEqual(t, "not_assessed", ai.Status, ai.Reason)
	sd, _ := res.Score.Check("STRUCTURED_DATA_MISSING")
	assert.Equal(t, "passed", sd.Status, "every https fixture page has JSON-LD")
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
	robotsCk, _ := res.Score.Check("AI_BOT_BLOCKED_BY_WILDCARD")
	assert.Equal(t, "passed", robotsCk.Status, "robots.txt is still fetched and evaluated when ignored: %s", robotsCk.Reason)
	md := readFile(t, filepath.Join(dir, "r.md"))
	assert.Contains(t, md, "robots.txt was IGNORED for this crawl")
	assert.Contains(t, md, "The Markdown negotiation probe was off")

	// A rubric override is recorded by file name; a bad one is refused.
	rub := filepath.Join(dir, "rubric.json")
	require.NoError(t, os.WriteFile(rub, []byte("{}"), 0o600))
	_, err = l.Report(t.Context(), id, ReportRequest{Options: ReportOptions{RubricFile: rub}})
	require.ErrorIs(t, err, ErrInvalid)
}

// TestReportRendered: with rendering, the checks of rendered pages are
// assessed against the rendered population (the stub renders /about and
// fails /contact), and a changed title is scored.
func TestReportRendered(t *testing.T) {
	hermetic(t)
	site := fixtureSite(t)
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir(),
		NewRenderer: func(context.Context, render.Options) (render.Renderer, error) { return stubRenderer{}, nil }})
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about", site.URL + "/contact"}
	c.Render.Mode = config.RenderAll
	c.Render.BrowserPath = os.Args[0]
	id, err := l.Start(t.Context(), StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	t.Cleanup(func() { _ = l.Close(t.Context(), id) })
	res, err := l.Report(t.Context(), id, ReportRequest{})
	require.NoError(t, err)
	ck, ok := res.Score.Check("TITLE_CHANGED_BY_JS")
	require.True(t, ok)
	assert.EqualValues(t, 1, ck.Population, "one page rendered")
	assert.Equal(t, "failed", ck.Status, "its title changed")
	ax, _ := res.Score.Check("AX_UNNAMED_CONTROL")
	assert.Equal(t, "passed", ax.Status, ax.Reason)
	orphan, _ := res.Score.Check("ORPHAN_PAGE")
	assert.Equal(t, "not_assessed", orphan.Status, "list mode follows no links")
	robotsCk, _ := res.Score.Check("AI_BOT_BLOCKED_BY_WILDCARD")
	assert.Equal(t, "passed", robotsCk.Status, "list mode: the first URL's origin finds its robots.txt: %s", robotsCk.Reason)
}
