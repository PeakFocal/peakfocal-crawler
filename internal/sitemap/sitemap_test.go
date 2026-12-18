// SPDX-License-Identifier: Apache-2.0

package sitemap

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

func get(t *testing.T, url string) io.Reader {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return bytes.NewReader(b)
}

func TestFixtureSitemaps(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 30, HugeSitemap: true})

	idx, err := Parse(get(t, site.URL+"/sitemap_index.xml"))
	require.NoError(t, err)
	assert.Equal(t, KindIndex, idx.Kind)
	require.Len(t, idx.Sitemaps, 8)
	assert.Equal(t, Ref{Loc: site.URL + "/sitemaps/pages.xml", Lastmod: "2026-11-01"}, idx.Sitemaps[0])

	pages, err := Parse(get(t, site.URL+"/sitemaps/pages.xml"))
	require.NoError(t, err)
	assert.Equal(t, KindURLSet, pages.Kind)
	require.Len(t, pages.URLs, 12)
	assert.Equal(t, URL{Loc: site.URL + "/", Lastmod: "2026-11-01"}, pages.URLs[0])

	blog, err := Parse(get(t, site.URL+"/sitemaps/blog.xml"))
	require.NoError(t, err)
	assert.Equal(t, "not-a-date", blog.URLs[3].Lastmod, "values are kept as written for later checks")

	intl, err := Parse(get(t, site.URL+"/sitemaps/intl.xml"))
	require.NoError(t, err)
	require.Len(t, intl.URLs, 2)
	assert.Equal(t, []Alternate{{Lang: "en", Href: site.URL + "/intl/sitemap-a"}, {Lang: "nl", Href: site.URL + "/intl/sitemap-b"}}, intl.URLs[0].Alternates)

	gen, err := Parse(get(t, site.URL+"/sitemaps/gen.xml.gz"))
	require.NoError(t, err)
	assert.True(t, gen.Gzipped, "gzip detected by magic bytes")
	assert.Len(t, gen.URLs, 30)

	bad, err := Parse(get(t, site.URL+"/sitemaps/malformed.xml"))
	require.Error(t, err)
	assert.Equal(t, []URL{{Loc: site.URL + "/about"}}, bad.URLs, "entries before the error are kept")

	_, err = Parse(get(t, site.URL+"/about"))
	assert.ErrorIs(t, err, ErrNotSitemap)
}

func TestPriorityAndWarnings(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<?xml version="1.0"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
<url><loc> https://a.example/x </loc><priority>0.8</priority><changefreq>daily</changefreq></url>
<url><priority>high</priority><loc>https://a.example/y</loc></url>
<url><lastmod>2026-01-01</lastmod></url>
</urlset>`))
	require.NoError(t, err)
	require.Len(t, doc.URLs, 2)
	assert.Equal(t, "https://a.example/x", doc.URLs[0].Loc, "whitespace trimmed")
	require.NotNil(t, doc.URLs[0].Priority)
	assert.InDelta(t, 0.8, *doc.URLs[0].Priority, 1e-9)
	assert.Equal(t, "daily", doc.URLs[0].Changefreq)
	assert.Nil(t, doc.URLs[1].Priority)
	assert.Len(t, doc.Warnings, 2)

	_, err = Parse(strings.NewReader(""))
	assert.ErrorIs(t, err, ErrNotSitemap)
}

func TestEntryLimit(t *testing.T) {
	var b bytes.Buffer
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for i := range MaxEntries + 5 {
		fmt.Fprintf(&b, "<url><loc>https://a.example/%d</loc></url>", i)
	}
	b.WriteString("</urlset>")
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(b.Bytes())
	_ = zw.Close()
	doc, err := Parse(&gz)
	require.NoError(t, err)
	assert.True(t, doc.Truncated)
	assert.Equal(t, TruncEntries, doc.TruncatedBy)
	assert.Len(t, doc.URLs, MaxEntries)
}

func TestFixtureEmptyAndHugeSitemaps(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 30, HugeSitemap: true})

	empty, err := Parse(get(t, site.URL+"/sitemaps/empty.xml"))
	require.NoError(t, err)
	assert.Equal(t, KindURLSet, empty.Kind)
	assert.Empty(t, empty.URLs)
	assert.False(t, empty.Truncated)

	huge, err := Parse(get(t, site.URL+"/sitemaps/huge.xml.gz"))
	require.NoError(t, err)
	assert.Len(t, huge.URLs, MaxEntries, "the 50,001st entry is cut")
	assert.True(t, huge.Truncated)
	assert.Equal(t, TruncEntries, huge.TruncatedBy)
}
