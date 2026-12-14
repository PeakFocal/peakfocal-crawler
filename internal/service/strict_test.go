// SPDX-License-Identifier: Apache-2.0

package service

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

// TestStrictRefusesTargets: under the strict policy an explicit target
// that is an address literal in a blocked range or a reserved name is
// refused before a crawl file is created; under local it is accepted.
func TestStrictRefusesTargets(t *testing.T) {
	dir := t.TempDir()
	l := New(Options{DataDir: dir, ProfileDir: t.TempDir(), Defaults: config.MCPDefaults})
	ctx := t.Context()
	for _, c := range []struct {
		name string
		set  func(*config.CrawlConfig)
	}{
		{"loopback literal", func(c *config.CrawlConfig) { c.StartURL = "http://127.0.0.1:8080/" }},
		{"localhost", func(c *config.CrawlConfig) { c.StartURL = "http://localhost/" }},
		{"metadata address", func(c *config.CrawlConfig) { c.StartURL = "http://169.254.169.254/latest/" }},
		{"private IPv6", func(c *config.CrawlConfig) { c.StartURL = "http://[fd00::1]/" }},
		{"list with one private URL", func(c *config.CrawlConfig) {
			c.Mode, c.URLs = config.ModeList, []string{"http://public.test/", "http://10.0.0.1/"}
		}},
		{"private sitemap", func(c *config.CrawlConfig) {
			c.Mode, c.SitemapURL = config.ModeSitemap, "http://192.168.1.1/sitemap.xml"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := config.MCPDefaults()
			c.set(&cfg)
			_, err := l.Start(ctx, StartRequest{Config: cfg})
			require.ErrorIs(t, err, ErrInvalid)
			assert.Contains(t, err.Error(), "strict network policy")
		})
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "no crawl file is created for a refused target")

	// Negative cases: a public host name passes the check (its address is
	// checked when the fetcher dials), and the local preset refuses nothing.
	cfg := config.MCPDefaults()
	cfg.StartURL = "http://public.test/"
	require.NoError(t, l.checkTargets(cfg))
	cfg.StartURL, cfg.Network = "http://127.0.0.1:8080/", config.PolicyLocal
	require.NoError(t, l.checkTargets(cfg))
}
