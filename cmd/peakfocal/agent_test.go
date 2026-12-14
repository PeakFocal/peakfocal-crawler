// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestAgentCommands crawls the fixture site and runs ai-access, llms-txt
// and the agent exports on the file (Phase 3).
func TestAgentCommands(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5})
	dir := t.TempDir()
	file := filepath.Join(dir, "site.peakfocal")
	code, _, errOut := runCLI(t, "crawl", site.URL+"/", "-o", file, "--max-depth", "2", "--max-response-bytes", "300000",
		"--max-backoff", "100ms", "--quiet")
	require.Equal(t, exitOK, code, errOut)

	code, out, errOut := runCLI(t, "ai-access", file)
	require.Equal(t, exitOK, code, errOut)
	for _, want := range []string{"Model training", "AI search indexing", "User-triggered fetching", "GPTBot", "Claude-SearchBot",
		"May be unintended:", "not recognised", "Contradictions:", "llms.txt " + site.URL + "/llms.txt: well formed",
		site.URL + "/status/404: answers 404, not 200", "Pages sending usage-preference headers", "no setting guarantees"} {
		assert.Contains(t, out, want)
	}
	code, out, errOut = runCLI(t, "ai-access", file, "--json")
	require.Equal(t, exitOK, code, errOut)
	var rep service.AIAccessReport
	require.NoError(t, json.Unmarshal([]byte(out), &rep), out)
	require.Len(t, rep.Origins, 1)
	assert.NotEmpty(t, rep.Origins[0].Flags)

	agents := filepath.Join(dir, "agents.json")
	require.NoError(t, os.WriteFile(agents, []byte(`{"version":1,"checked":"2026-11-22","agents":[{"token":"ExampleBot","vendor":"Example",
		"purpose":"ai_search","description":"d","source_url":"https://example.org/bot","checked":"2026-11-22"}]}`), 0o600))
	code, out, errOut = runCLI(t, "ai-access", file, "--agents", agents, "--json")
	require.Equal(t, exitOK, code, errOut)
	require.NoError(t, json.Unmarshal([]byte(out), &rep))
	assert.Equal(t, agents, rep.AgentList.Source)
	require.Len(t, rep.Origins[0].Agents, 1)
	code, _, _ = runCLI(t, "ai-access", file, "--agents", filepath.Join(dir, "missing.json"))
	assert.Equal(t, exitUsage, code)
	code, _, _ = runCLI(t, "ai-access")
	assert.Equal(t, exitUsage, code)

	code, out, errOut = runCLI(t, "llms-txt", file, "--max-links", "5")
	require.Equal(t, exitOK, code, errOut)
	assert.True(t, strings.HasPrefix(out, "# Acme Widgets: fixture home\n"), out)
	assert.Contains(t, errOut, "more pages left out")
	draft := filepath.Join(dir, "llms.txt")
	code, out, errOut = runCLI(t, "llms-txt", file, "-o", draft)
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "Wrote "+draft)
	code, _, _ = runCLI(t, "llms-txt", file, "-o", draft)
	assert.Equal(t, exitUsage, code, "no overwrite without asking")
	code, _, _ = runCLI(t, "llms-txt", file, "--max-links", "-2")
	assert.Equal(t, exitUsage, code)

	corpus := filepath.Join(dir, "corpus")
	code, out, errOut = runCLI(t, "export", file, "--format", "markdown", "-o", corpus)
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "Markdown files to "+corpus)
	entries, err := os.ReadDir(corpus)
	require.NoError(t, err)
	assert.NotEmpty(t, entries)
	pages := filepath.Join(dir, "pages.ndjson")
	code, out, errOut = runCLI(t, "export", file, "--format", "pages-ndjson", "-o", pages, "--json")
	require.Equal(t, exitOK, code, errOut)
	var res service.ExportResult
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	assert.Equal(t, service.ExportPageRecords, res.Format)
	assert.Positive(t, res.Items)
	code, _, _ = runCLI(t, "export", file, "--format", "docx")
	assert.Equal(t, exitUsage, code)
}

func TestCleanRemovesControlCharacters(t *testing.T) {
	assert.Equal(t, "a [31m b c", clean("a\x1b[31m\tb\nc\x7f"))
	assert.Equal(t, "evil txt", clean("evil"+string(rune(0x202e))+"txt"), "bidi overrides are removed")
}

func TestCrawlAgentFlags(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10})
	file := filepath.Join(t.TempDir(), "off.peakfocal")
	code, _, errOut := runCLI(t, "crawl", site.URL+"/markdown/negotiated", "-o", file, "--max-depth", "1", "--quiet",
		"--no-markdown", "--no-markdown-probe", "--no-llms-txt")
	require.Equal(t, exitOK, code, errOut)
	assert.Zero(t, site.Hits("/llms.txt"))
	code, out, errOut := runCLI(t, "ai-access", file)
	require.Equal(t, exitOK, code, errOut)
	assert.NotContains(t, out, "llms.txt "+site.URL)
	corpus := filepath.Join(t.TempDir(), "c")
	code, out, errOut = runCLI(t, "export", file, "--format", "markdown", "-o", corpus)
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "Wrote 0 Markdown files")
}
