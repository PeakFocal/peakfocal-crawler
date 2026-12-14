// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func inferredSpec(id string) FindingSpec {
	s := spec(id, "warning")
	s.Kind = "inferred"
	s.Threshold = ""
	return s
}

func inferred(id string, urlID int64, conf float64) InferredFinding {
	return InferredFinding{Spec: inferredSpec(id), URLID: urlID, Source: "markdown", Observed: "weak: " + id,
		Evidence: `[{"url":"u","source":"markdown","field":"passage","value":"quoted"}]`, Confidence: conf,
		Provenance: `{"provider":"anthropic","model":"m","prompt_version":"v1","input_hash":"` + strings.Repeat("a", 64) + `"}`}
}

func run(at int64) AssessmentRun {
	return AssessmentRun{Provider: "anthropic", Model: "m", PromptVersion: "v1", StartedAt: at, EndedAt: at + 10,
		Settings: `{"max_pages":2}`, InputTokens: 100, OutputTokens: 20}
}

func input(urlID int64, at int64) AssessmentInput {
	return AssessmentInput{URLID: urlID, What: "main-content Markdown", Chars: 1200, Truncated: true,
		InputHash: strings.Repeat("b", 64), SentAt: at, Model: "m-2026", Outcome: "assessed"}
}

func TestAssessmentsRoundTripAndReplace(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	ids := seedURLs(t, s, w, "http://h/b", "http://h/a")
	none, err := s.Assessment(ctx)
	require.NoError(t, err)
	assert.Nil(t, none, "a file without a run has none")

	// A deterministic finding on the same URL, which assessments never touch.
	require.NoError(t, w.Exec(ctx, AddFindings{RuleHits{Spec: spec("TITLE_MISSING", "warning"), Hits: []FindingHit{hit(ids[0], "no title")}}}))

	require.NoError(t, w.Exec(ctx, SaveAssessmentRun{ReplaceFindings: true, Run: run(1000), Inputs: []AssessmentInput{input(ids[0], 1001), input(ids[1], 1002)},
		Findings: []InferredFinding{inferred("INFERRED_ENTITY_CLARITY", ids[0], 0.8), inferred("INFERRED_ENTITY_CLARITY", ids[1], 0.4)}}))
	r, err := s.Assessment(ctx)
	require.NoError(t, err)
	require.NotNil(t, r)
	assert.Equal(t, "anthropic", r.Provider)
	assert.Equal(t, "v1", r.PromptVersion)
	assert.JSONEq(t, `{"max_pages":2}`, r.Settings)
	require.Len(t, r.Inputs, 2)
	assert.Equal(t, "http://h/a", r.Inputs[0].URL, "inputs in URL order")
	assert.True(t, r.Inputs[0].Truncated)
	assert.Equal(t, "m-2026", r.Inputs[0].Model)

	assert.Equal(t, []string{"INFERRED_ENTITY_CLARITY", "INFERRED_ENTITY_CLARITY"}, ruleIDs(t, s, FindingQuery{Kind: "inferred"}),
		"one inferred finding per URL: no unique index for inferred rows")
	assert.Equal(t, []string{"TITLE_MISSING"}, ruleIDs(t, s, FindingQuery{Kind: "deterministic"}))
	rows, _, err := s.Findings(ctx, FindingQuery{Kind: "inferred", Limit: 10})
	require.NoError(t, err)
	require.NotNil(t, rows[0].Confidence)
	require.NotNil(t, rows[0].Provenance)
	assert.Contains(t, *rows[0].Provenance, "anthropic")
	urls, total, err := s.FindingURLs(ctx, rows[0].ID, 0, 10)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	assert.Contains(t, *urls[0].Evidence, "quoted")
	inView, err := s.Query(ctx, query.Request{View: query.ViewFindingURLs, Fields: []string{"rule_id", "kind"},
		Filter: query.Filter{Conds: []query.Cond{{Field: "kind", Op: query.OpEq, Value: "inferred"}}}, Limit: 10, CountTotal: true})
	require.NoError(t, err)
	assert.EqualValues(t, 2, inView.Total, "the finding_urls view can tell inferred rows apart")
	det, _, err := s.Findings(ctx, FindingQuery{Kind: "deterministic", Limit: 10})
	require.NoError(t, err)
	assert.Nil(t, det[0].Provenance)

	// Rule operations leave inferred findings alone.
	require.NoError(t, w.Exec(ctx, ClearFindings{All: true}))
	require.NoError(t, w.Exec(ctx, RefreshFindings{}))
	assert.Len(t, ruleIDs(t, s, FindingQuery{Kind: "inferred"}), 2)
	assert.Empty(t, ruleIDs(t, s, FindingQuery{Kind: "deterministic"}))

	// A second run replaces the first entirely.
	require.NoError(t, w.Exec(ctx, SaveAssessmentRun{ReplaceFindings: true, Run: run(2000), Inputs: []AssessmentInput{input(ids[1], 2001)},
		Findings: []InferredFinding{inferred("INFERRED_CONTENT_USEFULNESS", ids[1], 0.9)}}))
	r, err = s.Assessment(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 2000, r.StartedAt)
	require.Len(t, r.Inputs, 1)
	assert.Equal(t, []string{"INFERRED_CONTENT_USEFULNESS"}, ruleIDs(t, s, FindingQuery{Kind: "inferred"}))

	runs, err := s.AssessmentRuns(ctx)
	require.NoError(t, err)
	require.Len(t, runs, 2, "the send log keeps every run")
	assert.False(t, runs[0].FindingsKept)
	assert.True(t, runs[1].FindingsKept)
	assert.Len(t, runs[0].Inputs, 2)
	assert.Equal(t, "complete", runs[0].Status)

	// A run that kept nothing is logged and leaves the findings.
	failed := run(3000)
	failed.Status = "failed"
	require.NoError(t, w.Exec(ctx, SaveAssessmentRun{Run: failed, Inputs: []AssessmentInput{input(ids[0], 3001)}}))
	assert.Equal(t, []string{"INFERRED_CONTENT_USEFULNESS"}, ruleIDs(t, s, FindingQuery{Kind: "inferred"}))
	r, err = s.Assessment(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 2000, r.StartedAt, "the kept run is still the 2000 one")
	runs, err = s.AssessmentRuns(ctx)
	require.NoError(t, err)
	require.Len(t, runs, 3)
	assert.Equal(t, "failed", runs[2].Status)

	require.NoError(t, w.Exec(ctx, ClearAssessments{}))
	r, err = s.Assessment(ctx)
	require.NoError(t, err)
	assert.Nil(t, r)
	assert.Empty(t, ruleIDs(t, s, FindingQuery{Kind: "inferred"}))
	runs, err = s.AssessmentRuns(ctx)
	require.NoError(t, err)
	assert.Len(t, runs, 3, "clearing findings never erases what was sent")
}

func TestAssessmentValidation(t *testing.T) {
	ctx := context.Background()
	for name, mod := range map[string]func(*SaveAssessmentRun){
		"no provider":           func(o *SaveAssessmentRun) { o.Run.Provider = "" },
		"bad times":             func(o *SaveAssessmentRun) { o.Run.EndedAt = 1 },
		"settings not json":     func(o *SaveAssessmentRun) { o.Run.Settings = "{" },
		"short hash":            func(o *SaveAssessmentRun) { o.Inputs[0].InputHash = "abc" },
		"deterministic kind":    func(o *SaveAssessmentRun) { o.Findings[0].Spec.Kind = "deterministic" },
		"confidence above 1":    func(o *SaveAssessmentRun) { o.Findings[0].Confidence = 1.5 },
		"confidence NaN":        func(o *SaveAssessmentRun) { o.Findings[0].Confidence = math.NaN() },
		"evidence not an array": func(o *SaveAssessmentRun) { o.Findings[0].Evidence = "{}" },
		"no provenance":         func(o *SaveAssessmentRun) { o.Findings[0].Provenance = "" },
		"bad severity":          func(o *SaveAssessmentRun) { o.Findings[0].Spec.Severity = "fatal" },
		"bad status":            func(o *SaveAssessmentRun) { o.Run.Status = "maybe" },
		"findings not replaced": func(o *SaveAssessmentRun) { o.ReplaceFindings = false },
	} {
		t.Run(name, func(t *testing.T) {
			s, w, _ := newStore(t)
			ids := seedURLs(t, s, w, "http://h/a")
			op := SaveAssessmentRun{ReplaceFindings: true, Run: run(1000), Inputs: []AssessmentInput{input(ids[0], 1001)},
				Findings: []InferredFinding{inferred("INFERRED_ENTITY_CLARITY", ids[0], 0.5)}}
			mod(&op)
			require.Error(t, w.Exec(ctx, op))
		})
	}
	t.Run("deterministic operations refuse inferred specs", func(t *testing.T) {
		s, w, _ := newStore(t)
		ids := seedURLs(t, s, w, "http://h/a")
		require.Error(t, w.Exec(ctx, AddFindings{RuleHits{Spec: inferredSpec("X"), Hits: []FindingHit{hit(ids[0], "o")}}}))
	})
}
