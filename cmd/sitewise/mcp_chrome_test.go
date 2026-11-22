// SPDX-License-Identifier: Apache-2.0

//go:build chrome && !windows

package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cnu/sitewise/internal/fixturesite"
)

// TestMCPRenderedRepresentations: over the real binary with a real
// browser, the rendered, diff and accessibility_tree representations have
// content, and closing the client leaves no browser process, also while a
// rendering crawl is running.
func TestMCPRenderedRepresentations(t *testing.T) {
	bin := buildBinary(t, t.TempDir(), "github.com/cnu/sitewise/cmd/sitewise", "sitewise")
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 200})
	tmp := t.TempDir()
	c := startMCP(t, bin, []string{"TMPDIR=" + tmp}, "--data-dir", t.TempDir(), "--network-policy", "local")
	start := c.ok(t, "crawl_start", map[string]any{"url": site.URL + "/js/app", "mode": "list", "render": "all",
		"urls": []string{site.URL + "/a11y/controls", site.URL + "/js/canonical-change"}})
	id := jStr(start["crawl_id"])
	st := c.waitComplete(t, id)
	require.Positive(t, jObj(st["counters"])["rendered"], st)
	for _, rep := range []string{"rendered", "accessibility_tree"} {
		out := c.ok(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/js/app", "representation": rep})
		assert.Nil(t, out["unavailable"], rep)
		assert.NotEmpty(t, out["content"], rep)
	}
	diff := c.ok(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/js/canonical-change", "representation": "diff"})
	assert.NotEmpty(t, diff["diff"])
	meta := c.ok(t, "get_page", map[string]any{"crawl_id": id, "url": site.URL + "/a11y/controls", "representation": "metadata"})
	assert.NotNil(t, jObj(jObj(meta["record"])["agent"])["accessibility"])

	// A rendering crawl still running when the client goes away.
	c.ok(t, "crawl_start", map[string]any{"url": site.URL + "/gen/0", "include": []string{"/gen/"}, "render": "all"})
	deadline := time.Now().Add(30 * time.Second)
	for len(processesWith(t, tmp)) == 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	require.NotEmpty(t, processesWith(t, tmp), "the browser is running before the client leaves")
	c.close(t)
	waitGone(t, tmp, 5*time.Second)
}
