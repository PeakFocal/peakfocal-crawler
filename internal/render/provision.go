// SPDX-License-Identifier: Apache-2.0

package render

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// CfTEndpoint is the Chrome for Testing JSON API listing the last known
// good version of each channel with its downloads
// (https://github.com/GoogleChromeLabs/chrome-for-testing#json-api-endpoints).
const CfTEndpoint = "https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json"

// HeadlessShell is the Chrome for Testing download the crawler manages.
const HeadlessShell = "chrome-headless-shell"

// Errors of provisioning.
var (
	// ErrConsent: a download was asked for without consent.
	ErrConsent = errors.New("downloading the browser needs consent")
	// ErrNoBuild: Chrome for Testing publishes no chrome-headless-shell
	// for this platform.
	ErrNoBuild = errors.New("no chrome-headless-shell build for this platform")
)

// Source says how a browser was found (handoff section 8, in resolution
// order).
type Source string

// Sources.
const (
	SourceConfigured Source = "configured"
	SourceInstalled  Source = "installed"
	SourceManaged    Source = "managed"
	SourceNone       Source = "none"
)

// Browser is the browser rendering would use.
type Browser struct {
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	Source  Source `json:"source"`
	// Note explains a fallback or what to do when nothing was found.
	Note string `json:"note,omitempty"`
}

// CfTPlatform maps a Go platform to the Chrome for Testing platform key.
// The keys were checked against the live endpoint on 22 Nov 2026:
// linux64, linux-arm64, mac-arm64, mac-x64, win32, win64.
func CfTPlatform(goos, goarch string) (string, bool) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "linux64", true
	case "linux/arm64":
		return "linux-arm64", true
	case "darwin/arm64":
		return "mac-arm64", true
	case "darwin/amd64":
		return "mac-x64", true
	case "windows/amd64":
		return "win64", true
	case "windows/386":
		return "win32", true
	}
	return "", false
}

// DefaultCacheDir is where the managed browser lives:
// <user cache dir>/<binary>/browser.
func DefaultCacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("browser cache: %w", err)
	}
	return filepath.Join(d, brand.Binary, "browser"), nil
}

// Provisioner finds or installs the browser in the order of handoff
// section 8: a configured path, an installed Chrome, Chromium or Edge, a
// managed chrome-headless-shell in the cache, and finally a download from
// Chrome for Testing with the user's consent.
type Provisioner struct {
	System   System
	GOOS     string
	GOARCH   string
	CacheDir string
	// Endpoint defaults to CfTEndpoint; it must be https.
	Endpoint string
	// Client defaults to an http.Client with a 10-minute timeout.
	Client *http.Client
	// MaxDownload caps the archive size (default 512 MB).
	MaxDownload int64
}

func (p Provisioner) endpoint() string {
	if p.Endpoint != "" {
		return p.Endpoint
	}
	return CfTEndpoint
}

// client returns the HTTP client, refusing any redirect to a URL that is
// not https, so no hop of the download is ever made in clear text.
func (p Provisioner) client() *http.Client {
	c := &http.Client{Timeout: 10 * time.Minute}
	if p.Client != nil {
		cc := *p.Client
		c = &cc
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("browser download: redirect to %s is not https", req.URL.Redacted())
		}
		if len(via) >= 10 {
			return errors.New("browser download: too many redirects")
		}
		return nil
	}
	return c
}

// manifest records the managed browser.
type manifest struct {
	Version     string    `json:"version"`
	Platform    string    `json:"platform"`
	URL         string    `json:"url"`
	SHA256      string    `json:"sha256"`
	Size        int64     `json:"size"`
	Binary      string    `json:"binary"` // relative to the cache dir
	InstalledAt time.Time `json:"installed_at"`
}

func (p Provisioner) manifestPath() string { return filepath.Join(p.CacheDir, "manifest.json") }

func (p Provisioner) readManifest() (manifest, error) {
	var m manifest
	b, err := os.ReadFile(p.manifestPath())
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("browser manifest: %w", err)
	}
	return m, nil
}

// Detect resolves the browser without downloading anything.
func (p Provisioner) Detect(ctx context.Context, configured string) (Browser, error) {
	explicit := configured != "" || p.System.Getenv(EnvBrowser) != ""
	path, err := FindBrowser(ctx, p.System, configured)
	if err == nil {
		src := SourceInstalled
		if explicit {
			src = SourceConfigured
		}
		b := Browser{Path: path, Source: src}
		if p.System.Version != nil {
			b.Version = p.System.Version(ctx, path)
		}
		return b, nil
	}
	if explicit || ctx.Err() != nil {
		return Browser{Source: SourceNone, Note: err.Error()}, err
	}
	if p.CacheDir != "" {
		if m, err := p.readManifest(); err == nil {
			bin := filepath.Join(p.CacheDir, m.Binary)
			if p.System.IsFile(bin) {
				return Browser{Path: bin, Version: m.Version, Source: SourceManaged}, nil
			}
		}
	}
	return Browser{Source: SourceNone, Note: p.noBrowserNote()}, ErrNoBrowser
}

func (p Provisioner) noBrowserNote() string {
	if _, ok := CfTPlatform(p.GOOS, p.GOARCH); !ok {
		return fmt.Sprintf("no Chrome, Chromium or Edge found, and Chrome for Testing publishes no %s build for %s/%s; install Chromium from your system's packages or set %s",
			HeadlessShell, p.GOOS, p.GOARCH, EnvBrowser)
	}
	return "no Chrome, Chromium or Edge found; run \"" + brand.Binary + " browser install\" to download " + HeadlessShell +
		" from Chrome for Testing, or set " + EnvBrowser
}

// browserVersion asks a browser binary for its version; empty when it
// cannot tell within 5 seconds.
func browserVersion(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// InstallOptions configure a download.
type InstallOptions struct {
	// Consent must be true; the download is never implicit.
	Consent bool
	// Progress receives bytes downloaded and the total (-1 if unknown).
	Progress func(done, total int64)
}

// cftResponse is the part of the Chrome for Testing JSON the installer
// reads.
type cftResponse struct {
	Channels map[string]struct {
		Version   string `json:"version"`
		Downloads map[string][]struct {
			Platform string `json:"platform"`
			URL      string `json:"url"`
		} `json:"downloads"`
	} `json:"channels"`
}

func httpsOnly(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("browser download: %q is not an https URL", raw)
	}
	return nil
}

// Install downloads the Stable chrome-headless-shell for this platform
// from Chrome for Testing into the cache directory. Chrome for Testing
// publishes no checksums, so the download is checked by its declared
// length, a size floor and cap, the zip's CRC-32 of every file and the
// presence of the binary; its SHA-256 is recorded in the manifest.
func (p Provisioner) Install(ctx context.Context, o InstallOptions) (Browser, error) {
	if !o.Consent {
		return Browser{Source: SourceNone}, ErrConsent
	}
	if p.CacheDir == "" {
		return Browser{Source: SourceNone}, errors.New("browser download: no cache directory")
	}
	platform, ok := CfTPlatform(p.GOOS, p.GOARCH)
	if !ok {
		return Browser{Source: SourceNone, Note: p.noBrowserNote()}, fmt.Errorf("%s/%s: %w", p.GOOS, p.GOARCH, ErrNoBuild)
	}
	if err := httpsOnly(p.endpoint()); err != nil {
		return Browser{Source: SourceNone}, err
	}
	version, dlURL, err := p.lookup(ctx, platform)
	if err != nil {
		return Browser{Source: SourceNone, Note: p.noBrowserNote()}, err
	}
	if err := os.MkdirAll(p.CacheDir, 0o755); err != nil {
		return Browser{Source: SourceNone}, fmt.Errorf("browser cache: %w", err)
	}
	archive, sum, size, err := p.download(ctx, dlURL, o.Progress)
	if err != nil {
		return Browser{Source: SourceNone}, err
	}
	defer os.Remove(archive)
	dirName := version + "-" + platform
	tmp := filepath.Join(p.CacheDir, ".extract-"+dirName)
	_ = os.RemoveAll(tmp)
	bin, err := extractZip(ctx, archive, tmp, binaryName(p.GOOS))
	if err != nil {
		_ = os.RemoveAll(tmp)
		return Browser{Source: SourceNone}, err
	}
	final := filepath.Join(p.CacheDir, dirName)
	_ = os.RemoveAll(final)
	if err := os.Rename(tmp, final); err != nil {
		_ = os.RemoveAll(tmp)
		return Browser{Source: SourceNone}, fmt.Errorf("browser cache: %w", err)
	}
	rel, err := filepath.Rel(tmp, bin)
	if err != nil {
		return Browser{Source: SourceNone}, fmt.Errorf("browser cache: %w", err)
	}
	m := manifest{Version: version, Platform: platform, URL: dlURL, SHA256: sum, Size: size,
		Binary: filepath.Join(dirName, rel), InstalledAt: time.Now().UTC()}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(p.manifestPath(), b, 0o644); err != nil {
		return Browser{Source: SourceNone}, fmt.Errorf("browser manifest: %w", err)
	}
	// Older managed versions are no longer needed.
	if entries, err := os.ReadDir(p.CacheDir); err == nil {
		for _, e := range entries {
			if e.IsDir() && e.Name() != dirName {
				_ = os.RemoveAll(filepath.Join(p.CacheDir, e.Name()))
			}
		}
	}
	return Browser{Path: filepath.Join(p.CacheDir, m.Binary), Version: version, Source: SourceManaged}, nil
}

func binaryName(goos string) string {
	if goos == "windows" {
		return HeadlessShell + ".exe"
	}
	return HeadlessShell
}

// lookup reads the Stable version and the download URL for platform.
func (p Provisioner) lookup(ctx context.Context, platform string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint(), nil)
	if err != nil {
		return "", "", fmt.Errorf("browser download: %w", err)
	}
	req.Header.Set("User-Agent", brand.DefaultUserAgent())
	resp, err := p.client().Do(req)
	if err != nil {
		return "", "", fmt.Errorf("browser download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("browser download: %s answered %s", p.endpoint(), resp.Status)
	}
	var data cftResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data); err != nil {
		return "", "", fmt.Errorf("browser download: read %s: %w", p.endpoint(), err)
	}
	stable, ok := data.Channels["Stable"]
	if !ok || stable.Version == "" {
		return "", "", errors.New("browser download: no Stable channel in the Chrome for Testing data")
	}
	for _, d := range stable.Downloads[HeadlessShell] {
		if d.Platform == platform {
			if err := httpsOnly(d.URL); err != nil {
				return "", "", err
			}
			return stable.Version, d.URL, nil
		}
	}
	return "", "", fmt.Errorf("%s (%s): %w", platform, stable.Version, ErrNoBuild)
}

// minArchive is a floor below which a download is not a browser (an
// error page served with status 200, say).
const minArchive = 1 << 20

func (p Provisioner) download(ctx context.Context, dlURL string, progress func(done, total int64)) (string, string, int64, error) {
	maxSize := p.MaxDownload
	if maxSize <= 0 {
		maxSize = 512 << 20
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", "", 0, fmt.Errorf("browser download: %w", err)
	}
	req.Header.Set("User-Agent", brand.DefaultUserAgent())
	resp, err := p.client().Do(req)
	if err != nil {
		return "", "", 0, fmt.Errorf("browser download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", 0, fmt.Errorf("browser download: %s answered %s", dlURL, resp.Status)
	}
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.Scheme != "https" {
		return "", "", 0, errors.New("browser download: redirected away from https")
	}
	total := resp.ContentLength
	if total > maxSize {
		return "", "", 0, fmt.Errorf("browser download: %d bytes is more than the %d-byte cap", total, maxSize)
	}
	f, err := os.CreateTemp(p.CacheDir, ".download-*.zip")
	if err != nil {
		return "", "", 0, fmt.Errorf("browser download: %w", err)
	}
	name := f.Name()
	fail := func(err error) (string, string, int64, error) {
		_ = f.Close()
		_ = os.Remove(name)
		return "", "", 0, err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	lastReport := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > maxSize {
				return fail(fmt.Errorf("browser download: more than the %d-byte cap", maxSize))
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return fail(fmt.Errorf("browser download: %w", err))
			}
			h.Write(buf[:n])
			if progress != nil && time.Since(lastReport) > 100*time.Millisecond {
				progress(done, total)
				lastReport = time.Now()
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return fail(fmt.Errorf("browser download: %w", rerr))
		}
	}
	if total >= 0 && done != total {
		return fail(fmt.Errorf("browser download: got %d of %d bytes", done, total))
	}
	if done < minArchive {
		return fail(fmt.Errorf("browser download: %d bytes is too small for a browser", done))
	}
	if progress != nil {
		progress(done, total)
	}
	if err := f.Close(); err != nil {
		return fail(fmt.Errorf("browser download: %w", err))
	}
	return name, hex.EncodeToString(h.Sum(nil)), done, nil
}

// maxExtracted bounds what an archive may unpack to (a real
// chrome-headless-shell unpacks to a few hundred megabytes).
const maxExtracted int64 = 2 << 30

// extractZip unpacks archive into dir, refusing entries that would land
// outside it and archives that unpack to more than maxExtracted, and
// returns the path of the file named bin. Reading each file to the end
// makes archive/zip verify its CRC-32.
func extractZip(ctx context.Context, archive, dir, bin string) (string, error) {
	return extractZipLimit(ctx, archive, dir, bin, maxExtracted)
}

func extractZipLimit(ctx context.Context, archive, dir, bin string, budget int64) (string, error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return "", fmt.Errorf("browser archive: %w", err)
	}
	defer zr.Close()
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("browser archive: %w", err)
	}
	found := ""
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("browser archive: %w", err)
		}
		target := filepath.Join(root, filepath.FromSlash(f.Name))
		if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return "", fmt.Errorf("browser archive: entry %q escapes the target directory", f.Name)
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", fmt.Errorf("browser archive: %w", err)
			}
			continue
		case mode&fs.ModeSymlink != 0:
			// Symlinks (in the macOS app bundle) are skipped: the
			// headless shell does not need them, and they could point
			// anywhere.
			continue
		}
		n, err := writeZipFile(f, target, mode, budget)
		if err != nil {
			return "", err
		}
		budget -= n
		if filepath.Base(target) == bin {
			found = target
		}
	}
	if found == "" {
		return "", fmt.Errorf("browser archive: no %s in the download", bin)
	}
	return found, nil
}

// writeZipFile writes one entry, at most budget bytes and no more than
// the entry declares, and returns the bytes written.
func writeZipFile(f *zip.File, target string, mode fs.FileMode, budget int64) (int64, error) {
	if f.UncompressedSize64 > uint64(budget) { //nolint:gosec // budget is never negative here
		return 0, fmt.Errorf("browser archive: unpacks to more than %d bytes", maxExtracted)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, fmt.Errorf("browser archive: %w", err)
	}
	rc, err := f.Open()
	if err != nil {
		return 0, fmt.Errorf("browser archive: %s: %w", f.Name, err)
	}
	defer rc.Close()
	perm := mode.Perm() | 0o600
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return 0, fmt.Errorf("browser archive: %w", err)
	}
	// Read one byte past the declared size, so an entry that lies about
	// its size is caught.
	limit := int64(f.UncompressedSize64) + 1 //nolint:gosec // checked against budget above
	n, err := io.Copy(out, io.LimitReader(rc, limit))
	if err == nil && n >= limit {
		err = errors.New("entry is larger than it declares")
	}
	if err != nil {
		_ = out.Close()
		return n, fmt.Errorf("browser archive: %s: %w", f.Name, err)
	}
	if err := out.Close(); err != nil {
		return n, fmt.Errorf("browser archive: %w", err)
	}
	return n, nil
}

// Remove deletes the managed browser and its cache directory. Installed
// browsers are never touched.
func (p Provisioner) Remove(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("remove browser: %w", err)
	}
	if p.CacheDir == "" {
		return nil
	}
	if err := os.RemoveAll(p.CacheDir); err != nil {
		return fmt.Errorf("remove browser: %w", err)
	}
	return nil
}
