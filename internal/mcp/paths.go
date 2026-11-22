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

	"github.com/cnu/sitewise/internal/brand"
	"github.com/cnu/sitewise/internal/service"
)

// nameRE is the shape of a crawl ID and of an export file name: a plain
// file name, never a path. It starts with a letter or digit, so ".", ".."
// and hidden names are refused, and it holds no separator.
var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)

func checkName(kind, name string) error {
	if !nameRE.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("%w: %s %q must be a plain name of letters, digits, dot, dash and underscore (no path)", service.ErrInvalid, kind, name)
	}
	return nil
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
	if _, err := s.svc.Status(ctx, cid); err == nil {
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
	if _, err := s.svc.Open(ctx, p, service.OpenReadOnly); err != nil {
		// A file made by an older build must be migrated first, which
		// needs a read-write open; it fails cleanly when another process
		// is writing the file.
		if _, err2 := s.svc.Open(ctx, p, service.OpenReadWrite); err2 != nil {
			return "", fmt.Errorf("open crawl %q: %w", id, err)
		}
	}
	return cid, nil
}

// exportPath returns where an export named name goes: a plain name in
// the export directory. An existing symbolic link there is refused, so an
// export can never write outside the directory.
func (s *Server) exportPath(name string) (string, error) {
	if err := checkName("file_name", name); err != nil {
		return "", err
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
