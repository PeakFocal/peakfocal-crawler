// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// TestPauseResumeWithSecrets pauses a crawl started with credentials and
// continues it with ResumeWith against the real service: every request
// before and after the pause carries the password and the secret header.
func TestPauseResumeWithSecrets(t *testing.T) {
	const pages = 150
	var refused, served atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "tester" || pass != "pw-1" || r.Header.Get("X-Api-Key") != "k-1" {
			if r.URL.Path != "/robots.txt" && r.URL.Path != "/llms.txt" {
				refused.Add(1)
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="t"`)
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		n, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/p/"))
		if err != nil || n < 0 || n >= pages {
			http.NotFound(w, r)
			return
		}
		served.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		next := ""
		if n+1 < pages {
			next = fmt.Sprintf(`<a href="/p/%d">next</a>`, n+1)
		}
		_, _ = fmt.Fprintf(w, "<!DOCTYPE html><html><head><title>Page %d</title></head><body><h1>Page %d</h1>%s</body></html>", n, n, next)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	svc := service.New(service.Options{DataDir: dataDir, ProfileDir: t.TempDir()})
	a, err := New(Options{Service: svc, Emitter: &recorder{}, StatePath: filepath.Join(t.TempDir(), "state.json"), DataDir: dataDir})
	require.NoError(t, err)
	a.Startup(t.Context())
	t.Cleanup(func() { _ = a.Shutdown(context.Background()) })
	crawls := NewCrawlAPI(a)

	c := config.Default()
	c.StartURL = srv.URL + "/p/0"
	c.Speed.MaxURLsPerSecond = 60
	c.Filters.CheckExternal = false
	c.Agent.MarkdownProbe = false
	c.Request.BasicAuth.Username = "tester"
	secrets := Secrets{BasicAuthPassword: "pw-1", Headers: map[string]string{"X-Api-Key": "k-1"}}
	st, err := crawls.StartWith(t.Context(), c, secrets)
	require.NoError(t, err)
	id := st.ID
	waitFor(t, "some pages", func() bool { return served.Load() >= 20 })
	require.NoError(t, crawls.Pause(t.Context(), id))
	waitFor(t, "paused", func() bool {
		s, err := crawls.Status(t.Context(), id)
		return err == nil && s.State == service.StatePaused
	})
	before := served.Load()
	require.Less(t, before, int64(pages))

	require.NoError(t, crawls.ResumeWith(t.Context(), id, secrets))
	waitFor(t, "more pages after the pause", func() bool { return served.Load() > before+10 })
	assert.Zero(t, refused.Load(), "every page request carried the credentials")
}
