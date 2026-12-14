// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func spec(id, sev string) FindingSpec {
	return FindingSpec{RuleID: id, Title: "Title of " + id, Category: "on_page", Severity: sev, Kind: "deterministic",
		Threshold: "max = 1", Rationale: `[{"title":"Doc","url":"https://example.org/doc"}]`, Why: "w", Fix: "f", Validate: "v"}
}

func hit(id int64, observed string) FindingHit {
	return FindingHit{URLID: id, Source: "raw", Observed: observed,
		Evidence: fmt.Sprintf(`[{"url":"u%d","source":"raw","value":"%s"}]`, id, observed)}
}

// seedURLs inserts n done URLs, http://h/0 .. and returns their ids.
func seedURLs(t *testing.T, s *Store, w *Writer, urls ...string) []int64 {
	t.Helper()
	ctx := context.Background()
	var in []NewURL
	for i, u := range urls {
		in = append(in, NewURL{URL: u, Hash: int64(1000 + i), Host: "h", IsInternal: true, DiscoveredVia: "link", State: StateQueued})
	}
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: in}))
	var ids []int64
	for _, u := range urls {
		row, err := s.URLByAddress(ctx, u)
		require.NoError(t, err)
		ids = append(ids, row.ID)
	}
	return ids
}

func ruleIDs(t *testing.T, s *Store, q FindingQuery) []string {
	t.Helper()
	q.Limit = 100
	rows, _, err := s.Findings(context.Background(), q)
	require.NoError(t, err)
	var out []string
	for _, r := range rows {
		out = append(out, r.RuleID)
	}
	return out
}

func TestPageFindingsInlineAndReplaced(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/b", "http://h/a")
	rules := []string{"TITLE_MISSING", "H1_MISSING"}
	save := func(id int64, hits ...RuleHits) {
		require.NoError(t, w.Exec(ctx, Result{URLID: id, State: StateDone, Findings: &PageFindings{Rules: rules, Hits: hits}}))
	}
	save(ids[0], RuleHits{Spec: spec("TITLE_MISSING", "warning"), Hits: []FindingHit{hit(ids[0], "no title on b")}})
	got, total, err := s.Findings(ctx, FindingQuery{Limit: 10})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	assert.Equal(t, "no title on b", got[0].Observed, "one URL: its own observation")
	assert.Equal(t, 1, got[0].URLCount)

	save(ids[1], RuleHits{Spec: spec("TITLE_MISSING", "warning"), Hits: []FindingHit{hit(ids[1], "no title on a")}},
		RuleHits{Spec: spec("H1_MISSING", "notice"), Hits: []FindingHit{hit(ids[1], "no h1 on a")}})
	f, err := s.FindingByID(ctx, got[0].ID)
	require.NoError(t, err)
	assert.Equal(t, 2, f.URLCount)
	assert.Equal(t, "Title of TITLE_MISSING (2 URLs)", f.Observed)

	// Saving the same URL again replaces what the page rules found on it.
	save(ids[1], RuleHits{Spec: spec("TITLE_MISSING", "warning"), Hits: []FindingHit{hit(ids[1], "no title on a")}})
	save(ids[1], RuleHits{Spec: spec("TITLE_MISSING", "warning"), Hits: []FindingHit{hit(ids[1], "no title on a")}})
	f, err = s.FindingByID(ctx, got[0].ID)
	require.NoError(t, err)
	assert.Equal(t, 2, f.URLCount, "idempotent")
	assert.Equal(t, []string{"TITLE_MISSING"}, ruleIDs(t, s, FindingQuery{}), "a finding left without URLs is not listed")

	// A fixed page drops out; the remaining URL's observation is used.
	save(ids[0])
	f, err = s.FindingByID(ctx, got[0].ID)
	require.NoError(t, err)
	assert.Equal(t, 1, f.URLCount)
	assert.Equal(t, "no title on a", f.Observed)

	// A Result without Findings leaves findings alone.
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[1], State: StateDone}))
	assert.Equal(t, []string{"TITLE_MISSING"}, ruleIDs(t, s, FindingQuery{}))
}

// TestInlineIDsAreStable: a page finding that loses its only URL and gains
// one again keeps its id.
func TestInlineIDsAreStable(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/a")
	save := func(hits ...RuleHits) {
		require.NoError(t, w.Exec(ctx, Result{URLID: ids[0], State: StateDone, Findings: &PageFindings{Rules: []string{"NOINDEX"}, Hits: hits}}))
	}
	save(RuleHits{Spec: spec("NOINDEX", "notice"), Hits: []FindingHit{hit(ids[0], "x")}})
	rows, _, err := s.Findings(ctx, FindingQuery{Limit: 1})
	require.NoError(t, err)
	save()
	assert.Empty(t, ruleIDs(t, s, FindingQuery{}))
	_, err = s.FindingByID(ctx, rows[0].ID)
	require.ErrorIs(t, err, ErrNotFound)
	save(RuleHits{Spec: spec("NOINDEX", "notice"), Hits: []FindingHit{hit(ids[0], "x")}})
	again, _, err := s.Findings(ctx, FindingQuery{Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, rows[0].ID, again[0].ID)
	res, err := s.Query(ctx, query.Request{View: query.ViewFindings, Fields: []string{"id"}, CountTotal: true})
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.Total)
	save()
	res, err = s.Query(ctx, query.Request{View: query.ViewFindings, Fields: []string{"id"}, CountTotal: true})
	require.NoError(t, err)
	assert.Zero(t, res.Total, "the findings view hides an emptied finding too")
}

func TestSiteFindingsAndRefresh(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/c", "http://h/a", "http://h/b")
	sp := spec("TITLE_DUPLICATE", "warning")
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: sp, Hits: []FindingHit{hit(ids[0], "c"), hit(ids[1], "a")}}}))
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: sp, Hits: []FindingHit{hit(ids[2], "b"), hit(ids[0], "c again")}}}))
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: spec("REDIRECT_LOOP", "error"), Hits: []FindingHit{hit(ids[0], "loop")}}}))
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: spec("NOINDEX", "notice"), Hits: []FindingHit{hit(ids[1], "noindex")}}}))
	require.NoError(t, w.Exec(ctx, RefreshFindings{}))

	assert.Equal(t, []string{"REDIRECT_LOOP", "TITLE_DUPLICATE", "NOINDEX"}, ruleIDs(t, s, FindingQuery{}), "most severe first")
	assert.Equal(t, []string{"REDIRECT_LOOP", "TITLE_DUPLICATE"}, ruleIDs(t, s, FindingQuery{MinRank: 2}))
	assert.Equal(t, []string{"NOINDEX"}, ruleIDs(t, s, FindingQuery{RuleID: "NOINDEX"}))
	assert.Equal(t, []string{"TITLE_DUPLICATE", "NOINDEX"}, ruleIDs(t, s, FindingQuery{URLID: &ids[1]}))
	assert.Empty(t, ruleIDs(t, s, FindingQuery{Categories: []string{"images"}}))
	assert.Empty(t, ruleIDs(t, s, FindingQuery{Kind: "inferred"}))

	rows, _, err := s.Findings(ctx, FindingQuery{RuleID: "TITLE_DUPLICATE", Limit: 1})
	require.NoError(t, err)
	d := rows[0]
	assert.Equal(t, 3, d.URLCount, "a URL already named counts once")
	var ev []map[string]string
	require.NoError(t, json.Unmarshal([]byte(d.Evidence), &ev))
	require.Len(t, ev, 3)
	assert.Equal(t, []string{"a", "b", "c"}, []string{ev[0]["value"], ev[1]["value"], ev[2]["value"]}, "sample in URL order")

	page, total, err := s.FindingURLs(ctx, d.ID, 1, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 3, total)
	require.Len(t, page, 1)
	assert.Equal(t, "http://h/b", page[0].URL)

	require.NoError(t, w.Exec(ctx, ClearFindings{Rules: []string{"TITLE_DUPLICATE"}}))
	assert.Equal(t, []string{"REDIRECT_LOOP", "NOINDEX"}, ruleIDs(t, s, FindingQuery{}))
	// A cleared finding keeps its id when its rule fires again.
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: sp, Hits: []FindingHit{hit(ids[1], "a")}}}))
	again, _, err := s.Findings(ctx, FindingQuery{RuleID: "TITLE_DUPLICATE", Limit: 1})
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.Equal(t, d.ID, again[0].ID)
	assert.Equal(t, 1, again[0].URLCount)
	assert.Equal(t, "a", again[0].Observed)

	// Refresh brings rule data up to date from the specs.
	changed := sp
	changed.Why, changed.Severity = "new why", "error"
	require.NoError(t, w.Exec(ctx, RefreshFindings{Specs: []FindingSpec{changed}}))
	f, err := s.FindingByID(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, "new why", f.Why)
	assert.Equal(t, "error", f.Severity)
	require.Error(t, w.Exec(ctx, RefreshFindings{Specs: []FindingSpec{{RuleID: "X"}}}), "specs are validated")
}

// TestInlineChangeDropsStaleSample: after a refresh, an inline write that
// changes a finding's URLs empties its stored sample, so readers do not
// show URLs it no longer names.
func TestInlineChangeDropsStaleSample(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/a", "http://h/b")
	pf := func(hits ...FindingHit) *PageFindings {
		p := &PageFindings{Rules: []string{"NOINDEX"}}
		if len(hits) > 0 {
			p.Hits = []RuleHits{{Spec: spec("NOINDEX", "notice"), Hits: hits}}
		}
		return p
	}
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[0], State: StateDone, Findings: pf(hit(ids[0], "a"))}))
	require.NoError(t, w.Exec(ctx, RefreshFindings{}))
	rows, _, err := s.Findings(ctx, FindingQuery{Limit: 1})
	require.NoError(t, err)
	assert.NotEqual(t, "[]", rows[0].Evidence)
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[1], State: StateDone, Findings: pf(hit(ids[1], "b"))}))
	f, err := s.FindingByID(ctx, rows[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "[]", f.Evidence, "an added URL empties the sample")
	require.NoError(t, w.Exec(ctx, RefreshFindings{}))
	require.NoError(t, w.Exec(ctx, Result{URLID: ids[0], State: StateDone, Findings: pf()}))
	f, err = s.FindingByID(ctx, rows[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "[]", f.Evidence, "a removed URL empties the sample")
	assert.Equal(t, "b", f.Observed)

	// A finding emptied by a re-run in progress is not found by id.
	require.NoError(t, w.Exec(ctx, ClearFindings{All: true}))
	_, err = s.FindingByID(ctx, rows[0].ID)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestClearThenRefreshDeletesEmptyFindings(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/a")
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: spec("NOINDEX", "notice"), Hits: []FindingHit{hit(ids[0], "x")}}}))
	rows, _, err := s.Findings(ctx, FindingQuery{Limit: 1})
	require.NoError(t, err)
	require.NoError(t, w.Exec(ctx, ClearFindings{All: true}))
	assert.Empty(t, ruleIDs(t, s, FindingQuery{}), "an emptied finding is not listed")
	require.NoError(t, w.Exec(ctx, RefreshFindings{}))
	_, err = s.FindingByID(ctx, rows[0].ID)
	require.ErrorIs(t, err, ErrNotFound)

	v, err := s.MetaValue(ctx, MetaRulesState)
	require.NoError(t, err)
	assert.Empty(t, v)
	require.NoError(t, w.Exec(ctx, SetMeta{Key: MetaRulesState, Value: "running"}))
	v, err = s.MetaValue(ctx, MetaRulesState)
	require.NoError(t, err)
	assert.Equal(t, "running", v)
	sample, err := s.FindingSample(ctx, 12345, 5)
	require.NoError(t, err)
	assert.Empty(t, sample)
}

func TestFindingOpsRejectBadInput(t *testing.T) {
	ctx := context.Background()
	bad := spec("X_RULE", "warning")
	for name, op := range map[string]Op{
		"severity":    AddFindings{RuleHits{Spec: func() FindingSpec { s := bad; s.Severity = "fatal"; return s }(), Hits: []FindingHit{hit(1, "o")}}},
		"inferred":    AddFindings{RuleHits{Spec: func() FindingSpec { s := bad; s.Kind = "inferred"; return s }(), Hits: []FindingHit{hit(1, "o")}}},
		"rationale":   AddFindings{RuleHits{Spec: func() FindingSpec { s := bad; s.Rationale = "{"; return s }(), Hits: []FindingHit{hit(1, "o")}}},
		"no why":      AddFindings{RuleHits{Spec: func() FindingSpec { s := bad; s.Why = ""; return s }(), Hits: []FindingHit{hit(1, "o")}}},
		"evidence":    AddFindings{RuleHits{Spec: bad, Hits: []FindingHit{{URLID: 1, Observed: "o", Evidence: "{}"}}}},
		"no observed": AddFindings{RuleHits{Spec: bad, Hits: []FindingHit{{URLID: 1, Evidence: "[]"}}}},
		"other url":   SavePageFindings{URLID: 2, Findings: PageFindings{Hits: []RuleHits{{Spec: bad, Hits: []FindingHit{hit(1, "o")}}}}},
		"result hit":  Result{URLID: 2, State: StateDone, Findings: &PageFindings{Hits: []RuleHits{{Spec: bad, Hits: []FindingHit{hit(1, "o")}}}}},
	} {
		_, w, _ := newStore(t)
		require.Error(t, w.Exec(ctx, op), name)
	}
}

func TestSavePageFindingsForRerun(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/a")
	op := SavePageFindings{URLID: ids[0], Findings: PageFindings{Rules: []string{"NOINDEX"},
		Hits: []RuleHits{{Spec: spec("NOINDEX", "notice"), Hits: []FindingHit{hit(ids[0], "noindex")}}}}}
	require.NoError(t, w.Exec(ctx, op))
	require.NoError(t, w.Exec(ctx, op))
	rows, total, err := s.Findings(ctx, FindingQuery{Limit: 5})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	assert.Equal(t, 1, rows[0].URLCount)
	assert.Equal(t, "Title of NOINDEX", *rows[0].Title)
	n, total, err := s.Findings(ctx, FindingQuery{})
	require.NoError(t, err)
	assert.Empty(t, n, "a zero limit counts only")
	assert.EqualValues(t, 1, total)
}
