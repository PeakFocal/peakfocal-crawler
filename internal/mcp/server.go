// SPDX-License-Identifier: Apache-2.0

// Package mcp is the MCP interface: six tools over stdio (handoff section
// 11, ADR 0015) built on the official Go SDK,
// github.com/modelcontextprotocol/go-sdk (ADR 0016). Like the CLI it calls
// internal/service only.
//
// The tools are crawl_start, crawl_status, query, get_page, get_findings
// and export_report. Every tool has a JSON schema inferred from a typed
// input struct (unknown arguments are refused), pages its results and
// caps the size of its answer. The operator, not the agent, chooses the
// data directory, the export directory, the network policy and the limit
// ceilings; no tool argument is a local path, a network policy or a
// credential.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// Defaults of Options.
const (
	// DefaultMaxResponseBytes caps the JSON text of one tool answer (about
	// 16,000 tokens at four characters per token).
	DefaultMaxResponseBytes = 64 << 10
	// MinMaxResponseBytes and MaxMaxResponseBytes bound the operator's cap.
	MinMaxResponseBytes = 4 << 10
	MaxMaxResponseBytes = 4 << 20
	// DefaultMaxRunning is how many crawls may run at once.
	DefaultMaxRunning = 2
	// shutdownWait bounds how long Shutdown waits for exports to stop.
	shutdownWait = 10 * time.Second
)

// Options are the operator's settings. None of them can be changed by a
// tool call.
type Options struct {
	// Version is reported to clients.
	Version string
	// DataDir holds the crawl files; a crawl ID is a file's base name
	// without the extension. It is created if missing. Required.
	DataDir string
	// ExportDir is where export_report writes; empty means
	// <DataDir>/exports.
	ExportDir string
	// MaxResponseBytes caps each tool answer; 0 means
	// DefaultMaxResponseBytes.
	MaxResponseBytes int
	// MaxURLs and MaxDepth are the ceilings crawl_start allows; 0 means the
	// service's defaults (500 URLs and depth 10 for MCP).
	MaxURLs  int
	MaxDepth int
	// MaxRunning caps the crawls this server runs at once; 0 means
	// DefaultMaxRunning.
	MaxRunning int
	Logger     *slog.Logger
}

// Server is the MCP server with its six tools.
type Server struct {
	svc       service.Service
	opts      Options
	srv       *sdk.Server
	dataDir   string
	exportDir string
	log       *slog.Logger

	// ctx ends when the server shuts down; exports run under it.
	ctx    context.Context
	cancel context.CancelFunc
	// jobsMu guards closing and the Add of jobs, so no job starts after
	// Shutdown began waiting.
	jobsMu  sync.Mutex
	closing bool
	jobs    sync.WaitGroup

	// openMu serialises opening crawl files, so two calls naming the same
	// unopened crawl cannot both open it.
	openMu sync.Mutex
	// startMu serialises crawl_start, so the running-crawl cap holds.
	startMu sync.Mutex
	// mu guards started.
	mu sync.Mutex
	// started lists the crawls this server started, with their URL caps.
	started map[service.CrawlID]int
	// migrating holds the crawls open read-write for a schema migration,
	// which other calls must not use until they are reopened read-only.
	migrating map[service.CrawlID]bool
	once      sync.Once
}

// New returns a server over svc, which should use config.MCPDefaults with
// the operator's network policy as its defaults.
func New(svc service.Service, opts Options) (*Server, error) {
	if svc == nil {
		return nil, errors.New("mcp: no service")
	}
	if opts.DataDir == "" {
		return nil, errors.New("mcp: no data directory")
	}
	switch m := opts.MaxResponseBytes; {
	case m == 0:
		opts.MaxResponseBytes = DefaultMaxResponseBytes
	case m < MinMaxResponseBytes || m > MaxMaxResponseBytes:
		return nil, fmt.Errorf("mcp: max response bytes %d outside %d..%d", m, MinMaxResponseBytes, MaxMaxResponseBytes)
	}
	if opts.MaxURLs < 0 || opts.MaxDepth < 0 || opts.MaxRunning < 0 {
		return nil, errors.New("mcp: limits must not be negative")
	}
	def := svc.DefaultConfig(context.Background())
	if opts.MaxURLs == 0 {
		opts.MaxURLs = def.Limits.MaxURLs
	}
	if opts.MaxDepth == 0 {
		opts.MaxDepth = def.Limits.MaxDepth
	}
	if opts.MaxRunning == 0 {
		opts.MaxRunning = DefaultMaxRunning
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	dataDir, err := realDir(opts.DataDir)
	if err != nil {
		return nil, fmt.Errorf("mcp: data directory: %w", err)
	}
	exp := opts.ExportDir
	if exp == "" {
		exp = filepath.Join(dataDir, "exports")
	}
	exportDir, err := realDir(exp)
	if err != nil {
		return nil, fmt.Errorf("mcp: export directory: %w", err)
	}
	if inside(exportDir, dataDir) {
		return nil, errors.New("mcp: the export directory must not be or contain the data directory, so an export can never replace crawl files")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{svc: svc, opts: opts, dataDir: dataDir, exportDir: exportDir, log: opts.Logger, ctx: ctx, cancel: cancel,
		started: map[service.CrawlID]int{}, migrating: map[service.CrawlID]bool{}}
	s.srv = sdk.NewServer(&sdk.Implementation{
		Name:       brand.Binary,
		Title:      brand.ProductName,
		Version:    opts.Version,
		WebsiteURL: "https://" + brand.Domain,
	}, &sdk.ServerOptions{Instructions: instructions(), Capabilities: &sdk.ServerCapabilities{}})
	if err := s.addTools(); err != nil {
		cancel()
		return nil, err
	}
	s.srv.AddReceivingMiddleware(s.capErrors)
	return s, nil
}

// realDir creates dir if needed and returns its absolute path with
// symbolic links resolved, so paths below it can be checked by prefix.
func realDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// MCP returns the SDK server, for tests and other transports.
func (s *Server) MCP() *sdk.Server { return s.srv }

// DataDir and ExportDir return the resolved directories.
func (s *Server) DataDir() string   { return s.dataDir }
func (s *Server) ExportDir() string { return s.exportDir }

// Run serves one client over t until the client disconnects (for stdio,
// when stdin closes) or ctx ends, then shuts down: exports are cancelled,
// running crawls are stopped resumable and every crawl file is closed, so
// no browser process is left behind.
func (s *Server) Run(ctx context.Context, t sdk.Transport) error {
	err := s.srv.Run(ctx, t)
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	return errors.Join(err, s.Shutdown(context.WithoutCancel(ctx)))
}

// Shutdown cancels exports, waits for them briefly and closes every open
// crawl. It is safe to call more than once.
func (s *Server) Shutdown(ctx context.Context) error {
	var errs []error
	s.once.Do(func() {
		s.jobsMu.Lock()
		s.closing = true
		s.jobsMu.Unlock()
		s.cancel()
		done := make(chan struct{})
		go func() { s.jobs.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(shutdownWait):
			s.log.Warn("exports did not stop in time")
		}
		list, err := s.svc.List(ctx)
		if err != nil {
			errs = append(errs, err)
		}
		for _, st := range list {
			if err := s.svc.Close(ctx, st.ID); err != nil && !errors.Is(err, service.ErrNotFound) {
				errs = append(errs, err)
			}
		}
	})
	return errors.Join(errs...)
}

// job runs fn under a context that ends when either the call's context or
// the server ends, and counts it so Shutdown can wait for it.
func (s *Server) job(ctx context.Context, fn func(ctx context.Context) error) error {
	s.jobsMu.Lock()
	if s.closing {
		s.jobsMu.Unlock()
		return fmt.Errorf("the server is shutting down: %w", service.ErrState)
	}
	s.jobs.Add(1)
	s.jobsMu.Unlock()
	defer s.jobs.Done()
	jctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	return fn(jctx)
}

func instructions() string {
	return brand.ProductName + " crawls websites and audits them for technical SEO and AI readiness. " +
		"Typical flow: crawl_start with a URL returns a crawl_id at once; poll crawl_status until state is complete; " +
		"then read the results with get_findings (issues with evidence), query (rows of named views such as urls, links, " +
		"redirects, duplicates, agent, ai_access) and get_page (one page as metadata, markdown, raw, rendered, diff, " +
		"accessibility_tree or links); export_report writes files for the user. crawl_status without a crawl_id lists the " +
		"crawl files on this machine, including ones made with the command line. Every answer is capped in size: when it " +
		"says truncated, call again with next_offset or ask for fewer fields. Crawl facts are measured, not inferred; " +
		"nothing here predicts rankings or AI citations, and robots.txt rules do not guarantee how any AI provider behaves."
}

// capErrors cuts the text of every tool error to the response cap. The
// SDK reports arguments that fail the input schema itself, and its message
// can quote the argument, however long.
func (s *Server) capErrors(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		res, err := next(ctx, method, req)
		// The SDK can hand back a typed nil result with a protocol error.
		if r, ok := res.(*sdk.CallToolResult); ok && r != nil && r.IsError {
			for _, c := range r.Content {
				if tc, ok := c.(*sdk.TextContent); ok {
					tc.Text, _ = cutString(tc.Text, max(s.opts.MaxResponseBytes-64, 256))
				}
			}
		}
		return res, err
	}
}
