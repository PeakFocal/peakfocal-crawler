// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// ErrWriterClosed is returned by a Writer after Close.
var ErrWriterClosed = errors.New("store writer closed")

// ErrWriterExists is returned by a second NewWriter on one Store.
var ErrWriterExists = errors.New("store already has a writer")

// Op is one unit of work for the Writer. The interface has an unexported
// method, so only this package defines operations and SQL stays here.
// Phase 1 adds the crawl operations (enqueue URLs, claim a batch, save a
// result); Phase 0 has SetMeta.
type Op interface {
	apply(ctx context.Context, tx *sql.Tx) error
}

// WriterOptions tunes batching (handoff section 5: every 200 results or
// 500 ms).
type WriterOptions struct {
	BatchSize     int
	FlushInterval time.Duration
	QueueSize     int
	Logger        *slog.Logger
}

func (o WriterOptions) withDefaults() WriterOptions {
	if o.BatchSize <= 0 {
		o.BatchSize = 200
	}
	if o.FlushInterval <= 0 {
		o.FlushInterval = 500 * time.Millisecond
	}
	if o.QueueSize <= 0 {
		o.QueueSize = 1024
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return o
}

type item struct {
	op  Op           // nil for a flush marker
	ack chan<- error // nil for fire-and-forget submissions
}

// Writer is the single goroutine that writes to the crawl file. Any
// goroutine may submit work; only the writer touches the write connection.
// A failed operation is a store failure: the writer stops and every later
// call returns the error (handoff section 5: only store failures are fatal).
type Writer struct {
	db *sql.DB
	// gen is the store's generation counter, raised after each commit.
	gen  *atomic.Uint64
	opts WriterOptions
	in   chan item
	done chan struct{}

	mu     sync.RWMutex // guards closed against sends on a closed channel
	closed bool

	errMu sync.Mutex
	err   error
}

// NewWriter starts the writer goroutine. Close it before closing the Store.
func (s *Store) NewWriter(opts WriterOptions) (*Writer, error) {
	if s.readOnly || s.wdb == nil {
		return nil, ErrReadOnly
	}
	if !s.writerStarted.CompareAndSwap(false, true) {
		return nil, ErrWriterExists
	}
	opts = opts.withDefaults()
	w := &Writer{db: s.wdb, gen: &s.gen, opts: opts, in: make(chan item, opts.QueueSize), done: make(chan struct{})}
	go w.run()
	return w, nil
}

// Submit queues op and returns without waiting for the commit.
func (w *Writer) Submit(ctx context.Context, op Op) error {
	if op == nil {
		return errors.New("store: nil op")
	}
	return w.send(ctx, item{op: op})
}

// Exec queues op and waits until the batch holding it commits. If ctx ends
// first, Exec returns the context error but the operation may still
// commit; callers that retry must make their operations idempotent.
func (w *Writer) Exec(ctx context.Context, op Op) error {
	if op == nil {
		return errors.New("store: nil op")
	}
	return w.sendWait(ctx, op)
}

// Flush waits until everything submitted before it has committed.
func (w *Writer) Flush(ctx context.Context) error { return w.sendWait(ctx, nil) }

func (w *Writer) sendWait(ctx context.Context, op Op) error {
	ack := make(chan error, 1)
	if err := w.send(ctx, item{op: op, ack: ack}); err != nil {
		return err
	}
	select {
	case err := <-ack:
		return err
	case <-ctx.Done():
		return fmt.Errorf("store writer: %w", ctx.Err())
	}
}

func (w *Writer) send(ctx context.Context, it item) error {
	if err := w.Err(); err != nil {
		return err
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return ErrWriterClosed
	}
	select {
	case w.in <- it:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("store writer: %w", ctx.Err())
	case <-w.done:
		if err := w.Err(); err != nil {
			return err
		}
		return ErrWriterClosed
	}
}

// Err returns the fatal error that stopped the writer, if any.
func (w *Writer) Err() error {
	w.errMu.Lock()
	defer w.errMu.Unlock()
	return w.err
}

func (w *Writer) fail(err error) {
	w.errMu.Lock()
	defer w.errMu.Unlock()
	if w.err == nil {
		w.err = err
	}
}

// Close commits what is queued, stops the goroutine and returns the fatal
// error, if any. It is safe to call more than once.
func (w *Writer) Close() error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.in)
	}
	w.mu.Unlock()
	<-w.done
	return w.Err()
}

func (w *Writer) run() {
	defer close(w.done)
	// Writes must finish even when the crawl context is cancelled, so the
	// writer uses its own context and stops only on Close.
	ctx := context.Background()
	var batch []item
	timer := time.NewTimer(w.opts.FlushInterval)
	timer.Stop()
	timerOn := false
	commit := func() {
		if timerOn {
			timer.Stop()
			timerOn = false
		}
		if len(batch) == 0 {
			return
		}
		err := w.Err()
		if err == nil {
			err = w.commit(ctx, batch)
			if err != nil {
				w.opts.Logger.Error("store write failed; stopping writer", "err", err)
				w.fail(err)
			}
		}
		for _, it := range batch {
			if it.ack != nil {
				it.ack <- err
			}
		}
		batch = batch[:0]
	}
	for {
		select {
		case it, ok := <-w.in:
			if !ok {
				commit()
				return
			}
			batch = append(batch, it)
			if it.ack != nil || len(batch) >= w.opts.BatchSize {
				commit()
			} else if !timerOn {
				timer.Reset(w.opts.FlushInterval)
				timerOn = true
			}
		case <-timer.C:
			timerOn = false
			commit()
		}
	}
}

func (w *Writer) commit(ctx context.Context, batch []item) (err error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write batch: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	for _, it := range batch {
		if it.op == nil {
			continue
		}
		if err = it.op.apply(ctx, tx); err != nil {
			return fmt.Errorf("write %T: %w", it.op, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit write batch: %w", err)
	}
	w.gen.Add(1)
	return nil
}

// SetMeta writes one crawl_meta entry.
type SetMeta struct {
	Key   string
	Value string
}

func (m SetMeta) apply(ctx context.Context, tx *sql.Tx) error {
	if m.Key == "" {
		return errors.New("empty meta key")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO crawl_meta(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, m.Key, m.Value)
	if err != nil {
		return fmt.Errorf("set meta %q: %w", m.Key, err)
	}
	return nil
}

// Meta keys written by the crawl engine.
const (
	MetaToolName      = "tool_name"
	MetaToolVersion   = "tool_version"
	MetaCreatedAt     = "created_at"
	MetaStartedAt     = "started_at"
	MetaEndedAt       = "ended_at"
	MetaState         = "state"
	MetaStartURL      = "start_url"
	MetaConfig        = "config"
	MetaEnvironment   = "environment"
	MetaRobotsMode    = "robots_mode"
	MetaNetworkPolicy = "network_policy"
	// MetaSeeded is "1" once a crawl's starting URLs are all written.
	MetaSeeded = "seeded"
)

// Meta returns every crawl_meta entry.
func (s *Store) Meta(ctx context.Context) (map[string]string, error) {
	rows, err := s.rdb.QueryContext(ctx, `SELECT key, value FROM crawl_meta ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("read meta: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("read meta: %w", err)
		}
		out[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read meta: %w", err)
	}
	return out, nil
}
