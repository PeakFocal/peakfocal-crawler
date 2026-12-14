// SPDX-License-Identifier: Apache-2.0

package service

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
)

const fixedPage = `<!doctype html><html lang="en"><head><title>A fixed page with a proper title</title>
<meta name="description" content="This page was fixed between the two crawls of the diff test."></head>
<body><h1>Fixed</h1><p>The title is back and the page reads well enough for the on-page checks.</p><a href="/">Home</a></body></html>`

// diffCrawls crawls one fixture site twice: the second time with
// /onpage/no-title fixed, /onpage/long-title answering 500 and the
// H1_MISSING rule turned off.
func diffCrawls(t *testing.T) (before, after string, site *fixturesite.Site) {
	t.Helper()
	hermetic(t)
	var changed atomic.Bool
	site = fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20,
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if changed.Load() {
					switch r.URL.Path {
					case "/onpage/no-title":
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						_, _ = w.Write([]byte(fixedPage))
						return
					case "/onpage/long-title":
						http.Error(w, "broken", http.StatusInternalServerError)
						return
					}
				}
				next.ServeHTTP(w, r)
			})
		}})
	l := newLocal(t)
	dir := t.TempDir()
	run := func(name string, mutate func(*config.CrawlConfig)) string {
		cfg := goldenConfig(site)
		if mutate != nil {
			mutate(&cfg)
		}
		path := filepath.Join(dir, name+".peakfocal")
		id, err := l.Start(t.Context(), StartRequest{Config: cfg, Path: path})
		require.NoError(t, err)
		st := waitDone(t, l, id)
		require.Equal(t, StateComplete, st.State, st.Error)
		require.NoError(t, l.Close(t.Context(), id))
		return path
	}
	before = run("before", nil)
	changed.Store(true)
	after = run("after", func(c *config.CrawlConfig) { c.Rules.Disabled = []string{"H1_MISSING"} })
	return before, after, site
}

func has(list []DiffEntry, rule, url string) bool {
	for _, e := range list {
		if e.RuleID == rule && e.URL == url {
			return true
		}
	}
	return false
}

func TestDiff(t *testing.T) {
	before, after, site := diffCrawls(t)
	l := newLocal(t)
	res, err := l.Diff(t.Context(), DiffRequest{Before: before, After: after})
	require.NoError(t, err)
	assert.Equal(t, DiffStatus, res.Status)
	noTitle, longTitle := site.URL+"/onpage/no-title", site.URL+"/onpage/long-title"

	assert.True(t, has(res.Resolved, "TITLE_MISSING", noTitle), "a fixed page resolves its finding")
	assert.True(t, has(res.NotRechecked, "TITLE_TOO_LONG", longTitle), "a page answering 500 gets no page checks: unknown, not resolved")
	for _, e := range res.NotRechecked {
		if e.RuleID == "TITLE_TOO_LONG" {
			assert.Contains(t, e.Reason, "status 500")
		}
	}
	assert.True(t, has(res.New, "SERVER_ERROR_5XX", longTitle), "a page that now fails is new")
	assert.False(t, has(res.Unchanged, "TITLE_MISSING", noTitle))
	assert.NotEmpty(t, res.Unchanged)
	require.NotEmpty(t, res.NotRechecked, "the after crawl turned H1_MISSING off")
	for _, e := range res.NotRechecked {
		if e.RuleID == "H1_MISSING" {
			assert.Equal(t, "the rule was turned off in the after crawl", e.Reason)
		}
	}
	for _, e := range res.Resolved {
		assert.NotEqual(t, "H1_MISSING", e.RuleID, "a rule that did not run never resolves anything")
	}
	assert.Equal(t, DiffCounts{New: len(res.New), Resolved: len(res.Resolved), Unchanged: len(res.Unchanged), NotRechecked: len(res.NotRechecked)}, res.Counts)
	assert.Equal(t, res.Before.Pairs, len(res.Resolved)+len(res.Unchanged)+len(res.NotRechecked))
	assert.Equal(t, res.After.Pairs, len(res.New)+len(res.Unchanged))

	// Ordered: most severe first, then rule and URL.
	for _, list := range [][]DiffEntry{res.New, res.Resolved, res.Unchanged, res.NotRechecked} {
		for i := 1; i < len(list); i++ {
			a, b := list[i-1], list[i]
			ok := a.Severity.Rank() > b.Severity.Rank() || (a.Severity.Rank() == b.Severity.Rank() &&
				(a.RuleID < b.RuleID || (a.RuleID == b.RuleID && a.URL < b.URL)))
			assert.True(t, ok, "%v before %v", a, b)
		}
	}

	// Deterministic, and a file against itself has no change.
	again, err := l.Diff(t.Context(), DiffRequest{Before: before, After: after})
	require.NoError(t, err)
	assert.Equal(t, res, again)
	same, err := l.Diff(t.Context(), DiffRequest{Before: before, After: before})
	require.NoError(t, err)
	assert.Empty(t, same.New)
	assert.Empty(t, same.Resolved)
	assert.Empty(t, same.NotRechecked)
	assert.Equal(t, same.Before.Pairs, len(same.Unchanged))

	// Reversed: what was new is resolved (no rule is off in the before
	// crawl, so every after-only pair was rechecked unless its URL was
	// not fetched).
	rev, err := l.Diff(t.Context(), DiffRequest{Before: after, After: before})
	require.NoError(t, err)
	assert.True(t, has(rev.Resolved, "SERVER_ERROR_5XX", longTitle))
	assert.True(t, has(rev.New, "TITLE_MISSING", noTitle))

	md := DiffMarkdown(res)
	for _, s := range []string{"# Findings diff", "proposed (PRD F11)", "## New (", "## Resolved (", "## Not rechecked (", "## Unchanged (",
		"Why not rechecked", "`" + noTitle + "`"} {
		assert.Contains(t, md, s)
	}
	assert.Equal(t, md, DiffMarkdown(again))
	errs := 0
	for _, e := range res.New {
		if e.Severity == rules.SeverityError {
			errs++
		}
	}
	assert.GreaterOrEqual(t, errs, 1, "the 500 is a new error")
	assert.Equal(t, errs, res.FailsOn(rules.SeverityError))
	assert.GreaterOrEqual(t, res.FailsOn(rules.SeverityNotice), 1)
}

func TestDiffErrors(t *testing.T) {
	l := newLocal(t)
	_, err := l.Diff(t.Context(), DiffRequest{Before: "", After: "x"})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = l.Diff(t.Context(), DiffRequest{Before: filepath.Join(t.TempDir(), "missing.peakfocal"), After: "x"})
	require.ErrorIs(t, err, ErrNotFound)
	assert.False(t, strings.Contains(err.Error(), "panic"))
}

func TestDiffRuleConditions(t *testing.T) {
	for _, c := range []struct {
		rule   string
		cat    rules.Category
		render bool
		page   bool
	}{
		{"TITLE_MISSING", rules.CategoryOnPage, false, true},
		{"JS_CONSOLE_ERRORS", rules.CategoryJavaScript, true, true},
		{"AX_UNNAMED_CONTROL", rules.CategoryAIAccess, true, true},
		{"MARKDOWN_PARITY_GAP", rules.CategoryAIAccess, false, true},
		{"MIXED_CONTENT", rules.CategoryResponseLinks, false, true},
		{"CLIENT_ERROR_4XX", rules.CategoryResponseLinks, false, false},
		{"NOINDEX", rules.CategoryIndexability, false, false},
		{"ORPHAN_PAGE", rules.CategorySitemaps, false, false},
	} {
		e := DiffEntry{RuleID: c.rule, Category: c.cat}
		assert.Equal(t, c.render, needsRender(e), c.rule)
		assert.Equal(t, c.page, pageCheck(e), c.rule)
	}
	assert.True(t, needsIndexable("STRUCTURED_DATA_MISSING"))
	assert.False(t, needsIndexable("TITLE_MISSING"))
}
