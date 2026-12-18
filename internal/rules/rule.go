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

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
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
	// Effort is the typical work to fix a finding of the rule and Impact
	// how much the problem can hold back crawling, indexing or
	// extraction; both order the report (catalogue.go, rulePriorities).
	Effort Level
	Impact Level
}

// Params holds the threshold values in force for one rule.
type Params map[string]float64

// PageInput is what a page rule sees: one URL's stored outcome. Inline,
// it is the Result the crawl is about to write; on a re-run it is rebuilt
// from the crawl file (store.EachStoredPage), so both runs read exactly
// what the file keeps.
type PageInput struct {
	URL           string
	Internal      bool
	DiscoveredVia string
	R             *store.Result
}

// IsPage reports whether the URL is an internal page (not an external
// link check or an image file check).
func (in PageInput) IsPage() bool {
	return in.R != nil && in.Internal && in.DiscoveredVia != "image"
}

// Status returns the HTTP status, 0 when there was no response.
func (in PageInput) Status() int {
	if in.R == nil || in.R.StatusCode == nil {
		return 0
	}
	return *in.R.StatusCode
}

// IsHTML reports whether the URL is an internal page fetched as an HTML
// document with a 2xx status, the precondition of most on-page rules.
func (in PageInput) IsHTML() bool {
	s := in.Status()
	return in.IsPage() && in.R.State == store.StateDone && in.R.Raw != nil && s >= 200 && s < 300
}

// Hit is one rule match on one URL. Site rules set URLID; the runner
// sets it for page rules.
type Hit struct {
	URLID    int64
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

// SiteRule checks the whole crawl in the analysis pass, after the
// analysis steps it reads (chains, duplicates, orphans, hreflang return
// links). It streams the crawl through data and emits each hit; emit
// returns an error only when the store fails.
type SiteRule interface {
	Rule
	CheckSite(ctx context.Context, data SiteData, p Params, emit func(Hit) error) error
}

// SiteData is the read-only view of a crawl the site rules use;
// *store.Store implements it.
type SiteData interface {
	EachLinkToError(ctx context.Context, fn func(store.LinkToError) error) error
	EachChain(ctx context.Context, kind string, fn func(store.ChainFact) error) error
	EachRedirect(ctx context.Context, fn func(store.RedirectFact) error) error
	EachCanonicalEdge(ctx context.Context, fn func(store.CanonicalEdge) error) error
	EachDuplicateMember(ctx context.Context, kind string, fn func(store.DuplicateMember) error) error
	EachHreflang(ctx context.Context, fn func(store.HreflangFact) error) error
	EachPage(ctx context.Context, fn func(store.PageFact) error) error
	EachSitemapPage(ctx context.Context, fn func(store.PageFact) error) error
	SitemapURLCount(ctx context.Context) (int64, error)
	EachCheckedImage(ctx context.Context, fn func(store.ImageFact) error) error
}

var _ SiteData = (*store.Store)(nil)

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
	if !m.Effort.Valid() || !m.Impact.Valid() {
		errs = append(errs, fmt.Errorf("bad effort %q or impact %q", m.Effort, m.Impact))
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

// ThresholdText states a rule's thresholds with overrides applied, as a
// finding records them (RuleRef.Threshold); "" for a rule without
// thresholds or an unknown id.
func (c *Catalogue) ThresholdText(id string, overrides map[string]float64) string {
	r, ok := c.byID[id]
	if !ok {
		return ""
	}
	return thresholdText(r.Meta(), c.Params(id, overrides))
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
	b.WriteString("# Rules\n\nGenerated from internal/rules/catalogue.go by `go generate ./internal/rules` (or `make rules-doc`). Do not edit by hand.\n\n")
	fmt.Fprintf(&b, "%d rules. Every rule links to the documentation or standard it is based on; every link returned HTTP 200 when checked on %s. ", len(c.rules), RationaleCheckedOn)
	b.WriteString("Thresholds are configurable defaults, not facts: override them with `rules.thresholds` (\"RULE_ID.threshold_name\" = value) in a profile, and turn rules off with `rules.disabled`. ")
	b.WriteString("Page rules run as each result is written; site rules run in the analysis pass. No rule claims that a robots.txt setting guarantees inclusion, exclusion, training behaviour or AI citation. ")
	b.WriteString("Effort (the typical work to fix) and impact (how much the problem can hold back crawling, indexing or extraction) are this tool's editorial grades; the audit report orders quick wins and actions by them (docs/RUBRIC.md).\n")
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
			fmt.Fprintf(&b, "\n### %s\n\n%s.\n\n- Severity: %s\n- Kind: %s\n- Scope: %s\n- Effort: %s\n- Impact: %s\n", m.ID, m.Title, m.Severity,
				m.Kind, m.Scope, m.Effort, m.Impact)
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
