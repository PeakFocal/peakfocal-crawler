// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func TestFindingsCommand(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5})
	file := filepath.Join(t.TempDir(), "site.peakfocal")
	code, _, errOut := runCLI(t, "crawl", site.URL+"/", "-o", file, "--max-depth", "2", "--max-response-bytes", "300000",
		"--max-backoff", "100ms", "--quiet", "--fail-on", "error")
	require.Equal(t, exitFindings, code, "crawl --fail-on error: the fixture has broken links and 404s: %s", errOut)

	// --json: a window of twelve-field findings, most severe first.
	code, out, errOut := runCLI(t, "findings", file, "--json", "--limit", "1000")
	require.Equal(t, exitOK, code, errOut)
	var all query.Window[service.StoredFinding]
	require.NoError(t, json.Unmarshal([]byte(out), &all), out)
	require.NotEmpty(t, all.Items)
	assert.EqualValues(t, len(all.Items), all.Total)
	assert.Equal(t, service.Severity("error"), all.Items[0].Severity)
	byRule := map[string]service.StoredFinding{}
	for _, f := range all.Items {
		require.NoError(t, f.Check(), f.ID)
		byRule[f.ID] = f
	}
	require.Contains(t, byRule, "CLIENT_ERROR_4XX")

	// Filters and windowing.
	code, out, _ = runCLI(t, "findings", file, "--json", "--severity", "error")
	require.Equal(t, exitOK, code)
	var errs query.Window[service.StoredFinding]
	require.NoError(t, json.Unmarshal([]byte(out), &errs))
	for _, f := range errs.Items {
		assert.Equal(t, service.Severity("error"), f.Severity)
	}
	code, out, _ = runCLI(t, "findings", file, "--json", "--category", "on_page,images", "--limit", "1000")
	require.Equal(t, exitOK, code)
	var cats query.Window[service.StoredFinding]
	require.NoError(t, json.Unmarshal([]byte(out), &cats))
	require.NotEmpty(t, cats.Items)
	for _, f := range cats.Items {
		assert.Contains(t, []service.Category{"on_page", "images"}, f.Category)
	}
	code, out, _ = runCLI(t, "findings", file, "--json", "--url", site.URL+"/status/404")
	require.Equal(t, exitOK, code)
	var byURL query.Window[service.StoredFinding]
	require.NoError(t, json.Unmarshal([]byte(out), &byURL))
	require.NotEmpty(t, byURL.Items)
	code, out, errOut = runCLI(t, "findings", file, "--offset", "1", "--limit", "1")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, "SEVERITY")
	assert.Contains(t, errOut, "use --offset 2")

	// Text and Markdown.
	code, out, _ = runCLI(t, "findings", file, "--rule", "CLIENT_ERROR_4XX")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, "CLIENT_ERROR_4XX")
	code, out, _ = runCLI(t, "findings", file, "--format", "md", "--rule", "CLIENT_ERROR_4XX")
	require.Equal(t, exitOK, code)
	assert.True(t, strings.HasPrefix(out, "# Findings: site.peakfocal"), out)
	assert.Contains(t, out, "## CLIENT_ERROR_4XX: Internal URL answers with a 4xx client error")
	assert.Contains(t, out, "**Fix:**")
	assert.Contains(t, out, "](https://developers.google.com/crawling/docs/troubleshooting/http-status-codes)")
	assert.Contains(t, out, "| URL | Source | Field | Value |")

	// --urls pages one finding's URLs with their evidence.
	fid := strconv.FormatInt(byRule["CLIENT_ERROR_4XX"].FindingID, 10)
	code, out, _ = runCLI(t, "findings", file, "--urls", fid, "--json", "--limit", "1")
	require.Equal(t, exitOK, code)
	var urls query.Window[service.FindingURL]
	require.NoError(t, json.Unmarshal([]byte(out), &urls))
	require.Len(t, urls.Items, 1)
	assert.EqualValues(t, byRule["CLIENT_ERROR_4XX"].URLCount, urls.Total)
	assert.Equal(t, "response", urls.Items[0].Source)
	code, out, _ = runCLI(t, "findings", file, "--urls", fid)
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, site.URL+"/status/404")
	code, out, _ = runCLI(t, "findings", file, "--urls", fid, "--format", "md")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, "## CLIENT_ERROR_4XX: URLs 1 to")

	// The query command has findings views too.
	code, out, _ = runCLI(t, "query", file, "--view", "findings", "--sort", "-severity_rank,rule_id", "--fields", "rule_id,severity,url_count", "--json")
	require.Equal(t, exitOK, code)
	var res query.Result
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	require.NotEmpty(t, res.Rows)
	assert.Equal(t, "error", res.Rows[0][1])
	code, out, _ = runCLI(t, "query", file, "--view", "finding_urls", "--filter", "finding_id="+fid, "--fields", "url,source,observed")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, site.URL+"/status/404")
	assert.Contains(t, out, "answered 404")

	// --fail-on on findings: exit 3 when findings at or above exist.
	code, _, _ = runCLI(t, "findings", file, "--fail-on", "error", "--limit", "1")
	assert.Equal(t, exitFindings, code)
	code, _, _ = runCLI(t, "findings", file, "--fail-on", "notice", "--rule", "NOPE_RULE")
	assert.Equal(t, exitFindings, code, "--fail-on counts every finding, not only the listed ones")

	// --rerun with changed settings, then the settings are kept.
	code, _, errOut = runCLI(t, "findings", file, "--rerun", "--disable", "CLIENT_ERROR_4XX", "--threshold", "LOW_WORD_COUNT.min_words=0")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, errOut, "rules ran again")
	code, out, _ = runCLI(t, "findings", file, "--json", "--rule", "CLIENT_ERROR_4XX")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, `"items":[]`)
	code, _, _ = runCLI(t, "findings", file, "--rerun", "--enable", "CLIENT_ERROR_4XX")
	require.Equal(t, exitOK, code)
	code, out, _ = runCLI(t, "findings", file, "--json", "--rule", "LOW_WORD_COUNT")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, `"items":[]`, "the stored threshold is used again")

	// Usage errors exit 2.
	for _, args := range [][]string{
		{"findings", file, "--severity", "fatal"},
		{"findings", file, "--format", "xml"},
		{"findings", file, "--fail-on", "fatal"},
		{"findings", file, "--urls", "abc"},
		{"findings", file, "--urls", "999999"},
		{"findings", file, "--threshold", "X=1"},
		{"findings", file, "--rerun", "--threshold", "TITLE_TOO_LONG.max_chars"},
		{"findings", file, "--rerun", "--disable", "NOPE"},
		{"findings", file, "--category", "speed"},
		{"findings", file, "--limit", "5000"},
		{"findings", filepath.Join(t.TempDir(), "missing.peakfocal")},
		{"findings"},
	} {
		code, _, errOut := runCLI(t, args...)
		assert.Equal(t, exitUsage, code, "%v: %s", args, errOut)
	}
}

// TestResumeFailOn: resume runs the rules too, so --fail-on can exit 3.
func TestResumeFailOn(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 3})
	dir := t.TempDir()
	file := filepath.Join(dir, "r.peakfocal")
	list := func(name, u string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte(u+"\n"), 0o600))
		return p
	}
	code, _, errOut := runCLI(t, "crawl", "--list", list("bad.txt", site.URL+"/status/404"), "-o", file, "--quiet", "--fail-on", "error")
	require.Equal(t, exitFindings, code, errOut)
	code, _, errOut = runCLI(t, "resume", file, "--quiet", "--fail-on", "error")
	assert.Equal(t, exitFindings, code, errOut)
	code, _, errOut = runCLI(t, "crawl", "--list", list("ok.txt", site.URL+"/about"), "-o", filepath.Join(dir, "ok.peakfocal"), "--quiet",
		"--fail-on", "error")
	assert.Equal(t, exitOK, code, "a page with only notices passes --fail-on error: %s", errOut)
}
