// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"strings"
)

// Default returns the catalogue of every shipped rule. This file is the
// single list of rules (handoff section 10): add a rule by declaring it
// here with its Meta, its check and positive and negative tests.
//
// Phase 0 ships one rule to prove the contract end to end; Phase 2 adds
// the first 40 and Phase 4 brings the total to about 60.
func Default() (*Catalogue, error) {
	return NewCatalogue(
		titleMissing{},
	)
}

// googleTitleLinks is Google Search Central's guidance on title links.
func googleTitleLinks() Link {
	return Link{
		Title: "Google Search Central: Influencing title links in Google Search",
		URL:   "https://developers.google.com/search/docs/appearance/title-link",
	}
}

// titleMissing fires when an HTML page has no title element or only an
// empty one.
type titleMissing struct{}

func (titleMissing) Meta() Meta {
	return Meta{
		ID:        "TITLE_MISSING",
		Title:     "Page has no title or an empty title",
		Category:  CategoryOnPage,
		Severity:  SeverityWarning,
		Kind:      KindDeterministic,
		Scope:     ScopePage,
		Rationale: []Link{googleTitleLinks()},
		Why:       "Google recommends that every page has a title in the <title> element; it is a main source of the title link shown in search results.",
		Fix:       "Add one <title> element in <head> with a concise, descriptive title for this page.",
		Validate:  "Re-crawl: the page has a non-empty <title> in the raw HTML.",
	}
}

func (r titleMissing) CheckPage(_ context.Context, in PageInput, _ Params) []Hit {
	if !in.IsHTML() {
		return nil
	}
	for _, t := range in.Raw.Titles {
		if strings.TrimSpace(t) != "" {
			return nil
		}
	}
	observed := "The page has no <title> element."
	value := "(none)"
	if len(in.Raw.Titles) > 0 {
		observed = "The page's <title> element is empty."
		value = `""`
	}
	return []Hit{{URL: in.URL, Observed: observed, Evidence: []Evidence{{URL: in.URL, Source: EvidenceRaw, Field: "title", Value: value}}}}
}
