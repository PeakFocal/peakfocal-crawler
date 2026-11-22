// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func agentResult(id int64) Result {
	return Result{URLID: id, State: StateDone, StatusCode: p(200), Raw: &PageFieldsRow{Source: SourceRaw, Title: p("T")},
		Agent: &AgentPageRow{TokensRawHTML: p(int64(100)), TokensMarkdown: p(int64(20)), MainStartBytes: p(int64(40)),
			MainStartRatio: p(0.4), ContentUsage: p("train-ai=n"), AXChecked: true, AXUnnamed: p(2), AXIssues: p("[]")},
		Extraction: &ExtractionRow{Method: "readability", Version: "v1", LowConfidence: true, Source: p("raw"), Words: p(12)},
		Markdown:   &BodyRow{Kind: BodyMarkdown, Encoding: "identity", Size: 3, Data: []byte("# T")},
		Probe: &MarkdownProbeRow{StatusCode: p(200), ContentType: p("text/markdown"), IsMarkdown: true, ServedFrom: p(ServedNegotiated),
			ParityCoverage: p(0.5), ParityMissing: p(`["details"]`)},
		ServedMarkdown: &BodyRow{Kind: BodyServedMarkdown, Encoding: "identity", Size: 1, Data: []byte("x")},
	}
}

func TestAgentRowsRoundTrip(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/", "http://h/b")
	require.NoError(t, w.Exec(ctx, agentResult(ids[0])))

	a, err := s.AgentPageOf(ctx, ids[0])
	require.NoError(t, err)
	assert.Equal(t, int64(100), *a.TokensRawHTML)
	assert.True(t, a.AXChecked)
	assert.Equal(t, 2, *a.AXUnnamed)
	assert.Equal(t, "train-ai=n", *a.ContentUsage)
	e, err := s.ExtractionOf(ctx, ids[0])
	require.NoError(t, err)
	assert.True(t, e.LowConfidence)
	assert.Equal(t, "raw", *e.Source)
	pr, err := s.MarkdownProbeOf(ctx, ids[0])
	require.NoError(t, err)
	assert.True(t, pr.IsMarkdown)
	assert.InDelta(t, 0.5, *pr.ParityCoverage, 1e-9)
	b, err := s.BodyOf(ctx, ids[0], BodyServedMarkdown)
	require.NoError(t, err)
	assert.Equal(t, "x", string(b.Data))

	// A re-run rebuilds the same rows.
	var seen bool
	require.NoError(t, s.EachStoredPage(ctx, func(sp StoredPage) error {
		if sp.Result.URLID == ids[0] {
			seen = true
			require.NotNil(t, sp.Result.Agent)
			require.NotNil(t, sp.Result.Probe)
			require.NotNil(t, sp.Result.Extraction)
			assert.Equal(t, 2, *sp.Result.Agent.AXUnnamed)
		} else {
			assert.Nil(t, sp.Result.Agent)
		}
		return nil
	}))
	assert.True(t, seen)

	// Writing the URL again without agent rows clears them.
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[0], State: StateDone, StatusCode: p(404)}))
	_, err = s.AgentPageOf(ctx, ids[0])
	require.ErrorIs(t, err, ErrNotFound)
	_, err = s.MarkdownProbeOf(ctx, ids[0])
	require.ErrorIs(t, err, ErrNotFound)
	_, err = s.ExtractionOf(ctx, ids[0])
	require.ErrorIs(t, err, ErrNotFound)
	_, err = s.BodyOf(ctx, ids[0], BodyMarkdown)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestAgentResultValidation(t *testing.T) {
	_, w, _ := newStore(t)
	ctx := context.Background()
	for name, mut := range map[string]func(*Result){
		"markdown kind": func(r *Result) { r.Markdown.Kind = BodyRawHTML },
		"served kind":   func(r *Result) { r.ServedMarkdown.Kind = BodyMarkdown },
		"encoding":      func(r *Result) { r.Markdown.Encoding = "gzip" },
		"no method":     func(r *Result) { r.Extraction.Method = "" },
		"served from":   func(r *Result) { r.Probe.ServedFrom = p("elsewhere") },
	} {
		r := agentResult(1)
		mut(&r)
		require.Error(t, r.validate(), name)
	}
	r := agentResult(1)
	require.NoError(t, r.validate())
	require.Error(t, w.Exec(ctx, SaveRobotsFile{Row: RobotsFileRow{Origin: "http://h", URL: "http://h/robots.txt", Availability: "maybe"}}))
}

func TestRobotsAndLLMsFiles(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/", "http://h/a", "http://h/gone")
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[1], State: StateDone, StatusCode: p(200), Indexable: p(false),
		IndexabilityReason: p("noindex")}))
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[2], State: StateDone, StatusCode: p(404)}))

	row := RobotsFileRow{Origin: "http://h", URL: "http://h/robots.txt", StatusCode: p(200), Availability: "available",
		Body: p("User-agent: *\nDisallow:\n"), FetchedAt: 1}
	require.NoError(t, w.Exec(ctx, SaveRobotsFile{Row: row}))
	row.Body = p("User-agent: *\nDisallow: /\n")
	require.NoError(t, w.Exec(ctx, SaveRobotsFile{Row: row}), "a second fetch replaces the first")
	files, err := s.RobotsFiles(ctx)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "User-agent: *\nDisallow: /\n", *files[0].Body)

	hash := func(u string) *int64 {
		r, err := s.URLByAddress(ctx, u)
		require.NoError(t, err)
		return p(r.URLHash)
	}
	llms := LLMsTxtRow{Origin: "http://h", URL: "http://h/llms.txt", StatusCode: p(200), Body: p("# H"), FetchedAt: 2,
		Links: []LLMsLinkRow{{Ordinal: 0, Title: p("A"), URL: "http://h/a", URLHash: hash("http://h/a")},
			{Ordinal: 1, URL: "http://h/gone", URLHash: hash("http://h/gone"), Optional: true},
			{Ordinal: 2, URL: "http://h/never", URLHash: p(int64(424242))}}}
	require.NoError(t, w.Exec(ctx, SaveLLMsTxt{Row: llms}))
	require.NoError(t, w.Exec(ctx, SaveLLMsTxt{Row: llms}), "saving again replaces the links")
	got, err := s.LLMsTxtFiles(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Len(t, got[0].Links, 3)
	var facts []LLMsLinkFact
	require.NoError(t, s.EachLLMsLink(ctx, func(f LLMsLinkFact) error { facts = append(facts, f); return nil }))
	require.Len(t, facts, 3)
	assert.Equal(t, 200, *facts[0].Status)
	assert.False(t, *facts[0].Indexable)
	assert.Equal(t, 404, *facts[1].Status)
	assert.True(t, facts[1].Optional)
	assert.Nil(t, facts[2].URLID, "never crawled")
	require.Error(t, w.Exec(ctx, SaveLLMsTxt{Row: LLMsTxtRow{Origin: "http://h", URL: "http://h/llms.txt",
		Links: []LLMsLinkRow{{URL: ""}}}}))

	id, u, ok, err := s.RootPage(ctx, "http://h", "h")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, ids[0], id)
	assert.Equal(t, "http://h/", u)
	_, _, ok, err = s.RootPage(ctx, "http://other", "other")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestEachMarkdownPageInURLOrder(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/z", "http://h/a", "http://h/m")
	for _, i := range []int{0, 1} {
		require.NoError(t, w.Exec(ctx, agentResult(ids[i])))
	}
	var got []string
	require.NoError(t, s.EachMarkdownPage(ctx, func(m MarkdownPage) error {
		got = append(got, m.URL)
		assert.Equal(t, "# T", string(m.Body.Data))
		assert.Equal(t, "readability", m.Extraction.Method)
		return nil
	}))
	assert.Equal(t, []string{"http://h/a", "http://h/z"}, got)
	r := agentResult(ids[2])
	r.Images = []ImageInput{{ImageRow: ImageRow{Src: "http://h/a.png", Source: SourceRaw, HasAlt: true, Alt: p("a"), Ordinal: 0}},
		{ImageRow: ImageRow{Src: "http://h/b.png", Source: SourceRendered, Ordinal: 0}},
		{ImageRow: ImageRow{Src: "http://h/c.png", Source: SourceRaw, Ordinal: 1}}}
	r.Structured = []StructuredDataRow{{Source: SourceRaw, Format: "json-ld", ParseOK: true, Types: p("Article"), Ordinal: 0}}
	r.RenderState = RenderRendered
	require.NoError(t, w.Exec(ctx, r))
	imgs, more, err := s.ImagesOf(ctx, ids[2], 2)
	require.NoError(t, err)
	assert.True(t, more)
	require.Len(t, imgs, 2)
	assert.Equal(t, "http://h/c.png", imgs[1].Src, "raw images first, in order")
	sd, more, err := s.StructuredDataOf(ctx, ids[2], 10)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, sd, 1)
	assert.Equal(t, "Article", *sd[0].Types)

	var pages []string
	require.NoError(t, s.EachInternalPage(ctx, func(u URLRow) error { pages = append(pages, u.URL); return nil }))
	assert.Equal(t, []string{"http://h/z", "http://h/a", "http://h/m"}, pages, "only fetched pages, in id order")
}
