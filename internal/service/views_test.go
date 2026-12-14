// SPDX-License-Identifier: Apache-2.0

package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// TestAgentViews reads the agent-native tables through the query views.
func TestAgentViews(t *testing.T) {
	l := newLocal(t)
	id, b := agentCrawl(t, l)
	ctx := t.Context()
	res, err := l.Rows(ctx, id, query.Request{View: query.ViewAgent, Filter: query.Filter{Conds: []query.Cond{
		{Field: "negotiates_markdown", Op: query.OpEq, Value: true}}}, Fields: []string{"url", "served_from", "vary_accept"}, Sort: []query.Sort{{Field: "url"}}})
	require.NoError(t, err)
	var urls []string
	for _, r := range res.Rows {
		u, _ := r[0].(string)
		urls = append(urls, u)
		assert.Equal(t, "negotiated", r[1])
	}
	assert.Contains(t, urls, b+"/markdown/negotiated")
	assert.NotContains(t, urls, b+"/", "the home page serves no Markdown")

	all, err := l.Rows(ctx, id, query.Request{View: query.ViewAgent, CountTotal: true})
	require.NoError(t, err)
	assert.Positive(t, all.Total)
	_, err = l.Rows(ctx, id, query.Request{View: query.ViewAgent, Sort: []query.Sort{{Field: "tokens_markdown"}}})
	require.ErrorIs(t, err, ErrInvalid, "unindexed fields filter but do not sort")

	links, err := l.Rows(ctx, id, query.Request{View: query.ViewLLMsLinks, Fields: []string{"url", "status_code", "url_state"}, Limit: 100})
	require.NoError(t, err)
	require.NotEmpty(t, links.Rows)
	var crawled int
	for _, r := range links.Rows {
		if r[1] != nil {
			crawled++
		}
	}
	assert.Positive(t, crawled, "the crawl fetched the URLs llms.txt lists")
}
