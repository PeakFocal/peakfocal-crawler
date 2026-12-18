// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// AnalysisAPI serves the analysis screens: findings, the raw-versus-
// rendered comparison, the agent view, the AI access audit, the report
// preview, the site structure and duplicates. Everything comes from the
// service in windows; nothing here analyses crawl data.
type AnalysisAPI struct{ app *App }

// NewAnalysisAPI returns the analysis service of a.
func NewAnalysisAPI(a *App) *AnalysisAPI { return &AnalysisAPI{app: a} }

// severities lists the severities in display order.
func severities() []service.Severity { return []service.Severity{"error", "warning", "notice"} }

// FindingRow is one issue type of the findings list.
type FindingRow struct {
	FindingID int64            `json:"finding_id"`
	RuleID    string           `json:"rule_id"`
	Title     string           `json:"title"`
	Severity  service.Severity `json:"severity"`
	Category  service.Category `json:"category"`
	URLCount  int64            `json:"url_count"`
	// Share is URLCount over the crawled internal URLs (0 to 1).
	Share float64 `json:"share"`
}

// SeverityCount is the number of issue types of one severity.
type SeverityCount struct {
	Severity string `json:"severity"`
	Count    int64  `json:"count"`
}

// FindingsList is one window of issue types.
type FindingsList struct {
	Items   []FindingRow `json:"items"`
	Offset  int          `json:"offset"`
	Limit   int          `json:"limit"`
	Total   int64        `json:"total"`
	HasMore bool         `json:"has_more"`
	// Counts has the issue types per severity ("" for all).
	Counts []SeverityCount `json:"counts"`
	// Pages is the denominator of Share: internal URLs fetched.
	Pages int64 `json:"pages"`
	// Incomplete is set when a re-run of the rules was interrupted.
	Incomplete bool `json:"incomplete,omitempty"`
}

func deterministic() query.Cond { return cond("kind", query.OpEq, string(service.KindDeterministic)) }

// Findings lists the deterministic findings (issue types), most severe
// first and then by the number of URLs, optionally of one severity.
func (a *AnalysisAPI) Findings(ctx context.Context, id service.CrawlID, severity string, offset, limit int) (FindingsList, error) {
	conds := []query.Cond{deterministic()}
	if severity != "" {
		if !validSeverity(severity) {
			return FindingsList{}, fmt.Errorf("severity %q: %w", severity, service.ErrInvalid)
		}
		conds = append(conds, cond("severity", query.OpEq, severity))
	}
	res, err := a.app.svc.Rows(ctx, id, query.Request{View: query.ViewFindings, Filter: query.Filter{Conds: conds},
		Fields: []string{"id", "rule_id", "title", "severity", "category", "url_count"},
		Sort:   []query.Sort{{Field: "severity_rank", Desc: true}, {Field: "url_count", Desc: true}, {Field: "rule_id"}},
		Offset: offset, Limit: limit, CountTotal: true})
	if err != nil {
		return FindingsList{}, fmt.Errorf("findings: %w", err)
	}
	filters := []query.Filter{{Conds: []query.Cond{deterministic()}}}
	for _, s := range severities() {
		filters = append(filters, query.Filter{Conds: []query.Cond{deterministic(), cond("severity", query.OpEq, string(s))}})
	}
	n, err := a.app.svc.Counts(ctx, id, query.ViewFindings, filters)
	if err != nil {
		return FindingsList{}, fmt.Errorf("findings: counts: %w", err)
	}
	pages, err := a.app.svc.Counts(ctx, id, query.ViewURLs, []query.Filter{{Conds: []query.Cond{
		cond("is_internal", query.OpEq, true), cond("fetched_at", query.OpNotNull, nil)}}})
	if err != nil {
		return FindingsList{}, fmt.Errorf("findings: pages: %w", err)
	}
	out := FindingsList{Offset: res.Offset, Limit: res.Limit, Total: res.Total, HasMore: res.HasMore, Pages: pages[0],
		Items: make([]FindingRow, 0, len(res.Rows))}
	out.Counts = append(out.Counts, SeverityCount{Severity: "", Count: n[0]})
	for i, s := range severities() {
		out.Counts = append(out.Counts, SeverityCount{Severity: string(s), Count: n[i+1]})
	}
	for _, r := range res.Rows {
		f := FindingRow{FindingID: asInt(r[0]), RuleID: asString(r[1]), Title: asString(r[2]),
			Severity: service.Severity(asString(r[3])), Category: service.Category(asString(r[4])), URLCount: asInt(r[5])}
		if out.Pages > 0 {
			f.Share = float64(f.URLCount) / float64(out.Pages)
		}
		out.Items = append(out.Items, f)
	}
	if st, err := a.app.svc.Status(ctx, id); err == nil {
		out.Incomplete = st.FindingsIncomplete
	}
	return out, nil
}

func validSeverity(s string) bool {
	for _, v := range severities() {
		if string(v) == s {
			return true
		}
	}
	return false
}

func asInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// MaxExamples is how many example URLs a finding's detail shows.
const MaxExamples = 4

// FindingDetail is one finding with its explanation and example URLs
// with their raw and rendered values.
type FindingDetail struct {
	service.StoredFinding
	Examples      []service.FindingURL `json:"examples"`
	ExamplesTotal int64                `json:"examples_total"`
	// Patterns are the finding's URLs grouped by path pattern, largest
	// first, from the first Patterns.Grouped of them.
	Patterns service.URLGroups `json:"patterns"`
}

// Finding returns one finding with its first example URLs and its URLs
// grouped by path pattern.
func (a *AnalysisAPI) Finding(ctx context.Context, id service.CrawlID, findingID int64) (FindingDetail, error) {
	f, err := a.app.svc.Finding(ctx, id, findingID)
	if err != nil {
		return FindingDetail{}, fmt.Errorf("finding: %w", err)
	}
	ex, err := a.app.svc.FindingURLEvidence(ctx, id, findingID, 0, MaxExamples)
	if err != nil {
		return FindingDetail{}, fmt.Errorf("finding: examples: %w", err)
	}
	gr, err := a.app.svc.FindingGroups(ctx, id, findingID)
	if err != nil {
		return FindingDetail{}, fmt.Errorf("finding: patterns: %w", err)
	}
	return FindingDetail{StoredFinding: f, Examples: ex.Items, ExamplesTotal: int64(f.URLCount), Patterns: gr}, nil
}

// FindingURLs returns a window of a finding's URLs with their evidence.
func (a *AnalysisAPI) FindingURLs(ctx context.Context, id service.CrawlID, findingID int64, offset, limit int) (query.Window[service.FindingURL], error) {
	w, err := a.app.svc.FindingURLEvidence(ctx, id, findingID, offset, limit)
	if err != nil {
		return query.Window[service.FindingURL]{}, fmt.Errorf("finding URLs: %w", err)
	}
	return w, nil
}

// Comparison is the raw-versus-rendered comparison of one page: the
// per-field diff the crawler stored, what rendering recorded and the
// page's JavaScript findings.
type Comparison struct {
	URL      string              `json:"url"`
	Fields   []service.FieldDiff `json:"fields"`
	Render   service.RenderInfo  `json:"render"`
	Findings []URLFinding        `json:"findings,omitempty"`
	// Unavailable explains a missing diff (rendering was off).
	Unavailable string `json:"unavailable,omitempty"`
}

// Compare returns the comparison of one page.
func (a *AnalysisAPI) Compare(ctx context.Context, id service.CrawlID, pageURL string) (Comparison, error) {
	pv, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: service.RepDiff})
	if err != nil {
		return Comparison{}, fmt.Errorf("compare: %w", err)
	}
	out := Comparison{URL: pv.URL, Fields: pv.Diff, Unavailable: pv.Unavailable}
	if out.Render, err = a.app.svc.RenderInfo(ctx, id, pv.URL); err != nil {
		return Comparison{}, fmt.Errorf("compare: %w", err)
	}
	fs, err := a.app.svc.Findings(ctx, id, service.FindingFilter{URL: pv.URL, Categories: []service.Category{"javascript"}, Limit: MaxURLFindings})
	if err != nil {
		return Comparison{}, fmt.Errorf("compare: findings: %w", err)
	}
	for _, f := range fs.Items {
		out.Findings = append(out.Findings, URLFinding{FindingID: f.FindingID, RuleID: f.ID, Title: f.Title, Severity: f.Severity, Category: f.Category})
	}
	return out, nil
}

// CompareBytes is how much of each document the side-by-side view
// compares.
const CompareBytes = 512 << 10

// SourceComparison is the side-by-side view of a page's raw HTML and
// rendered DOM, line by line, with the lines the other side lacks
// marked. The text is data: the interface shows it escaped.
type SourceComparison struct {
	URL      string     `json:"url"`
	Raw      []SideLine `json:"raw"`
	Rendered []SideLine `json:"rendered"`
	RawBytes int        `json:"raw_bytes"`
	// RenderedBytes is the size of the whole rendered DOM.
	RenderedBytes int `json:"rendered_bytes"`
	// Reformatted is set when long lines were broken between tags to
	// compare them; Truncated when a document was cut at CompareBytes or
	// MaxDiffLines.
	Reformatted bool   `json:"reformatted,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

// CompareSources returns the side-by-side comparison of one page.
func (a *AnalysisAPI) CompareSources(ctx context.Context, id service.CrawlID, pageURL string) (SourceComparison, error) {
	raw, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: service.RepRaw, MaxBytes: CompareBytes})
	if err != nil {
		return SourceComparison{}, fmt.Errorf("compare sources: %w", err)
	}
	ren, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: service.RepRendered, MaxBytes: CompareBytes})
	if err != nil {
		return SourceComparison{}, fmt.Errorf("compare sources: %w", err)
	}
	out := SourceComparison{URL: raw.URL, RawBytes: raw.TotalBytes, RenderedBytes: ren.TotalBytes}
	if raw.Unavailable != "" || ren.Unavailable != "" {
		out.Unavailable = strings.TrimSpace(raw.Unavailable + " " + ren.Unavailable)
		return out, nil
	}
	var cut bool
	out.Raw, out.Rendered, out.Reformatted, cut = compareDocs(raw.Content, ren.Content)
	out.Truncated = cut || raw.Truncated || ren.Truncated
	return out, nil
}

// SaveSources writes the whole raw HTML and rendered DOM of a page into
// dir as two files and returns their paths. Existing files are kept:
// a number is added to the new names.
func (a *AnalysisAPI) SaveSources(ctx context.Context, id service.CrawlID, pageURL, dir string) ([]string, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("save sources: no folder chosen: %w", service.ErrInvalid)
	}
	base := fileStem(pageURL)
	// Both documents must exist before anything is written.
	for _, rep := range []service.Representation{service.RepRaw, service.RepRendered} {
		pv, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: rep, MaxBytes: 1})
		if err != nil {
			return nil, fmt.Errorf("save sources: %w", err)
		}
		if pv.Unavailable != "" {
			return nil, fmt.Errorf("save sources: %s: %w", pv.Unavailable, service.ErrNotFound)
		}
	}
	var out []string
	for _, rep := range []service.Representation{service.RepRaw, service.RepRendered} {
		var b strings.Builder
		offset := 0
		for {
			pv, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: rep, Offset: offset, MaxBytes: 1 << 20})
			if err != nil {
				return out, fmt.Errorf("save sources: %w", err)
			}
			if pv.Unavailable != "" {
				return out, fmt.Errorf("save sources: %s: %w", pv.Unavailable, service.ErrNotFound)
			}
			b.WriteString(pv.Content)
			if !pv.Truncated || len(pv.Content) == 0 {
				break
			}
			offset = pv.Offset + len(pv.Content)
		}
		p, err := writeNew(dir, base, "."+string(rep)+".html", []byte(b.String()))
		if err != nil {
			return out, fmt.Errorf("save sources: %w", err)
		}
		out = append(out, p)
	}
	return out, nil
}

// fileStem turns a URL into a short, safe file name stem.
func fileStem(raw string) string {
	u, err := url.Parse(raw)
	s := raw
	if err == nil {
		s = u.Host + u.Path
		if u.RawQuery != "" {
			s += "-" + u.RawQuery
		}
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if len(out) > 80 {
		out = out[:80]
	}
	if out == "" {
		out = "page"
	}
	return out
}

// writeNew writes data to dir/stem+suffix, or with a number added
// before the suffix when that file exists, and returns the path written.
func writeNew(dir, stem, suffix string, data []byte) (string, error) {
	path := filepath.Join(dir, stem+suffix)
	for i := 0; i < 1000; i++ {
		p := path
		if i > 0 {
			p = filepath.Join(dir, stem+"-"+strconv.Itoa(i)+suffix)
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("write %s: %w", p, err)
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return "", fmt.Errorf("write %s: %w", p, err)
		}
		if err := f.Close(); err != nil {
			return "", fmt.Errorf("write %s: %w", p, err)
		}
		return p, nil
	}
	return "", fmt.Errorf("write %s: too many files with this name: %w", path, os.ErrExist)
}

// AgentRecord returns the structured page record of one URL: raw and
// rendered fields with provenance, the non-rendering view, the Markdown
// extraction, token estimates, the Markdown probe, usage signals and the
// accessibility checks.
func (a *AnalysisAPI) AgentRecord(ctx context.Context, id service.CrawlID, pageURL string) (*service.PageRecord, error) {
	pv, err := a.app.svc.Page(ctx, id, service.PageRequest{URL: pageURL, Representation: service.RepMetadata})
	if err != nil {
		return nil, fmt.Errorf("agent view: %w", err)
	}
	return pv.Record, nil
}

// AIAccess returns the site-level AI access audit.
func (a *AnalysisAPI) AIAccess(ctx context.Context, id service.CrawlID) (service.AIAccessReport, error) {
	r, err := a.app.svc.AIAccess(ctx, id, service.AIAccessRequest{})
	if err != nil {
		return service.AIAccessReport{}, fmt.Errorf("AI access: %w", err)
	}
	return r, nil
}

// DraftLLMsTxt returns a draft llms.txt from the crawl's indexable pages.
func (a *AnalysisAPI) DraftLLMsTxt(ctx context.Context, id service.CrawlID, maxLinks int) (service.LLMsTxtDraft, error) {
	d, err := a.app.svc.DraftLLMsTxt(ctx, id, service.LLMsTxtRequest{MaxLinks: maxLinks})
	if err != nil {
		return service.LLMsTxtDraft{}, fmt.Errorf("llms.txt draft: %w", err)
	}
	return d, nil
}

// SaveLLMsTxt generates the draft again and writes it to path (the
// interface never sends file contents to write, only a choice of file).
func (a *AnalysisAPI) SaveLLMsTxt(ctx context.Context, id service.CrawlID, maxLinks int, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("save llms.txt: no file chosen: %w", service.ErrInvalid)
	}
	d, err := a.DraftLLMsTxt(ctx, id, maxLinks)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(d.Text), 0o644); err != nil {
		return "", fmt.Errorf("save llms.txt: %w", err)
	}
	return path, nil
}

// MaxPreviewBytes caps each report document the preview returns.
const MaxPreviewBytes = 16 << 20

// ReportPreview is the AI Readiness Audit of a crawl as the files would
// be written, for the preview screen. HTML is a whole self-contained
// document: the interface shows it in a sandboxed frame, never in the
// app's own page.
type ReportPreview struct {
	Score     service.ScoreResult `json:"score"`
	Findings  int                 `json:"findings"`
	Blockers  int                 `json:"blockers"`
	QuickWins int                 `json:"quick_wins"`
	Markdown  string              `json:"markdown"`
	HTML      string              `json:"html"`
	// Assessments is what the crawl holds and whether a key is present;
	// IncludedAssessments says whether the preview shows them.
	Assessments         service.AssessmentStatus `json:"assessments"`
	IncludedAssessments bool                     `json:"included_assessments"`
}

// Overview is the summary a crawl opens on: the same figures as the first
// section of the report, so the screen and the exported file agree.
func (a *AnalysisAPI) Overview(ctx context.Context, id service.CrawlID) (service.Overview, error) {
	o, err := a.app.svc.Overview(ctx, id)
	if err != nil {
		return service.Overview{}, fmt.Errorf("overview: %w", err)
	}
	return o, nil
}

// FixPrompt is a prompt for a coding assistant, to paste together with the
// exported crawl report. It names the issues the Overview lists first.
func (a *AnalysisAPI) FixPrompt(ctx context.Context, id service.CrawlID) (string, error) {
	o, err := a.app.svc.Overview(ctx, id)
	if err != nil {
		return "", fmt.Errorf("fix prompt: %w", err)
	}
	st, err := a.app.svc.Status(ctx, id)
	if err != nil {
		return "", fmt.Errorf("fix prompt: %w", err)
	}
	return service.FixPrompt(st, o), nil
}

// Report builds the report into a temporary folder and returns both
// documents. includeAssessments adds the stored inferred assessments
// (it never calls a provider).
func (a *AnalysisAPI) Report(ctx context.Context, id service.CrawlID, includeAssessments bool) (ReportPreview, error) {
	st, err := a.app.svc.AssessmentStatus(ctx, id)
	if err != nil {
		return ReportPreview{}, fmt.Errorf("report: %w", err)
	}
	dir, err := os.MkdirTemp("", brand.Binary+"-report-*")
	if err != nil {
		return ReportPreview{}, fmt.Errorf("report: %w", err)
	}
	defer os.RemoveAll(dir)
	md, html := filepath.Join(dir, "report.md"), filepath.Join(dir, "report.html")
	res, err := a.app.svc.Report(ctx, id, service.ReportRequest{MarkdownPath: md, HTMLPath: html,
		Options: service.ReportOptions{IncludeAssessments: includeAssessments}})
	if err != nil {
		return ReportPreview{}, fmt.Errorf("report: %w", err)
	}
	out := ReportPreview{Score: res.Score, Findings: res.Findings, Blockers: res.Blockers, QuickWins: res.QuickWins,
		Assessments: st, IncludedAssessments: includeAssessments}
	if out.Markdown, err = readCapped(md); err != nil {
		return ReportPreview{}, fmt.Errorf("report: %w", err)
	}
	if out.HTML, err = readCapped(html); err != nil {
		return ReportPreview{}, fmt.Errorf("report: %w", err)
	}
	return out, nil
}

func readCapped(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if fi.Size() > MaxPreviewBytes {
		return "", fmt.Errorf("%s is %d bytes, over the preview limit; export it instead", filepath.Base(path), fi.Size())
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

// Structure returns one level of the site-structure tree.
func (a *AnalysisAPI) Structure(ctx context.Context, id service.CrawlID, prefix string, offset, limit int) (query.Window[service.FolderNode], error) {
	w, err := a.app.svc.Structure(ctx, id, service.StructureRequest{Prefix: prefix, Offset: offset, Limit: limit})
	if err != nil {
		return query.Window[service.FolderNode]{}, fmt.Errorf("structure: %w", err)
	}
	return w, nil
}

// DepthCount is the number of internal HTML pages at one click depth.
type DepthCount struct {
	// Depth is the click depth; -1 stands for deeper than MaxDepthShown.
	Depth int   `json:"depth"`
	Pages int64 `json:"pages"`
}

// MaxDepthShown is the deepest level counted on its own.
const MaxDepthShown = 20

// Depths counts the internal HTML pages per click depth, in one pass.
func (a *AnalysisAPI) Depths(ctx context.Context, id service.CrawlID) ([]DepthCount, error) {
	html := []query.Cond{cond("is_internal", query.OpEq, true), cond("content_type", query.OpPrefix, "text/html")}
	var filters []query.Filter
	for d := 0; d <= MaxDepthShown; d++ {
		filters = append(filters, query.Filter{Conds: append(append([]query.Cond{}, html...), cond("depth", query.OpEq, int64(d)))})
	}
	filters = append(filters, query.Filter{Conds: append(append([]query.Cond{}, html...), cond("depth", query.OpGt, int64(MaxDepthShown)))})
	n, err := a.app.svc.Counts(ctx, id, query.ViewURLs, filters)
	if err != nil {
		return nil, fmt.Errorf("depths: %w", err)
	}
	var out []DepthCount
	for i, c := range n {
		d := i
		if i > MaxDepthShown {
			d = -1
		}
		if c > 0 {
			out = append(out, DepthCount{Depth: d, Pages: c})
		}
	}
	return out, nil
}

// DuplicateGroup is one group of URLs sharing a value.
type DuplicateGroup struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Size  int64  `json:"size"`
}

// KindCount is the number of duplicate groups of one kind.
type KindCount struct {
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

// DuplicateGroups is a window of duplicate groups, largest first.
type DuplicateGroups struct {
	Items   []DuplicateGroup `json:"items"`
	Offset  int              `json:"offset"`
	Limit   int              `json:"limit"`
	Total   int64            `json:"total"`
	HasMore bool             `json:"has_more"`
	Kinds   []KindCount      `json:"kinds"`
}

// DuplicateKinds lists the duplicate kinds in display order.
func DuplicateKinds() []string {
	return []string{"title", "description", "h1", "content", "near_content"}
}

// Duplicates returns a window of duplicate groups, optionally of one
// kind, with the number of groups per kind.
func (a *AnalysisAPI) Duplicates(ctx context.Context, id service.CrawlID, kind string, offset, limit int) (DuplicateGroups, error) {
	var conds []query.Cond
	if kind != "" {
		ok := false
		for _, k := range DuplicateKinds() {
			ok = ok || k == kind
		}
		if !ok {
			return DuplicateGroups{}, fmt.Errorf("duplicate kind %q: %w", kind, service.ErrInvalid)
		}
		conds = append(conds, cond("kind", query.OpEq, kind))
	}
	res, err := a.app.svc.Rows(ctx, id, query.Request{View: query.ViewDuplicateGroups, Filter: query.Filter{Conds: conds},
		Fields: []string{"id", "kind", "value", "size"}, Sort: []query.Sort{{Field: "size", Desc: true}},
		Offset: offset, Limit: limit, CountTotal: true})
	if err != nil {
		return DuplicateGroups{}, fmt.Errorf("duplicates: %w", err)
	}
	filters := []query.Filter{{}}
	for _, k := range DuplicateKinds() {
		filters = append(filters, query.Filter{Conds: []query.Cond{cond("kind", query.OpEq, k)}})
	}
	n, err := a.app.svc.Counts(ctx, id, query.ViewDuplicateGroups, filters)
	if err != nil {
		return DuplicateGroups{}, fmt.Errorf("duplicates: counts: %w", err)
	}
	out := DuplicateGroups{Offset: res.Offset, Limit: res.Limit, Total: res.Total, HasMore: res.HasMore,
		Items: make([]DuplicateGroup, 0, len(res.Rows))}
	out.Kinds = append(out.Kinds, KindCount{Kind: "", Count: n[0]})
	for i, k := range DuplicateKinds() {
		out.Kinds = append(out.Kinds, KindCount{Kind: k, Count: n[i+1]})
	}
	for _, r := range res.Rows {
		out.Items = append(out.Items, DuplicateGroup{ID: asInt(r[0]), Kind: asString(r[1]), Value: asString(r[2]), Size: asInt(r[3])})
	}
	return out, nil
}

// DuplicateMembers returns a window of the URLs of one duplicate group.
func (a *AnalysisAPI) DuplicateMembers(ctx context.Context, id service.CrawlID, groupID int64, offset, limit int) (query.Window[string], error) {
	res, err := a.app.svc.Rows(ctx, id, query.Request{View: query.ViewDuplicates,
		Filter: query.Filter{Conds: []query.Cond{cond("group_id", query.OpEq, groupID)}},
		Fields: []string{"url"}, Sort: []query.Sort{{Field: "url"}}, Offset: offset, Limit: limit, CountTotal: true})
	if err != nil {
		return query.Window[string]{}, fmt.Errorf("duplicate members: %w", err)
	}
	w := query.Window[string]{Offset: res.Offset, Limit: res.Limit, Total: res.Total, HasMore: res.HasMore, Items: make([]string, 0, len(res.Rows))}
	for _, r := range res.Rows {
		w.Items = append(w.Items, asString(r[0]))
	}
	return w, nil
}

// AssessmentStatus says whether an API key is present and what the crawl
// file holds, for the report screen's inferred-assessments switch.
func (a *AnalysisAPI) AssessmentStatus(ctx context.Context, id service.CrawlID) (service.AssessmentStatus, error) {
	s, err := a.app.svc.AssessmentStatus(ctx, id)
	if err != nil {
		return service.AssessmentStatus{}, fmt.Errorf("assessment status: %w", err)
	}
	return s, nil
}
