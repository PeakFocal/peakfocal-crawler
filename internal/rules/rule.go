// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/cnu/sitewise/internal/parse"
)

// Scope says what a rule looks at.
type Scope string

// Scopes. Page rules run inline as each result is written; site rules run
// in the analysis pass (handoff section 5).
const (
	ScopePage Scope = "page"
	ScopeSite Scope = "site"
)

// Threshold is a configurable default, never a fact (handoff section 10).
type Threshold struct {
	Name    string  `json:"name"` // snake_case, unique within the rule
	Default float64 `json:"default"`
	Unit    string  `json:"unit"`
	Doc     string  `json:"doc"`
}

// Meta is a rule's declaration: identity, wording and rationale.
type Meta struct {
	ID         string
	Title      string
	Category   Category
	Severity   Severity
	Kind       Kind
	Scope      Scope
	Rationale  []Link
	Thresholds []Threshold
	Why        string
	Fix        string
	Validate   string
}

// Params holds the threshold values in force for one rule.
type Params map[string]float64

// PageInput is what a page rule sees: the response and both parses.
type PageInput struct {
	URL         string
	StatusCode  int
	ContentType string
	// Raw is the parse of the raw HTML; nil for non-HTML responses.
	Raw *parse.PageData
	// Rendered is the parse of the rendered DOM; nil when rendering is
	// off or failed.
	Rendered *parse.PageData
}

// IsHTML reports whether the response was an HTML document with a 2xx
// status, the precondition of most on-page rules.
func (in PageInput) IsHTML() bool {
	return in.Raw != nil && in.StatusCode >= 200 && in.StatusCode < 300
}

// Hit is one rule match on one URL.
type Hit struct {
	URL      string
	Observed string
	Evidence []Evidence
}

// Rule is a catalogue entry.
type Rule interface {
	Meta() Meta
}

// PageRule checks one page at a time.
type PageRule interface {
	Rule
	CheckPage(ctx context.Context, in PageInput, p Params) []Hit
}

// SiteRule checks the whole crawl in the analysis pass. Phase 2 defines
// the read-only data source it receives; it is declared here so the
// catalogue can hold both kinds.
type SiteRule interface {
	Rule
	isSiteRule()
}

// Catalogue is the validated set of rules.
type Catalogue struct {
	rules []Rule
	byID  map[string]Rule
}

// ErrInvalidRule wraps every catalogue validation error.
var ErrInvalidRule = errors.New("invalid rule")

// NewCatalogue validates rules and indexes them by id.
func NewCatalogue(rules ...Rule) (*Catalogue, error) {
	c := &Catalogue{byID: map[string]Rule{}}
	for _, r := range rules {
		m := r.Meta()
		if err := checkMeta(m); err != nil {
			return nil, err
		}
		if _, dup := c.byID[m.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate id %s", ErrInvalidRule, m.ID)
		}
		switch r.(type) {
		case PageRule:
			if m.Scope != ScopePage {
				return nil, fmt.Errorf("%w %s: a PageRule must declare ScopePage", ErrInvalidRule, m.ID)
			}
		case SiteRule:
			if m.Scope != ScopeSite {
				return nil, fmt.Errorf("%w %s: a SiteRule must declare ScopeSite", ErrInvalidRule, m.ID)
			}
		default:
			return nil, fmt.Errorf("%w %s: implements neither PageRule nor SiteRule", ErrInvalidRule, m.ID)
		}
		c.byID[m.ID] = r
		c.rules = append(c.rules, r)
	}
	sort.SliceStable(c.rules, func(i, j int) bool { return c.rules[i].Meta().ID < c.rules[j].Meta().ID })
	return c, nil
}

func checkMeta(m Meta) error {
	var errs []error
	if !ruleIDPattern.MatchString(m.ID) {
		errs = append(errs, fmt.Errorf("id %q is not UPPER_SNAKE_CASE", m.ID))
	}
	if strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Why) == "" || strings.TrimSpace(m.Fix) == "" || strings.TrimSpace(m.Validate) == "" {
		errs = append(errs, errors.New("title, why, fix and validate are required"))
	}
	if !m.Category.Valid() || !m.Severity.Valid() || !m.Kind.Valid() {
		errs = append(errs, fmt.Errorf("bad category %q, severity %q or kind %q", m.Category, m.Severity, m.Kind))
	}
	if m.Scope != ScopePage && m.Scope != ScopeSite {
		errs = append(errs, fmt.Errorf("bad scope %q", m.Scope))
	}
	if err := checkRationale(m.Rationale); err != nil {
		errs = append(errs, err)
	}
	seen := map[string]bool{}
	for _, t := range m.Thresholds {
		if t.Name == "" || seen[t.Name] || strings.ToLower(t.Name) != t.Name || t.Doc == "" {
			errs = append(errs, fmt.Errorf("threshold %q: names are unique snake_case with a doc", t.Name))
		}
		seen[t.Name] = true
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w %s: %w", ErrInvalidRule, m.ID, err)
	}
	return nil
}

// Rules returns the rules sorted by id.
func (c *Catalogue) Rules() []Rule { return slices.Clone(c.rules) }

// Get returns a rule by id.
func (c *Catalogue) Get(id string) (Rule, bool) {
	r, ok := c.byID[id]
	return r, ok
}

// Params returns a rule's thresholds with overrides applied. Overrides
// are keyed "RULE_ID.threshold_name" (config.RulesConfig.Thresholds).
func (c *Catalogue) Params(id string, overrides map[string]float64) Params {
	p := Params{}
	r, ok := c.byID[id]
	if !ok {
		return p
	}
	for _, t := range r.Meta().Thresholds {
		p[t.Name] = t.Default
		if v, ok := overrides[id+"."+t.Name]; ok {
			p[t.Name] = v
		}
	}
	return p
}

// MaxSampleURLs caps the URLs embedded in a Finding.
const MaxSampleURLs = 20

// Build aggregates a rule's hits into one Finding. URLs are sorted so the
// output is deterministic; evidence keeps one entry per sampled URL.
func Build(m Meta, p Params, hits []Hit) Finding {
	hs := slices.Clone(hits)
	slices.SortStableFunc(hs, func(a, b Hit) int { return strings.Compare(a.URL, b.URL) })
	f := Finding{
		ID: m.ID, Category: m.Category, Severity: m.Severity, Kind: m.Kind,
		Rule: RuleRef{Threshold: thresholdText(m, p), Rationale: slices.Clone(m.Rationale)},
		Why:  m.Why, Fix: m.Fix, Validate: m.Validate,
		URLs: []string{}, Evidence: []Evidence{},
	}
	seen := map[string]bool{}
	for _, h := range hs {
		if seen[h.URL] {
			continue
		}
		seen[h.URL] = true
		f.URLCount++
		if len(f.URLs) < MaxSampleURLs {
			f.URLs = append(f.URLs, h.URL)
			f.Evidence = append(f.Evidence, h.Evidence...)
		}
	}
	switch {
	case f.URLCount == 1:
		f.Observed = hs[0].Observed
	case f.URLCount > 1:
		f.Observed = fmt.Sprintf("%s (%d URLs)", m.Title, f.URLCount)
	}
	return f
}

func thresholdText(m Meta, p Params) string {
	var parts []string
	for _, t := range m.Thresholds {
		v, ok := p[t.Name]
		if !ok {
			v = t.Default
		}
		parts = append(parts, strings.TrimSpace(t.Name+" = "+strconv.FormatFloat(v, 'f', -1, 64)+" "+t.Unit))
	}
	return strings.Join(parts, "; ")
}

// WriteMarkdown writes the rule documentation (docs/RULES.md) from the
// catalogue, grouped by category.
func (c *Catalogue) WriteMarkdown(w io.Writer) error {
	var b strings.Builder
	b.WriteString("# Rules\n\nGenerated from internal/rules/catalogue.go by `go test ./internal/rules -run TestRulesDoc -update`. Do not edit by hand.\n\n")
	b.WriteString("Every rule links to the documentation or standard it is based on. Thresholds are configurable defaults, not facts.\n")
	for _, cat := range Categories() {
		var in []Meta
		for _, r := range c.rules {
			if m := r.Meta(); m.Category == cat {
				in = append(in, m)
			}
		}
		if len(in) == 0 {
			continue
		}
		b.WriteString("\n## " + string(cat) + "\n")
		for _, m := range in {
			fmt.Fprintf(&b, "\n### %s\n\n%s.\n\n- Severity: %s\n- Kind: %s\n- Scope: %s\n", m.ID, m.Title, m.Severity, m.Kind, m.Scope)
			for _, t := range m.Thresholds {
				fmt.Fprintf(&b, "- Threshold %s: %s %s (default). %s\n", t.Name, strconv.FormatFloat(t.Default, 'f', -1, 64), t.Unit, t.Doc)
			}
			esc := strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace
			fmt.Fprintf(&b, "- Why: %s\n- Fix: %s\n- Validate: %s\n- Rationale:", esc(m.Why), esc(m.Fix), esc(m.Validate))
			for _, l := range m.Rationale {
				fmt.Fprintf(&b, " [%s](%s)", l.Title, l.URL)
			}
			b.WriteString("\n")
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write rule docs: %w", err)
	}
	return nil
}
