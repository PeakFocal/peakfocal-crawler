// SPDX-License-Identifier: Apache-2.0

package service

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/report"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

func TestFindings(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "f.peakfocal")
	id, err := l.Start(ctx, StartRequest{Config: goldenConfig(site), Path: path})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State)
	require.Positive(t, st.Counters.Findings)

	all, err := l.Findings(ctx, id, FindingFilter{Limit: query.MaxLimit})
	require.NoError(t, err)
	require.EqualValues(t, len(all.Items), all.Total)
	require.Equal(t, st.Counters.Findings, all.Total)
	prev := 4
	for _, f := range all.Items {
		require.NoError(t, f.Check(), f.ID)
		require.LessOrEqual(t, f.Severity.Rank(), prev, "most severe first")
		prev = f.Severity.Rank()
	}

	errs, err := l.Findings(ctx, id, FindingFilter{MinSeverity: "error", Limit: 100})
	require.NoError(t, err)
	require.NotEmpty(t, errs.Items)
	for _, f := range errs.Items {
		assert.Equal(t, Severity("error"), f.Severity)
	}
	onpage, err := l.Findings(ctx, id, FindingFilter{Categories: []Category{"on_page"}, Limit: 100})
	require.NoError(t, err)
	for _, f := range onpage.Items {
		assert.Equal(t, Category("on_page"), f.Category)
	}
	one, err := l.Findings(ctx, id, FindingFilter{RuleID: "CLIENT_ERROR_4XX"})
	require.NoError(t, err)
	require.Len(t, one.Items, 1)
	byURL, err := l.Findings(ctx, id, FindingFilter{URL: site.URL + "/status/404"})
	require.NoError(t, err)
	var ids []string
	for _, f := range byURL.Items {
		ids = append(ids, f.ID)
	}
	assert.Contains(t, ids, "CLIENT_ERROR_4XX")
	none, err := l.Findings(ctx, id, FindingFilter{URL: site.URL + "/never-seen"})
	require.NoError(t, err)
	assert.Empty(t, none.Items)

	// Windowing: offset and limit like the grid.
	page2, err := l.Findings(ctx, id, FindingFilter{Offset: 1, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page2.Items, 1)
	assert.Equal(t, all.Items[1].FindingID, page2.Items[0].FindingID)
	assert.True(t, page2.HasMore)

	f, err := l.Finding(ctx, id, one.Items[0].FindingID)
	require.NoError(t, err)
	assert.Equal(t, "CLIENT_ERROR_4XX", f.ID)
	urls, err := l.FindingURLs(ctx, id, f.FindingID, 0, 2)
	require.NoError(t, err)
	assert.EqualValues(t, f.URLCount, urls.Total)
	assert.LessOrEqual(t, len(urls.Items), 2)
	ev, err := l.FindingURLEvidence(ctx, id, f.FindingID, 0, 10)
	require.NoError(t, err)
	require.NotEmpty(t, ev.Items)
	assert.Equal(t, "response", ev.Items[0].Source)
	assert.NotEmpty(t, ev.Items[0].Observed)

	// URLs by path pattern: every URL in one group, the same patterns as
	// the report's.
	gr, err := l.FindingGroups(ctx, id, f.FindingID)
	require.NoError(t, err)
	assert.EqualValues(t, f.URLCount, gr.Total)
	assert.Equal(t, f.URLCount, gr.Grouped, "under the bound, every URL is grouped")
	all4xx, err := l.FindingURLs(ctx, id, f.FindingID, 0, query.MaxLimit)
	require.NoError(t, err)
	sum := 0
	for i, g := range gr.Groups {
		sum += g.Count
		assert.Contains(t, all4xx.Items, g.Example)
		assert.Equal(t, report.PathPattern(g.Example), g.Pattern)
		if i > 0 {
			assert.GreaterOrEqual(t, gr.Groups[i-1].Count, g.Count, "largest first")
		}
	}
	assert.Equal(t, gr.Grouped, sum)
	want := report.GroupURLs(all4xx.Items)
	require.Len(t, gr.Groups, len(want))
	for i, g := range want {
		assert.Equal(t, PathGroup{Pattern: g.Pattern, Count: g.Count, Example: g.Example}, gr.Groups[i])
	}
	_, err = l.FindingGroups(ctx, id, 999999)
	require.ErrorIs(t, err, ErrNotFound)

	for name, err := range map[string]error{
		"bad severity": func() error { _, err := l.Findings(ctx, id, FindingFilter{MinSeverity: "fatal"}); return err }(),
		"bad category": func() error {
			_, err := l.Findings(ctx, id, FindingFilter{Categories: []Category{"speed"}})
			return err
		}(),
		"bad kind":  func() error { _, err := l.Findings(ctx, id, FindingFilter{Kind: "guess"}); return err }(),
		"bad limit": func() error { _, err := l.Findings(ctx, id, FindingFilter{Limit: query.MaxLimit + 1}); return err }(),
	} {
		require.ErrorIs(t, err, ErrInvalid, name)
	}
	_, err = l.Finding(ctx, id, 999999)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = l.FindingURLs(ctx, id, 999999, 0, 10)
	require.ErrorIs(t, err, ErrNotFound)

	// Re-running is idempotent; changed settings change the findings and
	// are stored in the crawl file.
	res, err := l.RerunRules(ctx, id, RulesRequest{})
	require.NoError(t, err)
	assert.Equal(t, all.Total, res.Findings)
	again, err := l.Findings(ctx, id, FindingFilter{Limit: query.MaxLimit})
	require.NoError(t, err)
	require.Len(t, again.Items, len(all.Items))
	assert.Equal(t, all.Items, again.Items, "same findings with the same ids")

	// Re-runs need a complete crawl; an interrupted re-run is reported.
	h, err := l.get(id)
	require.NoError(t, err)
	h.mu.Lock()
	h.state = StatePaused
	h.mu.Unlock()
	_, err = l.RerunRules(ctx, id, RulesRequest{})
	require.ErrorIs(t, err, ErrState)
	h.mu.Lock()
	h.state = StateAnalysing // as during a re-run
	h.mu.Unlock()
	require.ErrorIs(t, l.launch(h, false), ErrState, "a resume cannot start while the rules run")
	h.mu.Lock()
	h.state = StateComplete
	h.mu.Unlock()
	require.NoError(t, h.w.Exec(ctx, store.SetMeta{Key: store.MetaRulesState, Value: "running"}))
	st, err = l.Status(ctx, id)
	require.NoError(t, err)
	assert.True(t, st.FindingsIncomplete)
	res, err = l.RerunRules(ctx, id, RulesRequest{Disable: []string{"CLIENT_ERROR_4XX"}})
	require.NoError(t, err)
	st, err = l.Status(ctx, id)
	require.NoError(t, err)
	assert.False(t, st.FindingsIncomplete, "a finished re-run completes the findings")
	assert.Equal(t, StateComplete, st.State)
	h.mu.Lock()
	assert.Nil(t, h.eng, "a later Resume builds an engine with the new rule settings")
	h.mu.Unlock()
	require.NoError(t, l.Resume(ctx, id))
	waitDone(t, l, id)
	f4, err := l.Findings(ctx, id, FindingFilter{RuleID: "CLIENT_ERROR_4XX"})
	require.NoError(t, err)
	assert.Empty(t, f4.Items, "the resumed run keeps the rule disabled")
	assert.Equal(t, all.Total-1, res.Findings)
	assert.Equal(t, []string{"CLIENT_ERROR_4XX"}, res.Rules.Disabled)
	res, err = l.RerunRules(ctx, id, RulesRequest{Enable: []string{"CLIENT_ERROR_4XX"}, Thresholds: map[string]float64{"LOW_WORD_COUNT.min_words": 0}})
	require.NoError(t, err)
	assert.Empty(t, res.Rules.Disabled)
	low, err := l.Findings(ctx, id, FindingFilter{RuleID: "LOW_WORD_COUNT"})
	require.NoError(t, err)
	assert.Empty(t, low.Items, "nothing has fewer than 0 words")
	_, err = l.RerunRules(ctx, id, RulesRequest{Disable: []string{"NOPE"}})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = l.RerunRules(ctx, id, RulesRequest{Enable: []string{"NOPE"}})
	require.ErrorIs(t, err, ErrInvalid)

	// The settings survive closing and opening the file; a read-only open
	// cannot re-run.
	require.NoError(t, l.Close(ctx, id))
	id, err = l.Open(ctx, path, OpenReadOnly)
	require.NoError(t, err)
	_, err = l.RerunRules(ctx, id, RulesRequest{})
	require.ErrorIs(t, err, ErrState)
	low, err = l.Findings(ctx, id, FindingFilter{RuleID: "LOW_WORD_COUNT"})
	require.NoError(t, err)
	assert.Empty(t, low.Items)
}

func TestInvalidRuleSettings(t *testing.T) {
	l := newLocal(t)
	c := config.Default()
	c.StartURL = "http://127.0.0.1:1/"
	c.Rules.Thresholds = map[string]float64{"TITLE_TOO_LONG.max_words": 3}
	_, err := l.Start(t.Context(), StartRequest{Config: c})
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorIs(t, l.ValidateConfig(t.Context(), c), ErrInvalid)
	c.Rules.Thresholds = map[string]float64{"TITLE_TOO_LONG.max_chars": 70}
	require.NoError(t, l.ValidateConfig(t.Context(), c))
}
