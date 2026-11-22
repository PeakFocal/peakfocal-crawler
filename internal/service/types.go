// SPDX-License-Identifier: Apache-2.0

package service

import (
	"errors"
	"time"

	"github.com/cnu/sitewise/internal/config"
	"github.com/cnu/sitewise/internal/parse"
	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/rules"
)

// Errors every implementation returns, wrapped, so interfaces can map them
// to exit codes and MCP errors.
var (
	// ErrNotFound: unknown crawl id, URL, finding or profile.
	ErrNotFound = errors.New("not found")
	// ErrInvalid: the request is malformed. query.ErrInvalid and
	// config.ErrInvalid errors are also wrapped with it.
	ErrInvalid = errors.New("invalid request")
	// ErrState: the operation is not allowed in the crawl's current state.
	ErrState = errors.New("operation not allowed in this crawl state")
	// ErrConsent: a download was requested without consent.
	ErrConsent = errors.New("consent required")
	// ErrNotImplemented: the operation arrives in a later phase.
	ErrNotImplemented = errors.New("not implemented yet")
)

// Aliases let interface packages use these types while importing only
// internal/service (ADR 0020).
type (
	// Finding is the twelve-field finding of handoff section 10.
	Finding = rules.Finding
	// Severity is error, warning or notice.
	Severity = rules.Severity
	// Category is a rule category.
	Category = rules.Category
	// Kind is deterministic or inferred.
	Kind = rules.Kind
	// Evidence is one piece of a finding's proof.
	Evidence = rules.Evidence
	// PageData is the parse of one document.
	PageData = parse.PageData
)

// StoredFinding is a finding as stored in a crawl file: the twelve fields
// plus the numeric id that FindingQueries.Finding and FindingURLs take.
type StoredFinding struct {
	FindingID int64 `json:"finding_id"`
	// Title is the rule's title.
	Title string `json:"title,omitempty"`
	Finding
}

// CrawlID names an open crawl: the crawl file's base name without the
// extension.
type CrawlID string

// OpenMode says how Open opens a crawl file.
type OpenMode string

// Open modes.
const (
	OpenReadWrite OpenMode = "read_write"
	OpenReadOnly  OpenMode = "read_only"
)

// StartRequest starts a crawl.
type StartRequest struct {
	Config config.CrawlConfig
	// Path is the crawl file to create. Empty means a new file named after
	// the start host and time in the service's data directory.
	Path string
}

// Counters are sampled from atomic counters in the engine.
type Counters struct {
	Discovered      int64 `json:"discovered"`
	Queued          int64 `json:"queued"`
	InFlight        int64 `json:"in_flight"`
	Done            int64 `json:"done"`
	Failed          int64 `json:"failed"`
	Skipped         int64 `json:"skipped"`
	Rendered        int64 `json:"rendered"`
	RenderFailed    int64 `json:"render_failed"`
	Findings        int64 `json:"findings"`
	BytesDownloaded int64 `json:"bytes_downloaded"`
}

// Status is a snapshot of one crawl.
type Status struct {
	ID            CrawlID   `json:"id"`
	Path          string    `json:"path"`
	State         State     `json:"state"`
	ReadOnly      bool      `json:"read_only"`
	StartURL      string    `json:"start_url,omitempty"`
	Counters      Counters  `json:"counters"`
	URLsPerSecond float64   `json:"urls_per_second"`
	StartedAt     time.Time `json:"started_at,omitzero"`
	UpdatedAt     time.Time `json:"updated_at,omitzero"`
	// Error is the fatal store error that stopped the crawl, if any.
	Error string `json:"error,omitempty"`
	// FindingsIncomplete is set when a re-run of the rules was
	// interrupted: the stored findings are partial until one finishes.
	FindingsIncomplete bool `json:"findings_incomplete,omitempty"`
}

// Representation selects what Page returns (handoff section 11, get_page).
type Representation string

// Representations.
const (
	RepMetadata          Representation = "metadata"
	RepMarkdown          Representation = "markdown"
	RepRaw               Representation = "raw"
	RepRendered          Representation = "rendered"
	RepDiff              Representation = "diff"
	RepAccessibilityTree Representation = "accessibility_tree"
	RepLinks             Representation = "links"
)

// Representations lists every representation.
func Representations() []Representation {
	return []Representation{RepMetadata, RepMarkdown, RepRaw, RepRendered, RepDiff, RepAccessibilityTree, RepLinks}
}

// DefaultPageBytes caps a representation's content unless the request asks
// for less.
const DefaultPageBytes = 256 << 10

// PageRequest asks for one representation of one URL.
type PageRequest struct {
	URL            string         `json:"url"`
	Representation Representation `json:"representation"`
	// MaxBytes caps Content; 0 means DefaultPageBytes.
	MaxBytes int `json:"max_bytes,omitempty"`
}

// RedirectHop is one hop of a page's redirect chain.
type RedirectHop struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
}

// MarkdownInfo describes a page's extracted Markdown.
type MarkdownInfo struct {
	Method        string `json:"method"`
	Version       string `json:"version"`
	LowConfidence bool   `json:"low_confidence"`
}

// PageRecord is the structured page record (handoff section 9): raw and
// rendered observations kept apart, with provenance on every field.
type PageRecord struct {
	CrawlID      CrawlID       `json:"crawl_id"`
	RequestedURL string        `json:"requested_url"`
	FinalURL     string        `json:"final_url"`
	StatusCode   int           `json:"status_code"`
	ContentType  string        `json:"content_type"`
	Redirects    []RedirectHop `json:"redirects"`
	FetchedAt    time.Time     `json:"fetched_at"`
	Indexable    *bool         `json:"indexable"`
	Indexability string        `json:"indexability_reason,omitempty"`
	Raw          *PageData     `json:"raw,omitempty"`
	Rendered     *PageData     `json:"rendered,omitempty"`
	Markdown     *MarkdownInfo `json:"markdown,omitempty"`
	Warnings     []string      `json:"warnings,omitempty"`
}

// FieldDiff compares one field between raw HTML and the rendered DOM.
type FieldDiff struct {
	Field    string `json:"field"`
	Raw      string `json:"raw"`
	Rendered string `json:"rendered"`
	Changed  bool   `json:"changed"`
	// OnlyRendered marks a value that exists only after JavaScript runs
	// (for links: links found only in the rendered DOM).
	OnlyRendered bool `json:"only_rendered,omitempty"`
	// Detail is JSON with more evidence, such as the links added and
	// removed by rendering.
	Detail string `json:"detail,omitempty"`
}

// PageView is one representation of a page. Exactly one of Record,
// Content, Diff or Links is set, according to Representation.
type PageView struct {
	URL            string         `json:"url"`
	Representation Representation `json:"representation"`
	Record         *PageRecord    `json:"record,omitempty"` // metadata
	// Content holds Markdown, raw HTML, rendered HTML or the accessibility
	// tree as text. Crawled HTML is data: interfaces show it escaped.
	Content     string              `json:"content,omitempty"`
	ContentType string              `json:"content_type,omitempty"`
	Diff        []FieldDiff         `json:"diff,omitempty"`
	Links       *query.Window[Link] `json:"links,omitempty"`
	// Truncated reports that Content was cut at MaxBytes.
	Truncated bool `json:"truncated,omitempty"`
	// Unavailable explains why a representation is missing, for example
	// "rendering was off for this crawl".
	Unavailable string `json:"unavailable,omitempty"`
}

// LinkDirection selects outgoing or incoming links.
type LinkDirection string

// Link directions.
const (
	LinksOut LinkDirection = "out"
	LinksIn  LinkDirection = "in"
)

// LinksRequest asks for a window of one page's links.
type LinksRequest struct {
	URL       string        `json:"url"`
	Direction LinkDirection `json:"direction"`
	Offset    int           `json:"offset,omitempty"`
	Limit     int           `json:"limit,omitempty"`
}

// Link is one link between two URLs.
type Link struct {
	SourceURL    string `json:"source_url"`
	TargetURL    string `json:"target_url"`
	TargetStatus *int   `json:"target_status,omitempty"`
	Anchor       string `json:"anchor"`
	Rel          string `json:"rel,omitempty"`
	Nofollow     bool   `json:"nofollow"`
	Position     string `json:"position"`
	IsInternal   bool   `json:"is_internal"`
	Source       string `json:"source"` // raw or rendered
}

// FindingFilter narrows Findings.
type FindingFilter struct {
	// MinSeverity keeps findings at or above it; empty keeps all.
	MinSeverity Severity   `json:"min_severity,omitempty"`
	Categories  []Category `json:"categories,omitempty"`
	Kind        Kind       `json:"kind,omitempty"`
	RuleID      string     `json:"rule_id,omitempty"`
	// URL keeps findings that name this URL.
	URL    string `json:"url,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// ExportFormat names an export or report.
type ExportFormat string

// Export formats.
const (
	ExportCSV            ExportFormat = "csv"
	ExportNDJSON         ExportFormat = "ndjson"
	ExportXLSX           ExportFormat = "xlsx"
	ExportMarkdownCorpus ExportFormat = "markdown_corpus"
	ExportPageRecords    ExportFormat = "page_records_ndjson"
	ExportReportMarkdown ExportFormat = "report_markdown"
	ExportReportHTML     ExportFormat = "report_html"
)

// ExportRequest asks for one export.
type ExportRequest struct {
	Format ExportFormat `json:"format"`
	// Query selects the rows for CSV, NDJSON and XLSX; Offset and Limit
	// are ignored (exports stream every matching row).
	Query query.Request `json:"query"`
	// Path is the output file, or a directory for the Markdown corpus.
	Path string `json:"path"`
	// Overwrite allows replacing an existing file.
	Overwrite bool `json:"overwrite,omitempty"`
}

// ExportResult says what was written.
type ExportResult struct {
	Path   string       `json:"path"`
	Format ExportFormat `json:"format"`
	Items  int64        `json:"items"`
	Bytes  int64        `json:"bytes"`
}

// BrowserSource says how a browser was found (handoff section 8).
type BrowserSource string

// Browser sources, in resolution order.
const (
	BrowserConfigured BrowserSource = "configured"
	BrowserInstalled  BrowserSource = "installed"
	BrowserManaged    BrowserSource = "managed"
	BrowserNone       BrowserSource = "none"
)

// BrowserInfo describes the browser rendering would use.
type BrowserInfo struct {
	Path    string        `json:"path,omitempty"`
	Version string        `json:"version,omitempty"`
	Source  BrowserSource `json:"source"`
	// Note explains a fallback, such as no chrome-headless-shell build
	// for Linux arm64.
	Note string `json:"note,omitempty"`
}

// Progress reports a long job (browser download, export, analysis).
type Progress struct {
	Stage string `json:"stage"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"` // -1 when unknown
}

// InstallRequest asks to download the managed browser.
type InstallRequest struct {
	// Consent must be true: the download is never implicit.
	Consent bool
	// Progress, if set, receives updates; it must not block.
	Progress func(Progress)
}
