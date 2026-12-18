// SPDX-License-Identifier: Apache-2.0

package service

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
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
	for _, s := range []string{"# Findings diff", "## New (", "## Resolved (", "## Not rechecked (", "## Unchanged (",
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

// TestDiffRecheckNeedsCoverCatalogue keeps recheckNeeds in step with the
// catalogue: a rule without declared conditions would be reported as not
// rechecked forever, and a stale entry hides a renamed rule.
func TestDiffRecheckNeedsCoverCatalogue(t *testing.T) {
	cat, err := rules.Default()
	require.NoError(t, err)
	ids := map[string]bool{}
	for _, r := range cat.Rules() {
		m := r.Meta()
		ids[m.ID] = true
		needs, ok := recheckNeeds[m.ID]
		if !assert.True(t, ok, "%s has no recheck conditions in diff.go", m.ID) {
			continue
		}
		// Rules that read the rendered page or its accessibility tree.
		if m.Category == rules.CategoryJavaScript || strings.HasPrefix(m.ID, "AX_") {
			assert.NotZero(t, needs&needRender, "%s reads the rendered page", m.ID)
		}
		// Rules that read a page's HTML.
		switch m.Category {
		case rules.CategoryOnPage, rules.CategoryCanonicalsIntl, rules.CategoryImages, rules.CategoryStructuredData, rules.CategoryJavaScript:
			assert.NotZero(t, needs&needHTML, "%s reads the page's HTML", m.ID)
		}
	}
	for id := range recheckNeeds {
		assert.True(t, ids[id], "recheckNeeds names %s, which is not in the catalogue", id)
	}
	for id, want := range map[string]recheckNeed{
		"CONFLICTING_CANONICALS":         needHTML,
		"CONFLICTING_ROBOTS_DIRECTIVES":  needHTML,
		"NOINDEX":                        need200,
		"BROKEN_INTERNAL_LINK":           needHTML,
		"BROKEN_EXTERNAL_LINK":           needHTML | needExternal,
		"TITLE_DUPLICATE":                needIndexable,
		"CONTENT_DUPLICATE":              needIndexable,
		"NOT_IN_SITEMAP":                 needSitemap | needIndexable,
		"ORPHAN_PAGE":                    needLinkGraph,
		"BLOCKED_BY_ROBOTS":              needRobotsObeyed,
		"AI_BOT_BLOCKED_BY_WILDCARD":     needRobotsFile,
		"USAGE_PREF_HEADER_UNRECOGNISED": needHTML,
	} {
		assert.Equal(t, want, recheckNeeds[id]&want, id)
	}
}

// diffOne crawls the fixture site once and opens the file twice, as the
// before and the after side, so a test can change what the after side
// says about its crawl.
func diffOne(t *testing.T) (l *Local, path string, site *fixturesite.Site) {
	t.Helper()
	hermetic(t)
	site = fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20})
	l = newLocal(t)
	path = filepath.Join(t.TempDir(), "one.peakfocal")
	id, err := l.Start(t.Context(), StartRequest{Config: goldenConfig(site), Path: path})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)
	require.NoError(t, l.Close(t.Context(), id))
	return l, path, site
}

func openSide(t *testing.T, l *Local, path string) *diffFile {
	t.Helper()
	f, err := l.openDiffFile(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.st.Close() })
	return f
}

func pairOf(t *testing.T, f *diffFile, rule string) DiffEntry {
	t.Helper()
	var out []DiffEntry
	for _, e := range f.pairs {
		if e.RuleID == rule {
			out = append(out, e)
		}
	}
	require.NotEmpty(t, out, "the fixture crawl has a %s finding", rule)
	slices.SortFunc(out, func(a, b DiffEntry) int { return strings.Compare(a.URL, b.URL) })
	return out[0]
}

// TestDiffNotRechecked covers each way the after crawl can miss a check:
// a missing pair is then not rechecked, never resolved.
func TestDiffNotRechecked(t *testing.T) {
	l, path, site := diffOne(t)
	ctx := t.Context()
	before := openSide(t, l, path)

	// A file against itself: every pair's conditions hold, so the table
	// is no stricter than the rules it mirrors.
	self := openSide(t, l, path)
	for _, e := range before.pairs {
		if e.RuleID == "BLOCKED_BY_ROBOTS" {
			// Fires on URLs the crawl did not fetch: in a real diff its
			// pair is either still there or the URL was fetched.
			continue
		}
		reason, err := self.rechecked(ctx, before, e)
		require.NoError(t, err)
		assert.Empty(t, reason, "%s on %s", e.RuleID, e.URL)
	}

	reason := func(mutate func(*diffFile), e DiffEntry) string {
		t.Helper()
		after := openSide(t, l, path)
		if mutate != nil {
			mutate(after)
		}
		r, err := after.rechecked(ctx, before, e)
		require.NoError(t, err)
		return r
	}
	none := int64(0)
	home := site.URL + "/"
	for _, c := range []struct {
		name   string
		rule   string
		mutate func(*diffFile)
		want   string
	}{
		{"an interrupted re-run cleared the findings", "TITLE_TOO_LONG", func(f *diffFile) { f.rulesIncomplete = true }, "interrupted"},
		{"the rule turned off", "TITLE_TOO_LONG", func(f *diffFile) { f.cfg.Rules.Disabled = []string{"TITLE_TOO_LONG"} }, "turned off"},
		{"another threshold", "TITLE_TOO_LONG", func(f *diffFile) {
			f.cfg.Rules.Thresholds = map[string]float64{"TITLE_TOO_LONG.max_chars": 600}
		}, "another threshold (max_chars = 600"},
		{"robots.txt ignored", "BLOCKED_BY_ROBOTS", func(f *diffFile) { f.cfg.Robots = config.RobotsIgnoreReport }, "ignored robots.txt"},
		{"list mode counts no inlinks", "ORPHAN_PAGE", func(f *diffFile) { f.cfg.Mode = config.ModeList }, "list of URLs"},
		{"no sitemap read", "NOT_IN_SITEMAP", func(f *diffFile) { f.sitemapURLs = &none }, "no sitemap URLs"},
		{"no sitemap read (listed URL)", "SITEMAP_NON_200", func(f *diffFile) { f.sitemapURLs = &none }, "no sitemap URLs"},
		{"robots.txt not read", "AI_SEARCH_BLOCKED_TRAINING_ALLOWED", func(f *diffFile) { f.robotsFiles = map[string]string{} }, "robots.txt of this origin"},
		{"robots.txt unreachable", "AI_SEARCH_BLOCKED_TRAINING_ALLOWED", func(f *diffFile) {
			f.robotsFiles = map[string]string{originOf(site.URL): "unreachable"}
		}, "robots.txt of this origin"},
		{"llms.txt not answered", "LLMS_TXT_LINK_ERROR", func(f *diffFile) { f.llmsFiles = map[string]bool{} }, "llms.txt of this origin"},
		{"llms.txt off", "LLMS_TXT_LINK_ERROR", func(f *diffFile) { f.cfg.Agent.LLMsTxt = false }, "did not check llms.txt"},
		{"external links off", "BROKEN_EXTERNAL_LINK", func(f *diffFile) { f.cfg.Filters.CheckExternal = false }, "external links"},
		{"Markdown probe off", "MARKDOWN_NO_VARY", func(f *diffFile) { f.cfg.Agent.MarkdownProbe = false }, "probe for Markdown"},
		{"an incomplete crawl runs no site checks", "TITLE_DUPLICATE", func(f *diffFile) { f.complete = false }, "not complete"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := pairOf(t, before, c.rule)
			if c.rule == "BLOCKED_BY_ROBOTS" {
				e.URL = home // its own URLs were not fetched; take one that was
			}
			assert.Empty(t, reason(nil, e), "unchanged, the after side rechecked it")
			assert.Contains(t, reason(c.mutate, e), c.want)
		})
	}

	// Conditions on the URL as the after crawl saw it, with entries made
	// up for URLs whose answer does not let the rule run.
	missing := pairOf(t, before, "CLIENT_ERROR_4XX").URL
	for _, c := range []struct {
		rule, url, want string
	}{
		{"CONFLICTING_CANONICALS", missing, "did not answer 2xx with HTML (status 4"},
		{"CONFLICTING_ROBOTS_DIRECTIVES", missing, "did not answer 2xx with HTML"},
		{"USAGE_PREF_HEADER_UNRECOGNISED", missing, "did not answer 2xx with HTML"},
		{"BROKEN_INTERNAL_LINK", missing, "did not answer 2xx with HTML"},
		{"NOINDEX", missing, "did not answer 200 (status 4"},
		{"TITLE_CHANGED_BY_JS", home, "did not render"},
		{"AX_UNNAMED_CONTROL", home, "did not render"},
		{"TITLE_MISSING", site.URL + "/never-linked", "did not reach this URL"},
		{"NOT_A_RULE", home, "cannot tell"},
	} {
		got := reason(nil, DiffEntry{RuleID: c.rule, URL: c.url})
		assert.Contains(t, got, c.want, "%s on %s", c.rule, c.url)
	}
	// And the negative: a rule with no page condition on a page that now
	// answers is rechecked.
	assert.Empty(t, reason(nil, DiffEntry{RuleID: "CLIENT_ERROR_4XX", URL: home}))
	assert.Empty(t, reason(nil, DiffEntry{RuleID: "TITLE_MISSING", URL: home}))
}

// TestDiffInterruptedRerun runs the whole diff against an after file
// whose re-run of the rules was interrupted after it cleared the
// findings: nothing is resolved.
func TestDiffInterruptedRerun(t *testing.T) {
	l, before, _ := diffOne(t)
	ctx := t.Context()
	raw, err := os.ReadFile(before)
	require.NoError(t, err)
	after := filepath.Join(t.TempDir(), "after.peakfocal")
	require.NoError(t, os.WriteFile(after, raw, 0o600))
	id, err := l.Open(ctx, after, OpenReadWrite)
	require.NoError(t, err)
	h, err := l.get(id)
	require.NoError(t, err)
	require.NoError(t, h.w.Exec(ctx, store.SetMeta{Key: store.MetaRulesState, Value: "running"}))
	require.NoError(t, h.w.Exec(ctx, store.ClearFindings{All: true}))
	require.NoError(t, l.Close(ctx, id))

	res, err := l.Diff(ctx, DiffRequest{Before: before, After: after})
	require.NoError(t, err)
	assert.Zero(t, res.After.Pairs)
	assert.Empty(t, res.Resolved, "cleared findings are not fixes")
	assert.Empty(t, res.New)
	require.NotEmpty(t, res.NotRechecked)
	assert.Equal(t, res.Before.Pairs, len(res.NotRechecked))
	for _, e := range res.NotRechecked {
		assert.Contains(t, e.Reason, "re-run of the rules in the after file was interrupted")
	}
	assert.Contains(t, strings.Join(res.Notes, " "), "not a complete crawl")
}
