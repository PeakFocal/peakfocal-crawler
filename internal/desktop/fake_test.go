// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// recorder is an Emitter that keeps every event.
type recorder struct {
	mu     sync.Mutex
	events []event
}

type event struct {
	name string
	data any
	at   time.Time
}

func (r *recorder) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event{name, data, time.Now()})
}

func (r *recorder) named(name string) []event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []event
	for _, e := range r.events {
		if e.name == name {
			out = append(out, e)
		}
	}
	return out
}

// payload returns an event's data as T, failing the test otherwise.
func payload[T any](t testing.TB, e event) T {
	t.Helper()
	v, ok := e.data.(T)
	if !ok {
		t.Fatalf("event %s carries %T", e.name, e.data)
	}
	return v
}

// waitFor polls until f holds or the test times out.
func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// fakeService records calls and answers from fields; everything it does
// not override is service.Unimplemented.
type fakeService struct {
	service.Unimplemented
	mu       sync.Mutex
	rows     []query.Request
	counts   []query.View
	started  []config.CrawlConfig
	secrets  []service.Secrets
	resumed  int
	updates  []service.UpdateRequest
	result   query.Result
	rowsErr  error
	status   service.Status
	watch    chan service.Status
	watchErr error
	openErr  map[service.OpenMode]error
	opened   []service.OpenMode
	closed   []service.CrawlID
	saved    config.CrawlConfig
	profiles map[string]config.CrawlConfig
	exported []service.ExportRequest
	stopErr  error
	stopFn   func() error
	exportFn func(ctx context.Context) (service.ExportResult, error)
}

func newFake() *fakeService {
	return &fakeService{watch: make(chan service.Status, 100), openErr: map[service.OpenMode]error{},
		profiles: map[string]config.CrawlConfig{},
		status:   service.Status{ID: "c1", Path: "/tmp/c1.peakfocal", State: service.StateRunning, StartURL: "https://example.test/"}}
}

func (f *fakeService) Rows(_ context.Context, _ service.CrawlID, q query.Request) (query.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := q.Validate(); err != nil {
		return query.Result{}, fmt.Errorf("%w: %w", service.ErrInvalid, err)
	}
	f.rows = append(f.rows, q)
	return f.result, f.rowsErr
}

func (f *fakeService) Counts(_ context.Context, _ service.CrawlID, v query.View, filters []query.Filter) ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, flt := range filters {
		if _, err := (query.Request{View: v, Filter: flt}).Validate(); err != nil {
			return nil, fmt.Errorf("%w: %w", service.ErrInvalid, err)
		}
	}
	f.counts = append(f.counts, v)
	if f.rowsErr != nil {
		return nil, f.rowsErr
	}
	out := make([]int64, len(filters))
	for i := range out {
		out[i] = f.result.Total
	}
	return out, nil
}

func (f *fakeService) Status(context.Context, service.CrawlID) (service.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, nil
}

func (f *fakeService) List(context.Context) ([]service.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []service.Status{f.status}, nil
}

func (f *fakeService) Watch(context.Context, service.CrawlID) (<-chan service.Status, error) {
	if f.watchErr != nil {
		return nil, f.watchErr
	}
	return f.watch, nil
}

func (f *fakeService) Open(_ context.Context, _ string, mode service.OpenMode) (service.CrawlID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, mode)
	if err := f.openErr[mode]; err != nil {
		return "", err
	}
	return "c1", nil
}

func (f *fakeService) Close(_ context.Context, id service.CrawlID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeService) Stop(context.Context, service.CrawlID) error {
	if f.stopFn != nil {
		return f.stopFn()
	}
	return f.stopErr
}

func (f *fakeService) DefaultConfig(context.Context) config.CrawlConfig { return config.Default() }

func (f *fakeService) SaveProfile(_ context.Context, name string, c config.CrawlConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = c
	f.profiles[name] = c
	return nil
}

func (f *fakeService) LoadProfile(_ context.Context, name string) (config.CrawlConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.profiles[name]
	if !ok {
		return config.CrawlConfig{}, fmt.Errorf("profile %q: %w", name, service.ErrNotFound)
	}
	return c, nil
}

func (f *fakeService) ListProfiles(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for n := range f.profiles {
		out = append(out, n)
	}
	return out, nil
}

func (f *fakeService) Start(_ context.Context, req service.StartRequest) (service.CrawlID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, req.Config)
	return f.status.ID, nil
}

func (f *fakeService) SetSecrets(_ service.CrawlID, s service.Secrets) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets = append(f.secrets, s)
	return nil
}

func (f *fakeService) Resume(context.Context, service.CrawlID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumed++
	return nil
}

func (f *fakeService) CheckUpdate(_ context.Context, req service.UpdateRequest) (service.UpdateInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, req)
	return service.UpdateInfo{Configured: true, Current: req.Current, Latest: "v9.9.9", Newer: true}, nil
}

func (f *fakeService) DeleteProfile(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.profiles, name)
	return nil
}

func (f *fakeService) Export(ctx context.Context, _ service.CrawlID, req service.ExportRequest) (service.ExportResult, error) {
	f.mu.Lock()
	f.exported = append(f.exported, req)
	fn := f.exportFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return service.ExportResult{Path: req.Path, Format: req.Format, Items: 7}, nil
}

func newTestApp(t *testing.T, svc service.Service) (*App, *recorder) {
	t.Helper()
	rec := &recorder{}
	a, err := New(Options{Service: svc, Emitter: rec, StatePath: t.TempDir() + "/state.json", DataDir: "/data"})
	if err != nil {
		t.Fatal(err)
	}
	a.Startup(t.Context())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.Shutdown(ctx)
	})
	return a, rec
}
