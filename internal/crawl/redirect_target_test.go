// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// TestRedirectTargetKeepsDepth covers a redirect target at the depth limit.
// A redirect is not a link, so the target of a linked URL has the depth of
// that URL and is not skipped as too deep, which would leave the redirect
// row with no page behind it. A redirect found by a redirect adds one to the
// depth, so the limit still stops a chain that never ends.
func TestRedirectTargetKeepsDepth(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	c := fixtureConfig(site)
	c.StartURL = site.URL + "/redirects/"
	c.Limits.MaxDepth = 1
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))

	// chain-1 is linked, at depth 1; chain-2 is its target.
	row := h.url(t, site.URL+"/redirect/chain-2")
	assert.Equal(t, store.StateDone, row.State)
	assert.Equal(t, 1, row.Depth)
	assert.Equal(t, ViaRedirect, row.DiscoveredVia)
	// chain-3 is the target of a redirect that was itself found by one.
	next := h.url(t, site.URL+"/redirect/chain-3")
	assert.Equal(t, 2, next.Depth)
	assert.Equal(t, store.StateSkipped, next.State)
	require.NotNil(t, next.SkipReason)
	assert.Equal(t, SkipMaxDepth, *next.SkipReason)

	// The redirect rows name the status and title of the URL at the end of
	// their chain: 301 leads to a fetched page; chain-1 and chain-2 lead to
	// /redirect/final, which the depth limit left unfetched; a URL that does
	// not redirect has none.
	target := func(path string) []any {
		r, err := h.st.Query(t.Context(), query.Request{View: query.ViewURLs, Limit: 1,
			Fields: []string{"redirect_target_status", "redirect_target_title"},
			Filter: query.Filter{Conds: []query.Cond{{Field: "url", Op: query.OpEq, Value: site.URL + path}}}})
		require.NoError(t, err, path)
		require.Len(t, r.Rows, 1, path)
		return r.Rows[0]
	}
	got := target("/redirect/301")
	assert.EqualValues(t, 200, got[0])
	assert.NotEmpty(t, got[1], "the title of /about")
	assert.Equal(t, []any{nil, nil}, target("/redirect/chain-1"), "the end of the chain was not fetched")
	assert.Equal(t, []any{nil, nil}, target("/redirect/chain-2"), "the end of the chain was not fetched")
	assert.Equal(t, []any{nil, nil}, target("/about"), "a URL that does not redirect")
}

// TestExternalRedirectTargetIsChecked covers a redirect from an external
// URL. The external URL is checked with HEAD only, but its target is queued
// as a URL of its own, so the redirect row can name where it leads and the
// target's status is stored. A redirect from an image is not followed that
// way: the image is a resource, not a page.
func TestExternalRedirectTargetIsChecked(t *testing.T) {
	var ext atomic.Pointer[string]
	page := func(body string) []byte {
		return []byte(`<!DOCTYPE html><html lang="en"><head><title>Start</title></head><body>` + body + `</body></html>`)
	}
	site := fixturesite.NewServer(t, &fixturesite.Options{
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/x/start" {
					next.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write(page(`<a href="` + *ext.Load() + `/redirect">External redirect</a>`))
			})
		}})
	e := site.ExternalURL
	ext.Store(&e)

	c := fixtureConfig(site)
	c.StartURL = site.URL + "/x/start"
	c.Filters.CheckExternal = true
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))

	src := h.url(t, site.ExternalURL+"/redirect")
	require.NotNil(t, src.StatusCode)
	assert.Equal(t, http.StatusMovedPermanently, *src.StatusCode, "the redirect keeps its own status")
	assert.Equal(t, 1, src.RedirectCount)

	target := h.url(t, site.ExternalURL+"/ok")
	assert.Equal(t, ViaRedirect, target.DiscoveredVia)
	assert.False(t, target.IsInternal)
	assert.Equal(t, store.StateDone, target.State)
	require.NotNil(t, target.StatusCode)
	assert.Equal(t, http.StatusOK, *target.StatusCode)
}
