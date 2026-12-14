// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/llm/llmtest"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

const cliFakeKey = "sk-ant-cli-fake-0123456789"

func runCLIWith(t *testing.T, o service.Options, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runWith(context.Background(), args, &out, &errb, o)
	return code, out.String(), errb.String()
}

// modelAnswer quotes the first long line of the page text it was sent.
func modelAnswer(_ int, c llmtest.Captured) (int, http.Header, string) {
	user := c.User()
	text := user[strings.LastIndex(user, "\n<<<BEGIN PAGE-")+1:]
	text = text[strings.IndexByte(text, '\n')+1 : strings.LastIndex(text, "\n<<<END PAGE-")]
	quote := strings.TrimSpace(text)
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); len(line) >= 20 {
			quote = string([]rune(line)[:min(80, len([]rune(line)))])
			break
		}
	}
	var as []map[string]any
	for _, k := range []string{"entity_clarity", "citation_readiness", "content_usefulness"} {
		as = append(as, map[string]any{"kind": k, "rating": "weak", "summary": "Unclear.", "suggestion": "Say who wrote it.",
			"confidence": 0.5, "passages": []any{map[string]any{"quote": quote, "comment": "c"}}})
	}
	b, _ := json.Marshal(map[string]any{"assessments": as})
	return http.StatusOK, nil, llmtest.Message("claude-sonnet-5-5", string(b), "end_turn")
}

func crawlFixture(t *testing.T, site *fixturesite.Site, file string) {
	t.Helper()
	code, _, errOut := runCLI(t, "crawl", site.URL+"/", "-o", file, "--max-depth", "2", "--max-response-bytes", "300000",
		"--max-backoff", "100ms", "--quiet")
	require.Equal(t, exitOK, code, errOut)
}

func TestAssessCommand(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5})
	dir := t.TempDir()
	file := filepath.Join(dir, "site.peakfocal")
	crawlFixture(t, site, file)
	srv := llmtest.New(t, modelAnswer)
	withKey := service.Options{LLM: service.LLMOptions{BaseURL: srv.URL,
		LookupKey: func(context.Context) (string, string, error) { return cliFakeKey, "environment", nil }}}
	noKey := service.Options{LLM: service.LLMOptions{BaseURL: srv.URL,
		LookupKey: func(context.Context) (string, string, error) { return "", "", service.ErrNoKey }}}

	gate := func() (int, string) {
		code, _, errOut := runCLI(t, "findings", file, "--fail-on", "warning", "--json")
		return code, errOut
	}
	gateCode, gateErr := gate()
	_, scoreBefore, errOut := runCLI(t, "report", file, "--json", "--format", "md", "-o", filepath.Join(dir, "before.md"))
	require.NotEmpty(t, scoreBefore, errOut)

	// Off by default: neither flag is a usage error and nothing is sent.
	code, _, errOut := runCLIWith(t, withKey, "assess", file)
	assert.Equal(t, exitUsage, code)
	assert.Contains(t, errOut, "--llm")

	// A dry run needs no key and sends nothing.
	code, out, errOut := runCLIWith(t, noKey, "assess", file, "--dry-run", "--max-pages", "2", "--show-prompts")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "Dry run: nothing was sent")
	assert.Contains(t, out, "--- user message ---")
	code, out, errOut = runCLIWith(t, noKey, "assess", file, "--dry-run", "--max-pages", "2", "--json")
	require.Equal(t, exitOK, code, errOut)
	var dry service.AssessResult
	require.NoError(t, json.Unmarshal([]byte(out), &dry))
	assert.True(t, dry.DryRun)
	assert.Len(t, dry.Pages, 2)
	assert.Empty(t, srv.Requests())

	// No key: a clear usage error, nothing sent.
	code, _, errOut = runCLIWith(t, noKey, "assess", file, "--llm")
	assert.Equal(t, exitUsage, code)
	assert.Contains(t, errOut, "ANTHROPIC_API_KEY")
	assert.Empty(t, srv.Requests())

	code, out, errOut = runCLIWith(t, withKey, "assess", file, "--llm", "--max-pages", "2")
	require.Equal(t, exitOK, code, errOut)
	assert.Contains(t, out, "2 pages sent: 6 assessments kept, 0 rejected")
	assert.Contains(t, out, "key from the environment")
	require.Len(t, srv.Requests(), 2)
	assert.NotContains(t, out+errOut, cliFakeKey)

	// Gates, listings and the score ignore the inferred findings.
	code, errOut = gate()
	assert.Equal(t, gateCode, code)
	assert.Equal(t, gateErr, errOut)
	code, out, errOut = runCLI(t, "findings", file, "--json", "--limit", "500")
	require.Equal(t, exitOK, code, errOut)
	assert.NotContains(t, out, "INFERRED_")
	code, out, errOut = runCLI(t, "findings", file, "--json", "--kind", "inferred")
	require.Equal(t, exitOK, code, errOut)
	var inf query.Window[service.StoredFinding]
	require.NoError(t, json.Unmarshal([]byte(out), &inf), out)
	assert.EqualValues(t, 6, inf.Total)
	_, scoreAfter, _ := runCLI(t, "report", file, "--json", "--format", "md", "-o", filepath.Join(dir, "after.md"))
	_, scoreWith, _ := runCLI(t, "report", file, "--json", "--format", "md", "-o", filepath.Join(dir, "with.md"), "--include-assessments")
	scoreOnly := func(s string) any {
		var r service.ReportResult
		require.NoError(t, json.Unmarshal([]byte(s), &r), s)
		return r.Score
	}
	assert.Equal(t, scoreOnly(scoreBefore), scoreOnly(scoreAfter))
	assert.Equal(t, scoreOnly(scoreBefore), scoreOnly(scoreWith))
	with, err := os.ReadFile(filepath.Join(dir, "with.md"))
	require.NoError(t, err)
	assert.Contains(t, string(with), "### Content sent to the provider")
	assert.Contains(t, string(with), "INFERRED\\_ENTITY\\_CLARITY")
	after, err := os.ReadFile(filepath.Join(dir, "after.md"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "This report leaves those inferred")
	crawl, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.NotContains(t, string(crawl), cliFakeKey)
}

func TestDiffCommand(t *testing.T) {
	var changed atomic.Bool
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 50 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 5,
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if changed.Load() && r.URL.Path == "/onpage/long-title" {
					http.Error(w, "broken", http.StatusInternalServerError)
					return
				}
				next.ServeHTTP(w, r)
			})
		}})
	dir := t.TempDir()
	before, after := filepath.Join(dir, "before.peakfocal"), filepath.Join(dir, "after.peakfocal")
	crawlFixture(t, site, before)
	changed.Store(true)
	crawlFixture(t, site, after)

	code, out, errOut := runCLI(t, "diff", before, after)
	require.Equal(t, exitOK, code, errOut)
	for _, s := range []string{"# Findings diff", "## New (", "## Resolved (", "SERVER_ERROR_5XX", "`" + site.URL + "/onpage/long-title`"} {
		assert.Contains(t, out, s)
	}
	code, out2, _ := runCLI(t, "diff", before, after)
	require.Equal(t, exitOK, code)
	assert.Equal(t, out, out2, "deterministic")

	code, out, errOut = runCLI(t, "diff", before, after, "--json")
	require.Equal(t, exitOK, code, errOut)
	var res service.DiffResult
	require.NoError(t, json.Unmarshal([]byte(out), &res), out)
	assert.Positive(t, res.Counts.New)
	assert.Equal(t, service.DiffStatus, res.Status)
	code, out3, _ := runCLI(t, "diff", before, after, "--format", "json")
	require.Equal(t, exitOK, code)
	assert.Equal(t, out, out3)

	code, _, errOut = runCLI(t, "diff", before, after, "--fail-on-new", "error")
	assert.Equal(t, exitFindings, code, errOut)
	assert.Contains(t, errOut, "new findings at or above the --fail-on-new severity")
	code, _, _ = runCLI(t, "diff", before, before, "--fail-on-new", "notice")
	assert.Equal(t, exitOK, code, "no new findings against itself")
	for _, args := range [][]string{{"diff", before}, {"diff", before, after, "--fail-on-new", "fatal"}, {"diff", before, after, "--format", "csv"},
		{"diff", before, filepath.Join(dir, "missing.peakfocal")}} {
		code, _, _ := runCLI(t, args...)
		assert.Equal(t, exitUsage, code, args)
	}
}
