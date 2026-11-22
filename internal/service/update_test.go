// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cnu/sitewise/internal/brand"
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

	// The placeholder and an empty endpoint are not configured: nothing
	// is contacted.
	for _, ep := range []string{brand.UpdateURL, "", "https://releases.invalid/x.json"} {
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
