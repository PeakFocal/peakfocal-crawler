// SPDX-License-Identifier: Apache-2.0

package report

import (
	"fmt"

	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

// MaxTopIssues is how many issues the Overview lists to fix first.
const MaxTopIssues = 5

// DepthCount is the internal HTML pages at one click depth; Depth is -1 for
// every page deeper than the deepest level counted on its own.
type DepthCount struct {
	Depth int   `json:"depth"`
	Pages int64 `json:"pages"`
}

// Issue is one issue type of the Overview's "fix first" list.
type Issue struct {
	FindingID int64          `json:"finding_id"`
	RuleID    string         `json:"rule_id"`
	Title     string         `json:"title"`
	Severity  rules.Severity `json:"severity"`
	URLCount  int64          `json:"url_count"`
	// Share is URLCount over the internal URLs fetched (0 to 1).
	Share float64 `json:"share"`
}

// Overview is the summary a crawl opens on: how much was crawled, how the
// site is working and which issues come first. The desktop's Overview screen
// and the report's first section both read it, so they always agree. It
// holds stored facts only: no clock, no rate and no memory figure.
type Overview struct {
	// StartedAt and EndedAt are the crawl's own times (RFC 3339 UTC, empty
	// when not recorded), from the crawl file: the duration of the crawl,
	// not the time since the file was last touched.
	StartedAt string `json:"started_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
	// URLs is every URL found; External those of other hosts.
	URLs     int64 `json:"urls"`
	External int64 `json:"external"`
	// Fetched is the internal URLs fetched.
	Fetched int64 `json:"fetched"`
	// Pages is the internal HTML pages; Indexable and NotIndexable split them.
	Pages        int64 `json:"pages"`
	Indexable    int64 `json:"indexable"`
	NotIndexable int64 `json:"not_indexable"`
	// Status classes and fetch errors, over every URL.
	Redirects    int64 `json:"redirects"`
	ClientErrors int64 `json:"client_errors"`
	ServerErrors int64 `json:"server_errors"`
	FetchErrors  int64 `json:"fetch_errors"`
	// Broken is ClientErrors + ServerErrors + FetchErrors.
	Broken int64 `json:"broken"`
	// Depths is the pages per click depth.
	Depths []DepthCount `json:"depths"`
	// Issue types by severity (deterministic findings only).
	IssueTypes int64 `json:"issue_types"`
	Errors     int64 `json:"errors"`
	Warnings   int64 `json:"warnings"`
	Notices    int64 `json:"notices"`
	// Top is the issues to fix first: most severe, then most URLs.
	Top []Issue `json:"top"`
}

// IndexableShare is the share of HTML pages that are indexable (0 to 1) and
// false when there are no pages.
func (o Overview) IndexableShare() (float64, bool) {
	if o.Pages <= 0 {
		return 0, false
	}
	return float64(o.Indexable) / float64(o.Pages), true
}

// HealthRow is one line of the site-health table.
type HealthRow struct {
	Label string
	Count int64
}

// HealthRows lists the site-health counts in display order.
func (o Overview) HealthRows() []HealthRow {
	return []HealthRow{
		{"Redirects (3xx)", o.Redirects},
		{"Client errors (4xx)", o.ClientErrors},
		{"Server errors (5xx)", o.ServerErrors},
		{"Fetch errors", o.FetchErrors},
		{"Not indexable", o.NotIndexable},
	}
}

// DepthLabel names a click depth for readers.
func DepthLabel(d int) string {
	if d < 0 {
		return "Deeper"
	}
	return fmt.Sprintf("Depth %d", d)
}

// OverviewText is the summary sentences of the Overview section.
func (r *Report) OverviewText() []string {
	o := r.Overview
	share := "none of those pages could be judged for indexability"
	if s, ok := o.IndexableShare(); ok {
		share = fmt.Sprintf("%d of those %d (%s) are indexable", o.Indexable, o.Pages, pct(s))
	}
	out := []string{
		fmt.Sprintf("The crawl found %s: %s on this site and %s on other sites. It fetched %s, %d of them with the HTML content type; %s.",
			plural(o.URLs, "URL", "URLs"), plural(o.URLs-o.External, "URL", "URLs"), plural(o.External, "URL", "URLs"),
			plural(o.Fetched, "internal URL", "internal URLs"), o.Pages, share),
		fmt.Sprintf("%s could not be fetched or answered with an error (%d client errors, %d server errors, %d fetch errors).",
			plural(o.Broken, "URL", "URLs"), o.ClientErrors, o.ServerErrors, o.FetchErrors),
	}
	if o.IssueTypes > 0 {
		out = append(out, fmt.Sprintf("%s found: %s, %s and %s.", plural(o.IssueTypes, "issue type", "issue types"),
			plural(o.Errors, "error", "errors"), plural(o.Warnings, "warning", "warnings"), plural(o.Notices, "notice", "notices")))
	}
	return out
}
