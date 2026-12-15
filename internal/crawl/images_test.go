// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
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

// TestHeadForbiddenFallsBackToGet covers status checks against servers and
// bot filters that answer HEAD with 403 while serving the URL to GET: the
// check is repeated with GET, so the stored status is the one a browser
// sees. A URL that is also forbidden (or missing) to GET keeps that status.
func TestHeadForbiddenFallsBackToGet(t *testing.T) {
	heads, gets := map[string]int{}, map[string]int{}
	var mu sync.Mutex
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10,
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				if r.Method == http.MethodHead {
					heads[r.URL.Path]++
				} else {
					gets[r.URL.Path]++
				}
				mu.Unlock()
				switch {
				case r.Method == http.MethodHead && (r.URL.Path == "/static/img/logo.png" || r.URL.Path == "/static/img/missing.png"):
					http.Error(w, "forbidden", http.StatusForbidden)
				case r.Method == http.MethodHead && r.URL.Path == "/static/img/photo.png":
					http.Error(w, "not found", http.StatusNotFound)
				case r.URL.Path == "/static/img/large.png":
					http.Error(w, "forbidden", http.StatusForbidden)
				default:
					next.ServeHTTP(w, r)
				}
			})
		}})
	gallery := site.URL + "/images/gallery"
	c := fixtureConfig(site)
	c.StartURL = gallery
	c.Limits.MaxDepth = 1
	c.Filters.CheckImages = true
	h := newHarness(t, c)
	require.Equal(t, Completed, h.run(t, t.Context()))

	status := func(path string) int64 {
		row := h.url(t, site.URL+path)
		require.NotNil(t, row.StatusCode, path)
		return int64(*row.StatusCode)
	}
	assert.Equal(t, int64(200), status("/static/img/logo.png"), "HEAD 403 then GET 200 reports 200")
	assert.Equal(t, int64(200), status("/static/img/photo.png"), "HEAD 404 then GET 200 reports 200")
	assert.Equal(t, int64(404), status("/static/img/missing.png"), "HEAD 403 then GET 404 reports the GET status")
	assert.Equal(t, int64(403), status("/static/img/large.png"), "403 to GET as well stays 403")
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 1, gets["/static/img/logo.png"], "the fallback used GET")
	assert.Zero(t, heads["/images/gallery"], "pages are fetched with GET, never HEAD")
}

func TestHeadRefused(t *testing.T) {
	for _, s := range []int{http.StatusMethodNotAllowed, http.StatusNotImplemented, http.StatusForbidden, http.StatusNotFound} {
		assert.True(t, headRefused(s), s)
	}
	for _, s := range []int{http.StatusOK, http.StatusMovedPermanently, http.StatusUnauthorized, http.StatusGone, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		assert.False(t, headRefused(s), s)
	}
}
