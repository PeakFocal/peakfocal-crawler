// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"bytes"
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

// TestAnalysisScreensOnTheFixtureSite drives the analysis screens'
// services against the real service and a crawl of the whole fixture
// site: findings, examples and their URLs, the comparison (rendering off),
// the agent record, the AI access audit and llms.txt draft, the report
// preview, the site structure, depths and duplicates. It also checks
// that credentials given to StartWith appear in no file.
func TestAnalysisScreensOnTheFixtureSite(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{SlowDelay: 100 * time.Millisecond, OversizeBytes: 300 << 10, GeneratedPages: 20})
	dataDir, profiles := t.TempDir(), t.TempDir()
	svc := service.New(service.Options{DataDir: dataDir, ProfileDir: profiles})
	rec := &recorder{}
	statePath := filepath.Join(t.TempDir(), "state.json")
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: statePath, DataDir: dataDir})
	require.NoError(t, err)
	a.Startup(t.Context())
	t.Cleanup(func() { _ = a.Shutdown(t.Context()) })
	crawls, settings, an := NewCrawlAPI(a), NewSettingsAPI(a), NewAnalysisAPI(a)

	const password, token, proxyPass = "pw-7f3c9e", "tok-51d0aa", "px-90b2c4"
	c := settings.DefaultConfig(t.Context())
	c.StartURL = site.URL + "/"
	c.Store.RawHTML = true
	c.Request.BasicAuth.Username = "tester"
	st, err := crawls.StartWith(t.Context(), c, Secrets{BasicAuthPassword: password, ProxyPassword: proxyPass,
		Headers: map[string]string{"Authorization": "Bearer " + token}})
	require.NoError(t, err)
	id := st.ID
	// The whole fixture site has slow pages and retries: allow a minute.
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		s, err := crawls.Status(t.Context(), id)
		require.NoError(t, err)
		if s.State == service.StateComplete {
			break
		}
		require.True(t, time.Now().Before(deadline), "the crawl did not complete: %s", s.State)
	}

	// Findings: the list, the severity chips and one finding's detail.
	all, err := an.Findings(t.Context(), id, "", 0, 100)
	require.NoError(t, err)
	require.NotEmpty(t, all.Items)
	assert.Equal(t, int64(len(all.Items)), all.Total)
	assert.Positive(t, all.Pages)
	require.Len(t, all.Counts, 4)
	assert.Equal(t, all.Total, all.Counts[0].Count)
	assert.Equal(t, all.Counts[0].Count, all.Counts[1].Count+all.Counts[2].Count+all.Counts[3].Count)
	rank := map[service.Severity]int{"error": 3, "warning": 2, "notice": 1}
	for i := 1; i < len(all.Items); i++ {
		assert.GreaterOrEqual(t, rank[all.Items[i-1].Severity], rank[all.Items[i].Severity], "most severe first")
	}
	for _, f := range all.Items {
		assert.InDelta(t, float64(f.URLCount)/float64(all.Pages), f.Share, 1e-9)
	}
	errs, err := an.Findings(t.Context(), id, "error", 0, 100)
	require.NoError(t, err)
	assert.Equal(t, all.Counts[1].Count, errs.Total)
	for _, f := range errs.Items {
		assert.Equal(t, service.Severity("error"), f.Severity)
	}
	_, err = an.Findings(t.Context(), id, "fatal", 0, 10)
	assert.ErrorIs(t, err, service.ErrInvalid)

	top := all.Items[0]
	d, err := an.Finding(t.Context(), id, top.FindingID)
	require.NoError(t, err)
	assert.NotEmpty(t, d.Why)
	assert.NotEmpty(t, d.Fix)
	assert.NotEmpty(t, d.Rule.Rationale, "every finding links its rationale")
	assert.LessOrEqual(t, len(d.Examples), MaxExamples)
	assert.Equal(t, top.URLCount, d.ExamplesTotal)
	require.NotEmpty(t, d.Patterns.Groups, "URLs grouped by path pattern")
	assert.EqualValues(t, top.URLCount, d.Patterns.Total)
	grouped := 0
	for _, g := range d.Patterns.Groups {
		grouped += g.Count
	}
	assert.Equal(t, d.Patterns.Grouped, grouped)
	urls, err := an.FindingURLs(t.Context(), id, top.FindingID, 0, 2)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(urls.Items), 2)

	// The comparison of a page that was not rendered says so.
	cmp, err := an.Compare(t.Context(), id, site.URL+"/")
	require.NoError(t, err)
	assert.False(t, cmp.Render.Rendered)
	assert.NotEmpty(t, cmp.Render.Unavailable)
	sc, err := an.CompareSources(t.Context(), id, site.URL+"/")
	require.NoError(t, err)
	assert.NotEmpty(t, sc.Unavailable, "no rendered DOM to compare with")
	_, err = an.Compare(t.Context(), id, site.URL+"/never-crawled")
	assert.ErrorIs(t, err, service.ErrNotFound)

	// Save both writes nothing without a rendered DOM.
	dir := t.TempDir()
	saved, err := an.SaveSources(t.Context(), id, site.URL+"/", dir)
	require.ErrorIs(t, err, service.ErrNotFound)
	assert.Empty(t, saved)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
	p1, err := writeNew(dir, "site.test-a", ".raw.html", []byte("one"))
	require.NoError(t, err)
	p2, err := writeNew(dir, "site.test-a", ".raw.html", []byte("two"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "site.test-a.raw.html"), p1)
	assert.Equal(t, filepath.Join(dir, "site.test-a-1.raw.html"), p2, "the number goes before the suffix")

	// The agent record.
	r, err := an.AgentRecord(t.Context(), id, site.URL+"/")
	require.NoError(t, err)
	require.NotNil(t, r.Agent)
	assert.NotEmpty(t, r.Agent.Tokens.Heuristic, "token counts say they are estimates")
	require.NotNil(t, r.NonRendering)

	// The AI access audit and the llms.txt draft.
	acc, err := an.AIAccess(t.Context(), id)
	require.NoError(t, err)
	require.NotEmpty(t, acc.Origins)
	assert.NotEmpty(t, acc.Origins[0].Agents)
	draft, err := an.DraftLLMsTxt(t.Context(), id, 10)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(draft.Text, "# "))
	out := filepath.Join(t.TempDir(), "llms.txt")
	p, err := an.SaveLLMsTxt(t.Context(), id, 10, out)
	require.NoError(t, err)
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	assert.Equal(t, draft.Text, string(b))
	_, err = an.SaveLLMsTxt(t.Context(), id, 10, " ")
	assert.ErrorIs(t, err, service.ErrInvalid)

	// The report preview: both documents and the score, no assessments.
	rep, err := an.Report(t.Context(), id, false)
	require.NoError(t, err)
	assert.Contains(t, rep.HTML, "<html")
	assert.Contains(t, rep.Markdown, "# ")
	assert.NotContains(t, rep.Markdown, "Proposed", "no process labels in the report")
	assert.False(t, rep.Assessments.Stored)
	assert.False(t, rep.IncludedAssessments)

	// Site structure: origins, then folders under the start origin.
	root, err := an.Structure(t.Context(), id, "", 0, 50)
	require.NoError(t, err)
	require.NotEmpty(t, root.Items)
	assert.Equal(t, site.URL+"/", root.Items[0].Path)
	sub, err := an.Structure(t.Context(), id, site.URL+"/", 0, 100)
	require.NoError(t, err)
	var sum int64
	paths := map[string]bool{}
	for _, f := range sub.Items {
		sum += f.URLs
		paths[f.Path] = true
	}
	assert.Equal(t, root.Items[0].URLs, sum, "the children add up to their parent")
	assert.True(t, paths[site.URL+"/gen/"])
	_, err = an.Structure(t.Context(), id, "no-scheme/", 0, 10)
	assert.ErrorIs(t, err, service.ErrInvalid)
	depths, err := an.Depths(t.Context(), id)
	require.NoError(t, err)
	require.NotEmpty(t, depths)
	assert.Equal(t, 0, depths[0].Depth)

	// Duplicates: groups largest first, then a group's URLs.
	dups, err := an.Duplicates(t.Context(), id, "", 0, 50)
	require.NoError(t, err)
	require.NotEmpty(t, dups.Items, "the fixture has duplicate titles and content")
	for i := 1; i < len(dups.Items); i++ {
		assert.GreaterOrEqual(t, dups.Items[i-1].Size, dups.Items[i].Size)
	}
	mem, err := an.DuplicateMembers(t.Context(), id, dups.Items[0].ID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, dups.Items[0].Size, mem.Total)
	titles, err := an.Duplicates(t.Context(), id, "title", 0, 50)
	require.NoError(t, err)
	for _, g := range titles.Items {
		assert.Equal(t, "title", g.Kind)
	}
	_, err = an.Duplicates(t.Context(), id, "colour", 0, 50)
	assert.ErrorIs(t, err, service.ErrInvalid)

	// No secret is in the crawl file, the state file or a profile.
	require.NoError(t, settings.SaveProfile(t.Context(), "with-auth", c))
	require.NoError(t, crawls.Close(t.Context(), id))
	var files []string
	for _, root := range []string{dataDir, profiles, filepath.Dir(statePath)} {
		require.NoError(t, filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err == nil && fi.Mode().IsRegular() {
				files = append(files, p)
			}
			return err
		}))
	}
	require.NotEmpty(t, files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, secret := range []string{password, token, proxyPass} {
			assert.False(t, bytes.Contains(b, []byte(secret)), "%s holds a secret", f)
		}
	}
}
