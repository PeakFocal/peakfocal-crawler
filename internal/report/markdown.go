// SPDX-License-Identifier: Apache-2.0

package report

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/score"
)

var mdEscaper = strings.NewReplacer("\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]",
	"<", "&lt;", ">", "&gt;", "|", "\\|", "#", "\\#", "\n", " ", "\r", " ")

// MarkdownText escapes text for Markdown prose, so crawled or rule text
// cannot become markup.
func MarkdownText(s string) string { return mdEscaper.Replace(s) }

// ModelText escapes text written by a language model for Markdown prose:
// MarkdownText, and "://" and "www." broken so a URL the model repeats
// from a page never becomes an autolink.
func ModelText(s string) string {
	return strings.NewReplacer("://", ":\\/\\/", "www.", "www\\.").Replace(MarkdownText(s))
}

// MarkdownCode prints crawled text (a URL, an observation, an evidence
// value) as an inline code span, so it can never become Markdown markup,
// a live link or a mention; "(none)" when blank.
func MarkdownCode(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(none)"
	}
	return "`" + strings.NewReplacer("`", "'", "\n", " ", "\r", " ").Replace(s) + "`"
}

// MarkdownCell is MarkdownCode for a table cell: GitHub splits cells on a
// pipe even inside a code span unless it is escaped.
func MarkdownCell(s string) string {
	return strings.ReplaceAll(MarkdownCode(s), "|", "\\|")
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func pct(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }

// ScoreText is the score line for readers.
func (r *Report) ScoreText() string {
	if r.Score.Score == nil {
		return "not shown: " + r.Score.Withheld
	}
	return strconv.Itoa(*r.Score.Score) + " / 100"
}

// CategoryScoreText is a category's score for readers.
func CategoryScoreText(c score.CategoryResult) string {
	if c.Score == nil {
		return "not shown (" + c.Withheld + ")"
	}
	return strconv.Itoa(*c.Score)
}

// RubricLine names the rubric version and status.
func (r *Report) RubricLine() string {
	s := "rubric version " + r.Score.RubricVersion + " (" + r.Score.RubricSource + ")"
	if r.Rubric != nil && r.Rubric.StatusNote != "" {
		s += ", " + r.Rubric.StatusNote
	}
	return s
}

// SummaryText is the plain-language summary paragraph.
func (r *Report) SummaryText() []string {
	c := r.Crawl
	total := len(r.Findings)
	out := []string{
		fmt.Sprintf("This crawl fetched %s, %d of them HTML pages that answered successfully. It produced %s: %s, %s and %s.",
			plural(c.Pages, "internal URL", "internal URLs"), c.HTMLPages, plural(int64(total), "finding", "findings"),
			plural(int64(r.Severities[rules.SeverityError]), "error", "errors"), plural(int64(r.Severities[rules.SeverityWarning]), "warning", "warnings"),
			plural(int64(r.Severities[rules.SeverityNotice]), "notice", "notices")),
		fmt.Sprintf("The AI Readiness score summarises four areas: whether AI crawlers may fetch the site, whether its content can be extracted as text, whether it carries structured data, and whether its pages can be found through internal links and sitemaps. %s (titles, descriptions, images, hreflang and similar) %s counted beside the score and do not change it.",
			plural(int64(r.Score.Technical.Findings), "technical finding", "technical findings"), map[bool]string{true: "is", false: "are"}[r.Score.Technical.Findings == 1]),
		"Start with the blockers (section 4), then the quick wins (section 3). Every finding says why it matters, how to fix it and how to confirm the fix with a new crawl.",
		"The score is this tool's own diagnostic framework. It predicts neither search rankings nor AI citations.",
	}
	return out
}

// RuleTitle returns a rule's title from the catalogue.
func RuleTitle(id string) string {
	cat, err := rules.Default()
	if err != nil {
		return id
	}
	if r, ok := cat.Get(id); ok {
		return r.Meta().Title
	}
	return id
}

// StatusText is a check status for readers.
func StatusText(s string) string {
	switch s {
	case score.StatusPassed:
		return "passed"
	case score.StatusPartial:
		return "partly passed"
	case score.StatusFailed:
		return "failed"
	case score.StatusNotAssessed:
		return "not assessed"
	}
	return s
}

// TierText is a tier for readers.
func TierText(t string) string {
	switch t {
	case score.TierBlocker:
		return "blocker"
	case score.TierQuickWin:
		return "quick win"
	}
	return "other"
}

// GainText is an estimated gain for readers.
func GainText(a score.Action) string {
	switch {
	case !a.InScore:
		return "technical (not in the score)"
	case a.Gain <= 0:
		return "none shown"
	case a.Gain < 0.05:
		return "under 0.1 points"
	}
	return "about +" + strconv.FormatFloat(math.Round(a.Gain*10)/10, 'f', -1, 64) + " points"
}

// CheckNote says how much of a check's population a finding names, or
// why the check was not assessed.
func CheckNote(ck score.CheckResult) string {
	switch {
	case ck.Population > 0:
		return fmt.Sprintf("%d of %d pages affected", min(ck.Affected, ck.Population), ck.Population)
	case ck.Status != score.StatusNotAssessed && ck.Affected == 1:
		return "1 URL affected"
	case ck.Status != score.StatusNotAssessed && ck.Affected > 0:
		return fmt.Sprintf("%d URLs affected", ck.Affected)
	case ck.Status == score.StatusPassed:
		return "no finding"
	}
	return ck.Reason
}

// CountsToward names where a finding counts.
func (r *Report) CountsToward(f *Finding) string {
	if f.ScoreCategory == "" {
		return "technical finding (not in the score)"
	}
	for _, c := range r.Score.Categories {
		if c.ID == f.ScoreCategory {
			return "AI Readiness score, " + c.Title
		}
	}
	return f.ScoreCategory
}

// ConfigRows lists the crawl configuration for section 8.
func (r *Report) ConfigRows() [][2]string {
	c := r.Crawl
	robots := "respected"
	if c.RobotsIgnored {
		robots = "ignored at the operator's request (" + c.RobotsMode + ")"
	}
	onoff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	limit := func(n int) string {
		if n <= 0 {
			return "none"
		}
		return strconv.Itoa(n)
	}
	rows := [][2]string{
		{"Start URL", c.StartURL}, {"Mode", c.Mode}, {"Scope", c.Scope}, {"Crawl state", c.State},
		{"robots.txt", robots}, {"robots.txt of the start site", orNone(c.RobotsTxt)},
		{"JavaScript rendering", c.RenderMode}, {"User agent", c.UserAgent}, {"Network policy", c.NetworkPolicy},
		{"URL limit", limit(c.MaxURLs)}, {"Depth limit", limit(c.MaxDepth)},
		{"Markdown negotiation probe", onoff(c.MarkdownProbe)}, {"llms.txt check", onoff(c.LLMsTxt)},
		{"Image checks", onoff(c.CheckImages)}, {"External link checks", onoff(c.CheckExternal)},
		{"Sitemap URLs read", strconv.FormatInt(c.SitemapURLs, 10)},
		{"Pages fetched", strconv.FormatInt(c.Pages, 10)}, {"HTML pages (2xx)", strconv.FormatInt(c.HTMLPages, 10)},
		{"Pages rendered", strconv.FormatInt(c.Rendered, 10)}, {"URLs failed", strconv.FormatInt(c.Failed, 10)},
		{"URLs skipped", strconv.FormatInt(c.Skipped, 10)},
		{"Rules turned off", orNone(strings.Join(c.Disabled, ", "))}, {"Threshold overrides", orNone(strings.Join(c.Thresholds, "; "))},
	}
	return rows
}

// TimeRows lists the tool versions and timestamps for section 8.
func (r *Report) TimeRows() [][2]string {
	gen := "(not recorded)"
	if !r.GeneratedAt.IsZero() {
		gen = r.GeneratedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	tool := r.Tool.Name + " " + r.Tool.Version
	if r.Tool.Commit != "" {
		tool += " (commit " + r.Tool.Commit + ")"
	}
	return [][2]string{
		{"Report generated by", tool}, {"Report generated at", gen},
		{"Crawled by", orNone(r.Crawl.CrawledBy)}, {"Crawl file created", orNone(r.Crawl.CreatedAt)},
		{"Crawl started", orNone(r.Crawl.StartedAt)}, {"Crawl ended", orNone(r.Crawl.EndedAt)},
		{"Rubric", r.RubricLine()},
	}
}

// RobotsRecord states whether robots.txt was respected (C4).
func (r *Report) RobotsRecord() string {
	if r.Crawl.RobotsIgnored {
		return "robots.txt was IGNORED for this crawl: the operator chose the robots mode \"" + r.Crawl.RobotsMode + "\", so the crawler fetched URLs that robots.txt may disallow. Findings that depend on robots.txt blocks were not raised."
	}
	return "robots.txt was respected: the crawler did not fetch URLs that robots.txt disallows for its user agent."
}

// LLMRecord states which page content was sent to which LLM provider.
func (r *Report) LLMRecord() []string {
	if r.Inferred == nil {
		if r.InferredStored != "" {
			return []string{"No part of this report comes from an LLM. " + InferredOmittedText(r.InferredStored)}
		}
		return []string{"No page content was sent to any LLM provider: inferred assessments were not enabled for this report, and no part of it comes from an LLM."}
	}
	inf := r.Inferred
	out := []string{fmt.Sprintf("Inferred assessments (section 6) used provider %s, model %s, prompt version %s.", inf.Provider, inf.Model, inf.PromptVersion)}
	if len(inf.Sent) == 0 {
		out = append(out, "No page content was sent.")
	} else {
		var providers []string
		for _, s := range inf.Sent {
			if !slices.Contains(providers, s.Provider) {
				providers = append(providers, s.Provider)
			}
		}
		slices.Sort(providers)
		out = append(out, fmt.Sprintf("Page content sent to %s: the main-content Markdown, URL and title of a page, %s in %s, each listed in section 5 with the SHA-256 of the exact request. Nothing else from the crawl was sent, and the API key is never stored in the crawl file or in this report.",
			strings.Join(providers, ", "), plural(int64(len(inf.Sent)), "page request", "page requests"), plural(int64(max(inf.Runs, 1)), "run", "runs")))
	}
	out = append(out, "The score and every other section are computed from deterministic checks only; the inferred assessments never change them.")
	return out
}

// InferredOmittedText says that the crawl file records inferred
// assessments this report leaves out; by describes the send log.
func InferredOmittedText(by string) string {
	return "The crawl file records " + by + ". This report leaves those inferred (LLM) assessments and the record of what was sent out; generate the report with the option to include assessments to show them. They never change the score."
}

// InferredIntro introduces the inferred section.
func InferredIntro(inf *Inferred) string {
	return fmt.Sprintf("Inferred by a language model: provider %s, model %s, prompt version %s, run from %s to %s. "+
		"These assessments are opinions, not crawl facts. They are reported apart from the findings, never change the score, can differ between runs and models, "+
		"and each one quotes the passages of the page text it relied on (quotes that were not a verbatim part of the text sent were discarded).",
		inf.Provider, inf.Model, inf.PromptVersion, orNone(inf.StartedAt), orNone(inf.EndedAt))
}

// KeptText says which run the assessments shown come from when that is
// worth saying: none kept, or a run that did not complete.
func KeptText(inf *Inferred) string {
	switch {
	case inf.KeptStatus == "" && inf.Runs > 0:
		return "No run kept an assessment; the table below still lists every page that was sent."
	case inf.KeptStatus != "" && inf.KeptStatus != "complete":
		return "The assessments shown come from a run that was " + inf.KeptStatus + " before it reached every planned page."
	}
	return ""
}

// ConfidenceText prints an inferred finding's confidence.
func ConfidenceText(c *float64) string {
	if c == nil {
		return "(none)"
	}
	return strconv.FormatFloat(*c, 'f', 2, 64)
}

func writeInferred(b *strings.Builder, inf *Inferred) {
	p := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	p("%s\n", MarkdownText(InferredIntro(inf)))
	if s := KeptText(inf); s != "" {
		p("\n%s\n", MarkdownText(s))
	}
	if len(inf.Settings) > 0 {
		p("\nLimits: %s.\n", MarkdownText(strings.Join(inf.Settings, ", ")))
	}
	p("\n### Assessments\n\n")
	if len(inf.Findings) == 0 {
		p("No assessment was kept.\n")
	}
	for _, f := range inf.Findings {
		p("- %s on %s (%s, confidence %s): %s\n", MarkdownText(f.ID), MarkdownCode(firstURL(f)), f.Severity, ConfidenceText(f.Confidence), ModelText(f.Observed))
		for _, e := range f.Evidence {
			p("  - Passage: %s\n", MarkdownCode(e.Value))
		}
		p("  - Suggested change: %s\n", ModelText(f.Fix))
		if len(f.Rule.Rationale) > 0 {
			links := make([]string, len(f.Rule.Rationale))
			for i, l := range f.Rule.Rationale {
				links[i] = "[" + MarkdownText(l.Title) + "](" + l.URL + ")"
			}
			p("  - Criteria: %s\n", strings.Join(links, "; "))
		}
	}
	p("\n### Content sent to the provider\n\n")
	if len(inf.Sent) == 0 {
		p("No page content was sent.\n")
		return
	}
	p("| Run | Provider | URL | Content sent | Input SHA-256 | Sent at | Model | Outcome |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, s := range inf.Sent {
		p("| %s | %s | %s | %s | %s | %s | %s | %s |\n", MarkdownText(s.Run), MarkdownText(s.Provider), MarkdownCell(s.URL), MarkdownText(s.What),
			MarkdownCell(s.InputHash), MarkdownText(orNone(s.SentAt)), MarkdownCell(s.Model), MarkdownText(s.Outcome))
	}
}

// plural writes a count with the singular or plural noun.
func plural(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.FormatInt(n, 10) + " " + many
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(none)"
	}
	return s
}

// WriteMarkdown writes the report as Markdown.
func WriteMarkdown(w io.Writer, r *Report) error {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	p("# Crawl report: %s\n\n", MarkdownCode(r.Crawl.Name))
	p("Site: %s. Generated at %s by %s %s.\n", MarkdownCode(r.Crawl.StartURL), r.TimeRows()[1][1], MarkdownText(r.Tool.Name), MarkdownText(r.Tool.Version))

	p("\n## 1. Crawl overview\n\n")
	for _, s := range r.OverviewText() {
		p("%s\n\n", MarkdownText(s))
	}
	p("| Site health | URLs |\n| --- | --- |\n")
	for _, h := range r.Overview.HealthRows() {
		p("| %s | %d |\n", MarkdownText(h.Label), h.Count)
	}
	p("\n### Fix first\n\n")
	if len(r.Overview.Top) == 0 {
		p("No issues were found.\n")
	} else {
		p("| Severity | Issue | URLs | Share of pages fetched |\n| --- | --- | --- | --- |\n")
		for _, i := range r.Overview.Top {
			p("| %s | %s: %s | %d | %s |\n", i.Severity, i.RuleID, MarkdownText(i.Title), i.URLCount, pct(i.Share))
		}
		p("\nThe full list is in sections 3 to 7.\n")
	}
	p("\n### Pages by click depth\n\n")
	if len(r.Overview.Depths) == 0 {
		p("No HTML page has a depth yet.\n")
	} else {
		p("| Depth | Pages |\n| --- | --- |\n")
		for _, d := range r.Overview.Depths {
			p("| %s | %d |\n", DepthLabel(d.Depth), d.Pages)
		}
	}

	p("\n## 2. Summary and AI Readiness score\n\n**AI Readiness score: %s**\n\n", MarkdownText(r.ScoreText()))
	p("Coverage: %s of the rubric's weighted checks could be assessed. Scored with %s.\n\n", pct(r.Score.Coverage), MarkdownText(r.RubricLine()))
	for _, s := range r.SummaryText() {
		p("%s\n\n", MarkdownText(s))
	}
	p("| Category | Weight | Score | Checks assessed | Coverage |\n| --- | --- | --- | --- | --- |\n")
	for _, c := range r.Score.Categories {
		p("| %s | %s | %s | %d of %d | %s |\n", MarkdownText(c.Title), num(c.Weight), MarkdownText(CategoryScoreText(c)), c.Assessed, len(c.Checks), pct(c.Coverage))
	}
	t := r.Score.Technical
	p("\nTechnical findings (not in the score): %d (%d errors, %d warnings, %d notices).\n", t.Findings, t.Errors, t.Warnings, t.Notices)
	p("\n### Checks not assessed\n\n")
	if len(r.Score.NotAssessed) == 0 {
		p("Every check of the rubric could be assessed.\n")
	} else {
		p("These checks could not run on this crawl. They count as not assessed, not as failed, and are left out of the score.\n\n| Check | Category | Why it was not assessed |\n| --- | --- | --- |\n")
		for _, ck := range r.Score.NotAssessed {
			p("| %s: %s | %s | %s |\n", ck.Rule, MarkdownText(RuleTitle(ck.Rule)), MarkdownText(categoryTitle(r, ck.Category)), MarkdownText(ck.Reason))
		}
	}

	p("\n## 3. Quick wins\n\n")
	writeEntries(&b, r.QuickWins, "No quick wins: no finding of this crawl is graded low effort and high impact.")
	p("\n## 4. Blockers\n\n")
	writeEntries(&b, r.Blockers, "No blockers: no finding of this crawl has severity error.")

	p("\n## 5. Findings by category\n")
	if len(r.ByCategory) == 0 {
		p("\nNo findings.\n")
	}
	for _, cf := range r.ByCategory {
		p("\n### %s\n", MarkdownText(cf.Title))
		for _, f := range cf.Findings {
			writeFinding(&b, r, f)
		}
	}

	p("\n## 6. Inferred assessments\n\n")
	switch {
	case r.Inferred == nil && r.InferredStored != "":
		p("%s\n", MarkdownText(InferredOmittedText(r.InferredStored)))
	case r.Inferred == nil:
		p("Not enabled. Inferred (LLM) assessments are optional, off by default and need the operator's own API key; none was configured for this report, so no page content was sent to any LLM provider. They never change the score.\n")
	default:
		writeInferred(&b, r.Inferred)
	}

	p("\n## 7. Prioritised action list\n\n")
	if len(r.Actions) == 0 {
		p("Nothing to do: the crawl produced no findings.\n")
	} else {
		p("| # | Priority | Finding | URLs | Estimated score gain | Effort | Impact |\n| --- | --- | --- | --- | --- | --- | --- |\n")
		for i, a := range r.Actions {
			p("| %d | %s | %s: %s | %d | %s | %s | %s |\n", i+1, TierText(a.Tier), a.RuleID, MarkdownText(a.Finding.Title), a.URLCount, GainText(a.Action), a.Effort, a.Impact)
		}
	}

	p("\n## 8. Methodology and limitations\n\n### How the score works\n\n")
	if r.Rubric != nil {
		for _, s := range r.Rubric.MethodText() {
			p("- %s\n", MarkdownText(s))
		}
	}
	p("\n### Rubric and results for this crawl\n")
	for i, c := range r.Score.Categories {
		w := ""
		if r.Rubric != nil && i < len(r.Rubric.Categories) {
			w = r.Rubric.Categories[i].Rationale
		}
		p("\n#### %s (weight %s): %s\n\n%s\n\n| Check | Points | Earned | Result | Note |\n| --- | --- | --- | --- | --- |\n", MarkdownText(c.Title), num(c.Weight), MarkdownText(CategoryScoreText(c)), MarkdownText(w))
		for _, ck := range c.Checks {
			p("| %s | %s | %s | %s | %s |\n", ck.Rule, num(ck.Points), num(ck.Earned), StatusText(ck.Status), MarkdownText(CheckNote(ck)))
		}
	}
	p("\n### Prioritisation\n\n")
	for _, s := range score.PrioritisationText() {
		p("- %s\n", MarkdownText(s))
	}
	p("- %s\n", MarkdownText(score.GroupingText(score.MaxGroupURLs)))
	p("\n### Crawl configuration\n\n| Setting | Value |\n| --- | --- |\n")
	for _, row := range r.ConfigRows() {
		p("| %s | %s |\n", MarkdownText(row[0]), MarkdownCell(row[1]))
	}
	p("\n### Tool version and timestamps\n\n| Item | Value |\n| --- | --- |\n")
	for _, row := range r.TimeRows() {
		p("| %s | %s |\n", MarkdownText(row[0]), MarkdownCell(row[1]))
	}
	p("\n### robots.txt\n\n%s\n\n### LLM use\n\n", MarkdownText(r.RobotsRecord()))
	for _, s := range r.LLMRecord() {
		p("%s\n", MarkdownText(s))
	}
	p("\n### Limitations\n\n")
	for _, s := range r.Limitations {
		p("- %s\n", MarkdownText(s))
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

func categoryTitle(r *Report, id string) string {
	for _, c := range r.Score.Categories {
		if c.ID == id {
			return c.Title
		}
	}
	return id
}

func writeEntries(b *strings.Builder, es []Entry, none string) {
	if len(es) == 0 {
		b.WriteString(none + "\n")
		return
	}
	for _, e := range es {
		f := e.Finding
		fmt.Fprintf(b, "### %s: %s\n\n", f.ID, MarkdownText(f.Title))
		fmt.Fprintf(b, "- **What we found:** %s\n", MarkdownCode(f.Observed))
		fmt.Fprintf(b, "- **Why it matters:** %s\n", MarkdownText(f.Why))
		fmt.Fprintf(b, "- **Fix:** %s\n", MarkdownText(f.Fix))
		fmt.Fprintf(b, "- **How to confirm:** %s\n", MarkdownText(f.Validate))
		ex := "(none)"
		if len(f.URLs) > 0 {
			ex = MarkdownCode(f.URLs[0])
		}
		fmt.Fprintf(b, "- **URLs affected:** %d, for example %s\n- **Estimated score gain:** %s\n\n", f.URLCount, ex, GainText(e.Action))
	}
}

func writeFinding(b *strings.Builder, r *Report, f *Finding) {
	p := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	p("\n#### %s: %s\n\n", f.ID, MarkdownText(f.Title))
	p("- Severity: %s\n- Counts toward: %s\n- Effort: %s; impact: %s\n- URLs affected: %d\n", f.Severity, MarkdownText(r.CountsToward(f)), f.Effort, f.Impact, f.URLCount)
	if f.Rule.Threshold != "" {
		p("- Threshold (a configurable default): %s\n", MarkdownText(f.Rule.Threshold))
	}
	p("\n**What we found:** %s\n\n**Why it matters:** %s\n\n**Fix:** %s\n\n**How to confirm:** %s\n\n**Based on:**", MarkdownCode(f.Observed), MarkdownText(f.Why), MarkdownText(f.Fix), MarkdownText(f.Validate))
	for _, l := range f.Rule.Rationale {
		p(" [%s](%s)", MarkdownText(l.Title), l.URL)
	}
	p("\n\n**Example URLs:**\n\n")
	for i, u := range f.URLs {
		if i == MaxExampleURLs {
			break
		}
		p("- %s\n", MarkdownCode(u))
	}
	if f.URLCount > len(f.URLs) && len(f.URLs) > 0 {
		p("- and %d more\n", f.URLCount-min(len(f.URLs), MaxExampleURLs))
	}
	if len(f.Evidence) > 0 {
		p("\n| URL | Source | Field | Value |\n| --- | --- | --- | --- |\n")
		for i, e := range f.Evidence {
			if i == MaxEvidence {
				break
			}
			p("| %s | %s | %s | %s |\n", MarkdownCell(e.URL), MarkdownText(e.Source), MarkdownCell(e.Field), MarkdownCell(e.Value))
		}
	}
	if len(f.Groups) > 1 || (len(f.Groups) == 1 && f.Groups[0].Count > 1) {
		p("\n**URLs by path pattern** (Proposed): ")
		var parts []string
		for i, g := range f.Groups {
			if i == MaxGroups {
				parts = append(parts, fmt.Sprintf("%d more patterns", len(f.Groups)-MaxGroups))
				break
			}
			parts = append(parts, fmt.Sprintf("%s (%d)", MarkdownCode(g.Pattern), g.Count))
		}
		p("%s", strings.Join(parts, ", "))
		if f.GroupedURLs < f.URLCount {
			p("; grouped from the first %d of %d URLs", f.GroupedURLs, f.URLCount)
		}
		p(".\n")
	}
}
