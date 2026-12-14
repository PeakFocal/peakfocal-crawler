// SPDX-License-Identifier: Apache-2.0

// Package report builds the AI Readiness Audit report (handoff section
// 10, PRD F7, S1, S2) and writes it as Markdown or as one self-contained
// HTML file. It is pure: the service reads the crawl file and passes the
// facts, findings and score in, so the same crawl file always gives the
// same report (only the generated-at header comes from outside, and the
// caller can fix it).
//
// Crawled text (URLs, titles, evidence) is untrusted: Markdown prints it
// in code spans and HTML through html/template, as text and never as a
// live link.
package report

import (
	"slices"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/score"
)

// MaxExampleURLs is how many example URLs a finding shows.
const MaxExampleURLs = 5

// MaxEvidence is how many evidence items a finding shows.
const MaxEvidence = 10

// MaxGroups is how many path patterns a finding shows.
const MaxGroups = 10

// Evidence is one piece of a finding's proof.
type Evidence = rules.Evidence

// Tool names the program that wrote the report.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
}

// Crawl describes the crawl the report is about, from the crawl file.
type Crawl struct {
	Name     string // the crawl file's base name, without extension
	StartURL string
	Mode     string
	Scope    string
	State    string
	// CrawledBy is the tool name and version recorded in the file.
	CrawledBy string
	// Times are RFC 3339 UTC, empty when not recorded.
	CreatedAt, StartedAt, EndedAt string

	RobotsMode    string
	RobotsIgnored bool
	RobotsTxt     string // availability of the start origin's robots.txt
	RenderMode    string
	UserAgent     string
	NetworkPolicy string
	MaxURLs       int
	MaxDepth      int
	MarkdownProbe bool
	LLMsTxt       bool
	CheckImages   bool
	CheckExternal bool
	Disabled      []string
	Thresholds    []string // "RULE.name = value", sorted

	Pages, HTMLPages, Rendered, Failed, Skipped int64
	SitemapURLs                                 int64
	FindingsIncomplete                          bool
}

// Group is one path pattern of a finding's URLs (F12, Proposed).
type Group struct {
	Pattern string `json:"pattern"`
	Count   int    `json:"count"`
	Example string `json:"example"`
}

// Finding is one deterministic finding as the report shows it.
type Finding struct {
	rules.Finding
	Title  string
	Effort rules.Level
	Impact rules.Level
	// ScoreCategory is the rubric category the rule counts in, "" for a
	// technical finding.
	ScoreCategory string
	// Groups are the path patterns of the first GroupedURLs URLs.
	Groups      []Group
	GroupedURLs int
}

// ContentSent records the page content sent to an LLM provider for one
// page (Phase 4b): what was sent, the SHA-256 of the exact request, when,
// which model answered and the outcome.
type ContentSent struct {
	// Run numbers the run in the send log, with its status.
	Run       string
	Provider  string
	URL       string
	What      string
	InputHash string
	SentAt    string // RFC 3339 UTC
	Model     string
	Outcome   string
}

// Inferred is the inferred-assessments section (Phase 4b), read from the
// run stored in the crawl file. Nil means none is included.
type Inferred struct {
	Provider      string
	Model         string
	PromptVersion string
	// StartedAt and EndedAt are RFC 3339 UTC.
	StartedAt string
	EndedAt   string
	// Settings are the run's limits, one "name = value" each.
	Settings []string
	// Findings are the inferred findings, each naming one URL, in URL
	// order; their text comes from the model and is printed escaped.
	Findings []rules.Finding
	// Sent is the whole send log: every page sent in every run.
	Sent []ContentSent
	// Runs counts the runs in the send log; KeptStatus is the status of
	// the run whose findings are shown ("" when none is kept).
	Runs       int
	KeptStatus string
}

// Input is everything a report is built from.
type Input struct {
	GeneratedAt time.Time
	Tool        Tool
	Crawl       Crawl
	Rubric      *score.Rubric
	Score       score.Result
	Findings    []Finding
	// Overview is the summary section that opens the report.
	Overview Overview
	Inferred *Inferred
	// InferredStored names the provider and model of inferred
	// assessments the crawl file holds when Inferred is nil (the report
	// was asked to leave them out); empty when it holds none.
	InferredStored string
}

// Report is a built report, ready to write.
type Report struct {
	Input
	Blockers  []Entry
	QuickWins []Entry
	Actions   []Entry
	// ByCategory holds the findings in rule-category order.
	ByCategory  []CategoryFindings
	Limitations []string
	Severities  map[rules.Severity]int
}

// Entry is one finding in a prioritised list.
type Entry struct {
	score.Action
	Finding *Finding
}

// CategoryFindings are the findings of one rule category.
type CategoryFindings struct {
	Category rules.Category
	Title    string
	Findings []*Finding
}

// CategoryTitle is a rule category's name for readers.
func CategoryTitle(c rules.Category) string {
	switch c {
	case rules.CategoryResponseLinks:
		return "Response codes and links"
	case rules.CategoryIndexability:
		return "Indexability"
	case rules.CategoryOnPage:
		return "On-page content"
	case rules.CategoryCanonicalsIntl:
		return "Canonicals and international"
	case rules.CategoryImages:
		return "Images"
	case rules.CategorySitemaps:
		return "Sitemaps"
	case rules.CategoryJavaScript:
		return "JavaScript"
	case rules.CategoryStructuredData:
		return "Structured data"
	case rules.CategoryAIAccess:
		return "AI access"
	}
	return string(c)
}

// Build orders the findings and works out the prioritised lists. It
// keeps deterministic findings only.
func Build(in Input) Report {
	fs := make([]Finding, 0, len(in.Findings))
	for _, f := range in.Findings {
		if f.Kind == rules.KindDeterministic {
			fs = append(fs, f)
		}
	}
	slices.SortStableFunc(fs, func(a, b Finding) int {
		if d := b.Severity.Rank() - a.Severity.Rank(); d != 0 {
			return d
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	in.Findings = fs
	rep := Report{Input: in, Severities: map[rules.Severity]int{}}
	byID := map[string]*Finding{}
	items := make([]score.Item, 0, len(fs))
	for i := range rep.Findings {
		f := &rep.Findings[i]
		byID[f.ID] = f
		rep.Severities[f.Severity]++
		items = append(items, score.Item{RuleID: f.ID, Severity: f.Severity, Effort: f.Effort, Impact: f.Impact, URLCount: int64(f.URLCount)})
	}
	for _, a := range score.Prioritise(items, in.Score) {
		e := Entry{Action: a, Finding: byID[a.RuleID]}
		rep.Actions = append(rep.Actions, e)
		switch a.Tier {
		case score.TierBlocker:
			rep.Blockers = append(rep.Blockers, e)
		case score.TierQuickWin:
			rep.QuickWins = append(rep.QuickWins, e)
		}
	}
	for _, c := range rules.Categories() {
		cf := CategoryFindings{Category: c, Title: CategoryTitle(c)}
		for i := range rep.Findings {
			if rep.Findings[i].Category == c {
				cf.Findings = append(cf.Findings, &rep.Findings[i])
			}
		}
		if len(cf.Findings) > 0 {
			rep.ByCategory = append(rep.ByCategory, cf)
		}
	}
	if in.Inferred != nil {
		inf := *in.Inferred
		inf.Findings = slices.Clone(inf.Findings)
		slices.SortStableFunc(inf.Findings, func(a, b rules.Finding) int {
			if c := strings.Compare(firstURL(a), firstURL(b)); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		rep.Inferred = &inf
	}
	rep.Limitations = limitations(in)
	return rep
}

func firstURL(f rules.Finding) string {
	if len(f.URLs) == 0 {
		return ""
	}
	return f.URLs[0]
}

func limitations(in Input) []string {
	c := in.Crawl
	out := []string{
		"The audit is this tool's own diagnostic framework. It reports what a crawl observed and does not predict search rankings, AI citations or how any AI system will use the site.",
		"No robots.txt setting or usage-preference signal guarantees inclusion, exclusion, training behaviour or citation; whether a crawler honours them is up to its operator.",
		"Findings describe what this crawler received from the site at crawl time. Sites can answer automated clients differently from browsers, and pages change.",
		"Thresholds (title length, word count and others) are configurable defaults, not facts. Effort and impact grades are editorial judgements.",
		"Structured data is checked for presence and parsing only, not against schema.org types or search-feature requirements.",
	}
	if c.State != "complete" {
		out = append(out, "The crawl did not finish (state "+c.State+"): pages it did not reach are not in this report, and site-level checks may not have run.")
	}
	if c.MaxURLs > 0 && c.Pages >= int64(c.MaxURLs) {
		out = append(out, "The crawl stopped at its URL limit, so it covers part of the site only.")
	}
	if c.RenderMode == "off" || c.RenderMode == "" {
		out = append(out, "JavaScript rendering was off: checks of rendered content, the accessibility tree and links added by JavaScript were not assessed.")
	} else if c.Rendered == 0 {
		out = append(out, "Rendering was on but no page was rendered successfully, so the checks that need the rendered page were not assessed.")
	}
	if !c.MarkdownProbe {
		out = append(out, "The Markdown negotiation probe was off: served Markdown was not checked.")
	}
	if c.RobotsIgnored {
		out = append(out, "robots.txt was ignored for this crawl at the operator's request, so the crawl fetched URLs that robots.txt may disallow.")
	}
	if !c.CheckImages {
		out = append(out, "Image files were not requested (image checks off), so image size and broken image checks did not run.")
	}
	if !c.CheckExternal {
		out = append(out, "External links were not checked.")
	}
	if c.FindingsIncomplete {
		out = append(out, "A re-run of the rules was interrupted, so the findings are incomplete and no score is shown.")
	}
	return out
}
