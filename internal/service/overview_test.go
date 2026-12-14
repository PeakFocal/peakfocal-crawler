// SPDX-License-Identifier: Apache-2.0

package service

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func ovCond(field string, op query.Op, v any) query.Cond {
	return query.Cond{Field: field, Op: op, Value: v}
}

// The Overview's figures are the row counts of the lists the desktop's
// navigation opens (internal/desktop sections), computed another way.
func TestOverviewAgreesWithTheLists(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	o, err := l.Overview(t.Context(), id)
	require.NoError(t, err)

	html := []query.Cond{ovCond("is_internal", query.OpEq, true), ovCond("content_type", query.OpPrefix, "text/html")}
	filters := []query.Filter{
		{},
		{Conds: html},
		{Conds: []query.Cond{ovCond("is_internal", query.OpEq, false)}},
		{Conds: []query.Cond{ovCond("status_code", query.OpGe, 300), ovCond("status_code", query.OpLt, 400)}},
		{Conds: []query.Cond{ovCond("status_code", query.OpGe, 400), ovCond("status_code", query.OpLt, 500)}},
		{Conds: []query.Cond{ovCond("status_code", query.OpGe, 500)}},
		{Conds: []query.Cond{ovCond("error", query.OpNotNull, nil)}},
		{Conds: append(append([]query.Cond{}, html...), ovCond("indexable", query.OpEq, false))},
		{Conds: append(append([]query.Cond{}, html...), ovCond("indexable", query.OpEq, true))},
		{Conds: []query.Cond{ovCond("is_internal", query.OpEq, true), ovCond("fetched_at", query.OpNotNull, nil)}},
	}
	n, err := l.Counts(t.Context(), id, query.ViewURLs, filters)
	require.NoError(t, err)
	assert.Equal(t, []int64{o.URLs, o.Pages, o.External, o.Redirects, o.ClientErrors, o.ServerErrors, o.FetchErrors, o.NotIndexable, o.Indexable, o.Fetched}, n)
	assert.Equal(t, o.ClientErrors+o.ServerErrors+o.FetchErrors, o.Broken)
	assert.Positive(t, o.Pages)

	var depthPages int64
	for _, d := range o.Depths {
		depthPages += d.Pages
	}
	assert.Equal(t, o.Pages, depthPages, "every HTML page is at one depth")

	// Issues: most severe first, then most URLs; at most five.
	assert.LessOrEqual(t, len(o.Top), 5)
	assert.Equal(t, o.IssueTypes, o.Errors+o.Warnings+o.Notices)
	for i := 1; i < len(o.Top); i++ {
		a, b := o.Top[i-1], o.Top[i]
		assert.True(t, a.Severity.Rank() > b.Severity.Rank() || (a.Severity == b.Severity && a.URLCount >= b.URLCount), "%s before %s", a.RuleID, b.RuleID)
	}
	if assert.NotEmpty(t, o.Top) {
		assert.Equal(t, float64(o.Top[0].URLCount)/float64(o.Fetched), o.Top[0].Share)
		assert.NotEmpty(t, o.Top[0].Title)
	}
	assert.NotEmpty(t, o.EndedAt, "the crawl's own end time, not the time since the file was touched")
}

// The exported report opens with the same figures.
func TestReportOpensWithTheOverview(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	o, err := l.Overview(t.Context(), id)
	require.NoError(t, err)
	dir := t.TempDir()
	md, html := filepath.Join(dir, "r.md"), filepath.Join(dir, "r.html")
	_, err = l.Report(t.Context(), id, ReportRequest{MarkdownPath: md, HTMLPath: html, Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	want := fmt.Sprintf("The crawl found %d URLs", o.URLs)
	assert.Contains(t, readFile(t, md), "## 1. Crawl overview\n\n"+want)
	assert.Contains(t, readFile(t, html), want)
	for _, i := range o.Top {
		assert.Contains(t, readFile(t, md), i.RuleID+": ")
	}
}
