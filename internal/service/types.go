// SPDX-License-Identifier: Apache-2.0

package service

import (
	"errors"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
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
	// UsageSignal is one parsed usage-preference line or header.
	UsageSignal = aiaccess.Signal
	// AXIssue is one accessibility-tree problem.
	AXIssue = aiaccess.AXIssue
	// AIAgentAccess is what robots.txt says to one AI user agent.
	AIAgentAccess = aiaccess.AgentAccess
	// AIAccessFlag is an apparently accidental block.
	AIAccessFlag = aiaccess.Flag
	// UsageConflict is a contradiction among usage preferences.
	UsageConflict = aiaccess.Conflict
	// LLMsProblem is one way an llms.txt departs from the format.
	LLMsProblem = aiaccess.LLMsProblem
	// AIPurpose groups AI user agents.
	AIPurpose = aiaccess.Purpose
	// PageData is the parse of one document.
	PageData = parse.PageData
)

// Finding kinds: measured findings and LLM assessments (ADR 0014).
const (
	KindDeterministic = rules.KindDeterministic
	KindInferred      = rules.KindInferred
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
	// Workers is the crawl's configured number of parallel requests and
	// RenderTabs its browser tabs (0 when rendering is off); the desktop
	// status bar shows them.
	Workers    int `json:"workers,omitempty"`
	RenderTabs int `json:"render_tabs,omitempty"`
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
	// Offset is the byte offset in the content where Content starts, for
	// the markdown, raw, rendered and accessibility_tree representations;
	// it moves back to the start of a UTF-8 character. Page through long
	// content with Offset = PageView.Offset + len(Content) while Truncated.
	Offset int `json:"offset,omitempty"`
}

// RedirectHop is one hop of a page's redirect chain.
type RedirectHop struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
}

// MarkdownInfo describes a page's extracted Markdown: how it was made,
// from which document (raw HTML), how many words the main content has and
// why it may be unreliable.
type MarkdownInfo struct {
	Method        string   `json:"method"`
	Version       string   `json:"version"`
	LowConfidence bool     `json:"low_confidence"`
	Source        string   `json:"source,omitempty"`
	Words         int      `json:"words,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

// Field provenances of RecordField.
const (
	// ProvenanceRaw: the value is in the raw HTML (and the page was not
	// rendered, or rendering kept it and adds nothing).
	ProvenanceRaw = "raw"
	// ProvenanceRendered: the value exists only after JavaScript runs.
	ProvenanceRendered = "rendered"
	// ProvenanceBoth: raw HTML and rendered DOM agree.
	ProvenanceBoth = "raw_and_rendered"
	// ProvenanceDiffers: JavaScript changes the value.
	ProvenanceDiffers = "changed_by_js"
	// ProvenanceRemoved: the raw value is gone after JavaScript runs.
	ProvenanceRemoved = "removed_by_js"
)

// RecordField is one field of the page record with its provenance:
// what the raw HTML says, what the rendered DOM says (when the page was
// rendered) and which of them the value comes from.
type RecordField struct {
	Field      string `json:"field"`
	Raw        string `json:"raw"`
	Rendered   string `json:"rendered,omitempty"`
	Provenance string `json:"provenance"`
}

// NonRenderingView is how the page looks to a fetcher that does not run
// JavaScript (G3): which fields and links exist only after rendering.
type NonRenderingView struct {
	Rendered bool `json:"rendered"`
	// OnlyAfterJS lists fields empty in the raw HTML and set after
	// JavaScript; ChangedByJS fields JavaScript changes.
	OnlyAfterJS []string `json:"only_after_js,omitempty"`
	ChangedByJS []string `json:"changed_by_js,omitempty"`
	// LinksOnlyAfterJS counts links found only in the rendered DOM;
	// LinkedOnlyAfterJS reports that every link to this page exists only
	// after JavaScript runs.
	LinksOnlyAfterJS  int    `json:"links_only_after_js"`
	LinkedOnlyAfterJS bool   `json:"linked_only_after_js"`
	Note              string `json:"note,omitempty"`
}

// TokenEstimates are the G6 token weights of a page. Every count is an
// estimate made with Heuristic, not a tokenizer's output.
type TokenEstimates struct {
	Heuristic    string `json:"heuristic"`
	RawHTML      *int64 `json:"raw_html,omitempty"`
	RawText      *int64 `json:"raw_text,omitempty"`
	RenderedText *int64 `json:"rendered_text,omitempty"`
	Markdown     *int64 `json:"markdown,omitempty"`
	// MainStartBytes is where the main content's text starts in the raw
	// HTML; MainStartTokens estimates the tokens before it and
	// MainStartRatio is the share of the document before it.
	MainStartBytes  *int64   `json:"main_start_bytes,omitempty"`
	MainStartTokens *int64   `json:"main_start_tokens,omitempty"`
	MainStartRatio  *float64 `json:"main_start_ratio,omitempty"`
}

// MarkdownProbe is the G4 negotiation probe of a page and the G5 parity
// of the Markdown it serves.
type MarkdownProbe struct {
	StatusCode      *int     `json:"status_code,omitempty"`
	ContentType     string   `json:"content_type,omitempty"`
	NegotiatesMD    bool     `json:"negotiates_markdown"`
	VaryAccept      bool     `json:"vary_accept"`
	TokenHeader     string   `json:"token_header,omitempty"`
	AlternateURL    string   `json:"alternate_url,omitempty"`
	AlternateStatus *int     `json:"alternate_status,omitempty"`
	AlternateType   string   `json:"alternate_type,omitempty"`
	TwinURL         string   `json:"twin_url,omitempty"`
	TwinStatus      *int     `json:"twin_status,omitempty"`
	TwinType        string   `json:"twin_type,omitempty"`
	ServedFrom      string   `json:"served_from,omitempty"`
	ParityCoverage  *float64 `json:"parity_coverage,omitempty"`
	ParityMissing   []string `json:"parity_missing_sections,omitempty"`
	ParityNote      string   `json:"parity_note,omitempty"`
	Notes           string   `json:"notes,omitempty"`
}

// AccessibilityChecks are the G7 checks of the rendered page's
// accessibility tree.
type AccessibilityChecks struct {
	UnnamedControls     int       `json:"unnamed_controls"`
	UnlabelledFields    int       `json:"unlabelled_fields"`
	ClickNonInteractive int       `json:"click_on_non_interactive"`
	Issues              []AXIssue `json:"issues,omitempty"`
}

// AgentView gathers what the page offers an agent (handoff section 9).
type AgentView struct {
	Tokens        TokenEstimates       `json:"tokens"`
	MarkdownProbe *MarkdownProbe       `json:"markdown_probe,omitempty"`
	UsageSignals  []UsageSignal        `json:"usage_signals,omitempty"`
	Accessibility *AccessibilityChecks `json:"accessibility,omitempty"`
}

// RecordImage is one image of the page record.
type RecordImage struct {
	Src    string  `json:"src"`
	Alt    *string `json:"alt,omitempty"`
	Width  *int    `json:"width,omitempty"`
	Height *int    `json:"height,omitempty"`
	Source string  `json:"source"`
}

// RecordStructuredData is one structured data block of the page record.
type RecordStructuredData struct {
	Format     string `json:"format"`
	Types      string `json:"types,omitempty"`
	ParseOK    bool   `json:"parse_ok"`
	ParseError string `json:"parse_error,omitempty"`
	// Raw is the JSON-LD text, cut at MaxStructuredRaw bytes.
	Raw    string `json:"raw,omitempty"`
	Source string `json:"source"`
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
	// Fields gives the main fields with their provenance (G1).
	Fields []RecordField `json:"fields,omitempty"`
	// NonRendering is the view of a fetcher without JavaScript (G3).
	NonRendering *NonRenderingView `json:"non_rendering,omitempty"`
	Markdown     *MarkdownInfo     `json:"markdown,omitempty"`
	// Agent holds the token estimates, the Markdown probe, the
	// usage-preference headers and the accessibility checks.
	Agent          *AgentView             `json:"agent,omitempty"`
	Images         []RecordImage          `json:"images,omitempty"`
	StructuredData []RecordStructuredData `json:"structured_data,omitempty"`
	Warnings       []string               `json:"warnings,omitempty"`
	// Truncated reports that lists were cut to keep the record within
	// the requested size; the warnings say which.
	Truncated bool `json:"truncated,omitempty"`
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
	// Extraction describes the Markdown representation's extraction.
	Extraction *MarkdownInfo `json:"extraction,omitempty"`
	// Truncated reports that Content was cut at MaxBytes: more follows.
	Truncated bool `json:"truncated,omitempty"`
	// Offset is the byte offset where Content starts and TotalBytes the
	// size of the whole content (text representations only).
	Offset     int `json:"offset,omitempty"`
	TotalBytes int `json:"total_bytes,omitempty"`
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
	// Kind selects deterministic or inferred findings; empty means
	// deterministic (inferred assessments are listed only when asked).
	Kind   Kind   `json:"kind,omitempty"`
	RuleID string `json:"rule_id,omitempty"`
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
	// ExportFindingsMarkdown writes every finding as Markdown (F10).
	ExportFindingsMarkdown ExportFormat = "findings_markdown"
	ExportReportMarkdown   ExportFormat = "report_markdown"
	ExportReportHTML       ExportFormat = "report_html"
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
	// Report shapes the report formats (report_markdown, report_html).
	Report ReportOptions `json:"report,omitzero"`
}

// ExportResult says what was written.
type ExportResult struct {
	Path   string       `json:"path"`
	Format ExportFormat `json:"format"`
	Items  int64        `json:"items"`
	Bytes  int64        `json:"bytes"`
	// Score is the AI Readiness score, for the report formats.
	Score *ScoreResult `json:"score,omitempty"`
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

// AIAccessRequest asks for the AI access audit of a crawl.
type AIAccessRequest struct {
	// AgentsFile replaces the AI user-agent list (default: the list named
	// by the environment, the user's copy, or the embedded one). It is a
	// path on this machine, read by the service: only the local operator
	// may set it (the CLI does); a remote interface such as MCP must not
	// pass it through from a client.
	AgentsFile string `json:"agents_file,omitempty"`
	// MaxPaths caps the crawled paths evaluated per agent besides the
	// root; 0 means DefaultAIAccessPaths.
	MaxPaths int `json:"max_paths,omitempty"`
}

// DefaultAIAccessPaths is how many crawled paths the matrix evaluates.
const DefaultAIAccessPaths = 10000

// AIAgentList describes the user-agent list used.
type AIAgentList struct {
	Source  string `json:"source"`
	Checked string `json:"checked"`
	Agents  int    `json:"agents"`
}

// PageUsageSignals are the usage-preference headers of one page.
type PageUsageSignals struct {
	URL     string        `json:"url"`
	Signals []UsageSignal `json:"signals"`
}

// OriginAccess is the AI access audit of one crawled origin.
type OriginAccess struct {
	Origin       string          `json:"origin"`
	RobotsURL    string          `json:"robots_url"`
	Availability string          `json:"availability"`
	StatusCode   int             `json:"status_code,omitempty"`
	Agents       []AIAgentAccess `json:"agents"`
	Flags        []AIAccessFlag  `json:"flags,omitempty"`
	// Signals are the usage-preference lines of robots.txt and
	// Conflicts the contradictions among them.
	Signals   []UsageSignal   `json:"signals,omitempty"`
	Conflicts []UsageConflict `json:"conflicts,omitempty"`
}

// LLMsTxtLink is one llms.txt link with what the crawl found there.
type LLMsTxtLink struct {
	Section    string `json:"section,omitempty"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url"`
	Optional   bool   `json:"optional,omitempty"`
	Crawled    bool   `json:"crawled"`
	StatusCode *int   `json:"status_code,omitempty"`
	Indexable  *bool  `json:"indexable,omitempty"`
	Note       string `json:"note,omitempty"`
}

// LLMsTxtStatus is the llms.txt check of one origin (G10).
type LLMsTxtStatus struct {
	URL         string        `json:"url"`
	StatusCode  *int          `json:"status_code,omitempty"`
	ContentType string        `json:"content_type,omitempty"`
	Exists      bool          `json:"exists"`
	WellFormed  bool          `json:"well_formed"`
	Title       string        `json:"title,omitempty"`
	Problems    []LLMsProblem `json:"problems,omitempty"`
	Links       []LLMsTxtLink `json:"links,omitempty"`
	Note        string        `json:"note,omitempty"`
}

// AIAccessReport is the site-level AI access audit (handoff section 9).
type AIAccessReport struct {
	CrawlID   CrawlID         `json:"crawl_id"`
	AgentList AIAgentList     `json:"agent_list"`
	Origins   []OriginAccess  `json:"origins"`
	LLMsTxt   []LLMsTxtStatus `json:"llms_txt"`
	// Headers lists pages that send usage-preference headers (first
	// MaxHeaderPages).
	Headers []PageUsageSignals `json:"headers,omitempty"`
	Notes   []string           `json:"notes"`
}

// MaxHeaderPages caps AIAccessReport.Headers.
const MaxHeaderPages = 100

// LLMsTxtRequest asks for a draft llms.txt.
type LLMsTxtRequest struct {
	// MaxLinks caps the pages listed; 0 means DefaultLLMsLinks, at most
	// query.MaxLimit.
	MaxLinks int `json:"max_links,omitempty"`
}

// DefaultLLMsLinks is the default cap of a draft llms.txt.
const DefaultLLMsLinks = 100

// LLMsTxtDraft is a generated llms.txt.
type LLMsTxtDraft struct {
	Text    string `json:"text"`
	Links   int    `json:"links"`
	Omitted int    `json:"omitted"`
}
