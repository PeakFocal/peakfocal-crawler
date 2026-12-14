// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// TestImageChecks covers D6: with check_images, each image of a page is
// requested with HEAD for its status and size, without counting toward
// max_urls; without it, images are listed but never requested.
func TestImageChecks(t *testing.T) {
	site := fastSite(t, 0)
	gallery := site.URL + "/images/gallery"
	images := func(h *harness) map[string][]any {
		r, err := h.st.Query(t.Context(), query.Request{View: query.ViewImages, Fields: []string{"src", "file_size", "status_code"},
			Filter: where("page_url=" + gallery), Limit: 100})
		require.NoError(t, err)
		out := map[string][]any{}
		for _, row := range r.Rows {
			src, _ := row[0].(string)
			out[src] = row[1:]
		}
		return out
	}

	c := fixtureConfig(site)
	c.StartURL = gallery
	c.Limits.MaxDepth = 1
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	got := images(h)
	require.Contains(t, got, site.URL+"/static/img/logo.png")
	assert.Nil(t, got[site.URL+"/static/img/logo.png"][0], "images are not requested by default")
	assert.Zero(t, site.Hits("/static/img/large.png"))

	c.Filters.CheckImages = true
	c.Limits.MaxURLs = 2 // the gallery and one more page; image checks do not count
	h = newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))
	got = images(h)
	logo := got[site.URL+"/static/img/logo.png"]
	require.NotNil(t, logo[0], "the logo was checked")
	logoSize, _ := logo[0].(int64)
	assert.Positive(t, logoSize)
	assert.Equal(t, int64(200), logo[1])
	assert.Equal(t, int64(404), got[site.URL+"/static/img/missing.png"][1])
	large := got[site.URL+"/static/img/large.png"]
	require.NotNil(t, large[0])
	largeSize, _ := large[0].(int64)
	assert.Greater(t, largeSize, logoSize)
	assert.Equal(t, int64(200), got[site.ExternalURL+"/img/photo.png"][1], "external images are checked for status too")
	row := h.url(t, site.URL+"/static/img/logo.png")
	assert.Equal(t, ViaImage, row.DiscoveredVia)
	assert.Nil(t, row.Title, "an image is not parsed")
	n := h.count(t, query.Request{View: query.ViewURLs, Filter: where("is_internal=true", "state=done", "discovered_via!=image")})
	assert.Equal(t, int64(2), n, "max_urls counted pages only")
}
