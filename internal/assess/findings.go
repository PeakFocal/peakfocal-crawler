// SPDX-License-Identifier: Apache-2.0

package assess

import (
	"fmt"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

// Rationale pages behind the assessments' criteria, fetched on 22 Nov
// 2026 (docs/DECISIONS.md, Phase 4b). They describe what Google Search
// looks for in content; they are the criteria the prompt asks the model
// to judge, not a claim about how any system ranks or cites a page.
const (
	helpfulURL   = "https://developers.google.com/search/docs/fundamentals/creating-helpful-content"
	helpfulTitle = "Google Search Central: Creating helpful, reliable, people-first content"
	aiFeatures   = "https://developers.google.com/search/docs/appearance/ai-features"
	aiTitle      = "Google Search Central: AI features and your website"
)

// Meta describes an assessment kind as a finding.
type Meta struct {
	Kind      Kind
	RuleID    string
	Title     string
	Why       string
	Validate  string
	Rationale []rules.Link
}

const validateText = "Change the page, crawl it again and run the assessments again. Inferred results can vary between runs and models, so judge the change by the page itself."

// MetaOf returns the finding description of a kind.
func MetaOf(k Kind) Meta {
	ai := rules.Link{Title: aiTitle, URL: aiFeatures}
	switch k {
	case EntityClarity:
		return Meta{Kind: k, RuleID: "INFERRED_ENTITY_CLARITY", Title: "Entity clarity (inferred)",
			Why:       "A page that names who or what it is about, and who published it, is easier for people and for AI systems to understand and attribute correctly.",
			Validate:  validateText,
			Rationale: []rules.Link{{Title: helpfulTitle + " (Who, How and Why)", URL: helpfulURL + "#ask-who-how-why"}, ai}}
	case CitationReadiness:
		return Meta{Kind: k, RuleID: "INFERRED_CITATION_READINESS", Title: "Citation and evidence readiness (inferred)",
			Why:       "Specific, sourced claims (figures with dates, named sources, original data, named authors) can be quoted and attributed accurately; vague claims cannot.",
			Validate:  validateText,
			Rationale: []rules.Link{{Title: helpfulTitle + " (expertise questions)", URL: helpfulURL + "#expertise-questions"}, ai}}
	case ContentUsefulness:
		return Meta{Kind: k, RuleID: "INFERRED_CONTENT_USEFULNESS", Title: "Content usefulness (inferred)",
			Why:       "Main content that substantially answers a person's need, with original information or analysis, is what search systems say they aim to show.",
			Validate:  validateText,
			Rationale: []rules.Link{{Title: helpfulTitle + " (content and quality questions)", URL: helpfulURL + "#content-and-quality-questions"}, ai}}
	}
	return Meta{Kind: k}
}

// Severity maps a rating to a finding severity: weak is a warning,
// adequate and strong are notices. Inferred findings never count in the
// score, and the findings commands list them only when asked.
func Severity(r Rating) rules.Severity {
	if r == RatingWeak {
		return rules.SeverityWarning
	}
	return rules.SeverityNotice
}

// Finding turns an assessment of one URL into an inferred finding.
func (a Assessment) Finding(url string) rules.Finding {
	m := MetaOf(a.Kind)
	conf := a.Confidence
	f := rules.Finding{ID: m.RuleID, Category: rules.CategoryOnPage, Severity: Severity(a.Rating), Kind: rules.KindInferred,
		URLs: []string{url}, URLCount: 1, Observed: fmt.Sprintf("%s rated %s: %s", m.Title, a.Rating, a.Summary),
		Rule: rules.RuleRef{Rationale: m.Rationale}, Why: m.Why, Fix: a.Suggestion, Validate: m.Validate, Confidence: &conf}
	if f.Fix == "" {
		f.Fix = "No change suggested (rated " + string(a.Rating) + ")."
	}
	for _, p := range a.Passages {
		f.Evidence = append(f.Evidence, rules.Evidence{URL: url, Source: EvidenceSource, Field: "passage", Value: p.Quote})
	}
	return f
}

// EvidenceSource is the evidence source of a quoted passage: the
// main-content Markdown sent to the provider.
const EvidenceSource = "markdown"
