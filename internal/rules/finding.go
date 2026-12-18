// SPDX-License-Identifier: Apache-2.0

// Package rules holds the finding model (handoff section 10) and the rule
// catalogue. Every rule is declared once, in catalogue.go, with its
// rationale links, thresholds and wording; the same declaration drives the
// checks, the stored findings and the generated documentation
// (docs/RULES.md).
//
// Rules never invent SEO facts: each links to a search engine's
// documentation or a published standard, thresholds are configurable
// defaults, and no rule claims that a robots.txt setting guarantees
// inclusion, exclusion, training behaviour or AI citation.
package rules

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Severity of a finding.
type Severity string

// Severities, most severe first.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityNotice  Severity = "notice"
)

// Severities lists every severity, most severe first.
func Severities() []Severity { return []Severity{SeverityError, SeverityWarning, SeverityNotice} }

// Rank orders severities: error 3, warning 2, notice 1, unknown 0. The CLI
// uses it for --fail-on.
func (s Severity) Rank() int {
	switch s {
	case SeverityError:
		return 3
	case SeverityWarning:
		return 2
	case SeverityNotice:
		return 1
	}
	return 0
}

// Valid reports whether s is a known severity.
func (s Severity) Valid() bool { return s.Rank() > 0 }

// Kind separates measured findings from LLM assessments; the score uses
// deterministic findings only (ADR 0014).
type Kind string

// Kinds.
const (
	KindDeterministic Kind = "deterministic"
	KindInferred      Kind = "inferred"
)

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool { return k == KindDeterministic || k == KindInferred }

// Category groups rules (handoff section 10, "Rule categories").
type Category string

// Categories.
const (
	CategoryResponseLinks  Category = "response_links"
	CategoryIndexability   Category = "indexability"
	CategoryOnPage         Category = "on_page"
	CategoryCanonicalsIntl Category = "canonicals_international"
	CategoryImages         Category = "images"
	CategorySitemaps       Category = "sitemaps"
	CategoryJavaScript     Category = "javascript"
	CategoryStructuredData Category = "structured_data"
	CategoryAIAccess       Category = "ai_access"
)

// Categories lists every category in report order.
func Categories() []Category {
	return []Category{CategoryResponseLinks, CategoryIndexability, CategoryOnPage, CategoryCanonicalsIntl,
		CategoryImages, CategorySitemaps, CategoryJavaScript, CategoryStructuredData, CategoryAIAccess}
}

// Valid reports whether c is a known category.
func (c Category) Valid() bool {
	for _, k := range Categories() {
		if c == k {
			return true
		}
	}
	return false
}

// Level grades a rule's effort to fix and its impact (Phase 4): the
// report's quick wins and action list are ordered by them. They are this
// tool's editorial judgement, set per rule in catalogue.go, not facts.
type Level string

// Levels.
const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// Rank orders levels: high 3, medium 2, low 1, unknown 0.
func (l Level) Rank() int {
	switch l {
	case LevelHigh:
		return 3
	case LevelMedium:
		return 2
	case LevelLow:
		return 1
	}
	return 0
}

// Valid reports whether l is a known level.
func (l Level) Valid() bool { return l.Rank() > 0 }

// Link is a rationale reference.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// RuleRef describes the detection rule inside a finding.
type RuleRef struct {
	// Threshold states the threshold in force, for example
	// "title_max_chars = 60"; empty when the rule has none.
	Threshold string `json:"threshold,omitempty"`
	// Rationale links to the documentation or standard behind the rule.
	Rationale []Link `json:"rationale"`
}

// Evidence sources.
const (
	EvidenceRaw      = "raw"
	EvidenceRendered = "rendered"
	EvidenceHeader   = "header"
	EvidenceRobots   = "robots"
	EvidenceSitemap  = "sitemap"
	EvidenceResponse = "response"
)

// Confidence labels of deterministic findings. Some rules need two
// signals to report a URL, such as SOFT_404's error text and short main
// content. When the data for the second signal is missing, the rule
// still reports the URL and labels the hit with one more evidence item:
// Field EvidenceConfidence and Value ConfidenceOneSignal plus the reason
// (ConfidenceEvidence). A deterministic finding never carries the
// Confidence number, which belongs to inferred findings (Check).
const (
	EvidenceConfidence  = "confidence"
	ConfidenceOneSignal = "one signal"
)

// ConfidenceEvidence labels a hit that rests on one signal because the
// data for the other was missing, and says why.
func ConfidenceEvidence(url, source, reason string) Evidence {
	return Evidence{URL: url, Source: source, Field: EvidenceConfidence, Value: ConfidenceOneSignal + ": " + reason}
}

// Evidence is one piece of proof: the extracted value, header, robots
// line or DOM snippet, and where it came from.
type Evidence struct {
	URL    string `json:"url"`
	Source string `json:"source"`
	Field  string `json:"field,omitempty"`
	Value  string `json:"value"`
}

// Finding is the unit every interface reports: the twelve fields of
// handoff section 10. One finding names every URL a rule fired on; URLs
// holds a sample and URLCount the total, and the full list is a windowed
// query (query.ViewFindingURLs).
type Finding struct {
	ID       string     `json:"id"` // stable rule id, e.g. TITLE_MISSING
	Category Category   `json:"category"`
	Severity Severity   `json:"severity"`
	Kind     Kind       `json:"kind"`
	URLs     []string   `json:"urls"`
	URLCount int        `json:"url_count"`
	Observed string     `json:"observed"`
	Evidence []Evidence `json:"evidence"`
	Rule     RuleRef    `json:"rule"`
	Why      string     `json:"why"`
	Fix      string     `json:"fix"`
	Validate string     `json:"validate"`
	// Confidence is set for inferred findings only, between 0 and 1.
	Confidence *float64 `json:"confidence,omitempty"`
}

// ErrInvalidFinding wraps every Finding.Check error.
var ErrInvalidFinding = errors.New("invalid finding")

var ruleIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)

// Check verifies a finding is complete and consistent.
func (f Finding) Check() error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !ruleIDPattern.MatchString(f.ID) {
		bad("id %q is not UPPER_SNAKE_CASE", f.ID)
	}
	if !f.Category.Valid() {
		bad("unknown category %q", f.Category)
	}
	if !f.Severity.Valid() {
		bad("unknown severity %q", f.Severity)
	}
	switch f.Kind {
	case KindDeterministic:
		if f.Confidence != nil {
			bad("deterministic findings carry no confidence")
		}
	case KindInferred:
		if f.Confidence == nil || !(*f.Confidence >= 0 && *f.Confidence <= 1) { // NaN fails too
			bad("inferred findings need a confidence between 0 and 1")
		}
	default:
		bad("unknown kind %q", f.Kind)
	}
	if f.URLCount < len(f.URLs) || f.URLCount < 1 || len(f.URLs) == 0 {
		bad("a finding names at least one URL, and url_count (%d) covers the %d sample URLs", f.URLCount, len(f.URLs))
	}
	if len(f.Evidence) == 0 {
		bad("a finding carries evidence (handoff section 10)")
	}
	for name, v := range map[string]string{"observed": f.Observed, "why": f.Why, "fix": f.Fix, "validate": f.Validate} {
		if strings.TrimSpace(v) == "" {
			bad("%s is empty", name)
		}
	}
	if err := checkRationale(f.Rule.Rationale); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w %s: %w", ErrInvalidFinding, f.ID, err)
	}
	return nil
}

func checkRationale(links []Link) error {
	if len(links) == 0 {
		return errors.New("no rationale link: every rule cites documentation or a standard")
	}
	for _, l := range links {
		if !strings.HasPrefix(l.URL, "https://") || strings.TrimSpace(l.Title) == "" {
			return fmt.Errorf("rationale %q must be an https URL with a title", l.URL)
		}
	}
	return nil
}
