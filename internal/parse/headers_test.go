// SPDX-License-Identifier: Apache-2.0

package parse

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

func TestParseLinkHeader(t *testing.T) {
	got := ParseLinkHeader([]string{
		`<https://a.example/x>; rel="canonical", <https://a.example/es>; rel="alternate"; hreflang="es"`,
		`<https://a.example/y,z>; rel=next; title="a, b; c", <bad`,
		`<https://a.example/m>; rel="alternate preload"; HREFLANG=en-GB; hreflang=ignored-duplicate`,
		"junk without brackets",
	})
	require.Len(t, got, 4)
	assert.Equal(t, LinkValue{URL: "https://a.example/x", Rel: []string{"canonical"}, Params: map[string]string{}}, got[0])
	assert.Equal(t, "es", got[1].Params["hreflang"])
	assert.Equal(t, "https://a.example/y,z", got[2].URL, "commas inside <> belong to the URL")
	assert.Equal(t, "a, b; c", got[2].Params["title"])
	assert.Equal(t, []string{"alternate", "preload"}, got[3].Rel)
	assert.Equal(t, "en-GB", got[3].Params["hreflang"], "the first of duplicate parameters wins")
	assert.Empty(t, ParseLinkHeader(nil))
}

func TestDirectives(t *testing.T) {
	cases := []struct {
		name   string
		robots []RobotsMeta
		xrt    []string
		want   Directives
	}{
		{"none", nil, nil, Directives{}},
		{"meta noindex", []RobotsMeta{{Name: "robots", Content: "noindex"}}, nil, Directives{Noindex: true}},
		{"meta case", []RobotsMeta{{Name: "robots", Content: "NoIndex , NoFollow"}}, nil, Directives{Noindex: true, Nofollow: true}},
		{"meta none", []RobotsMeta{{Name: "robots", Content: "none"}}, nil, Directives{Noindex: true, Nofollow: true}},
		{"index follow", []RobotsMeta{{Name: "robots", Content: "index, follow"}}, nil, Directives{}},
		{"googlebot meta applies", []RobotsMeta{{Name: "googlebot", Content: "noindex"}}, nil, Directives{Noindex: true}},
		{"other bot meta ignored", []RobotsMeta{{Name: "bingbot", Content: "noindex"}}, nil, Directives{}},
		{"header noindex", nil, []string{"noindex"}, Directives{Noindex: true}},
		{"header for googlebot", nil, []string{"googlebot: noindex, nofollow"}, Directives{Noindex: true, Nofollow: true}},
		{"header for other bot", nil, []string{"otherbot: noindex"}, Directives{}},
		{"header unavailable_after is a rule", nil, []string{"unavailable_after: 25 Jun 2010 15:00:00 PST"}, Directives{}},
		{"header and meta combine", []RobotsMeta{{Name: "robots", Content: "noindex"}}, []string{"nofollow"}, Directives{Noindex: true, Nofollow: true}},
	}
	for _, c := range cases {
		p := &PageData{Robots: c.robots, XRobotsTags: c.xrt}
		assert.Equal(t, c.want, p.Directives("googlebot"), c.name)
	}
}

func TestApplyHeadersOnFixture(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	get := func(path string) *PageData {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site.URL+path, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		base, _ := url.Parse(site.URL + path)
		p, err := Parse(t.Context(), resp.Body, base, SourceRaw)
		require.NoError(t, err)
		ApplyHeaders(p, resp.Header, base)
		return p
	}
	p := get("/canonical/header")
	assert.Equal(t, []string{site.URL + "/canonical/target"}, p.HeaderCanonicals)
	assert.Empty(t, p.Canonicals)
	p = get("/canonical/conflict-header")
	assert.Equal(t, []string{site.URL + "/canonical/self"}, p.Canonicals)
	assert.Equal(t, []string{site.URL + "/canonical/target"}, p.HeaderCanonicals)
	p = get("/intl/header")
	assert.Equal(t, []Hreflang{{Lang: "es", Href: site.URL + "/intl/header"}, {Lang: "en", Href: site.URL + "/intl/en/"}}, p.HeaderHreflang)

	assert.Equal(t, Directives{Noindex: true}, get("/noindex/header").Directives("googlebot"))
	assert.Equal(t, Directives{}, get("/noindex/header-other-bot").Directives("googlebot"))
	assert.Equal(t, Directives{Noindex: true, Nofollow: true}, get("/noindex/header-and-meta").Directives("googlebot"))
	assert.Equal(t, Directives{Noindex: true}, get("/noindex/googlebot").Directives("googlebot"))
	assert.Equal(t, Directives{}, get("/noindex/googlebot").Directives())
	assert.Equal(t, Directives{Noindex: true, Nofollow: true}, get("/noindex/none").Directives("googlebot"))
	assert.Equal(t, Directives{}, get("/noindex/index-follow").Directives("googlebot"))
	assert.Equal(t, []string{"otherbot: noindex"}, get("/noindex/header-other-bot").XRobotsTags)
}
