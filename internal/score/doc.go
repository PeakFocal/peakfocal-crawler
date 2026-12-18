// SPDX-License-Identifier: Apache-2.0

package score

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// MethodText explains the scoring method in plain words; docs/RUBRIC.md
// and every report print it.
func (r *Rubric) MethodText() []string {
	pct := func(v float64) string { return strconv.FormatFloat(v*100, 'f', -1, 64) + "%" }
	return []string{
		"The AI Readiness score is this tool's own diagnostic framework. It summarises deterministic checks of the crawl; it does not predict search rankings, AI citations or how any AI system will use the site, and no robots.txt setting guarantees inclusion, exclusion, training behaviour or citation.",
		"Only deterministic findings count. Inferred (LLM) assessments, when enabled, are reported separately and never change the score.",
		"Each rubric check is one rule. A site check earns all its points when its rule has no finding and none when it has one. A share check earns its points times the share of its page population that the rule's finding does not name (for example 10 points, 3 of 30 HTML pages affected: 9 points).",
		"A check that could not run is not assessed, never failed: for example rendering was off, robots.txt was unreachable, no sitemap was read, the site serves no Markdown, the crawl did not finish, or the rule was turned off. Not-assessed checks are listed with the reason and left out of both the earned and the possible points.",
		"A category's score is 100 times its earned points divided by its assessed points, rounded to a whole number. It is shown only when at least " + pct(r.MinCategoryCoverage) + " of the category's points could be assessed.",
		"The overall score is the weighted mean of the shown categories' scores, rounded to a whole number. It is shown only when at least " + pct(r.MinCoverage) + " of all rubric points, weighted by category, could be assessed (the coverage), and never when the stored findings are incomplete.",
		"Findings of rules outside the rubric (titles, descriptions, images, hreflang, duplicates and other technical checks) are counted beside the score, not in it. Rules whose finding may well be intended (NOINDEX, BLOCKED_BY_ROBOTS, CANONICALISED) and the llms.txt notices (evidence that llms.txt affects any system is weak) are technical findings.",
		"The same crawl file and rubric always give the same score: nothing depends on the clock, the network or the order of storage.",
	}
}

// PrioritisationText explains how quick wins, blockers and the action
// list are chosen.
func PrioritisationText() []string {
	return []string{
		"Blockers are findings of severity error: they keep the URLs they name from being crawled, indexed or extracted (broken internal links, 4xx and 5xx answers, redirect loops and redirects to errors).",
		"Quick wins are the other findings whose rule is graded low effort and high impact in the rule catalogue (docs/RULES.md). The grades are this tool's editorial judgement, not facts.",
		"The prioritised action list orders every deterministic finding by tier (blockers, then quick wins, then the rest), then by the estimated score points a fix would regain, then by impact (higher first), effort (lower first), severity (higher first), number of URLs (more first) and rule id. The order is deterministic.",
		"The estimated gain of a score check is its lost points divided by its category's assessed points, times 100, times the category's share of the shown weights. It is an estimate: fixing several findings, or checks becoming assessable, moves the score differently.",
	}
}

// MaxGroupURLs bounds the URLs of one finding read for path grouping.
const MaxGroupURLs = 5000

// GroupingText explains the path-pattern grouping of a finding's URLs.
func GroupingText(bound int) string {
	return fmt.Sprintf("A finding's URLs are grouped by shared path pattern, a stand-in for the page template: the host and the first path segment, with any deeper path shown as /*, a numeric segment as {n}, a single slug-like segment (words joined by hyphens or underscores, any digit, as in /item42 or /12.html, or encoded characters, such as /my-first-post) as /* and a query as ?*. Groups are listed largest first; at most %d URLs of a finding, in URL order, are read for grouping, and the report says when a finding has more.", bound)
}

// WriteMarkdown writes docs/RUBRIC.md. measured names how a rule is
// checked (its scope), for the tables.
func (r *Rubric) WriteMarkdown(w io.Writer, measured func(string) string) error {
	var b strings.Builder
	b.WriteString("# AI Readiness rubric\n\nGenerated from internal/score/rubric.json by `go generate ./internal/score` (or `make rubric-doc`). Do not edit by hand.\n\n")
	fmt.Fprintf(&b, "Rubric version %s (%s). The weights and points below have a rationale for each category. They live in a data file, so they can change without a code change; every report records the rubric version it used.\n", r.Version, r.Date)
	b.WriteString("\n## How the score works\n\n")
	for _, p := range r.MethodText() {
		b.WriteString("- " + p + "\n")
	}
	b.WriteString("\n## Categories and weights\n\n| Category | Weight | What it measures |\n| --- | --- | --- |\n")
	for _, c := range r.Categories {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", c.Title, strconv.FormatFloat(c.Weight, 'f', -1, 64), c.Summary)
	}
	for _, c := range r.Categories {
		fmt.Fprintf(&b, "\n### %s (weight %s)\n\n%s\n\n**Why this weight:** %s\n\n| Rule | Points | Measure | Not assessed when |\n| --- | --- | --- | --- |\n",
			c.Title, strconv.FormatFloat(c.Weight, 'f', -1, 64), c.Summary, c.Rationale)
		for _, k := range c.Checks {
			measure, when := r.describe(k)
			fmt.Fprintf(&b, "| %s (%s) | %s | %s | %s |\n", k.Rule, measured(k.Rule), strconv.FormatFloat(k.Points, 'f', -1, 64), measure, strings.Join(when, "; "))
		}
	}
	b.WriteString("\n## Populations\n\n")
	for _, p := range []string{PopPages, PopHTMLPages, PopIndexable, PopRendered, PopAccessibility, PopMarkdown, PopHTTPS} {
		fmt.Fprintf(&b, "- %s: %s.\n", p, populationDoc(p))
	}
	b.WriteString("\n## Prioritisation\n\n")
	for _, p := range PrioritisationText() {
		b.WriteString("- " + p + "\n")
	}
	b.WriteString("- " + GroupingText(MaxGroupURLs) + "\n")
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write rubric: %w", err)
	}
	return nil
}

// describe returns how a check is measured and when it is not assessed.
func (r *Rubric) describe(k Check) (string, []string) {
	measure := "site: all or nothing"
	var when []string
	if k.Measure == MeasureShare {
		measure = "share of " + strings.ReplaceAll(k.Population, "_", " ")
		when = append(when, populationText(k.Population))
	}
	for _, q := range k.Requires {
		when = append(when, requirementText(q))
	}
	return measure, append(when, "the rule is turned off")
}

// Describe returns how a rubric check is measured and when it is not
// assessed, for the report's methodology section.
func (r *Rubric) Describe(rule string) (string, []string, bool) {
	for _, c := range r.Categories {
		for _, k := range c.Checks {
			if k.Rule == rule {
				m, w := r.describe(k)
				return m, w, true
			}
		}
	}
	return "", nil, false
}

func populationDoc(p string) string {
	switch p {
	case PopPages:
		return "internal URLs fetched, whatever their status (external link checks and image checks excluded)"
	case PopHTMLPages:
		return "internal HTML pages that answered 2xx"
	case PopIndexable:
		return "internal HTML pages that answered 200 and are indexable"
	case PopRendered:
		return "pages the browser rendered successfully"
	case PopAccessibility:
		return "rendered pages whose accessibility tree was checked"
	case PopMarkdown:
		return "pages for which the Markdown probe found a served or declared Markdown version"
	case PopHTTPS:
		return "HTML pages fetched over https and checked for mixed content (crawl files from before schema 5 have none)"
	}
	return p
}
