// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"slices"

	"github.com/PeakFocal/peakfocal-crawler/internal/report"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Overview is the summary a crawl opens on (internal/report.Overview): the
// desktop's Overview screen and the first section of the report read it.
type Overview = report.Overview

// FixPrompt is a prompt for a coding assistant (Claude Code, ChatGPT or
// similar) to paste together with the exported crawl report. It is pure: the
// same crawl gives the same text.
func FixPrompt(st Status, o Overview) string {
	return report.FixPrompt(report.PromptInput{Site: st.StartURL, CrawledAt: o.EndedAt, Overview: o})
}

// Overview implements Reports: the summary of a crawl, from the crawl file
// alone. It works while the crawl runs; the figures are those stored so far.
func (l *Local) Overview(ctx context.Context, id CrawlID) (Overview, error) {
	h, err := l.get(id)
	if err != nil {
		return Overview{}, err
	}
	cat, err := rules.Default()
	if err != nil {
		return Overview{}, err
	}
	return overview(ctx, h.st, cat)
}

func overview(ctx context.Context, st *store.Store, cat *rules.Catalogue) (Overview, error) {
	c, err := st.OverviewCounts(ctx)
	if err != nil {
		return Overview{}, err
	}
	depths, err := st.Depths(ctx)
	if err != nil {
		return Overview{}, err
	}
	meta, err := st.Meta(ctx)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{
		StartedAt: msTime(meta[store.MetaStartedAt]), EndedAt: msTime(meta[store.MetaEndedAt]),
		URLs: c.URLs, External: c.External, Fetched: c.Fetched, Pages: c.HTML, Indexable: c.Indexable, NotIndexable: c.NotIndexable,
		Redirects: c.Redirects, ClientErrors: c.ClientErrors, ServerErrors: c.ServerErrors, FetchErrors: c.FetchErrors,
		Broken: c.ClientErrors + c.ServerErrors + c.FetchErrors,
		Depths: make([]report.DepthCount, 0, len(depths)), Top: []report.Issue{},
	}
	for _, d := range depths {
		o.Depths = append(o.Depths, report.DepthCount{Depth: d.Depth, Pages: d.Pages})
	}
	rows, _, err := st.Findings(ctx, store.FindingQuery{Kind: string(rules.KindDeterministic), Limit: 1000})
	if err != nil {
		return Overview{}, err
	}
	// The order of the Issues list: most severe, then most URLs.
	slices.SortStableFunc(rows, func(a, b store.FindingRow) int {
		if d := rules.Severity(b.Severity).Rank() - rules.Severity(a.Severity).Rank(); d != 0 {
			return d
		}
		return b.URLCount - a.URLCount
	})
	o.IssueTypes = int64(len(rows))
	for _, r := range rows {
		switch rules.Severity(r.Severity) {
		case rules.SeverityError:
			o.Errors++
		case rules.SeverityWarning:
			o.Warnings++
		case rules.SeverityNotice:
			o.Notices++
		}
	}
	for _, r := range rows[:min(len(rows), report.MaxTopIssues)] {
		title := deref(r.Title)
		if m, ok := cat.Get(r.RuleID); ok && title == "" {
			title = m.Meta().Title
		}
		is := report.Issue{FindingID: r.ID, RuleID: r.RuleID, Title: title, Severity: rules.Severity(r.Severity), URLCount: int64(r.URLCount)}
		if o.Fetched > 0 {
			is.Share = float64(is.URLCount) / float64(o.Fetched)
		}
		o.Top = append(o.Top, is)
	}
	return o, nil
}
