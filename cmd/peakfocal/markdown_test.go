// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestMarkdownEscapesCrawledText: text from crawled pages cannot add
// Markdown structure, links, mentions or table columns.
func TestMarkdownEscapesCrawledText(t *testing.T) {
	hostile := "x | y `code` [a](http://evil.test) @someone <img src=x> # h\n- item"
	f := service.StoredFinding{FindingID: 7, Title: "Page has a noindex rule", Finding: service.Finding{ID: "NOINDEX",
		Category: "indexability", Severity: "notice", Kind: "deterministic", URLs: []string{"http://h.test/a|b"}, URLCount: 30,
		Observed: hostile, Why: "w", Fix: "f", Validate: "v"}}
	f.Evidence = []service.Evidence{{URL: "http://h.test/a|b", Source: "raw", Field: "meta_robots", Value: "noindex | googlebot: none"}}
	w := query.Window[service.StoredFinding]{Items: []service.StoredFinding{f}, Total: 1, Limit: 100}
	var b bytes.Buffer
	require.NoError(t, writeFindingsMarkdown(&b, w, service.FindingFilter{}, "c.peakfocal"))
	out := b.String()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "| `http") {
			assert.Equal(t, 5, strings.Count(line, " | ")+2, "four cells: %s", line)
			assert.Contains(t, line, "noindex \\| googlebot: none")
		}
	}
	assert.Contains(t, out, "**Observed:** `x | y 'code' [a](http://evil.test) @someone <img src=x> # h - item`")
	assert.NotContains(t, out, "\n- item")
	assert.Contains(t, out, "--urls 7")
	assert.Contains(t, out, "| `http://h.test/a\\|b` | raw | meta\\_robots | `noindex \\| googlebot: none` |")

	empty := query.Window[service.StoredFinding]{Items: nil, Total: 5, Offset: 100, Limit: 100}
	b.Reset()
	require.NoError(t, writeFindingsMarkdown(&b, empty, service.FindingFilter{}, "c.peakfocal"))
	assert.Contains(t, b.String(), "none at offset 100")
	assert.NotContains(t, b.String(), "101 to 100")
}
