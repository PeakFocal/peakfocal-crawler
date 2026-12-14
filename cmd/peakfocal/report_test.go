// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func TestReportCommand(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5})
	dir := t.TempDir()
	file := filepath.Join(dir, "site.peakfocal")
	code, _, errOut := runCLI(t, "crawl", site.URL+"/", "-o", file, "--max-depth", "2", "--max-response-bytes", "300000",
		"--max-backoff", "100ms", "--quiet")
	require.Equal(t, exitOK, code, errOut)

	// Default: both formats next to the crawl file; text summary.
	code, out, errOut := runCLI(t, "report", file, "--generated-at", "2026-11-22T12:00:00Z")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "AI Readiness score: ")
	assert.Contains(t, out, "Content extractability")
	md := filepath.Join(dir, "site-report.md")
	html := filepath.Join(dir, "site-report.html")
	first, err := os.ReadFile(md)
	require.NoError(t, err)
	_, err = os.Stat(html)
	require.NoError(t, err)

	// Existing files need --overwrite (a usage problem, exit 2); the same
	// file and time give a byte-identical report.
	code, _, _ = runCLI(t, "report", file)
	assert.Equal(t, exitUsage, code)
	code, _, errOut = runCLI(t, "report", file, "--overwrite", "--generated-at", "2026-11-22T12:00:00Z")
	require.Equal(t, exitOK, code, errOut)
	second, err := os.ReadFile(md)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(second))

	// --json: the score summary and the files written.
	code, out, errOut = runCLI(t, "report", file, "--json", "--format", "md", "-o", filepath.Join(dir, "r.md"))
	require.Equal(t, exitOK, code, errOut)
	var res service.ReportResult
	require.NoError(t, json.Unmarshal([]byte(out), &res), out)
	require.NotNil(t, res.Score.Score)
	assert.Len(t, res.Score.Categories, 4)
	require.Len(t, res.Files, 1)
	assert.Equal(t, service.ExportReportMarkdown, res.Files[0].Format)
	assert.Equal(t, "approved", res.Score.RubricStatus)

	// Usage errors.
	for _, args := range [][]string{
		{"report", file, "--format", "pdf"},
		{"report", file, "--generated-at", "yesterday"},
		{"report"},
		{"report", file, "--rubric", filepath.Join(dir, "missing.json"), "--format", "md", "-o", filepath.Join(dir, "x.md")},
	} {
		code, _, _ := runCLI(t, args...)
		assert.NotEqual(t, exitOK, code, args)
	}
	code, _, _ = runCLI(t, "report", filepath.Join(dir, "missing.peakfocal"))
	assert.NotEqual(t, exitOK, code)

	// The report never replaces the crawl file, even with --overwrite.
	code, _, errOut = runCLI(t, "report", file, "--format", "md", "-o", file, "--overwrite")
	assert.Equal(t, exitUsage, code, errOut)
	code, _, errOut = runCLI(t, "findings", file, "--json")
	require.Equal(t, exitOK, code, "the crawl file is intact: %s", errOut)
}

func TestReportPaths(t *testing.T) {
	for _, c := range []struct{ format, out, file, md, html string }{
		{"both", "", "/c/site.peakfocal", "/c/site-report.md", "/c/site-report.html"},
		{"both", "", "/c/crawl.db", "/c/crawl-report.md", "/c/crawl-report.html"},
		{"both", "/r/audit.HTML", "/c/s.peakfocal", "/r/audit.md", "/r/audit.html"},
		{"both", "/r/audit", "/c/s.peakfocal", "/r/audit.md", "/r/audit.html"},
		{"md", "", "/c/s.peakfocal", "/c/s-report.md", ""},
		{"html", "/r/x.htm", "/c/s.peakfocal", "", "/r/x.htm"},
	} {
		f := reportFlags{format: c.format, out: c.out}
		md, html, err := f.paths(c.file)
		require.NoError(t, err)
		assert.Equal(t, filepath.FromSlash(c.md), filepath.FromSlash(md), c)
		assert.Equal(t, filepath.FromSlash(c.html), filepath.FromSlash(html), c)
	}
	_, _, err := (&reportFlags{format: "pdf"}).paths("/c/s.peakfocal")
	require.Error(t, err)
}
