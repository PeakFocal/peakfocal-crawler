// SPDX-License-Identifier: Apache-2.0

// Package store owns the crawl file: one SQLite database per crawl in WAL
// mode, opened through the pure-Go driver modernc.org/sqlite (ADR 0005).
// It is the only package that contains SQL (ADR 0008).
//
// Concurrency: one Writer goroutine owns the write connection and commits
// in batches; everything else reads through a separate read-only pool, so
// readers never block the writer (handoff section 5).
//
// Schema changes go through a small migration runner keyed on PRAGMA
// user_version (ADR 0021); see migrations.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	// Register the pure-Go SQLite driver as "sqlite".
	_ "modernc.org/sqlite"
)

// ApplicationID marks a SQLite file as a crawl file (PRAGMA application_id).
// It spells "SWCF" in ASCII.
const ApplicationID = 0x53574346

// Errors returned when opening a crawl file.
var (
	ErrExists       = errors.New("crawl file already exists")
	ErrNotCrawlFile = errors.New("not a crawl file")
	ErrNewerSchema  = errors.New("crawl file was written by a newer version")
	ErrNeedsUpgrade = errors.New("crawl file needs a schema upgrade; open it read-write first")
	ErrReadOnly     = errors.New("crawl file is open read-only")
)

// Store is an open crawl file.
type Store struct {
	path     string
	readOnly bool
	// wdb has exactly one connection and is used only by the Writer
	// goroutine and by Open before the writer starts.
	wdb *sql.DB
	// rdb is the read-only pool every query uses.
	rdb *sql.DB
	// lock is held for as long as the store is open read-write.
	lock *os.File
	// writerStarted enforces one Writer per Store.
	writerStarted atomic.Bool
	// plans remembers what Query learnt about recent queries (plan.go).
	plans planCache
	// gen counts this store's committed write batches (plan.go).
	gen atomic.Uint64
}

// Options tunes how a crawl file is opened.
type Options struct {
	// ReadConns caps the read pool. Default 4.
	ReadConns int
}

func (o Options) readConns() int {
	if o.ReadConns <= 0 {
		return 4
	}
	return o.ReadConns
}

// fileURI turns a filesystem path into a SQLite "file:" URI. Characters
// SQLite treats specially in URIs (?, #, %) are percent-encoded, and
// Windows drive paths become file:/C:/... Windows UNC paths (\\server\share)
// are not supported: SQLite reads the server as a URI authority.
func fileURI(path string, params string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve crawl file path: %w", err)
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file:" + (&url.URL{Path: p}).EscapedPath() + "?" + params, nil
}

const (
	writeParams = "_busy_timeout=10000&_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=1&_txlock=immediate"
	readParams  = "mode=ro&_busy_timeout=10000&_foreign_keys=1&_query_only=1"
)

// Create makes a new crawl file and writes its schema. It fails with
// ErrExists if the path exists.
func Create(ctx context.Context, path string, opts Options) (*Store, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create %s: %w", path, ErrExists)
		}
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	s, err := openRW(ctx, path, opts, true)
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return s, nil
}

// Open opens an existing crawl file read-write, applies pending
// migrations and resets URLs left in state "fetching" to "queued", which
// is how a killed crawl resumes (handoff section 5). It takes an exclusive
// lock on path+LockSuffix first and fails with ErrLocked if another
// read-write Store holds it, so two writers never share a file.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return openRW(ctx, path, opts, false)
}

func openRW(ctx context.Context, path string, opts Options, fresh bool) (s *Store, err error) {
	lock, err := acquireLock(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = lock.Close()
		}
	}()
	wdsn, err := fileURI(path, writeParams)
	if err != nil {
		return nil, err
	}
	wdb, err := sql.Open("sqlite", wdsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	wdb.SetMaxOpenConns(1)
	wdb.SetMaxIdleConns(1)
	wdb.SetConnMaxLifetime(0)
	wdb.SetConnMaxIdleTime(0)

	if err := checkApplicationID(ctx, wdb, fresh); err != nil {
		_ = wdb.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := migrate(ctx, wdb); err != nil {
		_ = wdb.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := wdb.ExecContext(ctx, `UPDATE urls SET state = 'queued' WHERE state = 'fetching'`); err != nil {
		_ = wdb.Close()
		return nil, fmt.Errorf("open %s: reset in-flight URLs: %w", path, err)
	}
	rdb, err := openReadPool(path, opts)
	if err != nil {
		_ = wdb.Close()
		return nil, err
	}
	return &Store{path: path, wdb: wdb, rdb: rdb, lock: lock}, nil
}

// OpenReadOnly opens a crawl file for queries only. It never writes, so it
// cannot migrate: an older file returns ErrNeedsUpgrade.
func OpenReadOnly(ctx context.Context, path string, opts Options) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	rdb, err := openReadPool(path, opts)
	if err != nil {
		return nil, err
	}
	if err := checkApplicationID(ctx, rdb, false); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	v, err := userVersion(ctx, rdb)
	if err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	switch {
	case v > SchemaVersion():
		_ = rdb.Close()
		return nil, fmt.Errorf("open %s: schema %d, this build knows %d: %w", path, v, SchemaVersion(), ErrNewerSchema)
	case v < SchemaVersion():
		_ = rdb.Close()
		return nil, fmt.Errorf("open %s: schema %d, current %d: %w", path, v, SchemaVersion(), ErrNeedsUpgrade)
	}
	return &Store{path: path, readOnly: true, rdb: rdb}, nil
}

func openReadPool(path string, opts Options) (*sql.DB, error) {
	rdsn, err := fileURI(path, readParams)
	if err != nil {
		return nil, err
	}
	rdb, err := sql.Open("sqlite", rdsn)
	if err != nil {
		return nil, fmt.Errorf("open %s for reading: %w", path, err)
	}
	rdb.SetMaxOpenConns(opts.readConns())
	rdb.SetMaxIdleConns(opts.readConns())
	return rdb, nil
}

func checkApplicationID(ctx context.Context, db *sql.DB, fresh bool) error {
	var id int64
	if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return fmt.Errorf("read application_id: %w", errors.Join(ErrNotCrawlFile, err))
	}
	switch {
	case id == ApplicationID:
		return nil
	case id == 0 && fresh:
		if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA application_id = %d", ApplicationID)); err != nil {
			return fmt.Errorf("set application_id: %w", err)
		}
		return nil
	default:
		return ErrNotCrawlFile
	}
}

// Path returns the crawl file path.
func (s *Store) Path() string { return s.path }

// ReadOnly reports whether the store was opened with OpenReadOnly.
func (s *Store) ReadOnly() bool { return s.readOnly }

// Close closes both pools. Close the Writer first.
func (s *Store) Close() error {
	var errs []error
	if s.wdb != nil {
		// Fold the WAL back into the main file so the crawl is one file
		// again when it is copied or shared.
		if _, err := s.wdb.ExecContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			errs = append(errs, fmt.Errorf("checkpoint: %w", err))
		}
		errs = append(errs, s.wdb.Close())
	}
	errs = append(errs, s.rdb.Close())
	if s.lock != nil {
		errs = append(errs, s.lock.Close())
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("close %s: %w", s.path, err)
	}
	return nil
}
