// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func fakeSystem(goos string, env map[string]string, onPath map[string]string, files ...string) System {
	fs := map[string]bool{}
	for _, f := range files {
		fs[f] = true
	}
	return System{
		GOOS:   goos,
		Getenv: func(k string) string { return env[k] },
		LookPath: func(name string) (string, error) {
			if p, ok := onPath[name]; ok {
				return p, nil
			}
			return "", exec.ErrNotFound
		},
		IsFile: func(p string) bool { return fs[p] },
	}
}

func TestFindBrowserOrder(t *testing.T) {
	// Configured path wins over everything.
	sys := fakeSystem("linux", map[string]string{EnvBrowser: "/opt/env-chrome"}, map[string]string{"google-chrome": "/usr/bin/google-chrome"}, "/opt/cfg-chrome", "/opt/env-chrome")
	p, err := FindBrowser(context.Background(), sys, "/opt/cfg-chrome")
	require.NoError(t, err)
	require.Equal(t, "/opt/cfg-chrome", p)

	// Then the environment override.
	p, err = FindBrowser(context.Background(), sys, "")
	require.NoError(t, err)
	require.Equal(t, "/opt/env-chrome", p)

	// Then installed browsers, Chrome before Chromium.
	sys = fakeSystem("linux", nil, map[string]string{"chromium": "/usr/bin/chromium", "google-chrome": "/usr/bin/google-chrome"})
	p, err = FindBrowser(context.Background(), sys, "")
	require.NoError(t, err)
	require.Equal(t, "/usr/bin/google-chrome", p)

	// Absolute candidates are checked as files.
	sys = fakeSystem("darwin", nil, nil, "/Applications/Chromium.app/Contents/MacOS/Chromium")
	p, err = FindBrowser(context.Background(), sys, "")
	require.NoError(t, err)
	require.Equal(t, "/Applications/Chromium.app/Contents/MacOS/Chromium", p)
}

func TestFindBrowserWindowsEdgeFallback(t *testing.T) {
	env := map[string]string{"ProgramFiles": "C:/PF", "ProgramFiles(x86)": "C:/PF86"}
	edge := Candidates("windows", func(k string) string { return env[k] })
	var edgePath string
	for _, c := range edge {
		if strings.HasSuffix(c, "msedge.exe") && strings.HasPrefix(c, "C:") {
			edgePath = c
			break
		}
	}
	require.NotEmpty(t, edgePath)
	p, err := FindBrowser(context.Background(), fakeSystem("windows", env, nil, edgePath), "")
	require.NoError(t, err)
	require.Equal(t, edgePath, p)
}

func TestFindBrowserMissing(t *testing.T) {
	_, err := FindBrowser(context.Background(), fakeSystem("linux", nil, nil), "")
	require.ErrorIs(t, err, ErrNoBrowser)

	// A configured path that does not exist is an error, not a silent
	// fallback to another browser.
	sys := fakeSystem("linux", nil, map[string]string{"google-chrome": "/usr/bin/google-chrome"})
	_, err = FindBrowser(context.Background(), sys, "/nope/chrome")
	require.True(t, errors.Is(err, ErrNoBrowser))
	_, err = FindBrowser(context.Background(), sys, "not-on-path")
	require.ErrorIs(t, err, ErrNoBrowser)
}
