// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// AppID identifies the app to the operating system (single-instance
// lock); it matches productIdentifier in build/config.yml.
const AppID = "tools." + brand.Binary + ".desktop"

// MaxPendingOpens caps the files queued before the interface takes them.
const MaxPendingOpens = 8

// IsCrawlFile reports whether path names an existing crawl file by its
// extension (brand.FileExt, any case).
func IsCrawlFile(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), brand.FileExt) {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// CrawlFilesIn returns the crawl files among command-line arguments (the
// desktop file and the installers pass the file to open as an argument),
// as absolute paths. Relative arguments are resolved in wd, the working
// folder of the process that received them (empty: this process's).
func CrawlFilesIn(wd string, args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		p := a
		if !filepath.IsAbs(p) && wd != "" {
			p = filepath.Join(wd, p)
		}
		if p, err := filepath.Abs(p); err == nil && IsCrawlFile(p) {
			out = append(out, p)
		}
	}
	return out
}

// sameOpenWindow is how long a second request for the file just requested
// counts as the same request: on Linux and Windows Wails reports the
// command-line file as an open event as well.
const sameOpenWindow = 5 * time.Second

// RequestOpen asks the interface to open a crawl file: it is queued for
// PendingOpens and announced with EventOpenFile. Anything that is not an
// existing crawl file is ignored.
func (a *App) RequestOpen(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if !IsCrawlFile(path) {
		a.log.Warn("ignored a request to open a file that is not a crawl file", "path", path)
		return
	}
	a.mu.Lock()
	if path == a.lastOpen && time.Since(a.lastOpenAt) < sameOpenWindow {
		a.mu.Unlock()
		return
	}
	a.lastOpen, a.lastOpenAt = path, time.Now()
	if len(a.opens) < MaxPendingOpens {
		a.opens = append(a.opens, path)
	}
	a.mu.Unlock()
	a.em.Emit(EventOpenFile, OpenFile{Path: path})
}

// PendingOpens returns and forgets the crawl files the operating system
// asked to open. The interface calls it once it is ready, and again on
// each EventOpenFile.
func (c *CrawlAPI) PendingOpens() []string {
	c.app.mu.Lock()
	defer c.app.mu.Unlock()
	out := c.app.opens
	c.app.opens = nil
	return out
}
