// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestUpdateCheckSetting checks the update check: on by default, the
// build's endpoint shown as configured, and with the setting off the
// service is never asked (so nothing is contacted). The service here is a
// fake, so the check reaches no server.
func TestUpdateCheckSetting(t *testing.T) {
	svc := newFake()
	a, _ := newTestApp(t, svc)
	s := NewSettingsAPI(a)
	u, err := s.UpdateSettings()
	require.NoError(t, err)
	assert.True(t, u.Enabled, "on by default (PRD question 9)")
	assert.Equal(t, brand.UpdateEndpoint(), u.Endpoint)
	assert.True(t, u.Configured, "this build checks the project's releases")

	require.NoError(t, s.SetUpdateCheck(false))
	info, err := s.CheckForUpdate(t.Context())
	require.NoError(t, err)
	assert.Empty(t, svc.updates, "off: the service is not asked")
	assert.Contains(t, info.Note, "turned off")
	u, err = s.UpdateSettings()
	require.NoError(t, err)
	assert.False(t, u.Enabled)

	require.NoError(t, s.SetUpdateCheck(true))
	info, err = s.CheckForUpdate(t.Context())
	require.NoError(t, err)
	require.Len(t, svc.updates, 1)
	assert.Equal(t, brand.UpdateEndpoint(), svc.updates[0].Endpoint)
	assert.Equal(t, brand.Version, svc.updates[0].Current)
	assert.True(t, info.Newer)
}

// TestSecretsStayInMemory checks that StartWith hands the secrets to the
// service in memory and that ResumeWith gives them to a reopened crawl.
func TestSecretsStayInMemory(t *testing.T) {
	svc := newFake()
	a, _ := newTestApp(t, svc)
	c := NewCrawlAPI(a)
	cfg := config.Default()
	cfg.StartURL = "https://example.test/"
	cfg.Request.BasicAuth.Username = "me"
	cfg.Request.Headers = map[string]string{"X-Plain": "1"}
	_, err := c.StartWith(t.Context(), cfg, Secrets{BasicAuthPassword: "pw", ProxyUsername: "pu", ProxyPassword: "pp",
		Headers: map[string]string{"Authorization": "Bearer t"}})
	require.NoError(t, err)
	require.Len(t, svc.started, 1)
	got := svc.started[0].Request
	assert.Equal(t, "pw", got.BasicAuth.Password)
	assert.Equal(t, "pu", got.ProxyUsername)
	assert.Equal(t, "pp", got.ProxyPassword)
	assert.Equal(t, map[string]string{"X-Plain": "1", "Authorization": "Bearer t"}, got.Headers)
	assert.Equal(t, map[string]string{"X-Plain": "1"}, cfg.Request.Headers, "the caller's settings are not changed")

	require.NoError(t, c.ResumeWith(t.Context(), "c1", Secrets{}))
	assert.Empty(t, svc.secrets, "no secrets: nothing set")
	require.NoError(t, c.ResumeWith(t.Context(), "c1", Secrets{BasicAuthPassword: "pw"}))
	require.Len(t, svc.secrets, 1)
	assert.Equal(t, "pw", svc.secrets[0].BasicAuthPassword)
	assert.Equal(t, 2, svc.resumed)

	b, err := os.ReadFile(a.state.path)
	if err == nil {
		assert.NotContains(t, string(b), "pw")
	}
}

func TestRenameProfile(t *testing.T) {
	svc := newFake()
	a, _ := newTestApp(t, svc)
	s := NewSettingsAPI(a)
	require.NoError(t, s.SaveProfile(t.Context(), "old", config.Default()))
	require.NoError(t, s.SaveProfile(t.Context(), "other", config.Default()))
	require.NoError(t, s.SetActiveProfile(t.Context(), "old"))
	require.NoError(t, s.RenameProfile(t.Context(), "old", "new"))
	names, err := s.Profiles(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"new", "other"}, names)
	act, err := s.ActiveProfile(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "new", act.Name, "the active profile follows the rename")

	assert.ErrorIs(t, s.RenameProfile(t.Context(), "new", "other"), service.ErrInvalid, "the name is taken")
	assert.ErrorIs(t, s.RenameProfile(t.Context(), "new", " "), service.ErrInvalid)
	assert.ErrorIs(t, s.RenameProfile(t.Context(), "gone", "x"), service.ErrNotFound)
}

func TestOpenRequests(t *testing.T) {
	a, rec := newTestApp(t, newFake())
	dir := t.TempDir()
	crawl := filepath.Join(dir, "site"+brand.FileExt)
	require.NoError(t, os.WriteFile(crawl, []byte("x"), 0o600))
	other := filepath.Join(dir, "notes.txt")
	require.NoError(t, os.WriteFile(other, []byte("x"), 0o600))

	assert.Equal(t, []string{crawl}, CrawlFilesIn("", []string{"--flag", other, crawl, filepath.Join(dir, "missing"+brand.FileExt)}))
	assert.Equal(t, []string{crawl}, CrawlFilesIn(dir, []string{"site" + brand.FileExt}), "relative to the launch's working folder")
	assert.Empty(t, CrawlFilesIn(t.TempDir(), []string{"site" + brand.FileExt}))
	a.RequestOpen(other)
	a.RequestOpen(crawl)
	a.RequestOpen(filepath.Join(dir, "missing"+brand.FileExt))
	c := NewCrawlAPI(a)
	assert.Equal(t, []string{crawl}, c.PendingOpens(), "only existing crawl files are queued")
	assert.Empty(t, c.PendingOpens(), "taken once")
	ev := rec.named(EventOpenFile)
	require.Len(t, ev, 1)
	assert.Equal(t, crawl, payload[OpenFile](t, ev[0]).Path)
	// The same file reported twice by one launch (argument and open
	// event) is queued once.
	a.RequestOpen(crawl)
	assert.Empty(t, c.PendingOpens())
	second := filepath.Join(dir, "other"+brand.FileExt)
	require.NoError(t, os.WriteFile(second, []byte("x"), 0o600))
	for i := range MaxPendingOpens + 3 {
		a.mu.Lock()
		a.lastOpen = ""
		a.mu.Unlock()
		if i%2 == 0 {
			a.RequestOpen(crawl)
		} else {
			a.RequestOpen(second)
		}
	}
	assert.Len(t, c.PendingOpens(), MaxPendingOpens)
}

func TestMenuActionsAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range MenuActions() {
		assert.False(t, seen[m], m)
		seen[m] = true
	}
	assert.Contains(t, AppID, brand.Binary)
}
