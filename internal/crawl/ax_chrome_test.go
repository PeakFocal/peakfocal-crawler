// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package crawl

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

// TestRenderedAccessibilityChecks renders the fixture's controls page in
// a real browser and checks the G7 counts: one unnamed button, one
// unlabelled text field and one click handler on a div.
func TestRenderedAccessibilityChecks(t *testing.T) {
	site := fastSite(t, 0)
	c := fixtureConfig(site)
	c.Mode, c.URLs = config.ModeList, []string{site.URL + "/a11y/controls"}
	c.Render.Mode = config.RenderAll
	h := chromeHarness(t, c, netpolicy.Options{})
	require.Equal(t, Completed, h.run(t, t.Context()))
	a := h.agent(t, site.URL+"/a11y/controls")
	require.True(t, a.AXChecked, "the browser returned a tree")
	assert.Equal(t, 1, *a.AXUnnamed, s(a.AXIssues))
	assert.Equal(t, 1, *a.AXUnlabelled, s(a.AXIssues))
	assert.Equal(t, 1, *a.AXClick, s(a.AXIssues))
	assert.Contains(t, s(a.AXIssues), `"tag":"DIV"`)
	assert.Positive(t, *a.TokensRenderedText)
}
