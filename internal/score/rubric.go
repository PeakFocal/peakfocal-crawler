// SPDX-License-Identifier: Apache-2.0

// Package score computes the AI Readiness score (handoff section 10, PRD
// F5 and F6, ADR 0014): one reproducible 0 to 100 number from
// deterministic findings only, in four categories (AI crawler access,
// content extractability, structured data, internal discoverability).
//
// The rubric (weights, per-check points, what each check needs before it
// can run) is data, in rubric.json, so it can change without a code
// change; docs/RUBRIC.md is generated from it. A check that could not run
// counts as not assessed, never as failed, and the score is computed over
// assessed checks only. Inferred (LLM) findings never enter it.
//
// The package is pure: the service reads the facts and findings from the
// crawl file and passes them in.
package score

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

//go:generate go test -run TestRubricDoc -update .

//go:embed rubric.json
var embeddedRubric []byte

// ErrInvalidRubric wraps every rubric validation error.
var ErrInvalidRubric = errors.New("invalid rubric")

// Measures say how a check earns its points.
const (
	// MeasureSite: all points when the rule has no finding, none when it
	// has one (site-level checks such as robots.txt groups).
	MeasureSite = "site"
	// MeasureShare: points times the share of the population the rule's
	// finding does not name.
	MeasureShare = "share"
)

// Populations are the page counts a share check is measured against.
// A population of zero pages makes the check not assessed.
const (
	PopPages         = "pages"               // internal URLs fetched (any status), not image checks
	PopHTMLPages     = "html_pages"          // internal HTML pages answering 2xx
	PopIndexable     = "indexable_pages"     // HTML pages answering 200 that are indexable
	PopRendered      = "rendered_pages"      // pages rendered successfully
	PopAccessibility = "accessibility_pages" // rendered pages whose accessibility tree was checked
	PopMarkdown      = "markdown_pages"      // pages whose Markdown version was served or declared
	PopHTTPS         = "https_pages"         // https HTML pages checked for mixed content
)

// Requirements a check may need besides its population.
const (
	ReqAnalysis  = "analysis"    // the analysis pass ran (site rules)
	ReqRobotsTxt = "robots_txt"  // the start origin's robots.txt was fetched or is absent (not unreachable)
	ReqSitemap   = "sitemap"     // a sitemap with at least one URL was read
	ReqSpider    = "spider_mode" // the crawl followed links (orphans need a link graph)
)

func populationText(p string) string {
	switch p {
	case PopPages:
		return "no internal page was fetched"
	case PopHTMLPages:
		return "no internal HTML page answered 2xx"
	case PopIndexable:
		return "no indexable HTML page answered 200"
	case PopRendered:
		return "no page was rendered (rendering off or failed)"
	case PopAccessibility:
		return "no accessibility tree was checked (needs rendering)"
	case PopMarkdown:
		return "the site serves or declares no Markdown version of any page, or the Markdown probe was off"
	case PopHTTPS:
		return "no HTML page was fetched over https (mixed content applies to https pages only)"
	}
	return ""
}

func requirementText(r string) string {
	switch r {
	case ReqAnalysis:
		return "the analysis pass did not run (crawl not finished)"
	case ReqRobotsTxt:
		return "robots.txt could not be fetched (unreachable), so robots.txt rules were not evaluated"
	case ReqSitemap:
		return "no sitemap URL was read"
	case ReqSpider:
		return "the crawl did not follow links (list or sitemap mode)"
	}
	return ""
}

// Check is one rubric line: a rule and the points it carries.
type Check struct {
	Rule       string   `json:"rule"`
	Points     float64  `json:"points"`
	Measure    string   `json:"measure"`
	Population string   `json:"population,omitempty"`
	Requires   []string `json:"requires,omitempty"`
}

// Category is one of the four score categories.
type Category struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Weight    float64 `json:"weight"`
	Summary   string  `json:"summary"`
	Rationale string  `json:"rationale"`
	Checks    []Check `json:"checks"`
}

// Rubric is the published scoring rubric.
type Rubric struct {
	Version    string `json:"version"`
	Date       string `json:"date"`
	Status     string `json:"status"`
	StatusNote string `json:"status_note,omitempty"`
	// MinCoverage is the lowest weighted share of rubric points that must
	// be assessed for the overall score to be shown; MinCategoryCoverage
	// the same for one category.
	MinCoverage         float64    `json:"min_coverage"`
	MinCategoryCoverage float64    `json:"min_category_coverage"`
	Categories          []Category `json:"categories"`
	// Source says where the rubric came from: "embedded" or the base
	// name of an override file. It is not part of the JSON.
	Source string `json:"-"`
}

// CategoryIDs are the four categories of handoff section 10, in order.
func CategoryIDs() []string {
	return []string{"ai_crawler_access", "content_extractability", "structured_data", "internal_discoverability"}
}

// Default returns the embedded rubric.
func Default() (*Rubric, error) {
	return parse(embeddedRubric, "embedded")
}

// Load returns the rubric in path, or the embedded one when path is
// empty. An override file is for owners trying other weights; the report
// records its version and file name.
func Load(path string) (*Rubric, error) {
	if path == "" {
		return Default()
	}
	b, err := os.ReadFile(path) //nolint:gosec // an operator-chosen local file
	if err != nil {
		return nil, fmt.Errorf("read rubric: %w", err)
	}
	return parse(b, "file "+filepath.Base(path))
}

func parse(b []byte, source string) (*Rubric, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var r Rubric
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRubric, err)
	}
	r.Source = source
	if err := r.validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (r *Rubric) validate() error {
	cat, err := rules.Default()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRubric, err)
	}
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if strings.TrimSpace(r.Version) == "" || strings.TrimSpace(r.Status) == "" {
		bad("version and status are required")
	}
	if !finite(r.MinCoverage) || r.MinCoverage < 0 || r.MinCoverage > 1 ||
		!finite(r.MinCategoryCoverage) || r.MinCategoryCoverage < 0 || r.MinCategoryCoverage > 1 {
		bad("coverage minimums lie between 0 and 1")
	}
	ids := CategoryIDs()
	if len(r.Categories) != len(ids) {
		bad("the rubric has exactly the four categories %v", ids)
	}
	seen := map[string]string{}
	for i, c := range r.Categories {
		if i < len(ids) && c.ID != ids[i] {
			bad("category %d is %q, want %q", i, c.ID, ids[i])
		}
		if !finite(c.Weight) || c.Weight <= 0 || strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Rationale) == "" {
			bad("category %s needs a title, a rationale and a positive weight", c.ID)
		}
		if len(c.Checks) == 0 {
			bad("category %s has no checks", c.ID)
		}
		for _, k := range c.Checks {
			if _, ok := cat.Get(k.Rule); !ok {
				bad("check %s: no such rule", k.Rule)
			}
			if other, dup := seen[k.Rule]; dup {
				bad("rule %s is in %s and %s: a rule maps to at most one category", k.Rule, other, c.ID)
			}
			seen[k.Rule] = c.ID
			if !finite(k.Points) || k.Points <= 0 {
				bad("check %s: points must be positive", k.Rule)
			}
			switch k.Measure {
			case MeasureSite:
				if k.Population != "" {
					bad("check %s: a site check has no population", k.Rule)
				}
			case MeasureShare:
				if populationText(k.Population) == "" {
					bad("check %s: unknown population %q", k.Rule, k.Population)
				}
			default:
				bad("check %s: unknown measure %q", k.Rule, k.Measure)
			}
			for _, q := range k.Requires {
				if requirementText(q) == "" {
					bad("check %s: unknown requirement %q", k.Rule, q)
				}
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRubric, err)
	}
	return nil
}

// CategoryOf returns the score category a rule maps to, or "" when the
// rule is a technical (non-score) check.
func (r *Rubric) CategoryOf(rule string) string {
	for _, c := range r.Categories {
		for _, k := range c.Checks {
			if k.Rule == rule {
				return c.ID
			}
		}
	}
	return ""
}

// TotalWeight sums the category weights.
func (r *Rubric) TotalWeight() float64 {
	var w float64
	for _, c := range r.Categories {
		w += c.Weight
	}
	return w
}
