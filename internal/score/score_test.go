// SPDX-License-Identifier: Apache-2.0

package score

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

var update = flag.Bool("update", false, "rewrite docs/RUBRIC.md")

func rubric(t *testing.T) *Rubric {
	t.Helper()
	r, err := Default()
	require.NoError(t, err)
	return r
}

// allFacts makes every check assessable, with 10 pages in each population.
func allFacts() Facts {
	pops := map[string]int64{}
	for _, p := range []string{PopPages, PopHTMLPages, PopIndexable, PopRendered, PopAccessibility, PopMarkdown, PopHTTPS} {
		pops[p] = 10
	}
	return Facts{AnalysisDone: true, RobotsTxt: "available", SitemapURLs: 5, Spider: true, Populations: pops}
}

func det(rule string, n int64) FindingCount {
	return FindingCount{RuleID: rule, Kind: rules.KindDeterministic, Severity: rules.SeverityWarning, URLCount: n}
}

func TestDefaultRubric(t *testing.T) {
	r := rubric(t)
	assert.Equal(t, "embedded", r.Source)
	assert.Equal(t, "approved", r.Status)
	require.Len(t, r.Categories, 4)
	assert.InDelta(t, 100.0, r.TotalWeight(), 0.001, "the proposed weights add up to 100")
	cat, err := rules.Default()
	require.NoError(t, err)
	n := 0
	for _, c := range r.Categories {
		for _, k := range c.Checks {
			n++
			rule, ok := cat.Get(k.Rule)
			require.True(t, ok, k.Rule)
			assert.Equal(t, rules.KindDeterministic, rule.Meta().Kind, k.Rule)
			assert.Equal(t, c.ID, r.CategoryOf(k.Rule))
		}
	}
	assert.Greater(t, n, 30)
	assert.Empty(t, r.CategoryOf("TITLE_TOO_LONG"), "a technical rule maps to no category")
	assert.Empty(t, r.CategoryOf("NOINDEX"), "a rule that may be intended stays out of the score")
}

func TestRubricValidation(t *testing.T) {
	good, err := os.ReadFile("rubric.json")
	require.NoError(t, err)
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
		return p
	}
	r, err := Load(write("ok.json", string(good)))
	require.NoError(t, err)
	assert.Equal(t, "file ok.json", r.Source, "the report records the file name, not a local path")

	for name, body := range map[string]string{
		"unknown rule":       string(bytes.Replace(good, []byte(`"TITLE_MISSING"`), []byte(`"NO_SUCH_RULE"`), 1)),
		"rule in two places": string(bytes.Replace(good, []byte(`"H1_MISSING"`), []byte(`"TITLE_MISSING"`), 1)),
		"zero weight":        string(bytes.Replace(good, []byte(`"weight": 15`), []byte(`"weight": 0`), 1)),
		"bad population":     string(bytes.Replace(good, []byte(`"population": "pages"`), []byte(`"population": "visitors"`), 1)),
		"bad requirement":    string(bytes.Replace(good, []byte(`"spider_mode"`), []byte(`"luck"`), 1)),
		"bad measure":        string(bytes.Replace(good, []byte(`"measure": "site"`), []byte(`"measure": "vibes"`), 1)),
		"coverage above 1":   string(bytes.Replace(good, []byte(`"min_coverage": 0.5`), []byte(`"min_coverage": 5`), 1)),
		"unknown field":      string(bytes.Replace(good, []byte(`"version"`), []byte(`"bonus": 1, "version"`), 1)),
		"not JSON":           "weights: 1",
	} {
		_, err := Load(write("bad.json", body))
		require.ErrorIs(t, err, ErrInvalidRubric, name)
	}
	_, err = Load(filepath.Join(dir, "missing.json"))
	require.Error(t, err)
}

func TestComputeAllPassed(t *testing.T) {
	res := Compute(rubric(t), allFacts(), nil)
	require.NotNil(t, res.Score)
	assert.Equal(t, 100, *res.Score)
	assert.InDelta(t, 1.0, res.Coverage, 0.0001)
	assert.Empty(t, res.NotAssessed)
	for _, c := range res.Categories {
		require.NotNil(t, c.Score, c.ID)
		assert.Equal(t, 100, *c.Score, c.ID)
	}
	assert.Equal(t, "1", res.RubricVersion)
}

func TestComputeFailures(t *testing.T) {
	r := rubric(t)
	res := Compute(r, allFacts(), []FindingCount{
		det("STRUCTURED_DATA_MISSING", 10),    // all 10 indexable pages: 0 of 50 points
		det("STRUCTURED_DATA_PARSE_ERROR", 5), // half of 10 HTML pages: 25 of 50
		det("AI_BOT_BLOCKED_BY_WILDCARD", 1),  // site check: 0 of 25
		det("TITLE_TOO_LONG", 7),              // technical
		{RuleID: "CLIENT_ERROR_4XX", Kind: rules.KindDeterministic, Severity: rules.SeverityError, URLCount: 20}, // capped at the population
	})
	sd := res.Categories[2]
	require.Equal(t, "structured_data", sd.ID)
	require.NotNil(t, sd.Score)
	assert.Equal(t, 25, *sd.Score)
	ck, ok := res.Check("STRUCTURED_DATA_PARSE_ERROR")
	require.True(t, ok)
	assert.Equal(t, StatusPartial, ck.Status)
	assert.InDelta(t, 25.0, ck.Earned, 0.001)
	ck, _ = res.Check("STRUCTURED_DATA_MISSING")
	assert.Equal(t, StatusFailed, ck.Status)
	assert.Positive(t, ck.Gain)
	ck, _ = res.Check("AI_BOT_BLOCKED_BY_WILDCARD")
	assert.Equal(t, StatusFailed, ck.Status)
	assert.Zero(t, ck.Earned)
	ck, _ = res.Check("CLIENT_ERROR_4XX")
	assert.Zero(t, ck.Earned, "a share never goes below zero")
	ck, _ = res.Check("TITLE_MISSING")
	assert.Equal(t, StatusPassed, ck.Status)
	assert.Zero(t, ck.Gain)
	assert.Equal(t, Technical{Findings: 1, Warnings: 1}, res.Technical)
	require.NotNil(t, res.Score)
	assert.Less(t, *res.Score, 100)

	// The same inputs give the same result.
	assert.Equal(t, res, Compute(r, allFacts(), []FindingCount{
		det("STRUCTURED_DATA_MISSING", 10), det("STRUCTURED_DATA_PARSE_ERROR", 5), det("AI_BOT_BLOCKED_BY_WILDCARD", 1),
		det("TITLE_TOO_LONG", 7),
		{RuleID: "CLIENT_ERROR_4XX", Kind: rules.KindDeterministic, Severity: rules.SeverityError, URLCount: 20},
	}))
}

func TestInferredFindingsNeverCount(t *testing.T) {
	r := rubric(t)
	conf := FindingCount{RuleID: "STRUCTURED_DATA_MISSING", Kind: rules.KindInferred, Severity: rules.SeverityError, URLCount: 10}
	other := FindingCount{RuleID: "ENTITY_CLARITY", Kind: rules.KindInferred, Severity: rules.SeverityWarning, URLCount: 3}
	assert.Equal(t, Compute(r, allFacts(), nil), Compute(r, allFacts(), []FindingCount{conf, other}))
}

func TestNotAssessed(t *testing.T) {
	r := rubric(t)
	f := allFacts()
	f.Populations[PopRendered], f.Populations[PopAccessibility] = 0, 0 // rendering off
	f.RobotsTxt = "unreachable"
	f.SitemapURLs = 0
	f.Disabled = []string{"TITLE_MISSING"}
	res := Compute(r, f, []FindingCount{det("BLOCKED_RESOURCES", 3), det("AI_BOT_BLOCKED_BY_WILDCARD", 1)})
	reasons := map[string]string{}
	for _, ck := range res.NotAssessed {
		assert.Equal(t, StatusNotAssessed, ck.Status)
		reasons[ck.Rule] = ck.Reason
	}
	assert.Contains(t, reasons["BLOCKED_RESOURCES"], "rendered", "a finding of a check that cannot run is not counted")
	assert.Contains(t, reasons["AX_UNNAMED_CONTROL"], "accessibility tree")
	assert.Contains(t, reasons["AI_BOT_BLOCKED_BY_WILDCARD"], "robots.txt could not be fetched")
	assert.Contains(t, reasons["NOT_IN_SITEMAP"], "sitemap")
	assert.Contains(t, reasons["TITLE_MISSING"], "turned off")
	assert.NotContains(t, reasons, "STRUCTURED_DATA_MISSING")
	// Not assessed is never failed: the remaining checks all passed.
	for _, c := range res.Categories {
		if c.Score != nil {
			assert.Equal(t, 100, *c.Score, c.ID)
		}
	}
	require.NotNil(t, res.Score)
	assert.Equal(t, 100, *res.Score)
	assert.Less(t, res.Coverage, 1.0)
}

func TestWithheld(t *testing.T) {
	r := rubric(t)
	// Nothing could be checked: no pages, no analysis, no robots.txt.
	res := Compute(r, Facts{}, nil)
	assert.Nil(t, res.Score)
	assert.Contains(t, res.Withheld, "too few checks")
	for _, c := range res.Categories {
		assert.Nil(t, c.Score, c.ID)
		assert.NotEmpty(t, c.Withheld)
	}
	// Incomplete findings withhold everything.
	f := allFacts()
	f.FindingsIncomplete = true
	res = Compute(r, f, nil)
	assert.Nil(t, res.Score)
	assert.Contains(t, res.Withheld, "incomplete")
	// A category below its minimum coverage is withheld while the
	// others still give a score (with a stricter minimum than the
	// default, which lets the raw-HTML checks alone give a score).
	r2, err := Default()
	require.NoError(t, err)
	r2.MinCategoryCoverage = 0.3
	f = allFacts()
	for _, p := range []string{PopRendered, PopAccessibility, PopMarkdown, PopHTTPS} {
		f.Populations[p] = 0
	}
	res = Compute(r2, f, nil)
	ex := res.Categories[1]
	require.Equal(t, "content_extractability", ex.ID)
	assert.Nil(t, ex.Score)
	assert.Contains(t, ex.Withheld, "too few")
	require.NotNil(t, res.Score)
	// The default minimum shows it, from the raw-HTML checks, with their
	// coverage.
	res = Compute(r, f, nil)
	require.NotNil(t, res.Categories[1].Score)
	assert.Less(t, res.Categories[1].Coverage, 0.3)
}

func TestGainUsesUnroundedPoints(t *testing.T) {
	// 1 of 300 pages: 5 * (1 - 1/300) = 4.98333, rounded 4.98.
	f := allFacts()
	f.Populations[PopHTMLPages] = 300
	res := Compute(rubric(t), f, []FindingCount{det("USAGE_PREF_HEADER_UNRECOGNISED", 1)})
	ck, ok := res.Check("USAGE_PREF_HEADER_UNRECOGNISED")
	require.True(t, ok)
	assert.Equal(t, StatusPartial, ck.Status)
	assert.InDelta(t, 4.98, ck.Earned, 1e-9)
	assert.Positive(t, ck.Gain)
}

func TestPrioritise(t *testing.T) {
	r := rubric(t)
	res := Compute(r, allFacts(), []FindingCount{det("STRUCTURED_DATA_MISSING", 10), det("H1_MISSING", 2)})
	items := []Item{
		{RuleID: "TITLE_TOO_LONG", Severity: rules.SeverityNotice, Effort: rules.LevelLow, Impact: rules.LevelLow, URLCount: 4},
		{RuleID: "H1_MISSING", Severity: rules.SeverityNotice, Effort: rules.LevelLow, Impact: rules.LevelMedium, URLCount: 2},
		{RuleID: "STRUCTURED_DATA_MISSING", Severity: rules.SeverityNotice, Effort: rules.LevelMedium, Impact: rules.LevelMedium, URLCount: 10},
		{RuleID: "TITLE_MISSING", Severity: rules.SeverityWarning, Effort: rules.LevelLow, Impact: rules.LevelHigh, URLCount: 1},
		{RuleID: "CLIENT_ERROR_4XX", Severity: rules.SeverityError, Effort: rules.LevelMedium, Impact: rules.LevelHigh, URLCount: 3},
		{RuleID: "BROKEN_INTERNAL_LINK", Severity: rules.SeverityError, Effort: rules.LevelLow, Impact: rules.LevelHigh, URLCount: 3},
	}
	got := Prioritise(items, res)
	var order []string
	for _, a := range got {
		order = append(order, a.Tier+" "+a.RuleID)
	}
	assert.Equal(t, []string{
		"blocker BROKEN_INTERNAL_LINK", // same gain (0, not in the findings) and impact; lower effort first
		"blocker CLIENT_ERROR_4XX",
		"quick_win TITLE_MISSING",
		"other STRUCTURED_DATA_MISSING", // largest gain
		"other H1_MISSING",
		"other TITLE_TOO_LONG",
	}, order)
	assert.False(t, got[5].InScore)
	assert.True(t, got[3].InScore)
	assert.Equal(t, TierOther, TierOf(Item{Severity: rules.SeverityWarning, Effort: rules.LevelLow, Impact: rules.LevelMedium}))
	// Input order does not matter.
	rev := make([]Item, len(items))
	for i := range items {
		rev[i] = items[len(items)-1-i]
	}
	assert.Equal(t, got, Prioritise(rev, res))
}

func measuredBy(t *testing.T) func(string) string {
	cat, err := rules.Default()
	require.NoError(t, err)
	return func(id string) string {
		r, _ := cat.Get(id)
		return string(r.Meta().Scope) + " rule"
	}
}

// TestRubricDoc keeps docs/RUBRIC.md in step with rubric.json.
func TestRubricDoc(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, rubric(t).WriteMarkdown(&b, measuredBy(t)))
	path := filepath.Join("..", "..", "docs", "RUBRIC.md")
	if *update {
		require.NoError(t, os.WriteFile(path, b.Bytes(), 0o600))
	}
	have, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(have), b.String(), "docs/RUBRIC.md is stale; run go generate ./internal/score")
	assert.NotContains(t, strings.ToLower(b.String()), "approved by the owner")
}
