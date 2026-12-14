// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckUpdate(t *testing.T) {
	var hits atomic.Int32
	body := `{"version": "v1.4.0", "url": "https://example.test/releases/v1.4.0", "notes": "Faster."}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	l := New(Options{UpdateClient: srv.Client()})
	ctx := context.Background()

	// An empty endpoint and the reserved .invalid name are not
	// configured: nothing is contacted. (The build's own endpoint is not
	// listed: it is the real releases address, which a test must not use.)
	for _, ep := range []string{"", "https://releases.invalid/x.json"} {
		info, err := l.CheckUpdate(ctx, UpdateRequest{Endpoint: ep, Current: "v1.0.0"})
		require.NoError(t, err, ep)
		assert.False(t, info.Configured, ep)
		assert.Contains(t, info.Note, "no update endpoint")
		assert.False(t, UpdateEndpointConfigured(ep))
	}
	assert.Zero(t, hits.Load())

	info, err := l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL + "/latest.json", Current: "v1.2.3"})
	require.NoError(t, err)
	assert.True(t, info.Configured)
	assert.True(t, info.Newer)
	assert.Equal(t, "v1.4.0", info.Latest)
	assert.Equal(t, "https://example.test/releases/v1.4.0", info.URL)
	assert.Equal(t, int32(1), hits.Load())
	assert.True(t, UpdateEndpointConfigured(srv.URL))

	for current, newer := range map[string]bool{"v1.4.0": false, "1.5.0": false, "v1.3.9": true, "v0.9.0-rc1": true, "v1.4.0-rc1": true, "v1.4.0+build5": false} {
		info, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: current})
		require.NoError(t, err)
		assert.Equal(t, newer, info.Newer, current)
	}
	info, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "dev"})
	require.NoError(t, err)
	assert.False(t, info.Newer, "a development build is never told it is out of date")
	assert.Contains(t, info.Note, "development build")

	// Refusals: plain http off loopback, other schemes, bad documents.
	for _, ep := range []string{"http://example.test/latest.json", "ftp://example.test/x", "::"} {
		_, err := l.CheckUpdate(ctx, UpdateRequest{Endpoint: ep, Current: "v1.0.0"})
		assert.ErrorIs(t, err, ErrInvalid, ep)
	}
	for _, b := range []string{`{"version": "soon"}`, `not json`, `{"version": "v1.0.0", "notes": "` + strings.Repeat("x", MaxUpdateBytes) + `"}`} {
		body = b
		_, err := l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.0.0"})
		assert.Error(t, err)
	}
	body = `{"version": "v2.0.0", "url": "javascript:alert(1)"}`
	info, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.0.0"})
	require.NoError(t, err)
	assert.Empty(t, info.URL, "only an https release page is passed on")
}

// TestCheckUpdateGitHub reads the GitHub Releases API's latest-release
// document (brand.ReleasesLatestURL), with many assets, and treats "no
// release yet" and the rate limit as notes rather than errors.
func TestCheckUpdateGitHub(t *testing.T) {
	var assets []string
	for i := range 40 {
		assets = append(assets, fmt.Sprintf(`{"url": "https://api.github.com/repos/o/r/releases/assets/%d", "id": %d, "name": "peakfocal_1.4.0_linux_amd64_%d.tar.gz", "label": "", "uploader": {"login": "github-actions[bot]", "id": 41898282, "type": "Bot", "site_admin": false, "url": "https://api.github.com/users/github-actions%%5Bbot%%5D", "html_url": "https://github.com/apps/github-actions"}, "content_type": "application/gzip", "state": "uploaded", "size": 9000000, "download_count": 3, "created_at": "2026-11-22T00:00:00Z", "updated_at": "2026-11-22T00:00:00Z", "browser_download_url": "https://github.com/o/r/releases/download/v1.4.0/x%d.tar.gz"}`, i, i, i, i))
	}
	release := `{"url": "https://api.github.com/repos/o/r/releases/1", "html_url": "https://github.com/o/r/releases/tag/v1.4.0", "id": 1, "tag_name": "v1.4.0", "name": "v1.4.0", "draft": false, "prerelease": false, "body": "## Added\n- Faster.", "assets": [` + strings.Join(assets, ",") + `]}`
	status, body := http.StatusOK, release
	var gotUA, gotAccept, remaining string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotAccept = r.Header.Get("User-Agent"), r.Header.Get("Accept")
		if remaining != "" {
			w.Header().Set("X-RateLimit-Remaining", remaining)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	l := New(Options{UpdateClient: srv.Client()})
	ctx := context.Background()

	info, err := l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.2.0"})
	require.NoError(t, err)
	assert.True(t, info.Newer)
	assert.Equal(t, "v1.4.0", info.Latest)
	assert.Equal(t, "https://github.com/o/r/releases/tag/v1.4.0", info.URL)
	assert.Contains(t, info.Notes, "Faster.")
	assert.Equal(t, "PeakFocal-desktop/v1.2.0", gotUA, "names the product and version only")
	assert.Contains(t, gotAccept, "application/vnd.github+json")

	// Long notes are cut.
	body = `{"tag_name": "v1.4.0", "html_url": "https://github.com/o/r/releases/tag/v1.4.0", "body": "` + strings.Repeat("é", 5000) + `"}`
	info, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.2.0"})
	require.NoError(t, err)
	assert.LessOrEqual(t, len(info.Notes), maxUpdateNotes+len("…"))
	assert.True(t, utf8.ValidString(info.Notes))

	// A draft or pre-release is refused.
	body = `{"tag_name": "v9.0.0-rc1", "prerelease": true, "html_url": "https://github.com/o/r/releases/tag/v9.0.0-rc1"}`
	_, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.2.0"})
	require.Error(t, err)

	// No release yet, and the rate limit: notes, not errors, nothing newer.
	remaining = "0"
	for code, note := range map[int]string{http.StatusNotFound: "no release", http.StatusForbidden: "try again later", http.StatusTooManyRequests: "try again later"} {
		status, body = code, `{"message": "x"}`
		info, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.2.0"})
		require.NoError(t, err, code)
		assert.False(t, info.Newer, code)
		assert.Contains(t, info.Note, note, code)
		assert.False(t, info.CheckedAt.IsZero(), code)
	}
	// Other failures are errors: a 403 that is not the rate limit, a 500.
	remaining = ""
	for _, code := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		status = code
		_, err = l.CheckUpdate(ctx, UpdateRequest{Endpoint: srv.URL, Current: "v1.2.0"})
		require.Error(t, err, code)
	}
}

func TestAssessmentStatus(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	c := goldenConfig(site)
	ctx := t.Context()
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	waitDone(t, l, id)
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return "", "", ErrNoKey }
	st, err := l.AssessmentStatus(ctx, id)
	require.NoError(t, err)
	assert.False(t, st.KeyPresent)
	assert.False(t, st.Stored)
	assert.NotEmpty(t, st.KeyEnv)
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return "sk-test", "environment", nil }
	st, err = l.AssessmentStatus(ctx, id)
	require.NoError(t, err)
	assert.True(t, st.KeyPresent)
	assert.Equal(t, "environment", st.KeySource)
	l.opts.LLM.LookupKey = func(context.Context) (string, string, error) { return "", "", errors.New("keychain locked") }
	st, err = l.AssessmentStatus(ctx, id)
	require.NoError(t, err)
	assert.False(t, st.KeyPresent)
	assert.Contains(t, st.KeyProblem, "keychain locked")
	_, err = l.AssessmentStatus(ctx, "nope")
	assert.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, l.Close(ctx, id))
}
