// SPDX-License-Identifier: Apache-2.0

package score

import (
	"cmp"
	"math"
	"slices"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

// Facts are what the crawl file says about which checks could run. The
// service reads them from stored rows, never from the configuration
// alone: rendering can be on while the browser failed.
type Facts struct {
	// FindingsIncomplete: a re-run of the rules was interrupted, so the
	// stored findings are partial and no score is shown.
	FindingsIncomplete bool
	// AnalysisDone: the analysis pass ran, so site rules have results.
	AnalysisDone bool
	// RobotsTxt is the start origin's robots.txt availability:
	// "available", "unavailable" (absent, no restrictions) or
	// "unreachable"; empty when it was never fetched.
	RobotsTxt string
	// SitemapURLs counts the URLs listed in the sitemaps read.
	SitemapURLs int64
	// Spider: the crawl followed links.
	Spider bool
	// Disabled lists rule ids turned off in the crawl's rule settings.
	Disabled []string
	// Populations maps each Pop* name to its page count.
	Populations map[string]int64
}

// FindingCount is what the score reads of one stored finding.
type FindingCount struct {
	RuleID   string
	Kind     rules.Kind
	Severity rules.Severity
	URLCount int64
}

// Check statuses.
const (
	StatusPassed      = "passed"
	StatusPartial     = "partial"
	StatusFailed      = "failed"
	StatusNotAssessed = "not_assessed"
)

// CheckResult is one rubric check on one crawl.
type CheckResult struct {
	Rule     string  `json:"rule"`
	Category string  `json:"category"`
	Status   string  `json:"status"`
	Points   float64 `json:"points"`
	Earned   float64 `json:"earned"`
	// Affected is the finding's URL count; Population the pages the
	// share is measured against (share checks only).
	Affected   int64  `json:"affected"`
	Population int64  `json:"population,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// Gain estimates the overall score points regained by fixing the
	// finding, to four decimals (0 when the category or the score is not
	// shown). Earned is rounded to two decimals; the sums and the gain use
	// the unrounded values.
	Gain float64 `json:"gain"`

	// earnedRaw is Earned before rounding, for the sums and the gain.
	earnedRaw float64
}

// CategoryResult is one category's score.
type CategoryResult struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Weight float64 `json:"weight"`
	// Score is 0 to 100 over the assessed checks, nil when too little of
	// the category could be assessed (Withheld says why).
	Score    *int          `json:"score"`
	Withheld string        `json:"withheld,omitempty"`
	Coverage float64       `json:"coverage"`
	Assessed int           `json:"assessed_checks"`
	Checks   []CheckResult `json:"checks"`

	earned, assessedPoints, totalPoints float64
}

// Technical counts deterministic findings outside the score (PRD Q7).
type Technical struct {
	Findings int `json:"findings"`
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Notices  int `json:"notices"`
}

// Result is the AI Readiness score of one crawl.
type Result struct {
	RubricVersion string `json:"rubric_version"`
	RubricStatus  string `json:"rubric_status"`
	RubricSource  string `json:"rubric_source"`
	// Score is 0 to 100, nil when withheld (Withheld says why).
	Score      *int             `json:"score"`
	Withheld   string           `json:"withheld,omitempty"`
	Coverage   float64          `json:"coverage"`
	Categories []CategoryResult `json:"categories"`
	// NotAssessed lists every check that could not run, in rubric order.
	NotAssessed []CheckResult `json:"not_assessed"`
	Technical   Technical     `json:"technical"`
}

// round1 rounds to one decimal so results print the same everywhere.
func round1(v float64) float64 { return math.Round(v*10) / 10 }

// round2 rounds to two decimals; sums use the unrounded values.
func round2(v float64) float64 { return math.Round(v*100) / 100 }

// round4 rounds a gain to four decimals, so a small gain still orders
// above none.
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func roundInt(v float64) *int {
	n := int(math.Round(v))
	return &n
}

// Compute scores a crawl. Only deterministic findings count; inferred
// findings are ignored whatever their rule id (ADR 0014).
func Compute(r *Rubric, f Facts, findings []FindingCount) Result {
	affected := map[string]int64{}
	inRubric := map[string]bool{}
	for _, c := range r.Categories {
		for _, k := range c.Checks {
			inRubric[k.Rule] = true
		}
	}
	res := Result{RubricVersion: r.Version, RubricStatus: r.Status, RubricSource: r.Source,
		Categories: []CategoryResult{}, NotAssessed: []CheckResult{}}
	for _, fc := range findings {
		if fc.Kind != rules.KindDeterministic || fc.URLCount <= 0 {
			continue
		}
		if inRubric[fc.RuleID] {
			affected[fc.RuleID] += fc.URLCount
			continue
		}
		res.Technical.Findings++
		switch fc.Severity {
		case rules.SeverityError:
			res.Technical.Errors++
		case rules.SeverityWarning:
			res.Technical.Warnings++
		default:
			res.Technical.Notices++
		}
	}
	var weightAll, covered float64
	for _, c := range r.Categories {
		cr := CategoryResult{ID: c.ID, Title: c.Title, Weight: c.Weight, Checks: []CheckResult{}}
		for _, k := range c.Checks {
			ck := check(k, c.ID, f, affected[k.Rule])
			cr.totalPoints += k.Points
			if ck.Status != StatusNotAssessed {
				cr.assessedPoints += k.Points
				cr.earned += ck.Earned
				cr.Assessed++
				ck.earnedRaw, ck.Earned = ck.Earned, round2(ck.Earned)
			} else {
				res.NotAssessed = append(res.NotAssessed, ck)
			}
			cr.Checks = append(cr.Checks, ck)
		}
		cr.Coverage = round1(100*cr.assessedPoints/cr.totalPoints) / 100
		switch {
		case f.FindingsIncomplete:
			cr.Withheld = "the stored findings are incomplete (an interrupted re-run of the rules)"
		case cr.assessedPoints == 0:
			cr.Withheld = "no check of this category could be assessed"
		case cr.assessedPoints/cr.totalPoints < r.MinCategoryCoverage:
			cr.Withheld = "too few of this category's checks could be assessed"
		default:
			cr.Score = roundInt(100 * cr.earned / cr.assessedPoints)
		}
		weightAll += c.Weight
		covered += c.Weight * cr.assessedPoints / cr.totalPoints
		res.Categories = append(res.Categories, cr)
	}
	res.Coverage = round1(100*covered/weightAll) / 100
	var sumW, sumWS float64
	for _, cr := range res.Categories {
		if cr.Score != nil {
			sumW += cr.Weight
			sumWS += cr.Weight * 100 * cr.earned / cr.assessedPoints
		}
	}
	switch {
	case f.FindingsIncomplete:
		res.Withheld = "the stored findings are incomplete (an interrupted re-run of the rules); run the rules again"
	case covered/weightAll < r.MinCoverage || sumW == 0:
		res.Withheld = "too few checks could be assessed to give a score (see the not-assessed list)"
	default:
		res.Score = roundInt(sumWS / sumW)
	}
	// Gains: the overall points a fix would regain, given the shown
	// categories' weights.
	for i := range res.Categories {
		cr := &res.Categories[i]
		if cr.Score == nil || res.Score == nil {
			continue
		}
		for j := range cr.Checks {
			ck := &cr.Checks[j]
			if ck.Status == StatusNotAssessed {
				continue
			}
			ck.Gain = round4((ck.Points - ck.earnedRaw) / cr.assessedPoints * 100 * cr.Weight / sumW)
		}
	}
	return res
}

func check(k Check, category string, f Facts, affected int64) CheckResult {
	ck := CheckResult{Rule: k.Rule, Category: category, Points: k.Points, Affected: affected}
	notAssessed := func(reason string) CheckResult {
		ck.Status, ck.Reason, ck.Earned = StatusNotAssessed, reason, 0
		return ck
	}
	if slices.Contains(f.Disabled, k.Rule) {
		return notAssessed("the rule is turned off in this crawl's rule settings")
	}
	for _, q := range k.Requires {
		ok := true
		switch q {
		case ReqAnalysis:
			ok = f.AnalysisDone
		case ReqRobotsTxt:
			ok = f.RobotsTxt == "available" || f.RobotsTxt == "unavailable"
		case ReqSitemap:
			ok = f.SitemapURLs > 0
		case ReqSpider:
			ok = f.Spider
		}
		if !ok {
			return notAssessed(requirementText(q))
		}
	}
	switch k.Measure {
	case MeasureSite:
		ck.Earned = k.Points
		if affected > 0 {
			ck.Earned = 0
		}
	default:
		pop := f.Populations[k.Population]
		ck.Population = pop
		if pop <= 0 {
			return notAssessed(populationText(k.Population))
		}
		share := math.Min(1, float64(affected)/float64(pop))
		ck.Earned = k.Points * (1 - share)
	}
	switch {
	case affected == 0:
		ck.Status = StatusPassed
	case ck.Earned == 0:
		ck.Status = StatusFailed
	default:
		ck.Status = StatusPartial
	}
	return ck
}

// Check returns the result of one rule's check, if the rule is in the
// rubric.
func (r Result) Check(rule string) (CheckResult, bool) {
	for _, c := range r.Categories {
		for _, k := range c.Checks {
			if k.Rule == rule {
				return k, true
			}
		}
	}
	return CheckResult{}, false
}

// Item is one finding as the prioritisation sees it.
type Item struct {
	RuleID   string         `json:"rule_id"`
	Severity rules.Severity `json:"severity"`
	Effort   rules.Level    `json:"effort"`
	Impact   rules.Level    `json:"impact"`
	URLCount int64          `json:"url_count"`
}

// Tiers of the action list.
const (
	TierBlocker  = "blocker"
	TierQuickWin = "quick_win"
	TierOther    = "other"
)

// Action is one prioritised finding.
type Action struct {
	Item
	Tier string `json:"tier"`
	// Gain is the estimated score points regained (0 for technical
	// findings and when the score is withheld).
	Gain float64 `json:"gain"`
	// InScore reports that the rule is a score check.
	InScore bool `json:"in_score"`
}

// TierOf classifies a finding: a blocker is an error (it blocks crawling,
// indexing or extraction of the URLs it names); a quick win is any other
// finding whose rule is graded low effort and high impact.
func TierOf(it Item) string {
	switch {
	case it.Severity == rules.SeverityError:
		return TierBlocker
	case it.Effort == rules.LevelLow && it.Impact == rules.LevelHigh:
		return TierQuickWin
	}
	return TierOther
}

func tierRank(t string) int {
	switch t {
	case TierBlocker:
		return 0
	case TierQuickWin:
		return 1
	}
	return 2
}

// Prioritise orders findings for the action list. The order is total and
// uses no clock or randomness: tier (blockers, quick wins, the rest),
// then estimated score gain (higher first, to four decimals), impact
// (higher first), effort (lower first), severity (higher first), URL
// count (more first) and rule id.
func Prioritise(items []Item, res Result) []Action {
	out := make([]Action, 0, len(items))
	for _, it := range items {
		a := Action{Item: it, Tier: TierOf(it)}
		if ck, ok := res.Check(it.RuleID); ok {
			a.InScore, a.Gain = true, ck.Gain
		}
		out = append(out, a)
	}
	slices.SortStableFunc(out, func(a, b Action) int {
		return cmp.Or(
			cmp.Compare(tierRank(a.Tier), tierRank(b.Tier)),
			cmp.Compare(int64(math.Round(b.Gain*10000)), int64(math.Round(a.Gain*10000))),
			cmp.Compare(b.Impact.Rank(), a.Impact.Rank()),
			cmp.Compare(a.Effort.Rank(), b.Effort.Rank()),
			cmp.Compare(b.Severity.Rank(), a.Severity.Rank()),
			cmp.Compare(b.URLCount, a.URLCount),
			cmp.Compare(a.RuleID, b.RuleID),
		)
	})
	return out
}
