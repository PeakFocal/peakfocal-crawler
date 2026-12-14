// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

func (h *harness) probe(t *testing.T, u string) *store.MarkdownProbeRow {
	t.Helper()
	p, err := h.st.MarkdownProbeOf(context.Background(), h.url(t, u).ID)
	require.NoError(t, err, u)
	return p
}

func (h *harness) agent(t *testing.T, u string) *store.AgentPageRow {
	t.Helper()
	a, err := h.st.AgentPageOf(context.Background(), h.url(t, u).ID)
	require.NoError(t, err, u)
	return a
}

func TestAgentFactsOnFixture(t *testing.T) {
	site := fastSite(t, 0)
	h := newHarness(t, fixtureConfig(site))
	require.Equal(t, Completed, h.run(t, t.Context()))
	b := site.URL
	ctx := t.Context()

	// G4: negotiation with Vary, a token-count header and a declared twin.
	neg := h.probe(t, b+"/markdown/negotiated")
	assert.True(t, neg.IsMarkdown)
	assert.True(t, neg.VaryAccept)
	require.NotNil(t, neg.TokenHeader)
	assert.True(t, strings.HasPrefix(*neg.TokenHeader, "x-markdown-tokens: "), *neg.TokenHeader)
	assert.Equal(t, b+"/markdown/negotiated.md", s(neg.AlternateURL))
	assert.Equal(t, 200, *neg.AlternateStatus)
	assert.Equal(t, store.ServedNegotiated, s(neg.ServedFrom))
	assert.Nil(t, neg.TwinURL, "no twin probe when Markdown is negotiated or declared")
	// G5: the served Markdown carries the same content.
	require.NotNil(t, neg.ParityCoverage, s(neg.ParityNote))
	assert.InDelta(t, 1.0, *neg.ParityCoverage, 0.01)
	assert.Equal(t, "[]", s(neg.ParityMissing))
	served, err := h.st.BodyOf(ctx, h.url(t, b+"/markdown/negotiated").ID, store.BodyServedMarkdown)
	require.NoError(t, err)
	assert.Equal(t, "zstd", served.Encoding)

	noVary := h.probe(t, b+"/markdown/no-vary")
	assert.True(t, noVary.IsMarkdown)
	assert.False(t, noVary.VaryAccept)

	mismatch := h.probe(t, b+"/markdown/mismatch")
	require.NotNil(t, mismatch.ParityCoverage)
	assert.Less(t, *mismatch.ParityCoverage, 0.2)
	assert.Equal(t, `["Details","Usage"]`, s(mismatch.ParityMissing))

	htmlOnly := h.probe(t, b+"/markdown/html-only")
	assert.False(t, htmlOnly.IsMarkdown)
	assert.Equal(t, 200, *htmlOnly.StatusCode, "the page answers HTML")
	assert.Nil(t, htmlOnly.ServedFrom)

	// Twin probes stop on a host after ten misses.
	var twins, skipped int
	require.NoError(t, h.st.EachInternalPage(ctx, func(u store.URLRow) error {
		p, err := h.st.MarkdownProbeOf(ctx, u.ID)
		if err != nil {
			return nil //nolint:nilerr // non-HTML pages have no probe
		}
		if p.TwinURL != nil {
			twins++
			assert.True(t, strings.HasSuffix(*p.TwinURL, ".md"), *p.TwinURL)
		}
		if strings.Contains(s(p.Error), "not probed") {
			skipped++
		}
		return nil
	}))
	assert.Equal(t, twinGiveUp, twins, "the fixture has no .md twins")
	assert.Positive(t, skipped)
	assert.Zero(t, site.Hits("/private/allowed-page.md"), "twin probes obey robots.txt")

	// G2 and G6: extraction, Markdown body and token estimates.
	about := h.url(t, b+"/about")
	ex, err := h.st.ExtractionOf(ctx, about.ID)
	require.NoError(t, err)
	assert.Equal(t, "readability", ex.Method)
	assert.Equal(t, "raw", s(ex.Source))
	md, err := h.st.BodyOf(ctx, about.ID, store.BodyMarkdown)
	require.NoError(t, err)
	assert.Positive(t, md.Size)
	a := h.agent(t, b+"/about")
	assert.Greater(t, *a.TokensRawHTML, *a.TokensRawText)
	assert.Positive(t, *a.TokensMarkdown)
	require.NotNil(t, a.MainStartBytes)
	assert.Positive(t, *a.MainStartTokens)
	assert.Nil(t, a.TokensRenderedText, "rendering was off")
	assert.False(t, a.AXChecked)
	jsApp, err := h.st.ExtractionOf(ctx, h.url(t, b+"/js/app").ID)
	require.NoError(t, err)
	assert.True(t, jsApp.LowConfidence, "the raw HTML of a script-built page has no main content")

	// G9 inputs: usage-preference headers are kept as sent.
	assert.Equal(t, "train-ai=n, search=y", s(h.agent(t, b+"/ai/content-usage").ContentUsage))
	inv := h.agent(t, b+"/ai/content-usage-invalid")
	assert.Equal(t, "ai-train=perhaps", s(inv.ContentSignal))
	assert.Equal(t, "Accept", s(h.agent(t, b+"/markdown/negotiated").Vary))

	// G8 and G10 inputs: robots.txt and llms.txt are in the crawl file.
	files, err := h.st.RobotsFiles(ctx)
	require.NoError(t, err)
	require.Len(t, files, 1, "only crawled origins are kept")
	assert.Equal(t, b, files[0].Origin)
	assert.Contains(t, s(files[0].Body), "User-agent: Claude-SearchBot")
	llms, err := h.st.LLMsTxtFiles(ctx)
	require.NoError(t, err)
	require.Len(t, llms, 1)
	assert.Equal(t, 200, *llms[0].StatusCode)
	require.Len(t, llms[0].Links, 7)
	twin := h.url(t, b+"/markdown/negotiated.md")
	assert.Equal(t, ViaLLMsTxt, twin.DiscoveredVia, "listed only in llms.txt, queued when the frontier ran dry")
	assert.Equal(t, store.StateDone, twin.State)
	assert.Equal(t, 2, h.url(t, b+"/status/404").Depth, "llms.txt does not shorten the click depth of linked pages")
}

func TestProbeBacksOffAndFollowsOneRedirect(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/markdown/throttled", site.URL + "/markdown/alternate-redirect"}
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	th := h.probe(t, site.URL+"/markdown/throttled")
	assert.Equal(t, 429, *th.StatusCode)
	assert.Contains(t, s(th.Error), "backed off")
	assert.Nil(t, th.TwinURL, "no further probe after a 429")
	assert.Zero(t, site.Hits("/markdown/throttled.md"))

	alt := h.probe(t, site.URL+"/markdown/alternate-redirect")
	assert.Equal(t, site.URL+"/markdown/old.md", s(alt.AlternateURL))
	assert.Equal(t, 200, *alt.AlternateStatus, "the alternate is judged after one redirect")
	assert.Contains(t, s(alt.Error), "redirects to "+site.URL+"/markdown/negotiated.md")
	assert.Equal(t, store.ServedAlternate, s(alt.ServedFrom))
	assert.Equal(t, 1, site.Hits("/markdown/old.md"))
}

func TestAgentChecksOff(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Agent = config.Agent{}
	c.Store.Markdown = false
	c.StartURL = site.URL + "/markdown/negotiated"
	c.Limits.MaxDepth = 1
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	row := h.url(t, site.URL+"/markdown/negotiated")
	_, err := h.st.MarkdownProbeOf(t.Context(), row.ID)
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = h.st.ExtractionOf(t.Context(), row.ID)
	require.ErrorIs(t, err, store.ErrNotFound)
	a := h.agent(t, site.URL+"/markdown/negotiated")
	assert.Positive(t, *a.TokensRawHTML, "token estimates need no extra request")
	assert.Nil(t, a.TokensMarkdown)
	llms, err := h.st.LLMsTxtFiles(t.Context())
	require.NoError(t, err)
	assert.Empty(t, llms)
	assert.Zero(t, site.Hits("/llms.txt"))
	assert.Zero(t, site.Hits("/markdown/negotiated.md"))
}

func TestRenderedAgentFacts(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/a11y/controls"}
	c.Render.Mode = config.RenderAll
	tree := render.AXTree{Nodes: []render.AXNode{
		{ID: "1", Role: "RootWebArea", Name: "Controls", DOM: 1},
		{ID: "2", Role: "button", DOM: 10}, {ID: "3", Role: "textbox", DOM: 11},
		{ID: "4", Role: "textbox", Name: "Email", DOM: 12}, {ID: "5", Role: "generic", DOM: 13},
	}, ClickListeners: []int64{1, 13}, ClickTags: map[int64]string{1: "#document", 13: "DIV"}}
	ax, err := json.Marshal(tree)
	require.NoError(t, err)
	fr := &fakeRenderer{pages: map[string]render.Result{"/a11y/controls": {Status: render.StatusOK,
		HTML: "<html><body><h1>Rendered</h1><p>one two three four</p></body></html>", StartedAt: time.Now(), AXTree: ax}}}
	h := newRenderHarness(t, c, fr)
	require.Equal(t, Completed, h.run(t, t.Context()))
	a := h.agent(t, site.URL+"/a11y/controls")
	require.True(t, a.AXChecked)
	assert.Equal(t, 1, *a.AXUnnamed)
	assert.Equal(t, 1, *a.AXUnlabelled)
	assert.Equal(t, 1, *a.AXClick)
	assert.Contains(t, s(a.AXIssues), "click_on_non_interactive")
	assert.Equal(t, int64(7), *a.TokensRenderedText, "Rendered one two three four")
}
