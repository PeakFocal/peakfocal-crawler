// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// nameRE is the shape of a crawl ID and of an export file name: a plain
// file name, never a path. It starts with a letter or digit, so ".", ".."
// and hidden names are refused, and it holds no separator.
var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)

func checkName(kind, name string) error {
	if !nameRE.MatchString(name) || strings.Contains(name, "..") {
		shown, _ := cutString(name, 80)
		return fmt.Errorf("%w: %s %q must be a plain name of letters, digits, dot, dash and underscore, at most %d characters (no path)",
			service.ErrInvalid, kind, shown, maxNameLen)
	}
	return nil
}

// reservedName reports a name Windows reserves for devices (CON, NUL.csv,
// COM1 ...), which cannot be a file there. It applies to export names
// only: a crawl of con.example.com must stay readable.
func reservedName(name string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
		return true
	}
	return false
}

// inside reports whether path is dir or below it; both are clean absolute
// paths.
func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// crawlPath returns the crawl file of an ID in the data directory. The
// file must be a regular file there: a symbolic link is refused, so a
// crawl ID can never reach a file outside the data directory.
func (s *Server) crawlPath(id string) (string, error) {
	if err := checkName("crawl_id", id); err != nil {
		return "", err
	}
	p := filepath.Join(s.dataDir, id+brand.FileExt)
	if !inside(s.dataDir, p) {
		return "", fmt.Errorf("%w: crawl_id %q leaves the data directory", service.ErrInvalid, id)
	}
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no crawl %q in the data directory (crawl_status with no crawl_id lists them): %w", id, service.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("crawl %q: %w", id, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%w: crawl %q is not a regular file in the data directory (symbolic links are refused)", service.ErrInvalid, id)
	}
	return p, nil
}

// open makes sure the crawl is open in the service: a crawl this server
// started is already open; any other crawl file in the data directory,
// including one the CLI wrote or is still writing, is opened read-only.
func (s *Server) open(ctx context.Context, id string) (service.CrawlID, error) {
	cid := service.CrawlID(id)
	if err := checkName("crawl_id", id); err != nil {
		return "", err
	}
	if _, err := s.svc.Status(ctx, cid); err == nil && !s.isMigrating(cid) {
		return cid, nil
	}
	s.openMu.Lock()
	defer s.openMu.Unlock()
	if _, err := s.svc.Status(ctx, cid); err == nil {
		return cid, nil
	}
	p, err := s.crawlPath(id)
	if err != nil {
		return "", err
	}
	_, err = s.svc.Open(ctx, p, service.OpenReadOnly)
	if errors.Is(err, service.ErrNeedsUpgrade) {
		err = s.migrate(ctx, cid, p)
	}
	if err != nil {
		return "", fmt.Errorf("open crawl %q: %w", id, err)
	}
	return cid, nil
}

func (s *Server) isMigrating(id service.CrawlID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.migrating[id]
}

// migrate opens a file made by an older build read-write once, which
// applies the migrations (and fails cleanly if another process is
// writing it), then reopens it read-only so no write lock is kept. Other
// calls wait for it on openMu. The caller holds openMu.
func (s *Server) migrate(ctx context.Context, id service.CrawlID, path string) error {
	s.mu.Lock()
	s.migrating[id] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.migrating, id)
		s.mu.Unlock()
	}()
	if _, err := s.svc.Open(ctx, path, service.OpenReadWrite); err != nil {
		return err
	}
	if err := s.svc.Close(ctx, id); err != nil {
		return fmt.Errorf("the file was migrated but could not be closed and stays open read-write: %w", err)
	}
	_, err := s.svc.Open(ctx, path, service.OpenReadOnly)
	return err
}

// exportPath returns where an export named name goes: a plain name in
// the export directory. An existing symbolic link there is refused, so an
// export can never write outside the directory.
func (s *Server) exportPath(name string) (string, error) {
	if err := checkName("file_name", name); err != nil {
		return "", err
	}
	if strings.HasSuffix(name, ".") || reservedName(name) {
		return "", fmt.Errorf("%w: file_name %q is a name Windows reserves or cannot keep (CON, NUL, COM1, a trailing dot); choose another",
			service.ErrInvalid, name)
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{brand.FileExt, brand.FileExt + "-wal", brand.FileExt + "-shm", ".lock"} {
		if strings.HasSuffix(lower, suffix) {
			return "", fmt.Errorf("%w: file_name %q would look like a crawl file; choose another name", service.ErrInvalid, name)
		}
	}
	p := filepath.Join(s.exportDir, name)
	if !inside(s.exportDir, p) || p == s.exportDir {
		return "", fmt.Errorf("%w: file_name %q leaves the export directory", service.ErrInvalid, name)
	}
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", fmt.Errorf("export %q: %w", name, err)
	case fi.Mode()&fs.ModeSymlink != 0:
		return "", fmt.Errorf("%w: %q in the export directory is a symbolic link; refused", service.ErrInvalid, name)
	}
	return p, nil
}
