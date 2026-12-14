// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestCrawlThroughTheDesktopServices runs what a desktop user does
// against the real service and the local fixture site: configure, start,
// follow the events, browse the grid and the inspector, export, close
// and reopen from the recent list. No display is needed.
func TestCrawlThroughTheDesktopServices(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 40})
	dataDir := t.TempDir()
	svc := service.New(service.Options{DataDir: dataDir, ProfileDir: t.TempDir()})
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "state.json"), DataDir: dataDir})
	require.NoError(t, err)
	a.Startup(t.Context())
	crawls, data, exports, settings := NewCrawlAPI(a), NewDataAPI(a), NewExportAPI(a), NewSettingsAPI(a)

	c := settings.DefaultConfig(t.Context())
	c.StartURL = site.URL + "/gen/0"
	c.Filters.Include = []string{"/gen/"}
	c.Store.RawHTML = true
	require.NoError(t, settings.ValidateConfig(t.Context(), c))
	st, err := crawls.Start(t.Context(), c)
	require.NoError(t, err)
	assert.Equal(t, 5, st.Workers)
	id := st.ID

	waitFor(t, "the crawl to complete", func() bool {
		for _, e := range rec.named(EventCrawlState) {
			if payload[StateChange](t, e).To == service.StateComplete {
				return true
			}
		}
		return false
	})
	waitFor(t, "the final stats", func() bool {
		s := rec.named(EventCrawlStats)
		return len(s) > 0 && payload[CrawlStats](t, s[len(s)-1]).Status.State == service.StateComplete
	})
	stats := rec.named(EventCrawlStats)
	for i := 1; i < len(stats); i++ {
		// The recorder's clock reads a moment after the pump's; a loaded
		// CI machine can delay one recording more than another.
		assert.GreaterOrEqual(t, stats[i].at.Sub(stats[i-1].at), DefaultStatsInterval-50*time.Millisecond, "stats at most four times a second")
	}
	final := payload[CrawlStats](t, stats[len(stats)-1]).Status
	assert.GreaterOrEqual(t, final.Counters.Done, int64(40), "40 pages, plus robots.txt and llms.txt checks")

	// The grid: a window, a count, sorting and the URL filter in Go.
	w, err := data.Rows(t.Context(), GridRequest{CrawlID: id, Section: "internal_html", Limit: 10, CountTotal: true,
		Sort: []query.Sort{{Field: "url", Desc: true}}})
	require.NoError(t, err)
	assert.Equal(t, int64(40), w.Total)
	assert.Len(t, w.Rows, 10, "only the window is returned")
	assert.True(t, w.HasMore)
	first := *w.Rows[0].Cells[w.InspectColumn]
	assert.True(t, strings.HasPrefix(first, site.URL+"/gen/"))
	w2, err := data.Rows(t.Context(), GridRequest{CrawlID: id, Section: "internal_html", Offset: 10, Limit: 10,
		Sort: []query.Sort{{Field: "url", Desc: true}}})
	require.NoError(t, err)
	assert.Less(t, *w2.Rows[0].Cells[w2.InspectColumn], first, "the next window continues the sort")
	f, err := data.Rows(t.Context(), GridRequest{CrawlID: id, Section: "all", Search: "/gen/1", CountTotal: true, Limit: 100})
	require.NoError(t, err)
	assert.Equal(t, int64(11), f.Total, "/gen/1 and /gen/10 to /gen/19")

	counts, err := data.Counts(t.Context(), id)
	require.NoError(t, err)
	byID := map[string]int64{}
	for _, c := range counts {
		byID[c.ID] = c.Count
	}
	assert.Equal(t, int64(40), byID["internal_html"])
	assert.GreaterOrEqual(t, byID["all"], int64(40))

	// The inspector.
	page := site.URL + "/gen/0"
	d, err := data.Details(t.Context(), id, page)
	require.NoError(t, err)
	require.NotNil(t, d.Values["status_code"])
	assert.Equal(t, "200", *d.Values["status_code"])
	assert.NotEmpty(t, d.Provenance)
	out, err := data.Links(t.Context(), id, page, service.LinksOut, 0, 50)
	require.NoError(t, err)
	assert.NotEmpty(t, out.Items)
	src, err := data.Source(t.Context(), id, page, service.RepRaw, 0)
	require.NoError(t, err)
	assert.Contains(t, src.Content, "<html", "the raw HTML comes back as text, unchanged")
	assert.Equal(t, src.Offset+len(src.Content), src.NextOffset)
	_, err = data.Source(t.Context(), id, page, service.RepMetadata, 0)
	assert.ErrorIs(t, err, service.ErrInvalid)
	_, err = data.Details(t.Context(), id, site.URL+"/not-crawled")
	assert.ErrorIs(t, err, service.ErrNotFound)

	// An export of the current view.
	csv := filepath.Join(t.TempDir(), "view.csv")
	job, err := exports.Start(t.Context(), ExportInput{CrawlID: id, Format: service.ExportCSV, Path: csv,
		Grid: GridRequest{Section: "all", Search: "/gen/1"}})
	require.NoError(t, err)
	var done JobProgress
	waitFor(t, "the export", func() bool {
		for _, e := range rec.named(EventJobProgress) {
			if p := payload[JobProgress](t, e); p.JobID == job && p.Stage != StageRunning {
				done = p
				return true
			}
		}
		return false
	})
	require.Equal(t, StageDone, done.Stage, done.Error)
	assert.Equal(t, int64(11), done.Items)
	b, err := os.ReadFile(csv)
	require.NoError(t, err)
	assert.Equal(t, 12, strings.Count(string(b), "\n"), "a header and the 11 filtered rows")

	// Close, then reopen from the recent list.
	require.NoError(t, crawls.Close(t.Context(), id))
	recent, err := settings.Recent()
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, final.Counters.Done+final.Counters.Failed, recent[0].URLs)
	assert.Equal(t, page, recent[0].StartURL)
	st, err = crawls.Open(t.Context(), recent[0].Path)
	require.NoError(t, err)
	assert.Equal(t, service.StateComplete, st.State)
	assert.False(t, st.ReadOnly)
	require.NoError(t, a.Shutdown(t.Context()))
	list, err := crawls.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, list, "shutdown closes every crawl")

	// Profiles are TOML files that leave out the target.
	c.Speed.Workers = 3
	require.NoError(t, settings.SaveProfile(t.Context(), "gentle", c))
	got, err := settings.LoadProfile(t.Context(), "gentle")
	require.NoError(t, err)
	assert.Equal(t, 3, got.Speed.Workers)
	assert.Empty(t, got.StartURL)
	assert.Equal(t, config.RobotsRespect, got.Robots)
}

// TestPauseResumeStop drives the crawl controls of the top bar against
// the real service: pause, resume, then stop, whose analysis pass runs as
// a background job and ends with the crawl complete.
func TestPauseResumeStop(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 400})
	dataDir := t.TempDir()
	svc := service.New(service.Options{DataDir: dataDir, ProfileDir: t.TempDir()})
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: filepath.Join(t.TempDir(), "state.json"), DataDir: dataDir})
	require.NoError(t, err)
	a.Startup(t.Context())
	t.Cleanup(func() { _ = a.Shutdown(context.Background()) })
	crawls := NewCrawlAPI(a)

	c := config.Default()
	c.StartURL = site.URL + "/gen/0"
	c.Filters.Include = []string{"/gen/"}
	c.Speed.MaxURLsPerSecond = 100
	st, err := crawls.Start(t.Context(), c)
	require.NoError(t, err)
	id := st.ID
	sawState := func(s service.State) func() bool {
		return func() bool {
			for _, e := range rec.named(EventCrawlState) {
				if payload[StateChange](t, e).To == s {
					return true
				}
			}
			return false
		}
	}
	waitFor(t, "some pages", func() bool {
		s, err := crawls.Status(t.Context(), id)
		return err == nil && s.Counters.Done >= 20
	})
	require.NoError(t, crawls.Pause(t.Context(), id))
	waitFor(t, "paused", sawState(service.StatePaused))
	paused, err := crawls.Status(t.Context(), id)
	require.NoError(t, err)
	assert.Less(t, paused.Counters.Done, int64(400))

	require.NoError(t, crawls.Resume(t.Context(), id))
	waitFor(t, "running again", func() bool {
		s, err := crawls.Status(t.Context(), id)
		return err == nil && s.State == service.StateRunning && s.Counters.Done > paused.Counters.Done
	})

	job, err := crawls.Stop(t.Context(), id)
	require.NoError(t, err)
	var end JobProgress
	waitFor(t, "the analysis job", func() bool {
		for _, e := range rec.named(EventJobProgress) {
			if p := payload[JobProgress](t, e); p.JobID == job && p.Stage != StageRunning {
				end = p
				return true
			}
		}
		return false
	})
	assert.Equal(t, StageDone, end.Stage, end.Error)
	assert.Equal(t, JobAnalysis, end.Kind)
	waitFor(t, "complete", sawState(service.StateComplete))
	final, err := crawls.Status(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, service.StateComplete, final.State)
	assert.Less(t, final.Counters.Done, int64(400), "stopped before the end")
}
