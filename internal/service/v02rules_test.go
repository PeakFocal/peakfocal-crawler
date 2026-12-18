// SPDX-License-Identifier: Apache-2.0

package service

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

// TestRobotsTxtUnreachableEndToEnd crawls the fixture with a robots.txt
// that answers 503: the file-level rule names the root page, and the
// syntax rule, which needs a readable file, stays silent.
func TestRobotsTxtUnreachableEndToEnd(t *testing.T) {
	hermetic(t)
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20,
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					http.Error(w, "down", http.StatusServiceUnavailable)
					return
				}
				next.ServeHTTP(w, r)
			})
		}})
	l := newLocal(t)
	ctx := t.Context()
	cfg := goldenConfig(site)
	cfg.Limits.MaxDepth = 1
	id, err := l.Start(ctx, StartRequest{Config: cfg, Path: filepath.Join(t.TempDir(), "f.peakfocal")})
	require.NoError(t, err)
	require.Equal(t, StateComplete, waitDone(t, l, id).State)

	got, err := l.Findings(ctx, id, FindingFilter{RuleID: "ROBOTS_TXT_UNREACHABLE"})
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, "error", string(got.Items[0].Severity))
	assert.Contains(t, got.Items[0].Observed, "503")

	syntax, err := l.Findings(ctx, id, FindingFilter{RuleID: "ROBOTS_TXT_SYNTAX"})
	require.NoError(t, err)
	assert.Empty(t, syntax.Items)
}

// TestSitemapCutByFetchLimit serves a valid sitemap larger than the
// crawl's response size limit. The cut is the crawler's, not the file's
// fault: the file is recorded as cut by the fetch limit and neither
// SITEMAP_INVALID nor SITEMAP_EMPTY nor SITEMAP_TOO_MANY_URLS reports it.
func TestSitemapCutByFetchLimit(t *testing.T) {
	hermetic(t)
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20,
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/sitemap_index.xml" {
					var b strings.Builder
					b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
					for range 8000 { // about 500 KB, above the 256 KiB limit of goldenConfig
						b.WriteString("<url><loc>http://" + r.Host + "/about</loc></url>\n")
					}
					b.WriteString("</urlset>")
					w.Header().Set("Content-Type", "application/xml")
					_, _ = io.WriteString(w, b.String())
					return
				}
				next.ServeHTTP(w, r)
			})
		}})
	l := newLocal(t)
	ctx := t.Context()
	cfg := goldenConfig(site)
	cfg.Limits.MaxDepth = 1
	id, err := l.Start(ctx, StartRequest{Config: cfg, Path: filepath.Join(t.TempDir(), "f.peakfocal")})
	require.NoError(t, err)
	require.Equal(t, StateComplete, waitDone(t, l, id).State)

	for _, rule := range []string{"SITEMAP_INVALID", "SITEMAP_EMPTY", "SITEMAP_TOO_MANY_URLS"} {
		got, err := l.Findings(ctx, id, FindingFilter{RuleID: rule})
		require.NoError(t, err, rule)
		for _, f := range got.Items {
			assert.NotContains(t, f.Observed, "sitemap_index.xml", rule)
		}
	}
}
