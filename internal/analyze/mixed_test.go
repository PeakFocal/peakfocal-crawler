// SPDX-License-Identifier: Apache-2.0

package analyze_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/crawl"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// TestMixedContent crawls the https fixture host, trusting its
// self-signed certificate through the Go-only TLSRootCAs option, and
// checks MIXED_CONTENT names the page with blockable http subresources
// only, inline and after a re-run.
func TestMixedContent(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 1})
	secure := fixturesite.NewTLSServer(t, site.URL)
	c := config.Default()
	c.StartURL = secure.URL + "/"
	c.Limits.RequestTimeout = config.Duration(5 * time.Second)
	st, err := store.Create(context.Background(), filepath.Join(t.TempDir(), "tls.peakfocal"), store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := crawl.New(crawl.Options{Store: st, Writer: w, Config: c, TLSRootCAs: secure.CertPool()})
	require.NoError(t, err)
	t.Cleanup(func() { eng.Close(); _ = w.Close(); _ = st.Close() })
	require.NoError(t, eng.Seed(t.Context()))
	out, err := eng.Run(t.Context())
	require.NoError(t, err)
	require.Equal(t, crawl.Completed, out)
	cr := &crawled{st: st, w: w, eng: eng, cfg: c, ctx: context.Background()}

	var want []string
	for p, mixed := range fixturesite.TLSPaths() {
		row := cr.url(t, secure.URL+p)
		require.Equal(t, 200, *row.StatusCode, p)
		if mixed {
			want = append(want, p)
		}
	}
	n := int64(len(fixturesite.TLSPaths()))
	pc, err := st.PageCounts(cr.ctx)
	require.NoError(t, err)
	assert.Equal(t, store.PageCounts{Pages: n, HTML: n, Indexable: n, HTTPS: n}, pc, "every page is an indexable https HTML page; none rendered")

	got, ev := cr.findingMap(t)
	assert.Equal(t, want, got["MIXED_CONTENT"])
	assert.Contains(t, ev["MIXED_CONTENT"], "blockable resource(s) over http")
	assert.Contains(t, ev["MIXED_CONTENT "+secure.URL+"/mixed/active"], site.URL+"/static/app.js")
	// The passive page's http image is upgradeable: no finding.
	assert.NotContains(t, got["MIXED_CONTENT"], "/mixed/passive")

	run, err := rules.NewRunner(c.Rules)
	require.NoError(t, err)
	require.NoError(t, run.Rerun(cr.ctx, st, w))
	again, ev2 := cr.findingMap(t)
	assert.Equal(t, got, again)
	assert.Equal(t, ev, ev2)
}

// TestMixedContentNeedsTrust shows the https host is refused without the
// test-only certificate pool: no configuration can trust it.
func TestMixedContentNeedsTrust(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 1})
	secure := fixturesite.NewTLSServer(t, site.URL)
	c := config.Default()
	c.StartURL = secure.URL + "/"
	c.Limits.RequestTimeout = config.Duration(5 * time.Second)
	st, err := store.Create(context.Background(), filepath.Join(t.TempDir(), "tls.peakfocal"), store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	eng, err := crawl.New(crawl.Options{Store: st, Writer: w, Config: c})
	require.NoError(t, err)
	t.Cleanup(func() { eng.Close(); _ = w.Close(); _ = st.Close() })
	require.NoError(t, eng.Seed(t.Context()))
	_, err = eng.Run(t.Context())
	require.NoError(t, err)
	row, err := st.URLByAddress(context.Background(), secure.URL+"/")
	require.NoError(t, err)
	assert.Equal(t, store.StateFailed, row.State)
	require.NotNil(t, row.Error)
	assert.Contains(t, *row.Error, "certificate")
}
