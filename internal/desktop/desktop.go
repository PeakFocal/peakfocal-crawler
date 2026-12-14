// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// Event names. The interface subscribes to them; payloads are the types
// below.
const (
	// EventCrawlStats carries CrawlStats, at most once per StatsInterval
	// (four times a second by default) per crawl, and only when something
	// changed.
	EventCrawlStats = "crawl:stats"
	// EventCrawlState carries StateChange when a crawl's state changes.
	EventCrawlState = "crawl:state"
	// EventCrawlChanged carries DataChanged when the crawl's rows changed,
	// so the grid re-queries its window. It is throttled like the stats.
	EventCrawlChanged = "crawl:changed"
	// EventJobProgress carries JobProgress for exports, the analysis pass
	// after Stop and the browser download.
	EventJobProgress = "job:progress"
	// EventOpenFile carries OpenFile when the operating system asks the
	// app to open a crawl file (file association, a second launch).
	EventOpenFile = "app:open-file"
	// EventMenu carries MenuAction when an application menu item or its
	// shortcut is chosen.
	EventMenu = "app:menu"
)

// OpenFile asks the interface to open a crawl file.
type OpenFile struct {
	Path string `json:"path"`
}

// Menu actions (MenuAction.Action).
const (
	MenuNewCrawl       = "new_crawl"
	MenuOpen           = "open"
	MenuExport         = "export"
	MenuClose          = "close"
	MenuProfiles       = "profiles"
	MenuSettings       = "settings"
	MenuViewOverview   = "view_overview"
	MenuViewURLs       = "view_urls"
	MenuViewIssues     = "view_issues"
	MenuViewCompare    = "view_compare"
	MenuViewAgent      = "view_agent"
	MenuViewAIAccess   = "view_ai_access"
	MenuViewReport     = "view_report"
	MenuViewStructure  = "view_structure"
	MenuViewDuplicates = "view_duplicates"
	MenuShortcuts      = "shortcuts"
	MenuAbout          = "about"
)

// MenuActions lists every menu action, for the interface's handler.
func MenuActions() []string {
	return []string{MenuNewCrawl, MenuOpen, MenuExport, MenuClose, MenuProfiles, MenuSettings, MenuViewOverview, MenuViewURLs, MenuViewIssues,
		MenuViewCompare, MenuViewAgent, MenuViewAIAccess, MenuViewReport, MenuViewStructure, MenuViewDuplicates, MenuShortcuts, MenuAbout}
}

// MenuAction names a menu command the interface carries out.
type MenuAction struct {
	Action string `json:"action"`
}

// DefaultStatsInterval is the shortest time between two stats events of
// one crawl: at most four a second (handoff section 11).
const DefaultStatsInterval = 250 * time.Millisecond

// Emitter sends an event to the interface. The Wails adapter (build tag
// desktop) implements it with the application's event bus; tests record.
type Emitter interface {
	Emit(name string, data any)
}

// CrawlStats is the status-bar and progress payload.
type CrawlStats struct {
	Status service.Status `json:"status"`
	// ElapsedMs is the time since the crawl started, in milliseconds.
	ElapsedMs int64 `json:"elapsed_ms"`
	// MemoryBytes is the memory this app holds from the operating
	// system (Go runtime: obtained minus released).
	MemoryBytes uint64 `json:"memory_bytes"`
}

// StateChange reports a crawl moving from one state to another.
type StateChange struct {
	ID    service.CrawlID `json:"id"`
	From  service.State   `json:"from"`
	To    service.State   `json:"to"`
	Error string          `json:"error,omitempty"`
}

// DataChanged tells the grid that rows were added or changed.
type DataChanged struct {
	ID         service.CrawlID `json:"id"`
	Discovered int64           `json:"discovered"`
	Done       int64           `json:"done"`
	Findings   int64           `json:"findings"`
}

// Job kinds.
const (
	JobExport   = "export"
	JobAnalysis = "analysis"
	JobBrowser  = "browser"
)

// Job stages.
const (
	StageRunning = "running"
	StageDone    = "done"
	StageFailed  = "failed"
)

// JobProgress reports a long job. Total is -1 when unknown.
type JobProgress struct {
	JobID  string `json:"job_id"`
	Kind   string `json:"kind"`
	Stage  string `json:"stage"`
	Detail string `json:"detail,omitempty"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	// CrawlID names the crawl the job works on, if any.
	CrawlID service.CrawlID `json:"crawl_id,omitempty"`
	// Path is the file written (exports).
	Path  string `json:"path,omitempty"`
	Items int64  `json:"items,omitempty"`
	Error string `json:"error,omitempty"`
}

// Options configure an App.
type Options struct {
	Service service.Service
	Emitter Emitter
	// StatePath is the app's state file (recent crawls, active profile).
	// Empty means DefaultStatePath().
	StatePath string
	// DataDir is where new crawl files go; it is shown, not used: the
	// service was built with it.
	DataDir string
	Logger  *slog.Logger
	// StatsInterval overrides DefaultStatsInterval (tests).
	StatsInterval time.Duration
	// UpdateURL overrides brand.UpdateEndpoint (tests).
	UpdateURL string
}

// App is the desktop back end shared by the bound services.
type App struct {
	svc      service.Service
	em       Emitter
	state    *stateStore
	log      *slog.Logger
	interval time.Duration
	dataDir  string
	// updateURL is the update check's endpoint.
	updateURL string

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	// closed is set by Shutdown: no background work starts afterwards.
	closed  bool
	watches map[service.CrawlID]*watcher
	jobs    map[string]context.CancelFunc
	jobSeq  int64
	// stopping marks crawls whose Stop job runs.
	stopping map[service.CrawlID]bool
	wg       sync.WaitGroup
	// opens holds crawl files the operating system asked to open before
	// the interface was ready to take them (PendingOpens); lastOpen and
	// lastOpenAt drop the same request arriving twice.
	opens      []string
	lastOpen   string
	lastOpenAt time.Time
}

// New returns an App. Call Startup before use and Shutdown at exit; the
// Wails adapter does both.
func New(opts Options) (*App, error) {
	if opts.Service == nil {
		return nil, errors.New("desktop: no service")
	}
	if opts.Emitter == nil {
		return nil, errors.New("desktop: no emitter")
	}
	path := opts.StatePath
	if path == "" {
		p, err := DefaultStatePath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	if opts.StatsInterval <= 0 {
		opts.StatsInterval = DefaultStatsInterval
	}
	if opts.UpdateURL == "" {
		opts.UpdateURL = brand.UpdateEndpoint()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &App{svc: opts.Service, updateURL: opts.UpdateURL, em: opts.Emitter, state: &stateStore{path: path}, log: opts.Logger,
		interval: opts.StatsInterval, dataDir: opts.DataDir, ctx: ctx, cancel: cancel,
		watches: map[service.CrawlID]*watcher{}, jobs: map[string]context.CancelFunc{}, stopping: map[service.CrawlID]bool{}}, nil
}

// Startup ties the app's background work to ctx (the application's
// lifetime): when it ends, watches and jobs end too.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancel()
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.closed = false
}

// Shutdown ends watches and jobs and closes every open crawl, waiting at
// most until ctx ends.
func (a *App) Shutdown(ctx context.Context) error {
	a.mu.Lock()
	a.closed = true
	a.cancel()
	a.mu.Unlock()
	var errs []error
	list, err := a.svc.List(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("shutdown: list crawls: %w", err))
	}
	for _, st := range list {
		a.rememberCount(ctx, st)
		if err := a.svc.Close(ctx, st.ID); err != nil && !errors.Is(err, service.ErrNotFound) {
			errs = append(errs, fmt.Errorf("close %s: %w", st.ID, err))
		}
	}
	done := make(chan struct{})
	go func() { a.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		errs = append(errs, fmt.Errorf("shutdown: %w", ctx.Err()))
	}
	return errors.Join(errs...)
}

// spawn runs f in the background, tracked by Shutdown. It returns false,
// and runs nothing, once Shutdown has begun.
func (a *App) spawn(f func()) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return false
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		f()
	}()
	return true
}

// errClosed is returned for work asked of an app that is shutting down.
var errClosed = errors.New("the app is closing")

// newJob registers a cancellable job and returns its id and context.
func (a *App) newJob(kind string) (string, context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.jobSeq++
	id := kind + "-" + strconv.FormatInt(a.jobSeq, 10)
	ctx, cancel := context.WithCancel(a.ctx)
	a.jobs[id] = cancel
	return id, ctx
}

func (a *App) endJob(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.jobs[id]; ok {
		c()
		delete(a.jobs, id)
	}
}

// CancelJob cancels a running job; an unknown id is not an error (the job
// may just have finished).
func (a *App) CancelJob(id string) {
	a.endJob(id)
}

func (a *App) emitJob(p JobProgress) { a.em.Emit(EventJobProgress, p) }

// memory returns the bytes this process holds from the operating system.
func memory() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Sys - m.HeapReleased
}

// DefaultStatePath is <user config dir>/<binary>/desktop.json.
func DefaultStatePath() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("state file: %w", err)
	}
	return filepath.Join(d, brand.Binary, "desktop.json"), nil
}

// DefaultDataDir is where the desktop app creates crawl files: a folder
// named after the product in the user's Documents folder when it exists,
// else in the home folder.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("data directory: %w", err)
	}
	return dataDirUnder(home), nil
}

func dataDirUnder(home string) string {
	if fi, err := os.Stat(filepath.Join(home, "Documents")); err == nil && fi.IsDir() {
		return filepath.Join(home, "Documents", brand.Name)
	}
	return filepath.Join(home, brand.Name)
}
