// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite docs/RULES.md")

func TestSeverity(t *testing.T) {
	require.Greater(t, SeverityError.Rank(), SeverityWarning.Rank())
	require.Greater(t, SeverityWarning.Rank(), SeverityNotice.Rank())
	require.False(t, Severity("critical").Valid())
	require.True(t, CategoryAIAccess.Valid())
	require.False(t, Category("speed").Valid())
	require.False(t, Kind("guess").Valid())
}

func validFinding() Finding {
	return Finding{
		ID: "TITLE_MISSING", Category: CategoryOnPage, Severity: SeverityWarning, Kind: KindDeterministic,
		URLs: []string{"http://h/"}, URLCount: 1, Observed: "o", Why: "w", Fix: "f", Validate: "v",
		Evidence: []Evidence{{URL: "http://h/", Source: EvidenceRaw, Field: "title", Value: "(none)"}},
		Rule:     RuleRef{Rationale: []Link{{Title: "Doc", URL: "https://example.org/doc"}}},
	}
}

func TestFindingCheck(t *testing.T) {
	require.NoError(t, validFinding().Check())
	conf := 0.7
	inferred := validFinding()
	inferred.Kind, inferred.Confidence = KindInferred, &conf
	require.NoError(t, inferred.Check())

	tooHigh, nan := 1.5, math.NaN()
	for name, mutate := range map[string]func(*Finding){
		"lower-case id":               func(f *Finding) { f.ID = "title_missing" },
		"unknown category":            func(f *Finding) { f.Category = "speed" },
		"unknown severity":            func(f *Finding) { f.Severity = "fatal" },
		"unknown kind":                func(f *Finding) { f.Kind = "guess" },
		"confidence on deterministic": func(f *Finding) { f.Confidence = &conf },
		"inferred without confidence": func(f *Finding) { f.Kind = KindInferred },
		"confidence out of range":     func(f *Finding) { f.Kind, f.Confidence = KindInferred, &tooHigh },
		"confidence NaN":              func(f *Finding) { f.Kind, f.Confidence = KindInferred, &nan },
		"no urls":                     func(f *Finding) { f.URLs, f.URLCount = nil, 0 },
		"no evidence":                 func(f *Finding) { f.Evidence = nil },
		"no rationale":                func(f *Finding) { f.Rule.Rationale = nil },
		"http rationale":              func(f *Finding) { f.Rule.Rationale = []Link{{Title: "x", URL: "http://example.org"}} },
		"empty fix":                   func(f *Finding) { f.Fix = " " },
		"count below sample":          func(f *Finding) { f.URLCount = 0 },
	} {
		f := validFinding()
		mutate(&f)
		require.ErrorIs(t, f.Check(), ErrInvalidFinding, name)
	}
}

func TestFindingJSONHasTwelveFields(t *testing.T) {
	conf := 0.5
	f := validFinding()
	f.Kind, f.Confidence = KindInferred, &conf
	b, err := json.Marshal(f)
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(b, &m))
	for _, k := range []string{"id", "category", "severity", "kind", "urls", "observed", "evidence", "rule", "why", "fix", "validate", "confidence"} {
		require.Contains(t, m, k)
	}
}

type fakeRule struct{ m Meta }

func (r fakeRule) Meta() Meta                                       { return r.m }
func (fakeRule) CheckPage(context.Context, PageInput, Params) []Hit { return nil }

type fakeSite struct{ m Meta }

func (r fakeSite) Meta() Meta { return r.m }
func (fakeSite) CheckSite(context.Context, SiteData, Params, func(Hit) error) error {
	return nil
}

type metaOnly struct{ m Meta }

func (r metaOnly) Meta() Meta { return r.m }

func goodMeta(id string) Meta {
	return Meta{ID: id, Title: "t", Category: CategoryOnPage, Severity: SeverityNotice, Kind: KindDeterministic, Scope: ScopePage,
		Rationale: []Link{{Title: "Doc", URL: "https://example.org/doc"}}, Why: "w", Fix: "f", Validate: "v",
		Thresholds: []Threshold{{Name: "max_chars", Default: 60, Unit: "characters", Doc: "d"}}, Effort: LevelLow, Impact: LevelHigh}
}

func TestCatalogueValidation(t *testing.T) {
	c, err := NewCatalogue(fakeRule{goodMeta("B_RULE")}, fakeRule{goodMeta("A_RULE")})
	require.NoError(t, err)
	require.Equal(t, "A_RULE", c.Rules()[0].Meta().ID, "sorted by id")
	_, ok := c.Get("B_RULE")
	require.True(t, ok)

	site := goodMeta("SITE_RULE")
	site.Scope = ScopeSite
	_, err = NewCatalogue(fakeSite{site})
	require.NoError(t, err)

	bad := func(mutate func(*Meta)) Rule {
		m := goodMeta("X_RULE")
		mutate(&m)
		return fakeRule{m}
	}
	for name, rs := range map[string][]Rule{
		"duplicate":         {fakeRule{goodMeta("A")}, fakeRule{goodMeta("A")}},
		"bad id":            {bad(func(m *Meta) { m.ID = "x-rule" })},
		"no rationale":      {bad(func(m *Meta) { m.Rationale = nil })},
		"no fix":            {bad(func(m *Meta) { m.Fix = "" })},
		"bad scope":         {bad(func(m *Meta) { m.Scope = "global" })},
		"no effort":         {bad(func(m *Meta) { m.Effort = "" })},
		"bad impact":        {bad(func(m *Meta) { m.Impact = "huge" })},
		"page rule as site": {bad(func(m *Meta) { m.Scope = ScopeSite })},
		"dup threshold":     {bad(func(m *Meta) { m.Thresholds = append(m.Thresholds, m.Thresholds[0]) })},
		"neither kind":      {metaOnly{goodMeta("Y_RULE")}},
	} {
		_, err := NewCatalogue(rs...)
		require.ErrorIs(t, err, ErrInvalidRule, name)
	}
}

func TestParams(t *testing.T) {
	c, err := NewCatalogue(fakeRule{goodMeta("A_RULE")})
	require.NoError(t, err)
	require.Equal(t, Params{"max_chars": 60}, c.Params("A_RULE", nil))
	require.Equal(t, Params{"max_chars": 70}, c.Params("A_RULE", map[string]float64{"A_RULE.max_chars": 70, "B_RULE.max_chars": 1}))
	require.Empty(t, c.Params("NOPE", nil))
}

func TestThresholdText(t *testing.T) {
	m := goodMeta("B_RULE")
	m.Thresholds = nil
	c, err := NewCatalogue(fakeRule{goodMeta("A_RULE")}, fakeRule{m})
	require.NoError(t, err)
	require.Equal(t, "max_chars = 60 characters", c.ThresholdText("A_RULE", nil))
	require.Equal(t, "max_chars = 70 characters", c.ThresholdText("A_RULE", map[string]float64{"A_RULE.max_chars": 70}))
	require.Empty(t, c.ThresholdText("B_RULE", nil), "a rule without thresholds")
	require.Empty(t, c.ThresholdText("NOPE", nil))
	// The same text a finding of the rule records.
	f := Build(goodMeta("A_RULE"), c.Params("A_RULE", nil), []Hit{{URL: "http://h/", Observed: "o",
		Evidence: []Evidence{{URL: "http://h/", Source: EvidenceRaw, Value: "v"}}}})
	require.Equal(t, f.Rule.Threshold, c.ThresholdText("A_RULE", nil))
}

func TestBuildIsDeterministic(t *testing.T) {
	m := goodMeta("A_RULE")
	var hits []Hit
	for i := 30; i > 0; i-- {
		u := fmt.Sprintf("http://h/%02d", i)
		hits = append(hits, Hit{URL: u, Observed: "o", Evidence: []Evidence{{URL: u, Source: EvidenceRaw, Value: "v"}}})
	}
	hits = append(hits, hits[0]) // duplicate URL counts once
	f := Build(m, Params{"max_chars": 70}, hits)
	require.NoError(t, f.Check())
	require.Equal(t, 30, f.URLCount)
	require.Len(t, f.URLs, MaxSampleURLs)
	require.Equal(t, "http://h/01", f.URLs[0])
	require.Equal(t, "max_chars = 70 characters", f.Rule.Threshold)
	require.Equal(t, f, Build(m, Params{"max_chars": 70}, hits))
}

func TestDefaultCatalogue(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	require.NotEmpty(t, c.Rules())
	for _, r := range c.Rules() {
		m := r.Meta()
		f := Build(m, c.Params(m.ID, nil), []Hit{{URL: "http://h/", Observed: "o", Evidence: []Evidence{{URL: "http://h/", Source: EvidenceRaw, Value: "v"}}}})
		require.NoError(t, f.Check(), m.ID)
	}
}

// TestRulesDoc keeps docs/RULES.md in step with the catalogue. Run with
// -update to regenerate it.
func TestRulesDoc(t *testing.T) {
	c, err := Default()
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, c.WriteMarkdown(&buf))
	path := filepath.Join("..", "..", "docs", "RULES.md")
	if *update {
		require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "run go test ./internal/rules -run TestRulesDoc -update")
	require.Equal(t, string(want), buf.String(), "docs/RULES.md is stale; run go test ./internal/rules -run TestRulesDoc -update")
}

func TestRulePriorities(t *testing.T) {
	require.Greater(t, LevelHigh.Rank(), LevelMedium.Rank())
	require.Greater(t, LevelMedium.Rank(), LevelLow.Rank())
	require.False(t, Level("huge").Valid())
	c, err := Default()
	require.NoError(t, err)
	ids := map[string]bool{}
	for _, r := range c.Rules() {
		m := r.Meta()
		ids[m.ID] = true
		require.True(t, m.Effort.Valid() && m.Impact.Valid(), m.ID)
	}
	for id := range rulePriorities() {
		require.True(t, ids[id], "rulePriorities names %s, which is not in the catalogue", id)
	}
	require.Len(t, rulePriorities(), len(ids))
}
