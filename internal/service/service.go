// SPDX-License-Identifier: Apache-2.0

// Package service is the only API the interfaces call (handoff section 11,
// ADR 0008). The CLI (cmd/peakfocal), the MCP server (internal/mcp) and the
// desktop app (internal/desktop) depend on Service and the types in this
// package; none of them contains crawl or analysis logic.
//
// Every list operation is windowed (offset and limit, capped at
// query.MaxLimit) and every method takes a context. Implementations arrive
// phase by phase: lifecycle, Rows and CSV/NDJSON exports in Phase 1, Page
// representations, findings, XLSX and the browser in Phase 2, Markdown and
// the agent views in Phase 3, the score and reports in Phase 4. Unimplemented is a
// stand-in that interface code can build and test against meanwhile.
package service

import (
	"context"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// Service is the whole application surface, grouped as in
// docs/ARCHITECTURE.md.
type Service interface {
	Lifecycle
	Queries
	FindingQueries
	Exports
	Browsers
	Profiles
	AgentQueries
	Reports
	Assessments
	Diffs
	Updates
}

// Reports build the AI Readiness Audit (handoff section 10): the score
// and the Markdown and HTML reports, from the crawl file alone.
type Reports interface {
	// Report computes the AI Readiness score and writes the report files
	// the request names (none computes the score only). The same crawl
	// file and options give the same score and byte-identical files.
	Report(ctx context.Context, id CrawlID, req ReportRequest) (ReportResult, error)
	// Overview summarises a crawl: what it found, how the site is working
	// and which issues come first. It is the first section of the report
	// and the desktop's Overview screen.
	Overview(ctx context.Context, id CrawlID) (Overview, error)
}

// AgentQueries read the site-level agent-native checks (handoff section
// 9): the AI access audit and a draft llms.txt.
type AgentQueries interface {
	// AIAccess evaluates the stored robots.txt files for every AI user
	// agent in the list, parses usage preferences and checks llms.txt.
	AIAccess(ctx context.Context, id CrawlID, req AIAccessRequest) (AIAccessReport, error)
	// DraftLLMsTxt generates a draft llms.txt from the crawl's indexable
	// pages.
	DraftLLMsTxt(ctx context.Context, id CrawlID, req LLMsTxtRequest) (LLMsTxtDraft, error)
}

// Lifecycle starts, controls and observes crawls. A crawl is identified by
// a CrawlID, the base name of its crawl file (decision log, PRD question 6).
type Lifecycle interface {
	// Start validates the configuration, creates the crawl file and
	// starts crawling in the background. It returns as soon as the crawl
	// is running.
	Start(ctx context.Context, req StartRequest) (CrawlID, error)
	// Open opens an existing crawl file. Read-write opening applies
	// migrations and makes an interrupted crawl resumable.
	Open(ctx context.Context, path string, mode OpenMode) (CrawlID, error)
	// Resume continues a paused or interrupted crawl.
	Resume(ctx context.Context, id CrawlID) error
	// Pause stops taking new URLs; in-flight work completes.
	Pause(ctx context.Context, id CrawlID) error
	// Stop ends the crawl and runs the analysis pass on what was fetched.
	Stop(ctx context.Context, id CrawlID) error
	// Close releases the crawl file. A running crawl is stopped first.
	Close(ctx context.Context, id CrawlID) error
	// Status returns the current state and counters.
	Status(ctx context.Context, id CrawlID) (Status, error)
	// Watch streams status at most four times per second until ctx ends
	// or the crawl is closed; the channel is then closed.
	Watch(ctx context.Context, id CrawlID) (<-chan Status, error)
	// List returns the open crawls.
	List(ctx context.Context) ([]Status, error)
	// SetSecrets gives an open crawl that is not running the credentials
	// and headers its stored configuration lacks, before Resume.
	SetSecrets(id CrawlID, s Secrets) error
}

// Queries read crawl data in windows (ADR 0007).
type Queries interface {
	// Rows returns one window of a view.
	Rows(ctx context.Context, id CrawlID, req query.Request) (query.Result, error)
	// Page returns one page in one representation, capped at
	// PageRequest.MaxBytes.
	Page(ctx context.Context, id CrawlID, req PageRequest) (PageView, error)
	// Links returns a window of a page's outgoing or incoming links.
	Links(ctx context.Context, id CrawlID, req LinksRequest) (query.Window[Link], error)
	// Counts counts the rows of one view matching each filter, in one
	// pass (at most query.MaxCountFilters filters).
	Counts(ctx context.Context, id CrawlID, view query.View, filters []query.Filter) ([]int64, error)
	// RenderInfo returns what rendering a page recorded: timing,
	// console, failed and blocked requests and the screenshot.
	RenderInfo(ctx context.Context, id CrawlID, url string) (RenderInfo, error)
	// Structure returns one level of the site-structure tree: the
	// internal URLs below a prefix grouped by their next path segment.
	Structure(ctx context.Context, id CrawlID, req StructureRequest) (query.Window[FolderNode], error)
}

// FindingQueries read findings.
type FindingQueries interface {
	// Findings lists findings, most severe first, then by rule id.
	Findings(ctx context.Context, id CrawlID, f FindingFilter) (query.Window[StoredFinding], error)
	// Finding returns one finding with its evidence.
	Finding(ctx context.Context, id CrawlID, findingID int64) (StoredFinding, error)
	// FindingURLs returns a window of a finding's affected URLs.
	FindingURLs(ctx context.Context, id CrawlID, findingID int64, offset, limit int) (query.Window[string], error)
	// FindingURLEvidence returns a window of a finding's URLs with the
	// evidence of each.
	FindingURLEvidence(ctx context.Context, id CrawlID, findingID int64, offset, limit int) (query.Window[FindingURL], error)
	// FindingGroups groups a finding's URLs by path pattern (PRD F12),
	// reading at most the first score.MaxGroupURLs in URL order.
	FindingGroups(ctx context.Context, id CrawlID, findingID int64) (URLGroups, error)
	// RerunRules runs every rule again on a crawl that is not running,
	// with changed rule settings; running it twice gives the same
	// findings.
	RerunRules(ctx context.Context, id CrawlID, req RulesRequest) (RulesResult, error)
}

// Exports write files from a crawl.
type Exports interface {
	// Export writes the requested export or report and returns where.
	Export(ctx context.Context, id CrawlID, req ExportRequest) (ExportResult, error)
}

// Browsers manage the browser used for rendering (handoff section 8).
type Browsers interface {
	// DetectBrowser finds a browser without downloading anything.
	DetectBrowser(ctx context.Context) (BrowserInfo, error)
	// InstallBrowser downloads chrome-headless-shell; it requires
	// req.Consent.
	InstallBrowser(ctx context.Context, req InstallRequest) (BrowserInfo, error)
	// RemoveBrowser deletes the managed browser, if any.
	RemoveBrowser(ctx context.Context) error
}

// Profiles manage saved crawl settings.
type Profiles interface {
	// DefaultConfig returns the defaults for this interface: config.Default
	// for the CLI and desktop app, config.MCPDefaults for MCP.
	DefaultConfig(ctx context.Context) config.CrawlConfig
	ValidateConfig(ctx context.Context, c config.CrawlConfig) error
	ListProfiles(ctx context.Context) ([]string, error)
	LoadProfile(ctx context.Context, name string) (config.CrawlConfig, error)
	SaveProfile(ctx context.Context, name string, c config.CrawlConfig) error
	DeleteProfile(ctx context.Context, name string) error
}
