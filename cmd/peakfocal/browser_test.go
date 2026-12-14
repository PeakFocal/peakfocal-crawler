// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func TestBrowserCommands(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv(service.EnvBrowser, filepath.Join(t.TempDir(), "no-such-browser"))

	code, out, errOut := runCLI(t, "browser", "detect", "--json")
	require.Equal(t, exitOK, code, errOut)
	var info service.BrowserInfo
	require.NoError(t, json.Unmarshal([]byte(out), &info))
	assert.Equal(t, service.BrowserNone, info.Source, "a configured browser that is missing is not replaced silently")
	assert.Contains(t, info.Note, "no-such-browser")

	code, _, errOut = runCLI(t, "browser", "install")
	assert.Equal(t, exitUsage, code)
	assert.Contains(t, errOut, "--yes", "nothing is downloaded without consent")
	entries, _ := os.ReadDir(cache)
	assert.Empty(t, entries)

	if runtime.GOOS == "linux" { // XDG_CACHE_HOME moves the cache only on Linux
		code, out, _ = runCLI(t, "browser", "remove", "--json")
		require.Equal(t, exitOK, code)
		assert.JSONEq(t, `{"removed":true}`, out)
	}
	code, _, _ = runCLI(t, "browser", "frobnicate")
	assert.Equal(t, exitUsage, code)
}

func TestRenderFlags(t *testing.T) {
	site := fixturesite.NewServer(t, &fixturesite.Options{GeneratedPages: 2})
	dir := t.TempDir()
	code, _, errOut := runCLI(t, "crawl", site.URL+"/", "-o", filepath.Join(dir, "a.peakfocal"), "--render", "sometimes")
	assert.Equal(t, exitUsage, code, errOut)
	code, _, errOut = runCLI(t, "crawl", site.URL+"/", "-o", filepath.Join(dir, "b.peakfocal"), "--render", "all", "--viewport", "tablet")
	assert.Equal(t, exitUsage, code, errOut)
	code, _, errOut = runCLI(t, "crawl", site.URL+"/", "-o", filepath.Join(dir, "c.peakfocal"), "--render", "all", "--render-tabs", "0")
	assert.Equal(t, exitUsage, code, errOut)

	// Rendering with a browser that does not exist fails the run with a
	// clear message instead of crawling without rendering.
	t.Setenv(service.EnvBrowser, filepath.Join(t.TempDir(), "no-such-browser"))
	code, _, errOut = runCLI(t, "crawl", site.URL+"/", "-q", "-o", filepath.Join(dir, "d.peakfocal"), "--render", "all", "--max-urls", "2")
	assert.Equal(t, exitRuntime, code, errOut)
	assert.Contains(t, errOut, "rendering")
	assert.Contains(t, errOut, "no-such-browser")
}
