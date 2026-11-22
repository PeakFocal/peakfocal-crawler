// SPDX-License-Identifier: Apache-2.0

package render

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCfTPlatform(t *testing.T) {
	cases := map[string]string{
		"linux/amd64": "linux64", "linux/arm64": "linux-arm64", "darwin/arm64": "mac-arm64",
		"darwin/amd64": "mac-x64", "windows/amd64": "win64", "windows/386": "win32",
	}
	for in, want := range cases {
		goos, goarch, _ := cut(in)
		got, ok := CfTPlatform(goos, goarch)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"windows/arm64", "freebsd/amd64", "linux/riscv64"} {
		goos, goarch, _ := cut(in)
		_, ok := CfTPlatform(goos, goarch)
		assert.False(t, ok, in)
	}
}

func cut(s string) (string, string, bool) {
	for i := range s {
		if s[i] == '/' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// fakeZip builds an archive shaped like a chrome-headless-shell download:
// a folder with the binary and a large data file (the size floor is 1 MB).
func fakeZip(t *testing.T, folder, bin string, extra map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte, mode os.FileMode) {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	add(folder+"/"+bin, []byte("#!/bin/sh\necho fake\n"), 0o755)
	noise := make([]byte, 1100<<10)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range noise {
		noise[i] = byte(r.UintN(256))
	}
	add(folder+"/resources.pak", noise, 0o644)
	for name, data := range extra {
		add(name, []byte(data), 0o644)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

type fakeCfT struct {
	srv       *httptest.Server
	archive   []byte
	platforms []string
	lie       bool // declare a longer Content-Length than sent
}

func newFakeCfT(t *testing.T, archive []byte, platforms ...string) *fakeCfT {
	t.Helper()
	f := &fakeCfT{archive: archive, platforms: platforms}
	mux := http.NewServeMux()
	mux.HandleFunc("/json", func(w http.ResponseWriter, _ *http.Request) {
		var dl []map[string]string
		for _, p := range f.platforms {
			dl = append(dl, map[string]string{"platform": p, "url": f.srv.URL + "/dl/" + p + ".zip"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"timestamp": "2026-11-22T00:00:00Z", "channels": map[string]any{
			"Stable": map[string]any{"channel": "Stable", "version": "158.0.8127.36", "revision": "1",
				"downloads": map[string]any{"chrome": dl, HeadlessShell: dl}}}})
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, _ *http.Request) {
		n := len(f.archive)
		if f.lie {
			n += 1000
		}
		w.Header().Set("Content-Length", strconv.Itoa(n))
		_, _ = w.Write(f.archive)
	})
	f.srv = httptest.NewTLSServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// noBrowsers is a System with no installed browser: only files under
// root exist.
func noBrowsers(goos, root string) System {
	return System{GOOS: goos, Getenv: func(string) string { return "" },
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
		IsFile: func(p string) bool {
			if !strings.HasPrefix(p, root) {
				return false
			}
			fi, err := os.Stat(p)
			return err == nil && fi.Mode().IsRegular()
		}}
}

func TestInstallDetectRemove(t *testing.T) {
	const goos, goarch = "linux", "amd64"
	cft := newFakeCfT(t, fakeZip(t, "chrome-headless-shell-linux64", HeadlessShell, nil), "linux64", "mac-arm64", "win64")
	root := t.TempDir()
	p := Provisioner{System: noBrowsers(goos, root), GOOS: goos, GOARCH: goarch, CacheDir: filepath.Join(root, "browser"),
		Endpoint: cft.srv.URL + "/json", Client: cft.srv.Client()}
	ctx := context.Background()

	b, err := p.Detect(ctx, "")
	require.ErrorIs(t, err, ErrNoBrowser)
	assert.Equal(t, SourceNone, b.Source)
	assert.Contains(t, b.Note, "browser install")

	_, err = p.Install(ctx, InstallOptions{})
	require.ErrorIs(t, err, ErrConsent, "never download without consent")
	assert.NoDirExists(t, p.CacheDir)

	var reports int
	var last [2]int64
	b, err = p.Install(ctx, InstallOptions{Consent: true, Progress: func(done, total int64) { reports++; last = [2]int64{done, total} }})
	require.NoError(t, err)
	assert.Equal(t, SourceManaged, b.Source)
	assert.Equal(t, "158.0.8127.36", b.Version)
	assert.FileExists(t, b.Path)
	assert.Equal(t, HeadlessShell, filepath.Base(b.Path))
	assert.Positive(t, reports)
	assert.Equal(t, int64(len(cft.archive)), last[0])
	assert.Equal(t, last[0], last[1])
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(b.Path)
		require.NoError(t, err)
		assert.NotZero(t, fi.Mode()&0o100, "the binary is executable")
	}
	var m manifest
	raw, err := os.ReadFile(filepath.Join(p.CacheDir, "manifest.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &m))
	assert.Len(t, m.SHA256, 64)
	assert.Equal(t, "linux64", m.Platform)

	b2, err := p.Detect(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, SourceManaged, b2.Source, "step 3: the cached download")
	assert.Equal(t, b.Path, b2.Path)

	// An installed browser wins over the managed one (step 2 before 3),
	// and a configured path wins over both (step 1).
	inst := p
	inst.System.LookPath = func(name string) (string, error) {
		if name == "google-chrome" {
			return "/opt/google/chrome/chrome", nil
		}
		return "", errors.New("not found")
	}
	b3, err := inst.Detect(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, SourceInstalled, b3.Source)
	assert.Equal(t, "/opt/google/chrome/chrome", b3.Path)
	b4, err := inst.Detect(ctx, b.Path)
	require.NoError(t, err)
	assert.Equal(t, SourceConfigured, b4.Source)
	_, err = inst.Detect(ctx, "/does/not/exist/chrome")
	require.ErrorIs(t, err, ErrNoBrowser, "a configured path that is missing is an error, not a fallback")

	require.NoError(t, p.Remove(ctx))
	assert.NoDirExists(t, p.CacheDir)
	_, err = p.Detect(ctx, "")
	require.ErrorIs(t, err, ErrNoBrowser)
	require.NoError(t, p.Remove(ctx), "removing twice is fine")
}

func TestInstallRefusals(t *testing.T) {
	ctx := context.Background()
	good := fakeZip(t, "chrome-headless-shell-linux64", HeadlessShell, nil)

	t.Run("no build for the platform", func(t *testing.T) {
		cft := newFakeCfT(t, good, "linux64")
		p := Provisioner{System: noBrowsers("linux", "/nonexistent-root"), GOOS: "linux", GOARCH: "arm64", CacheDir: t.TempDir(),
			Endpoint: cft.srv.URL + "/json", Client: cft.srv.Client()}
		b, err := p.Install(ctx, InstallOptions{Consent: true})
		require.ErrorIs(t, err, ErrNoBuild)
		assert.NotEmpty(t, b.Note)
	})
	t.Run("platform without Chrome for Testing", func(t *testing.T) {
		p := Provisioner{System: noBrowsers("windows", "/nonexistent-root"), GOOS: "windows", GOARCH: "arm64", CacheDir: t.TempDir()}
		_, err := p.Install(ctx, InstallOptions{Consent: true})
		require.ErrorIs(t, err, ErrNoBuild)
		b, err := p.Detect(ctx, "")
		require.ErrorIs(t, err, ErrNoBrowser)
		assert.Contains(t, b.Note, "publishes no")
	})
	t.Run("plain http endpoint", func(t *testing.T) {
		p := Provisioner{System: noBrowsers("linux", "/nonexistent-root"), GOOS: "linux", GOARCH: "amd64", CacheDir: t.TempDir(), Endpoint: "http://example.invalid/json"}
		_, err := p.Install(ctx, InstallOptions{Consent: true})
		require.ErrorContains(t, err, "not an https URL")
	})
	for name, tc := range map[string]struct {
		archive []byte
		lie     bool
		want    string
	}{
		"truncated download":   {archive: good, lie: true, want: "browser download"},
		"too small":            {archive: []byte("<html>error</html>"), want: "too small"},
		"no binary":            {archive: fakeZip(t, "something", "other-binary", nil), want: "no " + HeadlessShell},
		"entry escapes target": {archive: fakeZip(t, "chrome-headless-shell-linux64", HeadlessShell, map[string]string{"../../evil": "x"}), want: "escapes"},
		"corrupt archive":      {archive: corrupt(good), want: "browser archive"},
	} {
		t.Run(name, func(t *testing.T) {
			cft := newFakeCfT(t, tc.archive, "linux64")
			cft.lie = tc.lie
			dir := filepath.Join(t.TempDir(), "cache")
			p := Provisioner{System: noBrowsers("linux", "/nonexistent-root"), GOOS: "linux", GOARCH: "amd64", CacheDir: dir,
				Endpoint: cft.srv.URL + "/json", Client: cft.srv.Client()}
			_, err := p.Install(ctx, InstallOptions{Consent: true})
			require.ErrorContains(t, err, tc.want)
			_, err = os.Stat(filepath.Join(dir, "manifest.json"))
			assert.ErrorIs(t, err, os.ErrNotExist, "no manifest after a failed install")
			_, err = os.Stat(filepath.Join(filepath.Dir(dir), "evil"))
			assert.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

// corrupt flips bytes inside the stored data file, so its CRC-32 no
// longer matches.
func corrupt(b []byte) []byte {
	out := bytes.Clone(b)
	for i := 600 << 10; i < 600<<10+64; i++ {
		out[i] ^= 0xff
	}
	return out
}

func TestExtractBudget(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	require.NoError(t, os.WriteFile(archive, fakeZip(t, "chrome-headless-shell-linux64", HeadlessShell, nil), 0o600))
	_, err := extractZipLimit(context.Background(), archive, filepath.Join(dir, "out"), HeadlessShell, 1000)
	require.ErrorContains(t, err, "unpacks to more than")
	bin, err := extractZipLimit(context.Background(), archive, filepath.Join(dir, "ok"), HeadlessShell, maxExtracted)
	require.NoError(t, err)
	assert.FileExists(t, bin)
}

func TestDownloadRefusesPlainHTTPRedirects(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) }))
	t.Cleanup(plain.Close)
	var tlsSrv *httptest.Server
	tlsSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"channels": map[string]any{"Stable": map[string]any{"version": "1",
				"downloads": map[string]any{HeadlessShell: []map[string]string{{"platform": "linux64", "url": tlsSrv.URL + "/dl.zip"}}}}}})
			return
		}
		http.Redirect(w, r, plain.URL+"/dl.zip", http.StatusFound)
	}))
	t.Cleanup(tlsSrv.Close)
	p := Provisioner{System: noBrowsers("linux", "/nonexistent-root"), GOOS: "linux", GOARCH: "amd64", CacheDir: t.TempDir(),
		Endpoint: tlsSrv.URL + "/json", Client: tlsSrv.Client()}
	_, err := p.Install(context.Background(), InstallOptions{Consent: true})
	require.ErrorContains(t, err, "is not https", "a redirect hop to http is never followed")
}
