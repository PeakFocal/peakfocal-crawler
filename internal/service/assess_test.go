// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/llm"
	"github.com/PeakFocal/peakfocal-crawler/internal/llm/llmtest"
)

const fakeKey = "sk-ant-fake-key-0123456789"

// pageTextOf returns the page text a request sent: what lies between the
// last opening boundary line and the closing one.
func pageTextOf(user string) string {
	i := strings.LastIndex(user, "\n<<<BEGIN PAGE-")
	if i < 0 {
		return ""
	}
	rest := user[i+1:]
	nl := strings.IndexByte(rest, '\n')
	end := strings.LastIndex(rest, "\n<<<END PAGE-")
	if nl < 0 || end < nl {
		return ""
	}
	return rest[nl+1 : end]
}

// quoteFrom picks a verbatim quote from the page text.
func quoteFrom(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if len(line) >= 20 {
			r := []rune(line)
			return string(r[:min(len(r), 80)])
		}
	}
	return strings.TrimSpace(text)
}

// fakeAnswer answers like a model: three assessments quoting the page,
// the first quote replaced by invented text when invent is set.
func fakeAnswer(invent bool) llmtest.Answer {
	return func(_ int, c llmtest.Captured) (int, http.Header, string) {
		q := quoteFrom(pageTextOf(c.User()))
		var as []map[string]any
		for i, k := range []string{"entity_clarity", "citation_readiness", "content_usefulness"} {
			quote := q
			if invent && i == 0 {
				quote = "This sentence is not on the page."
			}
			rating := []string{"weak", "adequate", "strong"}[i]
			as = append(as, map[string]any{"kind": k, "rating": rating, "summary": "Summary of " + k + ".",
				"passages": []any{map[string]any{"quote": quote, "comment": "Shows it."}}, "suggestion": "", "confidence": 0.6})
		}
		b, _ := json.Marshal(map[string]any{"assessments": as})
		return http.StatusOK, nil, llmtest.Message("claude-sonnet-5-5-20261001", string(b), "end_turn")
	}
}

func withFakeLLM(t *testing.T, l *Local, a llmtest.Answer) *llmtest.Server {
	t.Helper()
	srv := llmtest.New(t, a)
	l.opts.LLM = LLMOptions{BaseURL: srv.URL, Retry: llm.Retry{MaxRetries: -1},
		LookupKey: func(context.Context) (string, string, error) { return fakeKey, "environment", nil },
		Now:       func() time.Time { return fixedTime }}
	return srv
}

func scoreOf(t *testing.T, l *Local, id CrawlID) ScoreResult {
	t.Helper()
	res, err := l.Report(t.Context(), id, ReportRequest{Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	return res.Score
}

// TestAssessEndToEnd stores inferred assessments from a fake provider and
// shows the score, the deterministic findings and every report section
// but the fifth are unchanged by them.
func TestAssessEndToEnd(t *testing.T) {
	l, id, site := crawlForReport(t, nil)
	h, err := l.get(id)
	require.NoError(t, err)
	before := scoreOf(t, l, id)
	require.NotNil(t, before.Score)
	st, err := l.Status(t.Context(), id)
	require.NoError(t, err)
	detBefore := st.Counters.Findings

	srv := withFakeLLM(t, l, fakeAnswer(false))

	// Off by default: no request without the explicit opt-in.
	_, err = l.Assess(t.Context(), id, AssessRequest{})
	require.ErrorIs(t, err, ErrInvalid)

	// A dry run needs no key and sends nothing.
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) {
		t.Fatal("a dry run never looks up the key")
		return "", "", nil
	}
	dry, err := l.Assess(t.Context(), id, AssessRequest{DryRun: true, IncludePrompts: true, Limits: AssessLimits{MaxPages: 3}})
	require.NoError(t, err)
	assert.True(t, dry.DryRun)
	require.Len(t, dry.Pages, 3)
	assert.Equal(t, "anthropic", dry.Provider)
	assert.Equal(t, "claude-sonnet-5-5", dry.Model)
	assert.Equal(t, "v1", dry.PromptVersion)
	require.NotNil(t, dry.Pages[0].Prompt)
	assert.Contains(t, dry.Pages[0].Prompt.User, dry.Pages[0].URL)
	assert.NotEmpty(t, dry.Skipped, "the page limit leaves the rest out")
	assert.Empty(t, srv.Requests(), "a dry run sends nothing")
	assert.LessOrEqual(t, dry.ReservedTokens, dry.Limits.TokenBudget)
	assert.True(t, strings.HasPrefix(dry.Pages[0].URL, site.URL))

	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return fakeKey, "environment", nil }
	res, err := l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 3}})
	require.NoError(t, err)
	assert.False(t, res.DryRun)
	assert.Equal(t, "environment", res.KeySource)
	require.Len(t, res.Pages, 3)
	assert.Equal(t, 9, res.Assessed)
	assert.Zero(t, res.Rejected)
	reqs := srv.Requests()
	require.Len(t, reqs, 3)
	for i, r := range reqs {
		assert.Equal(t, fakeKey, r.Header.Get("x-api-key"))
		assert.Equal(t, llm.AnthropicVersion, r.Header.Get("anthropic-version"))
		assert.Equal(t, dry.Pages[i].InputHash, res.Pages[i].InputHash, "the dry run shows exactly what is sent")
		assert.Equal(t, dry.Pages[i].Prompt.User, r.User())
	}

	// The proof: the score and the deterministic findings are unchanged.
	assert.Equal(t, before, scoreOf(t, l, id), "inferred findings never change the score")
	st, err = l.Status(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, detBefore, st.Counters.Findings)
	det, err := l.Findings(t.Context(), id, FindingFilter{Limit: 500})
	require.NoError(t, err)
	for _, f := range det.Items {
		assert.Equal(t, KindDeterministic, f.Kind, "listings show deterministic findings unless asked")
	}
	inf, err := l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 500})
	require.NoError(t, err)
	require.EqualValues(t, 9, inf.Total)
	for _, f := range inf.Items {
		require.NoError(t, f.Check())
		require.NotNil(t, f.Confidence)
		assert.Equal(t, "markdown", f.Evidence[0].Source)
	}

	// The report: without the option it leaves them out and says so;
	// with it, section 6 lists them and what was sent where.
	dir := t.TempDir()
	plain, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "plain.md"), Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	md := readFile(t, filepath.Join(dir, "plain.md"))
	assert.Contains(t, md, "This report leaves those inferred (LLM) assessments")
	assert.Contains(t, md, "1 run that sent page content (3 page requests) to anthropic")
	assert.NotContains(t, md, "Summary of entity")
	with, err := l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "with.md"), HTMLPath: filepath.Join(dir, "with.html"),
		Options: ReportOptions{GeneratedAt: fixedTime, IncludeAssessments: true}})
	require.NoError(t, err)
	assert.Equal(t, plain.Score, with.Score)
	assert.Equal(t, before, with.Score)
	mdw := readFile(t, filepath.Join(dir, "with.md"))
	sec := mdw[strings.Index(mdw, "## 6. Inferred assessments"):strings.Index(mdw, "## 7. Prioritised action list")]
	assert.Contains(t, sec, "provider anthropic, model claude-sonnet-5-5, prompt version v1")
	assert.Contains(t, sec, "Summary of entity\\_clarity")
	for _, p := range res.Pages {
		assert.Contains(t, sec, p.InputHash)
		assert.Contains(t, sec, "`"+p.URL+"`")
	}
	assert.Contains(t, mdw, "Page content sent to anthropic")
	// Every section but the fifth (and the LLM record) is the same.
	cut := func(s string) string {
		i, j := strings.Index(s, "## 6. Inferred assessments"), strings.Index(s, "## 7. Prioritised action list")
		require.Positive(t, i)
		require.Greater(t, j, i)
		s = s[:i] + s[j:]
		lines := strings.Split(s, "\n")
		out := lines[:0]
		for _, ln := range lines {
			if !strings.Contains(ln, "LLM") && !strings.Contains(ln, "inferred") && !strings.Contains(ln, "Inferred") && !strings.Contains(ln, "anthropic") {
				out = append(out, ln)
			}
		}
		return strings.Join(out, "\n")
	}
	assert.Equal(t, cut(md), cut(mdw))
	html := readFile(t, filepath.Join(dir, "with.html"))
	assert.Contains(t, html, "Content sent to the provider")
	assert.NotContains(t, html+mdw+md, fakeKey)

	// Re-running the rules keeps the inferred findings; a second run
	// replaces them.
	_, err = l.RerunRules(t.Context(), id, RulesRequest{})
	require.NoError(t, err)
	inf, err = l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 1})
	require.NoError(t, err)
	assert.EqualValues(t, 9, inf.Total)
	res, err = l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 1}})
	require.NoError(t, err)
	assert.Equal(t, 3, res.Assessed)
	inf, err = l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 1})
	require.NoError(t, err)
	assert.EqualValues(t, 3, inf.Total)
	assert.Equal(t, before, scoreOf(t, l, id))

	// The key never reaches the crawl file.
	require.NoError(t, l.Close(t.Context(), id))
	for _, p := range []string{h.path, h.path + "-wal"} {
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		require.NoError(t, err)
		assert.NotContains(t, string(b), fakeKey, p)
		assert.NotContains(t, string(b), "x-api-key")
	}
}

func TestAssessRejectsInventedQuotes(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	withFakeLLM(t, l, fakeAnswer(true))
	res, err := l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 2}})
	require.NoError(t, err)
	assert.Equal(t, 4, res.Assessed)
	assert.Equal(t, 2, res.Rejected)
	for _, p := range res.Pages {
		assert.Equal(t, "assessed: 2 kept, 1 rejected", p.Outcome)
	}
	inf, err := l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 50})
	require.NoError(t, err)
	for _, f := range inf.Items {
		assert.NotEqual(t, "INFERRED_ENTITY_CLARITY", f.ID, "an assessment without a verbatim quote is not stored")
	}
}

func TestAssessNeedsKeyAndWritableFile(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	srv := withFakeLLM(t, l, fakeAnswer(false))
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return "", "", llm.ErrNoKey }
	_, err := l.Assess(t.Context(), id, AssessRequest{Enable: true})
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorIs(t, err, ErrNoKey)
	assert.Empty(t, srv.Requests())

	// An authentication failure ends the run and stores nothing.
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return fakeKey, "keychain", nil }
	srv.SetAnswer(func(int, llmtest.Captured) (int, http.Header, string) {
		return http.StatusUnauthorized, nil, llmtest.Error("authentication_error", "invalid x-api-key "+fakeKey)
	})
	_, err = l.Assess(t.Context(), id, AssessRequest{Enable: true})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), fakeKey)
	assert.Len(t, srv.Requests(), 1)
	inf, err := l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 1})
	require.NoError(t, err)
	assert.Zero(t, inf.Total)

	// The page was sent all the same: the report must say so, with or
	// without the assessments, and never claim nothing was sent.
	dir := t.TempDir()
	_, err = l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "plain.md"), Options: ReportOptions{GeneratedAt: fixedTime}})
	require.NoError(t, err)
	_, err = l.Report(t.Context(), id, ReportRequest{MarkdownPath: filepath.Join(dir, "with.md"),
		Options: ReportOptions{GeneratedAt: fixedTime, IncludeAssessments: true}})
	require.NoError(t, err)
	plain, with := readFile(t, filepath.Join(dir, "plain.md")), readFile(t, filepath.Join(dir, "with.md"))
	for _, md := range []string{plain, with} {
		assert.NotContains(t, md, "No page content was sent")
		assert.NotContains(t, md, "no page content was sent")
	}
	assert.Contains(t, plain, "1 run that sent page content (1 page request) to anthropic")
	assert.Contains(t, with, "No run kept an assessment")
	assert.Contains(t, with, "1 (failed)")
	assert.Contains(t, with, "Page content sent to anthropic")
	assert.NotContains(t, plain+with, fakeKey)

	// Read-only files can be dry-run but not assessed.
	h, err := l.get(id)
	require.NoError(t, err)
	path := h.path
	require.NoError(t, l.Close(t.Context(), id))
	ro, err := l.Open(t.Context(), path, OpenReadOnly)
	require.NoError(t, err)
	defer func() { _ = l.Close(context.WithoutCancel(t.Context()), ro) }()
	_, err = l.Assess(t.Context(), ro, AssessRequest{Enable: true})
	require.ErrorIs(t, err, ErrState)
	_, err = l.Assess(t.Context(), ro, AssessRequest{DryRun: true})
	require.NoError(t, err)
	_, err = l.Assess(t.Context(), ro, AssessRequest{DryRun: true, Limits: AssessLimits{MaxPages: 100000}})
	require.ErrorIs(t, err, ErrInvalid)
}

// TestAssessKeepsEarlierRun shows a run that keeps nothing (every page
// failed, or no page fits the limits) leaves the stored assessments.
func TestAssessKeepsEarlierRun(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	srv := withFakeLLM(t, l, fakeAnswer(false))
	_, err := l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 1}})
	require.NoError(t, err)

	srv.SetAnswer(func(int, llmtest.Captured) (int, http.Header, string) {
		return http.StatusInternalServerError, nil, llmtest.Error("api_error", "down")
	})
	res, err := l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 2}})
	require.NoError(t, err)
	assert.False(t, res.Stored)
	assert.Contains(t, res.Note, "left as they were")
	assert.Contains(t, res.Pages[0].Outcome, "error:")
	inf, err := l.Findings(t.Context(), id, FindingFilter{Kind: KindInferred, Limit: 1})
	require.NoError(t, err)
	assert.EqualValues(t, 3, inf.Total, "the earlier run is kept")

	n := len(srv.Requests())
	_, err = l.Assess(t.Context(), id, AssessRequest{Enable: true, Limits: AssessLimits{TokenBudget: 10}})
	require.ErrorIs(t, err, ErrInvalid, "no page fits the budget")
	assert.Len(t, srv.Requests(), n, "nothing sent")
	dry, err := l.Assess(t.Context(), id, AssessRequest{DryRun: true, Limits: AssessLimits{TokenBudget: 10}})
	require.NoError(t, err)
	assert.Empty(t, dry.Pages)
	assert.Positive(t, dry.SkippedTotal)
	assert.NotEmpty(t, dry.Note)
}

// TestAssessHoldsTheFile shows a running assessment refuses a second one
// and a resume, and that Close cancels it.
func TestAssessHoldsTheFile(t *testing.T) {
	l, id, _ := crawlForReport(t, nil)
	h, err := l.get(id)
	require.NoError(t, err)
	path := h.path
	arrived, release := make(chan struct{}, 8), make(chan struct{})
	defer close(release)
	withFakeLLM(t, l, func(int, llmtest.Captured) (int, http.Header, string) {
		arrived <- struct{}{}
		select {
		case <-release:
		case <-time.After(20 * time.Second):
		}
		return http.StatusOK, nil, llmtest.Message("m", "{}", "end_turn")
	})
	done := make(chan error, 1)
	go func() {
		_, err := l.Assess(context.Background(), id, AssessRequest{Enable: true, Limits: AssessLimits{MaxPages: 2}})
		done <- err
	}()
	select {
	case <-arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("no request reached the fake")
	}
	_, err = l.Assess(t.Context(), id, AssessRequest{Enable: true})
	require.ErrorIs(t, err, ErrState)
	require.ErrorIs(t, l.Resume(t.Context(), id), ErrState)
	_, err = l.RerunRules(t.Context(), id, RulesRequest{})
	require.ErrorIs(t, err, ErrState)
	// A dry run only reads: it is allowed.
	_, err = l.Assess(t.Context(), id, AssessRequest{DryRun: true})
	require.NoError(t, err)

	closed := make(chan error, 1)
	go func() { closed <- l.Close(context.Background(), id) }()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled, "Close cancels the run")
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not cancel the assessment")
	}
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return")
	}

	// The interrupted request may have reached the provider: the file
	// records it and the report says so.
	ro, err := l.Open(t.Context(), path, OpenReadOnly)
	require.NoError(t, err)
	defer func() { _ = l.Close(context.WithoutCancel(t.Context()), ro) }()
	md := filepath.Join(t.TempDir(), "r.md")
	_, err = l.Report(t.Context(), ro, ReportRequest{MarkdownPath: md, Options: ReportOptions{GeneratedAt: fixedTime, IncludeAssessments: true}})
	require.NoError(t, err)
	text := readFile(t, md)
	assert.Contains(t, text, "1 (interrupted)")
	assert.Contains(t, text, "interrupted: the request may have reached the provider")
	assert.NotContains(t, text, "no page content was sent")
	assert.NotContains(t, text, "No page content was sent")
}
