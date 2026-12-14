// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package render

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

// TestHTTPSThroughTheProxy renders an https page whose scripts come from
// its own host and from a second https host: both go through the proxy's
// CONNECT tunnels once interception approves them.
func TestHTTPSThroughTheProxy(t *testing.T) {
	js := func(code string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte(code))
		}
	}
	second := httptest.NewTLSServer(js(`document.title += " second";`))
	t.Cleanup(second.Close)
	mux := http.NewServeMux()
	mux.HandleFunc("/same.js", js(`document.title += " same";`))
	first := httptest.NewTLSServer(mux)
	t.Cleanup(first.Close)
	body := `<!DOCTYPE html><html><head><title>TLS</title><script src="/same.js"></script><script src="` + second.URL + `/x.js"></script></head><body><h1>TLS page</h1></body></html>`

	p := startPool(t, t.Context(), Options{insecureTLS: true})
	res, err := p.Render(t.Context(), Request{URL: first.URL + "/page", Status: 200,
		Header: http.Header{"Content-Type": {"text/html"}}, Body: []byte(body)})
	require.NoError(t, err)
	require.Equal(t, StatusOK, res.Status, res.Error)
	assert.Contains(t, res.HTML, "<title>TLS same second</title>", "%+v", res.Requests)
	assert.Zero(t, res.FailedRequests, "%+v", res.Requests)
	assert.Zero(t, res.BlockedRequests, "%+v", res.Requests)
}

// TestWorkerRequestsObeyRobots: a dedicated worker's fetch of a path
// robots.txt disallows must not reach the server.
func TestWorkerRequestsObeyRobots(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	allow := func(_ context.Context, u *url.URL) (bool, string) {
		if strings.HasPrefix(u.Path, "/private/") {
			return false, "line 5: Disallow: /private/"
		}
		return true, ""
	}
	p := startPool(t, t.Context(), Options{Allow: allow})
	body := `<!DOCTYPE html><html><head><title>Worker</title></head><body><h1>Worker</h1><script>
var w = new Worker(URL.createObjectURL(new Blob(['fetch("` + site.URL + `/private/tracker.js").then(function(){postMessage("done")}, function(){postMessage("failed")})'], {type: "text/javascript"})));
w.onmessage = function(e){ document.title = "Worker " + e.data; };
</script></body></html>`
	res, err := p.Render(t.Context(), Request{URL: site.URL + "/worker-page", Status: 200,
		Header: http.Header{"Content-Type": {"text/html"}}, Body: []byte(body)})
	require.NoError(t, err)
	require.Equal(t, StatusOK, res.Status, res.Error)
	assert.Zero(t, site.Hits("/private/tracker.js"), "a worker request bypassed robots.txt: %+v", res.Requests)
	assert.Equal(t, 1, res.BlockedRequests, "the worker's request passed interception and robots.txt blocked it")
	assert.Zero(t, site.Hits("/favicon.ico"), "no favicon request per page")
	t.Logf("title %q, requests %+v", between(res.HTML, "<title>", "</title>"), res.Requests)
}

func between(s, a, b string) string {
	_, rest, ok := strings.Cut(s, a)
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(rest, b)
	return v
}
