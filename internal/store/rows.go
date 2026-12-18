// SPDX-License-Identifier: Apache-2.0

package store

// Row types mirror the crawl-file tables. Phase 1 and later write them
// through Writer operations and read them through typed queries; the
// generic grid path is Store.Query. Nullable columns are pointers.

// URLState is the frontier state of a URL.
type URLState string

// URL states. A URL left in StateFetching when the process dies is reset
// to StateQueued on Open.
const (
	StateQueued   URLState = "queued"
	StateFetching URLState = "fetching"
	StateDone     URLState = "done"
	StateFailed   URLState = "failed"
	StateSkipped  URLState = "skipped"
)

// Source says where an observation came from.
type Source string

// Sources. Header and sitemap apply to hreflang only.
const (
	SourceRaw      Source = "raw"
	SourceRendered Source = "rendered"
	SourceHeader   Source = "header"
	SourceSitemap  Source = "sitemap"
)

// URLRow is one row of urls: frontier entry and fetch result in one.
type URLRow struct {
	ID                 int64
	URL                string
	URLHash            int64
	Host               string
	IsInternal         bool
	State              URLState
	SkipReason         *string
	DiscoveredVia      string
	DiscoveredFrom     *int64
	Depth              int
	Attempts           int
	NotBefore          *int64
	StatusCode         *int
	ContentType        *string
	ContentLength      *int64
	TransferSize       *int64
	ResponseMS         *int64
	FetchedAt          *int64
	FinalURL           *string
	RedirectCount      int
	RedirectTargetID   *int64
	RobotsAllowed      *bool
	RobotsLine         *string
	Indexable          *bool
	IndexabilityReason *string
	Error              *string
	InSitemap          bool
	Inlinks            int
	UniqueInlinks      int
	Outlinks           int
	RenderState        string
	// Copies of the raw PageFieldsRow, written in the same operation, so
	// the URL grid can sort on them through an index (ADR 0021).
	Title             *string
	TitleLength       *int
	MetaDescription   *string
	DescriptionLength *int
	H1                *string
	H1Count           *int
	Canonical         *string
	CanonicalHeader   *string
	MetaRobots        *string
	XRobotsTag        *string
	WordCount         *int
	ContentHash       *string
	Lang              *string
	// Analysis flags (schema 2).
	RenderedInlinks   int
	LinkedOnlyAfterJS bool
	Orphan            bool
}

// PageFieldsRow is one row of page_fields: the parsed fields of a page from
// one source (raw HTML or rendered DOM).
type PageFieldsRow struct {
	URLID             int64
	Source            Source
	Title             *string
	TitleLength       *int
	TitleCount        int
	MetaDescription   *string
	DescriptionLength *int
	DescriptionCount  int
	H1                *string
	H1Count           int
	H2Count           int
	Canonical         *string
	CanonicalHeader   *string
	CanonicalCount    int
	MetaRobots        *string
	XRobotsTag        *string
	Noindex           bool
	Nofollow          bool
	Lang              *string
	Charset           *string
	WordCount         *int
	ContentHash       *string
	RelNext           *string
	RelPrev           *string
	MetaRefresh       *string
	InternalLinks     int
	ExternalLinks     int
	ImageCount        int
	StructuredBlocks  int
	// SimHash is the 64-bit SimHash of the visible text (schema 2).
	SimHash *int64
	// Canonicals is a JSON array of every distinct canonical target, head
	// links first, then HTTP Link headers, normalised (schema 3). NULL in
	// files written before schema 3.
	Canonicals *string
	// InsecureSubresources is a JSON array of the http subresources of a
	// raw page fetched over https (schema 5): objects with url, element
	// and blockable. "[]" when there are none; NULL for http pages and
	// files written before schema 5.
	InsecureSubresources *string
	// BodyCanonicals is a JSON array of the rel=canonical targets found in
	// <body> (schema 7), normalised: "[]" for a raw page with none, NULL
	// for rendered rows and files written before schema 7.
	BodyCanonicals *string
}

// MaxInsecureSubresources caps PageFieldsRow.InsecureSubresources.
const MaxInsecureSubresources = 50

// HeadingRow is one heading.
type HeadingRow struct {
	ID      int64
	URLID   int64
	Source  Source
	Level   int
	Ordinal int
	Text    string
}

// LinkRow is one link.
type LinkRow struct {
	ID         int64
	SourceID   int64
	TargetID   *int64
	TargetURL  string
	Source     Source
	Element    string
	Anchor     *string
	Alt        *string
	Rel        *string
	Nofollow   bool
	Position   *string
	IsInternal bool
	Ordinal    int
}

// RedirectHop is one hop of a redirect chain.
type RedirectHop struct {
	URLID      int64
	Hop        int
	FromURL    string
	ToURL      string
	StatusCode int
}

// ImageRow is one image reference.
type ImageRow struct {
	ID        int64
	URLID     int64
	SrcID     *int64
	Src       string
	Source    Source
	Alt       *string
	HasAlt    bool
	AltLength *int
	Width     *int
	Height    *int
	InLink    bool
	Loading   *string
	Ordinal   int
}

// HreflangRow is one hreflang annotation.
type HreflangRow struct {
	ID        int64
	URLID     int64
	Source    Source
	Lang      string
	Href      string
	TargetID  *int64
	LangValid bool
	HasReturn *bool
}

// StructuredDataRow is one structured data block.
type StructuredDataRow struct {
	ID         int64
	URLID      int64
	Source     Source
	Format     string
	Types      *string
	ParseOK    bool
	ParseError *string
	Raw        *string
	Ordinal    int
}

// SitemapRow is one sitemap file.
type SitemapRow struct {
	ID         int64
	URL        string
	Kind       string
	ParentID   *int64
	StatusCode *int
	Error      *string
	Entries    int
	FetchedAt  *int64
	// Truncated names the limit that cut the file short ("entries" or
	// "bytes"), "" for a file read whole, NULL before schema 7.
	Truncated *string
}

// SitemapEntryRow is one url entry of a sitemap.
type SitemapEntryRow struct {
	ID         int64
	SitemapID  int64
	Loc        string
	URLID      *int64
	Lastmod    *string
	Changefreq *string
	Priority   *float64
}

// BodyKind names a stored body.
type BodyKind string

// Body kinds. Bodies are optional and zstd-compressed.
const (
	BodyRawHTML        BodyKind = "raw_html"
	BodyRenderedHTML   BodyKind = "rendered_html"
	BodyMarkdown       BodyKind = "markdown"
	BodyServedMarkdown BodyKind = "served_markdown"
)

// BodyRow is one stored body.
type BodyRow struct {
	ID       int64
	URLID    int64
	Kind     BodyKind
	Encoding string
	Size     int64
	Data     []byte
}

// ExtractionRow records how a page's Markdown was produced.
type ExtractionRow struct {
	URLID         int64
	Method        string
	Version       string
	LowConfidence bool
	Warnings      *string
	// Source is the document the Markdown was extracted from (raw or
	// rendered) and Words the main content's word count (schema 4).
	Source *string
	Words  *int
}

// RenderDiagRow is the render diagnostics of one page.
type RenderDiagRow struct {
	URLID           int64
	Status          string
	Error           *string
	FinalURL        *string
	StartedAt       *int64
	LoadMS          *int64
	TotalMS         *int64
	ConsoleErrors   int
	FailedRequests  int
	BlockedRequests int
	Console         *string
	Requests        *string
	AXTree          []byte
	Viewport        *string
	BrowserVersion  *string
	Screenshot      []byte
}

// Render diff fields (schema 2), the fields handoff section 8 compares.
const (
	DiffTitle       = "title"
	DiffDescription = "description"
	DiffCanonical   = "canonical"
	DiffMetaRobots  = "meta_robots"
	DiffH1          = "h1"
	DiffLinks       = "links"
	DiffWordCount   = "word_count"
)

// DiffFields lists the render diff fields in display order.
func DiffFields() []string {
	return []string{DiffTitle, DiffDescription, DiffCanonical, DiffMetaRobots, DiffH1, DiffLinks, DiffWordCount}
}

// RenderDiffRow compares one field of a page between the raw HTML and the
// rendered DOM. OnlyRendered marks a value that exists only after
// JavaScript ran (empty raw, non-empty rendered); Detail holds JSON with
// more evidence, such as the links that appear only after rendering.
type RenderDiffRow struct {
	URLID        int64
	Field        string
	Raw          *string
	Rendered     *string
	Changed      bool
	OnlyRendered bool
	Detail       *string
}

// ChainRow is a redirect or canonical chain found by the analysis pass.
// Path is a JSON array of the URLs in order, starting with the page.
type ChainRow struct {
	ID          int64
	Kind        string
	URLID       int64
	Length      int
	FinalURL    *string
	FinalURLID  *int64
	FinalStatus *int
	IsLoop      bool
	Path        string
}

// SitemapAlternateRow is one xhtml:link hreflang alternate of a sitemap
// entry.
type SitemapAlternateRow struct {
	ID      int64
	EntryID int64
	Lang    string
	Href    string
}

// DuplicateGroupRow is one group of URLs sharing a value.
type DuplicateGroupRow struct {
	ID        int64
	Kind      string
	ValueHash string
	Value     *string
	Size      int
}

// FindingRow is one stored finding. Evidence and Rationale are JSON; the
// rules package owns their shape.
type FindingRow struct {
	ID            int64
	RuleID        string
	Category      string
	Severity      string
	Kind          string
	Observed      string
	Evidence      string
	RuleThreshold *string
	Rationale     string
	Why           string
	Fix           string
	Validate      string
	Confidence    *float64
	URLCount      int
	CreatedAt     int64
	// Title is the rule's title (schema 3).
	Title *string
	// Provenance is the JSON provenance of an inferred finding (schema
	// 6); nil for deterministic findings.
	Provenance *string
}

// FindingURLRow links a finding to one affected URL.
type FindingURLRow struct {
	FindingID int64
	URLID     int64
	Source    *string
	Evidence  *string
}
