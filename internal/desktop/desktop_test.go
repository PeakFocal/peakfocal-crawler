// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func TestNewNeedsServiceAndEmitter(t *testing.T) {
	_, err := New(Options{Emitter: &recorder{}})
	assert.Error(t, err)
	_, err = New(Options{Service: newFake()})
	assert.Error(t, err)
}

// The stats pump emits at most one stats event per interval however fast
// the service reports, only when something changed, every state change,
// and the last status when the stream ends.
func TestStatsAreThrottled(t *testing.T) {
	svc := newFake()
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "s.json"), StatsInterval: 50 * time.Millisecond})
	require.NoError(t, err)
	a.Startup(t.Context())
	require.NoError(t, a.watch("c1"))
	require.NoError(t, a.watch("c1"), "a second watch of the same crawl is a no-op")

	start := time.Now()
	st := svc.status
	for i := range 100 {
		st.Counters.Done = int64(i)
		st.UpdatedAt = time.Now()
		svc.watch <- st
		time.Sleep(2 * time.Millisecond)
	}
	// The same status again (only the time differs) is not news.
	for range 20 {
		st.UpdatedAt = time.Now()
		svc.watch <- st
	}
	st.State = service.StatePaused
	svc.watch <- st
	close(svc.watch)
	waitFor(t, "the pump to end", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.watches) == 0
	})
	elapsed := time.Since(start)

	stats := rec.named(EventCrawlStats)
	maxStats := int(elapsed/(50*time.Millisecond)) + 2
	assert.LessOrEqual(t, len(stats), maxStats, "at most one stats event per interval (%d in %s)", len(stats), elapsed)
	assert.GreaterOrEqual(t, len(stats), 2)
	for i := 1; i < len(stats); i++ {
		// The recorder's clock reads a moment after the pump's, by more on
		// a loaded machine; allow a fifth of the interval.
		assert.GreaterOrEqual(t, stats[i].at.Sub(stats[i-1].at), 50*time.Millisecond-10*time.Millisecond, "events %d and %d too close", i-1, i)
	}
	last := payload[CrawlStats](t, stats[len(stats)-1])
	assert.Equal(t, int64(99), last.Status.Counters.Done, "the final status is always delivered")
	assert.Equal(t, service.StatePaused, last.Status.State)
	assert.Positive(t, last.MemoryBytes)

	states := rec.named(EventCrawlState)
	require.Len(t, states, 2, "the first state and the change to paused")
	assert.Equal(t, StateChange{ID: "c1", To: service.StateRunning}, states[0].data)
	assert.Equal(t, StateChange{ID: "c1", From: service.StateRunning, To: service.StatePaused}, states[1].data)

	changed := rec.named(EventCrawlChanged)
	assert.LessOrEqual(t, len(changed), len(stats), "data-changed events are throttled with the stats")
	assert.Equal(t, int64(99), payload[DataChanged](t, changed[len(changed)-1]).Done)
}

func TestStatsNotRepeatedWhenNothingChanges(t *testing.T) {
	svc := newFake()
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "s.json"), StatsInterval: 10 * time.Millisecond})
	require.NoError(t, err)
	a.Startup(t.Context())
	require.NoError(t, a.watch("c1"))
	st := svc.status
	for range 5 {
		st.UpdatedAt = time.Now()
		svc.watch <- st
		time.Sleep(25 * time.Millisecond)
	}
	close(svc.watch)
	waitFor(t, "the pump to end", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.watches) == 0 })
	assert.Len(t, rec.named(EventCrawlStats), 1, "an unchanged crawl sends one stats event")
	assert.Len(t, rec.named(EventCrawlChanged), 1)
}

func TestElapsedTimeCountsRunningOnly(t *testing.T) {
	svc := newFake()
	a, rec := newTestApp(t, svc)
	require.NoError(t, a.watch("c1"))
	st := svc.status
	// Started long ago (a reopened file): that time is not elapsed time.
	st.StartedAt = time.Now().Add(-72 * time.Hour)
	st.UpdatedAt = time.Now()
	svc.watch <- st
	time.Sleep(120 * time.Millisecond)
	st.State = service.StatePaused
	svc.watch <- st
	close(svc.watch)
	waitFor(t, "the pump to end", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.watches) == 0 })
	stats := rec.named(EventCrawlStats)
	last := payload[CrawlStats](t, stats[len(stats)-1])
	assert.GreaterOrEqual(t, last.ElapsedMs, int64(100))
	assert.Less(t, last.ElapsedMs, int64(5000), "only the time seen running counts")
}

func TestStatsKeepPaceWithABusyCrawl(t *testing.T) {
	svc := newFake()
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "s.json"), StatsInterval: 50 * time.Millisecond})
	require.NoError(t, err)
	a.Startup(t.Context())
	require.NoError(t, a.watch("c1"))
	st := svc.status
	start := time.Now()
	for i := 0; time.Since(start) < 600*time.Millisecond; i++ {
		st.Counters.Done = int64(i)
		svc.watch <- st
		time.Sleep(5 * time.Millisecond)
	}
	close(svc.watch)
	waitFor(t, "the pump to end", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.watches) == 0 })
	n := len(rec.named(EventCrawlStats))
	// 600 ms at one event per 50 ms is 12; allow slack for a loaded
	// machine, but not the half rate (6) a ticker-only pump gave.
	assert.GreaterOrEqual(t, n, 7, "a busy crawl gets about one stats event per interval")
	assert.LessOrEqual(t, n, 14)
}

func TestOldPumpLeavesANewWatchAlone(t *testing.T) {
	a, _ := newTestApp(t, newFake())
	old := &watcher{cancel: func() {}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	current := &watcher{cancel: cancel}
	a.mu.Lock()
	a.watches["c1"] = current
	a.mu.Unlock()
	a.endWatch("c1", old)
	a.mu.Lock()
	assert.Same(t, current, a.watches["c1"], "a reopened crawl keeps its pump")
	a.mu.Unlock()
	assert.NoError(t, ctx.Err())
	a.endWatch("c1", current)
	assert.Error(t, ctx.Err())
	a.mu.Lock()
	assert.Empty(t, a.watches)
	a.mu.Unlock()
}

func TestFailedOpenLeavesNothingOpen(t *testing.T) {
	svc := newFake()
	svc.watchErr = errors.New("watch failed")
	a, _ := newTestApp(t, svc)
	_, err := NewCrawlAPI(a).Open(t.Context(), "/tmp/c1.peakfocal")
	require.ErrorContains(t, err, "watch failed")
	assert.Equal(t, []service.CrawlID{"c1"}, svc.closed, "the file is closed again")
	r, err := NewSettingsAPI(a).Recent()
	require.NoError(t, err)
	assert.Empty(t, r, "a file that could not be opened is not recent")
}

func TestStopOnlyOnce(t *testing.T) {
	svc := newFake()
	block := make(chan struct{})
	svc.stopFn = func() error { <-block; return nil }
	a, rec := newTestApp(t, svc)
	c := NewCrawlAPI(a)
	_, err := c.Stop(t.Context(), "c1")
	require.NoError(t, err)
	_, err = c.Stop(t.Context(), "c1")
	assert.ErrorIs(t, err, service.ErrState, "a second Stop while the first runs is refused")
	close(block)
	waitFor(t, "the job", func() bool { return len(rec.named(EventJobProgress)) == 2 })
	waitFor(t, "stop to be allowed again", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.stopping) == 0 })
	_, err = c.Stop(t.Context(), "c1")
	assert.NoError(t, err)
}

func TestNoWorkAfterShutdown(t *testing.T) {
	svc := newFake()
	a, _ := newTestApp(t, svc)
	require.NoError(t, a.Shutdown(t.Context()))
	_, err := NewExportAPI(a).Start(t.Context(), ExportInput{CrawlID: "c1", Format: service.ExportCSV, Path: "/x.csv"})
	assert.ErrorIs(t, err, errClosed)
	_, err = NewCrawlAPI(a).Stop(t.Context(), "c1")
	assert.ErrorIs(t, err, errClosed)
	_, err = NewSettingsAPI(a).InstallBrowser(t.Context())
	assert.ErrorIs(t, err, errClosed)
}

func TestSectionsAreValidQueries(t *testing.T) {
	ids := map[string]bool{}
	for _, s := range Sections() {
		assert.False(t, ids[s.ID], "duplicate section %s", s.ID)
		ids[s.ID] = true
		assert.Contains(t, []string{GroupOverview, GroupCrawl, GroupAnalysis, GroupPage}, s.Group)
		assert.Contains(t, []string{ScreenGrid, ScreenOverview, ScreenFindings, ScreenStructure, ScreenDuplicates, ScreenCompare, ScreenAgent,
			ScreenAIAccess, ScreenReport}, s.Screen, s.ID)
		if s.View == "" {
			assert.NotEqual(t, ScreenGrid, s.Screen, "a grid needs a view")
			_, _, err := GridRequest{Section: s.ID}.request()
			require.ErrorIs(t, err, service.ErrInvalid, "a screen-only section has no rows")
			continue
		}
		q, _, err := GridRequest{Section: s.ID}.request()
		require.NoError(t, err, s.ID)
		_, err = q.Validate()
		require.NoError(t, err, "section %s builds an invalid query", s.ID)
		if s.InspectField != "" {
			assert.Contains(t, q.Fields, s.InspectField, s.ID)
		}
		if s.TypeFilters {
			assert.Equal(t, query.ViewURLs, s.View, "type chips filter content_type of the URL list")
		}
	}
	for _, tf := range TypeFilters() {
		q, _, err := GridRequest{Section: "all", TypeFilter: tf.ID}.request()
		require.NoError(t, err, tf.ID)
		_, err = q.Validate()
		require.NoError(t, err, "type filter %s", tf.ID)
	}
}

func TestGridRequest(t *testing.T) {
	q, sec, err := GridRequest{Section: "internal_html", TypeFilter: "css", Search: " /blog ", Fields: []string{"title"},
		Sort: []query.Sort{{Field: "title", Desc: true}}, Offset: 200, Limit: 100, CountTotal: true,
		Conds: []GridCond{{Field: "status_code", Op: query.OpGe, Value: "400"}, {Field: "depth", Op: query.OpIn, Values: []string{"1", "2"}},
			{Field: "canonical", Op: query.OpIsNull, Value: "ignored"}}}.request()
	require.NoError(t, err)
	assert.Equal(t, "internal_html", sec.ID)
	assert.Equal(t, []string{"url", "title"}, q.Fields, "the inspect field is fetched first even when hidden")
	assert.Equal(t, []query.Sort{{Field: "title", Desc: true}}, q.Sort)
	assert.Equal(t, 200, q.Offset)
	assert.True(t, q.CountTotal)
	// Section filter (internal HTML), no chip (the section has none), the
	// search on the URL, then the extra conditions.
	assert.Equal(t, []query.Cond{
		{Field: "is_internal", Op: query.OpEq, Value: true},
		{Field: "content_type", Op: query.OpPrefix, Value: "text/html"},
		{Field: "url", Op: query.OpContains, Value: "/blog"},
		{Field: "status_code", Op: query.OpGe, Value: "400"},
		{Field: "depth", Op: query.OpIn, Values: []any{"1", "2"}},
		{Field: "canonical", Op: query.OpIsNull},
	}, q.Filter.Conds)
	v, err := q.Validate()
	require.NoError(t, err)
	assert.Equal(t, int64(400), v.Filter.Conds[3].Value, "text values are converted by the query layer")

	q, _, err = GridRequest{Section: "all", TypeFilter: "images"}.request()
	require.NoError(t, err)
	assert.Equal(t, []query.Cond{{Field: "content_type", Op: query.OpPrefix, Value: "image/"}}, q.Filter.Conds)
	assert.Equal(t, []query.Sort{{Field: "id"}}, q.Sort, "default order is crawl order")

	for _, bad := range []GridRequest{{Section: "nope"}, {Section: "all", TypeFilter: "nope"}} {
		_, _, err := bad.request()
		assert.ErrorIs(t, err, service.ErrInvalid)
	}
}

func TestRowsAsText(t *testing.T) {
	svc := newFake()
	svc.result = query.Result{View: query.ViewURLs,
		Columns: []query.Column{{Name: "url", Type: query.TypeString}, {Name: "status_code", Type: query.TypeInt},
			{Name: "indexable", Type: query.TypeBool}, {Name: "fetched_at", Type: query.TypeTime}, {Name: "x", Type: query.TypeFloat}},
		Rows:  [][]any{{"https://a.test/<script>", int64(200), true, int64(1763805600000), 0.25}, {"https://a.test/b", nil, false, nil, nil}},
		Total: 2, Limit: 100}
	a, _ := newTestApp(t, svc)
	w, err := NewDataAPI(a).Rows(t.Context(), GridRequest{CrawlID: "c1", Section: "all", Limit: 100})
	require.NoError(t, err)
	assert.Equal(t, 0, w.InspectColumn)
	require.Len(t, w.Rows, 2)
	s := func(v string) *string { return &v }
	assert.Equal(t, []*string{s("https://a.test/<script>"), s("200"), s("true"), s("2025-11-22T10:00:00Z"), s("0.25")}, w.Rows[0].Cells,
		"cells are plain text; markup in crawled values is left for the interface to escape")
	assert.Equal(t, []*string{s("https://a.test/b"), nil, s("false"), nil, nil}, w.Rows[1].Cells)
	assert.Equal(t, int64(2), w.Total)

	svc.rowsErr = errors.New("boom")
	_, err = NewDataAPI(a).Rows(t.Context(), GridRequest{CrawlID: "c1", Section: "all"})
	assert.ErrorContains(t, err, "boom")
}

func TestCounts(t *testing.T) {
	svc := newFake()
	svc.result = query.Result{Columns: []query.Column{{Name: "url", Type: query.TypeString}}, Total: 42}
	a, _ := newTestApp(t, svc)
	counts, err := NewDataAPI(a).Counts(t.Context(), "c1")
	require.NoError(t, err)
	got := map[string]int64{}
	for _, c := range counts {
		got[c.ID] = c.Count
	}
	assert.Equal(t, int64(42), got["all"])
	assert.Equal(t, int64(42), got["issues"], "issues count the deterministic findings")
	assert.NotContains(t, got, "structure", "screens not built yet have no count")
	assert.Empty(t, svc.rows, "counts never read rows")
	views := map[query.View]int{}
	for _, v := range svc.counts {
		views[v]++
	}
	for v, n := range views {
		assert.Equal(t, 1, n, "the sections of view %s are counted in one call", v)
	}
	svc.rowsErr = service.ErrNotFound
	_, err = NewDataAPI(a).Counts(t.Context(), "gone")
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestOpenFallsBackToReadOnly(t *testing.T) {
	svc := newFake()
	svc.openErr[service.OpenReadWrite] = errors.New("database is locked")
	a, _ := newTestApp(t, svc)
	_, err := NewCrawlAPI(a).Open(t.Context(), "/tmp/c1.peakfocal")
	require.NoError(t, err)
	assert.Equal(t, []service.OpenMode{service.OpenReadWrite, service.OpenReadOnly}, svc.opened)

	svc = newFake()
	svc.openErr[service.OpenReadWrite] = service.ErrNotFound
	a, _ = newTestApp(t, svc)
	_, err = NewCrawlAPI(a).Open(t.Context(), "/tmp/missing.peakfocal")
	assert.ErrorIs(t, err, service.ErrNotFound, "a missing file is not retried read-only")
	assert.Len(t, svc.opened, 1)

	_, err = NewCrawlAPI(a).Open(t.Context(), "  ")
	assert.ErrorIs(t, err, service.ErrInvalid)
}

func TestRecentCrawls(t *testing.T) {
	svc := newFake()
	dir := t.TempDir()
	path := filepath.Join(dir, "c1"+brand.FileExt)
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	svc.status.Path = path
	svc.status.Counters = service.Counters{Done: 10, Failed: 2}
	a, _ := newTestApp(t, svc)
	_, err := NewCrawlAPI(a).Open(t.Context(), path)
	require.NoError(t, err)
	s := NewSettingsAPI(a)
	r, err := s.Recent()
	require.NoError(t, err)
	require.Len(t, r, 1)
	assert.Equal(t, "c1"+brand.FileExt, r[0].Name)
	assert.Equal(t, int64(12), r[0].URLs)
	assert.False(t, r[0].Missing)

	svc.status.Counters.Done = 50
	require.NoError(t, NewCrawlAPI(a).Close(t.Context(), "c1"))
	r, _ = s.Recent()
	assert.Equal(t, int64(52), r[0].URLs, "closing records the final count")
	assert.Equal(t, []service.CrawlID{"c1"}, svc.closed)

	require.NoError(t, os.Remove(path))
	r, _ = s.Recent()
	assert.True(t, r[0].Missing, "a deleted file is marked, not dropped")
	require.NoError(t, s.ForgetRecent(path))
	r, _ = s.Recent()
	assert.Empty(t, r)

	// The state file is the app's own: owner-only, and no crawl data.
	fi, err := os.Stat(a.state.path)
	require.NoError(t, err)
	if fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("state file mode %v is readable by others", fi.Mode().Perm())
	}
}

func TestRecentListIsCapped(t *testing.T) {
	var list []Recent
	for i := range MaxRecent + 5 {
		list = touch(list, Recent{Path: strings.Repeat("x", i+1)})
	}
	assert.Len(t, list, MaxRecent)
	assert.Equal(t, strings.Repeat("x", MaxRecent+5), list[0].Path, "newest first")
	list = touch(list, Recent{Path: "x"})
	assert.Equal(t, "x", list[0].Path)
	n := 0
	for _, e := range list {
		if e.Path == "x" {
			n++
		}
	}
	assert.Equal(t, 1, n, "touching a path moves it, never duplicates it")
	assert.Len(t, forget(list, "x"), MaxRecent-1)
}

func TestCorruptStateFileStartsEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	require.NoError(t, os.WriteFile(p, []byte("{not json"), 0o600))
	s := &stateStore{path: p}
	st, err := s.read()
	require.NoError(t, err)
	assert.Empty(t, st.Recent)
	require.NoError(t, s.update(func(st *appState) { st.ActiveProfile = "fast" }))
	st, err = s.read()
	require.NoError(t, err)
	assert.Equal(t, "fast", st.ActiveProfile)
}

func TestProfiles(t *testing.T) {
	svc := newFake()
	a, _ := newTestApp(t, svc)
	s := NewSettingsAPI(a)
	c := config.Default()
	c.StartURL, c.URLs, c.SitemapURL = "https://a.test/", []string{"https://a.test/x"}, "https://a.test/s.xml"
	c.Speed.Workers = 9
	require.NoError(t, s.SaveProfile(t.Context(), "fast", c))
	assert.Empty(t, svc.saved.StartURL, "a profile holds settings, not the crawl target")
	assert.Empty(t, svc.saved.URLs)
	assert.Empty(t, svc.saved.SitemapURL)
	assert.Equal(t, 9, svc.saved.Speed.Workers)

	ap, err := s.ActiveProfile(t.Context())
	require.NoError(t, err)
	assert.Empty(t, ap.Name, "the defaults are active until a profile is chosen")

	require.NoError(t, s.SetActiveProfile(t.Context(), "fast"))
	ap, err = s.ActiveProfile(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "fast", ap.Name)
	assert.Equal(t, 9, ap.Config.Speed.Workers)

	assert.ErrorIs(t, s.SetActiveProfile(t.Context(), "missing"), service.ErrNotFound)

	// A profile deleted elsewhere falls back to the defaults with a note.
	delete(svc.profiles, "fast")
	ap, err = s.ActiveProfile(t.Context())
	require.NoError(t, err)
	assert.Empty(t, ap.Name)
	assert.Contains(t, ap.Note, "fast")

	require.NoError(t, s.SetActiveProfile(t.Context(), ""))
	svc.profiles["slow"] = config.Default()
	require.NoError(t, s.SetActiveProfile(t.Context(), "slow"))
	require.NoError(t, s.DeleteProfile(t.Context(), "slow"))
	ap, _ = s.ActiveProfile(t.Context())
	assert.Empty(t, ap.Name, "deleting the active profile makes the defaults active")
	assert.Empty(t, ap.Note)
}

func TestAppInfo(t *testing.T) {
	a, _ := newTestApp(t, newFake())
	i := NewSettingsAPI(a).AppInfo()
	assert.Equal(t, brand.Name, i.Name)
	assert.Equal(t, brand.FileExt, i.FileExt)
	assert.Equal(t, "/data", i.DataDir)
	assert.Equal(t, Licence, i.Licence)
	assert.NotEmpty(t, NewSettingsAPI(a).UserAgents())
}

func TestExportJob(t *testing.T) {
	svc := newFake()
	a, rec := newTestApp(t, svc)
	e := NewExportAPI(a)
	id, err := e.Start(t.Context(), ExportInput{CrawlID: "c1", Format: service.ExportCSV, Path: "/out/x.csv",
		Grid: GridRequest{Section: "client_errors", Search: "blog", Offset: 500, Limit: 10, CountTotal: true}})
	require.NoError(t, err)
	waitFor(t, "the export to finish", func() bool { return len(rec.named(EventJobProgress)) == 2 })
	ev := rec.named(EventJobProgress)
	assert.Equal(t, JobProgress{JobID: id, Kind: JobExport, Stage: StageRunning, Total: -1, CrawlID: "c1", Path: "/out/x.csv"}, ev[0].data)
	done := payload[JobProgress](t, ev[1])
	assert.Equal(t, StageDone, done.Stage)
	assert.Equal(t, int64(7), done.Items)
	require.Len(t, svc.exported, 1)
	q := svc.exported[0].Query
	assert.Equal(t, query.ViewURLs, q.View)
	assert.Zero(t, q.Offset, "exports stream every matching row")
	assert.False(t, q.CountTotal)
	assert.Contains(t, q.Filter.Conds, query.Cond{Field: "url", Op: query.OpContains, Value: "blog"}, "the export keeps the grid's filters")

	// The export has exactly the chosen columns (the grid adds the URL
	// for the inspector; the file does not).
	_, err = e.Start(t.Context(), ExportInput{CrawlID: "c1", Format: service.ExportCSV, Path: "/out/y.csv",
		Grid: GridRequest{Section: "all", Fields: []string{"status_code", "title"}}})
	require.NoError(t, err)
	waitFor(t, "the second export", func() bool { return len(rec.named(EventJobProgress)) == 4 })
	assert.Equal(t, []string{"status_code", "title"}, svc.exported[1].Query.Fields)

	// Whole-crawl formats ignore the grid.
	_, err = e.Start(t.Context(), ExportInput{CrawlID: "c1", Format: service.ExportReportHTML, Path: "/out/r.html", Grid: GridRequest{Section: "nope"}})
	require.NoError(t, err)
	waitFor(t, "the report", func() bool { return len(rec.named(EventJobProgress)) == 6 })
	assert.Empty(t, svc.exported[2].Query.View)

	for _, bad := range []ExportInput{{Format: "pdf", Path: "/x"}, {Format: service.ExportCSV, Path: " "},
		{Format: service.ExportCSV, Path: "/x", Grid: GridRequest{Section: "nope"}}} {
		_, err := e.Start(t.Context(), bad)
		assert.ErrorIs(t, err, service.ErrInvalid)
	}
}

func TestJobsCanBeCancelledAndFail(t *testing.T) {
	svc := newFake()
	started := make(chan struct{})
	svc.exportFn = func(ctx context.Context) (service.ExportResult, error) {
		close(started)
		<-ctx.Done()
		return service.ExportResult{}, ctx.Err()
	}
	a, rec := newTestApp(t, svc)
	id, err := NewExportAPI(a).Start(t.Context(), ExportInput{CrawlID: "c1", Format: service.ExportNDJSON, Path: "/x.ndjson"})
	require.NoError(t, err)
	<-started
	NewExportAPI(a).Cancel(id)
	waitFor(t, "the cancelled job", func() bool { return len(rec.named(EventJobProgress)) == 2 })
	end := payload[JobProgress](t, rec.named(EventJobProgress)[1])
	assert.Equal(t, StageFailed, end.Stage)
	assert.Contains(t, end.Error, "canceled")

	svc.stopErr = service.ErrState
	job, err := NewCrawlAPI(a).Stop(t.Context(), "c1")
	require.NoError(t, err)
	waitFor(t, "the analysis job", func() bool { return len(rec.named(EventJobProgress)) == 4 })
	ev := rec.named(EventJobProgress)
	assert.Equal(t, job, payload[JobProgress](t, ev[3]).JobID)
	assert.Equal(t, JobAnalysis, payload[JobProgress](t, ev[3]).Kind)
	assert.Equal(t, StageFailed, payload[JobProgress](t, ev[3]).Stage)
}

func TestShutdownClosesCrawls(t *testing.T) {
	svc := newFake()
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "s.json")})
	require.NoError(t, err)
	a.Startup(t.Context())
	require.NoError(t, a.watch("c1"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, a.Shutdown(ctx))
	assert.Equal(t, []service.CrawlID{"c1"}, svc.closed)
}

func TestBrandModuleIsCurrent(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "generated", "brand.ts"))
	require.NoError(t, err)
	assert.Equal(t, BrandTS(), string(b), "run go generate ./internal/desktop")
	assert.Contains(t, BrandTS(), "name: \""+brand.Name+"\"")
	lic, err := os.ReadFile(filepath.Join("..", "..", "LICENSE"))
	require.NoError(t, err)
	b, err = os.ReadFile(filepath.Join("..", "..", "frontend", "src", "generated", "licence.ts"))
	require.NoError(t, err)
	assert.Equal(t, LicenceTS(string(lic)), string(b), "run go generate ./internal/desktop")
	assert.Contains(t, string(lic), "Apache License")
}

func TestDataDir(t *testing.T) {
	home := t.TempDir()
	assert.Equal(t, filepath.Join(home, brand.Name), dataDirUnder(home))
	require.NoError(t, os.Mkdir(filepath.Join(home, "Documents"), 0o700))
	assert.Equal(t, filepath.Join(home, "Documents", brand.Name), dataDirUnder(home))
}
