// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func TestCrawlQueryExport(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 10})
	dir := t.TempDir()
	file := filepath.Join(dir, "site.peakfocal")
	code, out, errOut := runCLI(t, "crawl", site.URL+"/", "-o", file, "--max-depth", "2", "--max-response-bytes", "300000",
		"--max-backoff", "100ms", "--json", "--fail-on", "warning", "--header", "X-Test: 1", "--user-agent", "googlebot-smartphone")
	require.Equal(t, exitFindings, code, "the fixture has warnings and errors, so --fail-on warning exits 3: %s", errOut)
	assert.Contains(t, errOut, "findings at or above the --fail-on severity")
	var st service.Status
	require.NoError(t, json.Unmarshal([]byte(out), &st), "stdout holds only the JSON status: %q", out)
	assert.Equal(t, service.StateComplete, st.State)
	assert.Equal(t, file, st.Path)
	assert.Positive(t, st.Counters.Done)
	assert.Contains(t, errOut, "done", "progress goes to stderr")

	code, out, errOut = runCLI(t, "query", file, "--filter", "status_code>=500", "--fields", "url,status_code", "--sort", "url", "--count")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, site.URL+"/status/500")
	assert.Contains(t, errOut, "matching rows")
	code, out, _ = runCLI(t, "query", file, "--view", "links", "--limit", "2", "--json")
	require.Equal(t, exitOK, code)
	var res query.Result
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Len(t, res.Rows, 2)
	assert.True(t, res.HasMore)
	// googlebot-smartphone obeys the Googlebot group, which allows /blocked-for-us/.
	code, out, _ = runCLI(t, "query", file, "--filter", "url="+site.URL+"/blocked-for-us/page", "--fields", "state", "--json")
	require.Equal(t, exitOK, code)
	assert.Contains(t, out, `"done"`)

	csvPath := filepath.Join(dir, "out.csv")
	code, out, errOut = runCLI(t, "export", file, "-o", csvPath, "--fields", "url,status_code,title", "--sort", "url")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "Wrote")
	f, err := os.Open(csvPath)
	require.NoError(t, err)
	recs, err := csv.NewReader(f).ReadAll()
	_ = f.Close()
	require.NoError(t, err)
	assert.Equal(t, []string{"url", "status_code", "title"}, recs[0])
	code, _, errOut = runCLI(t, "export", file, "-o", csvPath)
	assert.Equal(t, exitUsage, code, "existing output without --overwrite: %s", errOut)
	code, out, _ = runCLI(t, "export", file, "--view", "redirects", "--format", "ndjson", "--json")
	require.Equal(t, exitOK, code)
	var er service.ExportResult
	require.NoError(t, json.Unmarshal([]byte(out), &er))
	assert.True(t, strings.HasSuffix(er.Path, "site-redirects.ndjson"))
	assert.Positive(t, er.Items)
	xlsxPath := filepath.Join(dir, "urls.xlsx")
	code, out, errOut = runCLI(t, "export", file, "-o", xlsxPath, "--json")
	require.Equal(t, exitOK, code, errOut)
	require.NoError(t, json.Unmarshal([]byte(out), &er))
	assert.Equal(t, service.ExportXLSX, er.Format, "the format follows the .xlsx extension")
	assert.Positive(t, er.Items)
	head := make([]byte, 2)
	xf, err := os.Open(xlsxPath)
	require.NoError(t, err)
	_, err = xf.Read(head)
	_ = xf.Close()
	require.NoError(t, err)
	assert.Equal(t, "PK", string(head), "an XLSX file is a zip archive")

	code, out, errOut = runCLI(t, "resume", file, "--json")
	require.Equal(t, exitOK, code, "resuming a complete crawl finishes at once: %s", errOut)
	require.NoError(t, json.Unmarshal([]byte(out), &st))
	assert.Equal(t, service.StateComplete, st.State)
}

func TestCrawlDefaultFileName(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 3})
	dir := t.TempDir()
	t.Chdir(dir)
	code, out, errOut := runCLI(t, "crawl", "--list", "-", "-q")
	assert.Equal(t, exitUsage, code, "an empty list: %s %s", out, errOut)
	list := filepath.Join(dir, "urls.txt")
	require.NoError(t, os.WriteFile(list, []byte("# comment\n"+site.URL+"/gen/0\n"+site.URL+"/gen/1\n"), 0o600))
	code, out, errOut = runCLI(t, "crawl", "--list", list, "-q")
	require.Equal(t, exitOK, code, errOut)
	assert.Empty(t, errOut, "--quiet prints no progress")
	host := strings.ReplaceAll(strings.TrimPrefix(site.URL, "http://"), ":", "-")
	matches, err := filepath.Glob(filepath.Join(dir, host+"-*.peakfocal"))
	require.NoError(t, err)
	assert.Len(t, matches, 1, "default name <host>-<timestamp>.peakfocal: %s", out)
}

func TestCrawlUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"crawl"},
		{"crawl", "not a url"},
		{"crawl", "http://a.test/", "--fail-on", "critical"},
		{"crawl", "http://a.test/", "--scope", "galaxy"},
		{"crawl", "http://a.test/", "--robots", "maybe"},
		{"crawl", "http://a.test/", "--header", "novalue"},
		{"crawl", "http://a.test/", "--sitemap", "http://a.test/s.xml"},
		{"crawl", "http://a.test/", "--config", "missing.toml"},
		{"crawl", "http://a.test/", "--network-policy", "strict", "--proxy", "http://p.test:8080"},
		{"crawl", "http://a.test/", "--user-agent", "netscape"},
		{"resume", filepath.Join(t.TempDir(), "missing.peakfocal")},
		{"query", filepath.Join(t.TempDir(), "missing.peakfocal")},
		{"export", "x.peakfocal", "--format", "xml"},
	} {
		code, _, errOut := runCLI(t, args...)
		assert.Equal(t, exitUsage, code, "args %v: %s", args, errOut)
	}
}

func TestCrawlConfigFile(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 20})
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profile.toml")
	require.NoError(t, os.WriteFile(cfg, []byte("[limits]\nmax_urls = 3\n[filters]\ninclude = [\"/gen/\"]\ncheck_external = false\n"), 0o600))
	file := filepath.Join(dir, "c.peakfocal")
	code, _, errOut := runCLI(t, "crawl", site.URL+"/gen/0", "--config", cfg, "-o", file, "-q")
	require.Equal(t, exitOK, code, errOut)
	code, out, _ := runCLI(t, "query", file, "--filter", "state=done", "--count", "--json")
	require.Equal(t, exitOK, code)
	var res query.Result
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Len(t, res.Rows, 3, "max_urls from the config file")
	code, _, _ = runCLI(t, "crawl", site.URL+"/gen/0", "--config", cfg, "-o", file, "-q")
	assert.Equal(t, exitUsage, code, "the output file exists")
}
