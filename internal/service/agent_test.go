// SPDX-License-Identifier: Apache-2.0

package service

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
)

// agentCrawl crawls the whole fixture site with the default settings.
func agentCrawl(t *testing.T, l *Local) (CrawlID, string) {
	t.Helper()
	site := fixtureSite(t)
	c := goldenConfig(site)
	c.Limits.MaxDepth = 2
	id, err := l.Start(t.Context(), StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	return id, site.URL
}

// TestAgentNative runs one crawl of the fixture site and checks the
// Phase 3 surfaces on it.
func TestAgentNative(t *testing.T) {
	l := newLocal(t)
	id, b := agentCrawl(t, l)
	t.Run("representations", func(t *testing.T) { testAgentRepresentations(t, l, id, b) })
	t.Run("ai access", func(t *testing.T) { testAIAccessReport(t, l, id, b) })
	t.Run("llms.txt draft", func(t *testing.T) { testDraftLLMsTxt(t, l, id, b) })
	t.Run("exports", func(t *testing.T) { testAgentExports(t, l, id, b) })
}

func testAgentRepresentations(t *testing.T, l *Local, id CrawlID, b string) {
	ctx := t.Context()

	v, err := l.Page(ctx, id, PageRequest{URL: b + "/markdown/negotiated", Representation: RepMarkdown})
	require.NoError(t, err)
	assert.Empty(t, v.Unavailable)
	assert.Contains(t, v.Content, "This page is also served as Markdown.")
	assert.Contains(t, v.Content, "## Details")
	assert.Equal(t, "text/markdown; charset=utf-8", v.ContentType)
	require.NotNil(t, v.Extraction)
	assert.Equal(t, "readability", v.Extraction.Method)
	assert.Equal(t, "raw", v.Extraction.Source)
	assert.False(t, v.Extraction.LowConfidence)
	short, err := l.Page(ctx, id, PageRequest{URL: b + "/markdown/negotiated", Representation: RepMarkdown, MaxBytes: 20})
	require.NoError(t, err)
	assert.True(t, short.Truncated)
	assert.LessOrEqual(t, len(short.Content), 20)
	pdf, err := l.Page(ctx, id, PageRequest{URL: b + "/files/report.pdf", Representation: RepMarkdown})
	require.NoError(t, err)
	assert.Contains(t, pdf.Unavailable, "only internal HTML pages")

	v, err = l.Page(ctx, id, PageRequest{URL: b + "/markdown/negotiated"})
	require.NoError(t, err)
	rec := v.Record
	require.NotNil(t, rec)
	require.NotEmpty(t, rec.Fields)
	assert.Equal(t, RecordField{Field: "title", Raw: "Markdown negotiation", Provenance: ProvenanceRaw}, rec.Fields[0])
	require.NotNil(t, rec.NonRendering)
	assert.False(t, rec.NonRendering.Rendered)
	assert.Contains(t, rec.NonRendering.Note, "rendering was off")
	require.NotNil(t, rec.Markdown)
	require.NotNil(t, rec.Agent)
	assert.Contains(t, rec.Agent.Tokens.Heuristic, "estimate")
	assert.Positive(t, *rec.Agent.Tokens.RawHTML)
	require.NotNil(t, rec.Agent.MarkdownProbe)
	assert.True(t, rec.Agent.MarkdownProbe.NegotiatesMD)
	assert.True(t, rec.Agent.MarkdownProbe.VaryAccept)
	assert.InDelta(t, 1.0, *rec.Agent.MarkdownProbe.ParityCoverage, 0.01)

	v, err = l.Page(ctx, id, PageRequest{URL: b + "/ai/content-usage-invalid"})
	require.NoError(t, err)
	require.Len(t, v.Record.Agent.UsageSignals, 2)
	assert.NotEmpty(t, v.Record.Agent.UsageSignals[0].Problems)

	v, err = l.Page(ctx, id, PageRequest{URL: b + "/structured/article"})
	require.NoError(t, err)
	require.NotEmpty(t, v.Record.StructuredData)
	assert.Equal(t, "json-ld", v.Record.StructuredData[0].Format)
	v, err = l.Page(ctx, id, PageRequest{URL: b + "/images/gallery"})
	require.NoError(t, err)
	assert.NotEmpty(t, v.Record.Images)

	// A small cap trims the lists and says so.
	full, err := l.Page(ctx, id, PageRequest{URL: b + "/"})
	require.NoError(t, err)
	small, err := l.Page(ctx, id, PageRequest{URL: b + "/", MaxBytes: 6000})
	require.NoError(t, err)
	assert.True(t, small.Record.Truncated)
	assert.Less(t, len(small.Record.Raw.Links), len(full.Record.Raw.Links))
	js, err := json.Marshal(small.Record)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(js), 6000)
	tiny, err := l.Page(ctx, id, PageRequest{URL: b + "/", MaxBytes: 300})
	require.NoError(t, err)
	assert.True(t, tiny.Record.Truncated, "a record that cannot fit still says it was cut")
}

func testAIAccessReport(t *testing.T, l *Local, id CrawlID, b string) {
	ctx := t.Context()
	rep, err := l.AIAccess(ctx, id, AIAccessRequest{})
	require.NoError(t, err)
	assert.Positive(t, rep.AgentList.Agents)
	require.Len(t, rep.Origins, 1)
	o := rep.Origins[0]
	assert.Equal(t, b, o.Origin)
	byToken := map[string]AIAgentAccess{}
	for _, a := range o.Agents {
		byToken[a.Token] = a
	}
	assert.False(t, byToken["Claude-SearchBot"].RootAllowed)
	assert.True(t, byToken["ClaudeBot"].RootAllowed)
	assert.Positive(t, byToken["ClaudeBot"].PathsBlocked, "ClaudeBot may not fetch /blog/")
	assert.False(t, byToken["GPTBot"].RootAllowed)
	assert.Equal(t, "*", byToken["Meta-WebIndexer"].Group)
	require.Len(t, o.Flags, 1)
	assert.Contains(t, o.Flags[0].Tokens, "Claude-SearchBot")
	assert.NotEmpty(t, o.Signals)
	assert.NotEmpty(t, o.Conflicts)
	require.Len(t, rep.LLMsTxt, 1)
	llms := rep.LLMsTxt[0]
	assert.True(t, llms.Exists)
	assert.True(t, llms.WellFormed, "%v", llms.Problems)
	notes := map[string]string{}
	for _, ln := range llms.Links {
		notes[strings.TrimPrefix(ln.URL, b)] = ln.Note
	}
	assert.Equal(t, "answers 404, not 200", notes["/status/404"])
	assert.Contains(t, notes["/noindex/meta"], "not indexable")
	assert.Empty(t, notes["/about"])
	var headerURLs []string
	for _, h := range rep.Headers {
		headerURLs = append(headerURLs, h.URL)
	}
	assert.Contains(t, headerURLs, b+"/ai/content-usage")
	assert.Contains(t, strings.Join(rep.Notes, " "), "no setting guarantees")

	_, err = l.AIAccess(ctx, id, AIAccessRequest{AgentsFile: filepath.Join(t.TempDir(), "missing.json")})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = l.AIAccess(ctx, "nope", AIAccessRequest{})
	require.ErrorIs(t, err, ErrNotFound)
}

func testDraftLLMsTxt(t *testing.T, l *Local, id CrawlID, b string) {
	ctx := t.Context()
	d, err := l.DraftLLMsTxt(ctx, id, LLMsTxtRequest{})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(d.Text, "# Acme Widgets: fixture home\n\n> The home page"), d.Text[:80])
	assert.Contains(t, d.Text, "- [About Acme Widgets]("+b+"/about): Who we are")
	assert.NotContains(t, d.Text, b+"/noindex/meta)", "only indexable pages")
	assert.NotContains(t, d.Text, b+"/status/404)")
	again, err := l.DraftLLMsTxt(ctx, id, LLMsTxtRequest{})
	require.NoError(t, err)
	assert.Equal(t, d, again)
	capped, err := l.DraftLLMsTxt(ctx, id, LLMsTxtRequest{MaxLinks: 3})
	require.NoError(t, err)
	assert.Equal(t, 3, capped.Links)
	assert.Positive(t, capped.Omitted)
	_, err = l.DraftLLMsTxt(ctx, id, LLMsTxtRequest{MaxLinks: -1})
	require.ErrorIs(t, err, ErrInvalid)
}

func testAgentExports(t *testing.T, l *Local, id CrawlID, b string) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "corpus")
	res, err := l.Export(ctx, id, ExportRequest{Format: ExportMarkdownCorpus, Path: dir})
	require.NoError(t, err)
	assert.Positive(t, res.Items)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, int(res.Items))
	var found string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "127-0-0-1") && strings.Contains(e.Name(), "markdown-negotiated-") {
			found = e.Name()
		}
	}
	require.NotEmpty(t, found, "safe names from host and path")
	first, err := os.ReadFile(filepath.Join(dir, found))
	require.NoError(t, err)
	text := string(first)
	assert.True(t, strings.HasPrefix(text, "---\nurl: \""+b+"/markdown/negotiated\"\ntitle: \"Markdown negotiation\"\ncrawled: "), text)
	assert.Contains(t, text, "low_confidence: false\n---\n\n")

	_, err = l.Export(ctx, id, ExportRequest{Format: ExportMarkdownCorpus, Path: dir})
	require.ErrorIs(t, err, ErrInvalid, "a directory with files needs overwrite")
	_, err = l.Export(ctx, id, ExportRequest{Format: ExportMarkdownCorpus, Path: dir, Overwrite: true})
	require.NoError(t, err)
	second, err := os.ReadFile(filepath.Join(dir, found))
	require.NoError(t, err)
	assert.Equal(t, first, second, "deterministic")

	path := filepath.Join(t.TempDir(), "pages.ndjson")
	res, err = l.Export(ctx, id, ExportRequest{Format: ExportPageRecords, Path: path})
	require.NoError(t, err)
	assert.Positive(t, res.Items)
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var n int64
	for sc.Scan() {
		var rec PageRecord
		require.NoError(t, json.Unmarshal(sc.Bytes(), &rec))
		assert.Equal(t, id, rec.CrawlID)
		assert.NotEmpty(t, rec.RequestedURL)
		n++
	}
	require.NoError(t, sc.Err())
	assert.Equal(t, res.Items, n)
}

// axRenderer returns the raw page and a tree with an unnamed button.
type axRenderer struct{}

func (axRenderer) Render(_ context.Context, req render.Request) (render.Result, error) {
	html := strings.Replace(string(req.Body), "</body>", "<p>Text added by JavaScript.</p></body>", 1)
	html = strings.Replace(html, "<title>", "<title>JS ", 1)
	return render.Result{Status: render.StatusOK, HTML: html, FinalURL: req.URL,
		AXTree: []byte(`{"nodes":[{"id":"1","role":"RootWebArea"},{"id":"2","role":"button","dom":5}]}`)}, nil
}

func (axRenderer) Close() error { return nil }

func TestRenderedAgentRecord(t *testing.T) {
	site := fixtureSite(t)
	l := New(Options{DataDir: t.TempDir(), ProfileDir: t.TempDir(),
		NewRenderer: func(context.Context, render.Options) (render.Renderer, error) { return axRenderer{}, nil }})
	closeAtEnd(t, l)
	c := config.Default()
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/about"}
	c.Render.Mode = config.RenderAll
	c.Render.BrowserPath = os.Args[0]
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	v, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/about"})
	require.NoError(t, err)
	rec := v.Record
	assert.Equal(t, RecordField{Field: "title", Raw: "About Acme Widgets", Rendered: "JS About Acme Widgets", Provenance: ProvenanceDiffers},
		rec.Fields[0])
	assert.Equal(t, ProvenanceBoth, rec.Fields[4].Provenance, "h1")
	require.NotNil(t, rec.NonRendering)
	assert.True(t, rec.NonRendering.Rendered)
	assert.Contains(t, rec.NonRendering.ChangedByJS, "title")
	require.NotNil(t, rec.Agent.Accessibility)
	assert.Equal(t, 1, rec.Agent.Accessibility.UnnamedControls)
	assert.Positive(t, *rec.Agent.Tokens.RenderedText)
	f, err := l.Findings(ctx, id, FindingFilter{RuleID: "AX_UNNAMED_CONTROL"})
	require.NoError(t, err)
	require.Len(t, f.Items, 1)
	assert.Equal(t, []string{site.URL + "/about"}, f.Items[0].URLs)
}

func TestProvenance(t *testing.T) {
	assert.Equal(t, ProvenanceRaw, provenance("a", "", false))
	assert.Equal(t, ProvenanceBoth, provenance("a", "a", true))
	assert.Equal(t, ProvenanceRendered, provenance("", "a", true))
	assert.Equal(t, ProvenanceRemoved, provenance("a", "", true))
	assert.Equal(t, ProvenanceDiffers, provenance("a", "b", true))
	assert.Equal(t, ProvenanceRaw, provenance("", "", true))
}
