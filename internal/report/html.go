// SPDX-License-Identifier: Apache-2.0

package report

import (
	"fmt"
	"html/template"
	"io"

	"github.com/PeakFocal/peakfocal-crawler/internal/score"
)

// The HTML report is one self-contained file: embedded CSS, no script, no
// font, no image and no external stylesheet. Crawled text goes through
// html/template's escaping and is printed as text (crawled URLs are never
// links); the only links are the rule catalogue's rationale pages.

const reportCSS = `
:root{color-scheme:light;--fg:#1b1f24;--muted:#4a5560;--line:#c9d1d9;--bg:#ffffff;--soft:#f3f5f7;--accent:#0b5cad;--bar:#1f6f43}
*{box-sizing:border-box}
body{margin:0;font:16px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;color:var(--fg);background:var(--bg)}
.skip{position:absolute;left:-9999px}.skip:focus{left:1rem;top:1rem;background:#fff;padding:.5rem;border:2px solid var(--accent)}
header,main,footer{max-width:62rem;margin:0 auto;padding:0 1.25rem}
header{padding-top:1.5rem;border-bottom:1px solid var(--line)}
h1{font-size:1.75rem;margin:.25rem 0 .5rem}h2{font-size:1.4rem;margin-top:2.5rem;border-bottom:1px solid var(--line);padding-bottom:.25rem}
h3{font-size:1.15rem;margin-top:1.75rem}h4{font-size:1.02rem;margin-top:1.5rem}
a{color:var(--accent)}a:focus{outline:3px solid var(--accent);outline-offset:2px}
code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.9em;background:var(--soft);padding:.05em .3em;border-radius:3px;overflow-wrap:anywhere;word-break:break-word}
table{border-collapse:collapse;width:100%;margin:.75rem 0;font-size:.95rem}
caption{text-align:left;font-weight:600;padding:.25rem 0}
th,td{border:1px solid var(--line);padding:.4rem .5rem;text-align:left;vertical-align:top}
th{background:var(--soft)}
.score{display:flex;align-items:center;gap:1.25rem;margin:1rem 0;padding:1rem;border:2px solid var(--line);border-radius:6px}
.score .value{font-size:2.6rem;font-weight:700}
.bar{height:.75rem;background:var(--soft);border:1px solid var(--line);border-radius:3px;width:12rem}
.bar span{display:block;height:100%;background:var(--bar)}
.note{color:var(--muted)}
.finding{border-left:4px solid var(--line);padding-left:1rem;margin:1rem 0}
.sev-error{border-left-color:#a4161a}.sev-warning{border-left-color:#9a6700}.sev-notice{border-left-color:#57606a}
dl.meta{display:grid;grid-template-columns:max-content 1fr;gap:.2rem 1rem;margin:.5rem 0}dl.meta dt{font-weight:600}dl.meta dd{margin:0}
nav ol{columns:2}
@media print{.skip,nav{display:none}h2{break-before:auto}.finding{break-inside:avoid}}
`

const reportHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>Crawl report: {{.Crawl.Name}}</title>
<style>{{css}}</style>
</head>
<body>
<a class="skip" href="#main">Skip to the report</a>
<header>
<p class="note">{{.Tool.Name}} crawl report</p>
<h1>Crawl report: <code>{{.Crawl.Name}}</code></h1>
<p>Site: <code>{{.Crawl.StartURL}}</code>. Generated at {{index (index .TimeRows 1) 1}} by {{.Tool.Name}} {{.Tool.Version}}.</p>
<nav aria-label="Sections"><ol>
<li><a href="#overview">Crawl overview</a></li><li><a href="#summary">Summary and AI Readiness score</a></li><li><a href="#quick-wins">Quick wins</a></li><li><a href="#blockers">Blockers</a></li>
<li><a href="#findings">Findings by category</a></li><li><a href="#inferred">Inferred assessments</a></li>
<li><a href="#actions">Prioritised action list</a></li><li><a href="#method">Methodology and limitations</a></li>
</ol></nav>
</header>
<main id="main">
<section aria-labelledby="overview">
<h2 id="overview">1. Crawl overview</h2>
{{range .OverviewText}}<p>{{.}}</p>
{{end}}
<table>
<caption>Site health</caption>
<thead><tr><th scope="col">Site health</th><th scope="col">URLs</th></tr></thead>
<tbody>
{{range .Overview.HealthRows}}<tr><th scope="row">{{.Label}}</th><td>{{.Count}}</td></tr>
{{end}}</tbody>
</table>
<h3>Fix first</h3>
{{if .Overview.Top}}<table>
<caption>The most severe issues, with the most URLs first</caption>
<thead><tr><th scope="col">Severity</th><th scope="col">Issue</th><th scope="col">URLs</th><th scope="col">Share of pages fetched</th></tr></thead>
<tbody>
{{range .Overview.Top}}<tr><td>{{.Severity}}</td><td>{{.RuleID}}: {{.Title}}</td><td>{{.URLCount}}</td><td>{{pct .Share}}</td></tr>
{{end}}</tbody>
</table>
<p>The full list is in sections 3 to 7.</p>
{{else}}<p>No issues were found.</p>{{end}}
<h3>Pages by click depth</h3>
{{if .Overview.Depths}}<table>
<caption>Internal HTML pages by click depth</caption>
<thead><tr><th scope="col">Depth</th><th scope="col">Pages</th></tr></thead>
<tbody>
{{range .Overview.Depths}}<tr><th scope="row">{{depthlabel .Depth}}</th><td>{{.Pages}}</td></tr>
{{end}}</tbody>
</table>
{{else}}<p>No HTML page has a depth yet.</p>{{end}}
</section>

<section aria-labelledby="summary">
<h2 id="summary">2. Summary and AI Readiness score</h2>
<div class="score" role="group" aria-label="AI Readiness score">
{{- if .Score.Score}}
<div class="value">{{deref .Score.Score}}<span class="note"> / 100</span></div>
<div class="bar" aria-hidden="true"><span style="width:{{width .Score.Score}}"></span></div>
{{- else}}
<div><strong>Score not shown.</strong> {{.Score.Withheld}}</div>
{{- end}}
<div>AI Readiness score<br><span class="note">Coverage {{pct .Score.Coverage}}; {{.RubricLine}}</span></div>
</div>
{{range .SummaryText}}<p>{{.}}</p>
{{end}}
<table>
<caption>Score by category</caption>
<thead><tr><th scope="col">Category</th><th scope="col">Weight</th><th scope="col">Score</th><th scope="col">Checks assessed</th><th scope="col">Coverage</th></tr></thead>
<tbody>
{{range .Score.Categories}}<tr><th scope="row">{{.Title}}</th><td>{{num .Weight}}</td><td>{{catscore .}}</td><td>{{.Assessed}} of {{len .Checks}}</td><td>{{pct .Coverage}}</td></tr>
{{end}}</tbody>
</table>
<p>Technical findings (not in the score): {{.Score.Technical.Findings}} ({{.Score.Technical.Errors}} errors, {{.Score.Technical.Warnings}} warnings, {{.Score.Technical.Notices}} notices).</p>
<h3>Checks not assessed</h3>
{{if .Score.NotAssessed}}<p>These checks could not run on this crawl. They count as not assessed, not as failed, and are left out of the score.</p>
<table><caption>Checks not assessed</caption>
<thead><tr><th scope="col">Check</th><th scope="col">Category</th><th scope="col">Why it was not assessed</th></tr></thead>
<tbody>
{{range .Score.NotAssessed}}<tr><td>{{.Rule}}: {{title .Rule}}</td><td>{{cattitle .Category}}</td><td>{{.Reason}}</td></tr>
{{end}}</tbody></table>
{{else}}<p>Every check of the rubric could be assessed.</p>{{end}}
</section>

<section aria-labelledby="quick-wins">
<h2 id="quick-wins">3. Quick wins</h2>
{{if .QuickWins}}{{range .QuickWins}}{{template "entry" .}}{{end}}{{else}}<p>No quick wins: no finding of this crawl is graded low effort and high impact.</p>{{end}}
</section>

<section aria-labelledby="blockers">
<h2 id="blockers">4. Blockers</h2>
{{if .Blockers}}{{range .Blockers}}{{template "entry" .}}{{end}}{{else}}<p>No blockers: no finding of this crawl has severity error.</p>{{end}}
</section>

<section aria-labelledby="findings">
<h2 id="findings">5. Findings by category</h2>
{{if not .ByCategory}}<p>No findings.</p>{{end}}
{{range .ByCategory}}<h3>{{.Title}}</h3>
{{range .Findings}}{{template "finding" (pair $ .)}}{{end}}{{end}}
</section>

<section aria-labelledby="inferred">
<h2 id="inferred">6. Inferred assessments</h2>
{{if .Inferred}}{{with .Inferred}}<p>{{inferredintro .}}</p>
{{with kept .}}<p>{{.}}</p>{{end}}
{{if .Settings}}<p>Limits: {{range $i, $s := .Settings}}{{if $i}}, {{end}}{{$s}}{{end}}.</p>{{end}}
<h3>Assessments</h3>
{{if .Findings}}{{range .Findings}}<div class="finding sev-{{.Severity}}">
<h4>{{.ID}} on <code>{{firsturl .}}</code></h4>
<dl class="meta">
<dt>Judgement</dt><dd>{{.Observed}}</dd>
<dt>Severity and confidence</dt><dd>{{.Severity}}, confidence {{confidence .Confidence}}</dd>
{{range .Evidence}}<dt>Passage</dt><dd><code>{{.Value}}</code></dd>
{{end}}<dt>Suggested change</dt><dd>{{.Fix}}</dd>
<dt>Criteria</dt><dd>{{range $i, $l := .Rule.Rationale}}{{if $i}}; {{end}}<a href="{{$l.URL}}">{{$l.Title}}</a>{{end}}</dd>
</dl></div>
{{end}}{{else}}<p>No assessment was kept.</p>{{end}}
<h3>Content sent to the provider</h3>
{{if .Sent}}<table><caption>Page content sent to LLM providers</caption>
<thead><tr><th scope="col">Run</th><th scope="col">Provider</th><th scope="col">URL</th><th scope="col">Content sent</th><th scope="col">Input SHA-256</th><th scope="col">Sent at</th><th scope="col">Model</th><th scope="col">Outcome</th></tr></thead><tbody>
{{range .Sent}}<tr><td>{{.Run}}</td><td>{{.Provider}}</td><td><code>{{.URL}}</code></td><td>{{.What}}</td><td><code>{{.InputHash}}</code></td><td>{{.SentAt}}</td><td><code>{{.Model}}</code></td><td>{{.Outcome}}</td></tr>
{{end}}</tbody></table>{{else}}<p>No page content was sent.</p>{{end}}{{end}}
{{else if .InferredStored}}<p>{{omitted .InferredStored}}</p>
{{else}}<p>Not enabled. Inferred (LLM) assessments are optional, off by default and need the operator's own API key; none was configured for this report, so no page content was sent to any LLM provider. They never change the score.</p>{{end}}
</section>

<section aria-labelledby="actions">
<h2 id="actions">7. Prioritised action list</h2>
{{if .Actions}}<table><caption>Every finding, most urgent first</caption>
<thead><tr><th scope="col">#</th><th scope="col">Priority</th><th scope="col">Finding</th><th scope="col">URLs</th><th scope="col">Estimated score gain</th><th scope="col">Effort</th><th scope="col">Impact</th></tr></thead>
<tbody>
{{range $i, $a := .Actions}}<tr><td>{{inc $i}}</td><td>{{tier $a.Tier}}</td><td>{{$a.RuleID}}: {{$a.Finding.Title}}</td><td>{{$a.URLCount}}</td><td>{{gain $a.Action}}</td><td>{{$a.Effort}}</td><td>{{$a.Impact}}</td></tr>
{{end}}</tbody></table>
{{else}}<p>Nothing to do: the crawl produced no findings.</p>{{end}}
</section>

<section aria-labelledby="method">
<h2 id="method">8. Methodology and limitations</h2>
<h3>How the score works</h3>
<ul>{{range method}}<li>{{.}}</li>{{end}}</ul>
<h3>Rubric and results for this crawl</h3>
{{range $i, $c := .Score.Categories}}<h4>{{$c.Title}} (weight {{num $c.Weight}}): {{catscore $c}}</h4>
<p>{{rationale $i}}</p>
<table><caption>{{$c.Title}}: checks</caption>
<thead><tr><th scope="col">Check</th><th scope="col">Points</th><th scope="col">Earned</th><th scope="col">Result</th><th scope="col">Note</th></tr></thead>
<tbody>
{{range $c.Checks}}<tr><td>{{.Rule}}</td><td>{{num .Points}}</td><td>{{num .Earned}}</td><td>{{status .Status}}</td><td>{{checknote .}}</td></tr>
{{end}}</tbody></table>
{{end}}
<h3>Prioritisation</h3>
<ul>{{range prio}}<li>{{.}}</li>{{end}}<li>{{grouping}}</li></ul>
<h3>Crawl configuration</h3>
<table><caption>Crawl configuration</caption><thead><tr><th scope="col">Setting</th><th scope="col">Value</th></tr></thead><tbody>
{{range .ConfigRows}}<tr><th scope="row">{{index . 0}}</th><td><code>{{index . 1}}</code></td></tr>
{{end}}</tbody></table>
<h3>Tool version and timestamps</h3>
<table><caption>Tool version and timestamps</caption><thead><tr><th scope="col">Item</th><th scope="col">Value</th></tr></thead><tbody>
{{range .TimeRows}}<tr><th scope="row">{{index . 0}}</th><td>{{index . 1}}</td></tr>
{{end}}</tbody></table>
<h3>robots.txt</h3>
<p>{{.RobotsRecord}}</p>
<h3>LLM use</h3>
{{range .LLMRecord}}<p>{{.}}</p>{{end}}
<h3>Limitations</h3>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
</section>
</main>
<footer><p class="note">Generated by {{.Tool.Name}} from the crawl file. The audit is this tool's own diagnostic framework and predicts neither search rankings nor AI citations.</p></footer>
</body>
</html>
{{define "entry"}}<div class="finding sev-{{.Finding.Severity}}">
<h3>{{.Finding.ID}}: {{.Finding.Title}}</h3>
<dl class="meta">
<dt>What we found</dt><dd><code>{{.Finding.Observed}}</code></dd>
<dt>Why it matters</dt><dd>{{.Finding.Why}}</dd>
<dt>Fix</dt><dd>{{.Finding.Fix}}</dd>
<dt>How to confirm</dt><dd>{{.Finding.Validate}}</dd>
<dt>URLs affected</dt><dd>{{.Finding.URLCount}}{{if .Finding.URLs}}, for example <code>{{index .Finding.URLs 0}}</code>{{end}}</dd>
<dt>Estimated score gain</dt><dd>{{gain .Action}}</dd>
</dl></div>
{{end}}
{{define "finding"}}{{$r := .R}}{{with .F}}<div class="finding sev-{{.Severity}}">
<h4 id="rule-{{.ID}}">{{.ID}}: {{.Title}}</h4>
<dl class="meta">
<dt>Severity</dt><dd>{{.Severity}}</dd>
<dt>Counts toward</dt><dd>{{$r.CountsToward .}}</dd>
<dt>Effort and impact</dt><dd>effort {{.Effort}}, impact {{.Impact}}</dd>
<dt>URLs affected</dt><dd>{{.URLCount}}</dd>
{{if .Rule.Threshold}}<dt>Threshold</dt><dd>{{.Rule.Threshold}} (a configurable default)</dd>{{end}}
<dt>What we found</dt><dd><code>{{.Observed}}</code></dd>
<dt>Why it matters</dt><dd>{{.Why}}</dd>
<dt>Fix</dt><dd>{{.Fix}}</dd>
<dt>How to confirm</dt><dd>{{.Validate}}</dd>
<dt>Based on</dt><dd>{{range $i, $l := .Rule.Rationale}}{{if $i}}; {{end}}<a href="{{$l.URL}}">{{$l.Title}}</a>{{end}}</dd>
</dl>
<p><strong>Example URLs</strong></p>
<ul>{{range examples .URLs}}<li><code>{{.}}</code></li>{{end}}{{if more .}}<li>and {{more .}} more</li>{{end}}</ul>
{{if .Evidence}}<table><caption>Evidence for {{.ID}}</caption>
<thead><tr><th scope="col">URL</th><th scope="col">Source</th><th scope="col">Field</th><th scope="col">Value</th></tr></thead><tbody>
{{range evidence .Evidence}}<tr><td><code>{{.URL}}</code></td><td>{{.Source}}</td><td>{{.Field}}</td><td><code>{{.Value}}</code></td></tr>
{{end}}</tbody></table>{{end}}
{{if showgroups .}}<p><strong>URLs by path pattern</strong> (Proposed): {{range $i, $g := groups .Groups}}{{if $i}}, {{end}}<code>{{$g.Pattern}}</code> ({{$g.Count}}){{end}}{{if gt (len .Groups) 10}}, {{sub (len .Groups) 10}} more patterns{{end}}{{if lt .GroupedURLs .URLCount}}; grouped from the first {{.GroupedURLs}} of {{.URLCount}} URLs{{end}}.</p>{{end}}
</div>{{end}}
{{end}}
`

type findingCtx struct {
	R *Report
	F *Finding
}

func clip[T any](xs []T, n int) []T {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func newTemplate(r *Report) (*template.Template, error) {
	funcs := template.FuncMap{
		"css":   func() template.CSS { return template.CSS(reportCSS) }, //nolint:gosec // a constant of this package
		"deref": func(p *int) int { return *p },
		"width": func(p *int) template.CSS {
			return template.CSS(fmt.Sprintf("%d%%", max(0, min(100, *p)))) //nolint:gosec // an integer
		},
		"pct":        pct,
		"depthlabel": DepthLabel,
		"num":        num,
		"catscore":   CategoryScoreText,
		"title":      RuleTitle,
		"cattitle":   func(id string) string { return categoryTitle(r, id) },
		"tier":       TierText,
		"gain":       GainText,
		"status":     StatusText,
		"inc":        func(i int) int { return i + 1 },
		"sub":        func(a, b int) int { return a - b },
		"method": func() []string {
			if r.Rubric == nil {
				return nil
			}
			return r.Rubric.MethodText()
		},
		"prio":     score.PrioritisationText,
		"grouping": func() string { return score.GroupingText(score.MaxGroupURLs) },
		"rationale": func(i int) string {
			if r.Rubric == nil || i >= len(r.Rubric.Categories) {
				return ""
			}
			return r.Rubric.Categories[i].Rationale
		},
		"checknote":     CheckNote,
		"inferredintro": InferredIntro,
		"kept":          KeptText,
		"omitted":       InferredOmittedText,
		"confidence":    ConfidenceText,
		"firsturl":      firstURL,
		"pair":          func(r *Report, f *Finding) findingCtx { return findingCtx{R: r, F: f} },
		"examples":      func(us []string) []string { return clip(us, MaxExampleURLs) },
		"more": func(f *Finding) int {
			if f.URLCount > len(f.URLs) && len(f.URLs) > 0 {
				return f.URLCount - min(len(f.URLs), MaxExampleURLs)
			}
			return 0
		},
		"evidence": func(e []Evidence) []Evidence { return clip(e, MaxEvidence) },
		"groups":   func(g []Group) []Group { return clip(g, MaxGroups) },
		"showgroups": func(f *Finding) bool {
			return len(f.Groups) > 1 || (len(f.Groups) == 1 && f.Groups[0].Count > 1)
		},
	}
	t, err := template.New("report").Funcs(funcs).Parse(reportHTML)
	if err != nil {
		return nil, fmt.Errorf("report template: %w", err)
	}
	return t, nil
}

// WriteHTML writes the report as one self-contained HTML file.
func WriteHTML(w io.Writer, r *Report) error {
	t, err := newTemplate(r)
	if err != nil {
		return err
	}
	if err := t.Execute(w, r); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
