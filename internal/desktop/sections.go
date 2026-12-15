// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"slices"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

// Section groups.
const (
	GroupCrawl    = "crawl"
	GroupAnalysis = "analysis"
	// GroupOverview is the first entry, shown without a heading.
	GroupOverview = "overview"
	// GroupPage holds the screens about the selected URL.
	GroupPage = "page"
)

// Screens.
const (
	ScreenGrid       = "grid"
	ScreenOverview   = "overview"
	ScreenFindings   = "findings"
	ScreenStructure  = "structure"
	ScreenDuplicates = "duplicates"
	ScreenCompare    = "compare"
	ScreenAgent      = "agent"
	ScreenAIAccess   = "ai_access"
	ScreenReport     = "report"
)

// Section is one entry of the workspace's left navigation: a view of the
// crawl file with a fixed filter, default columns and sort. The filter is
// presentation only (which rows the entry lists); every query still runs
// in the service.
type Section struct {
	ID    string     `json:"id"`
	Label string     `json:"label"`
	Group string     `json:"group"`
	View  query.View `json:"view"`
	// Columns are the default columns; the column chooser offers every
	// field of the view.
	Columns []string `json:"columns"`
	// InspectField holds the page URL the inspector opens for a row;
	// empty when rows are not pages.
	InspectField string `json:"inspect_field,omitempty"`
	// TypeFilters is set when the content-type chips apply.
	TypeFilters bool `json:"type_filters"`
	// Screen names the screen the entry opens: "grid" (a window of rows,
	// the default) or one of the analysis screens: findings, structure,
	// duplicates, compare, agent, ai_access or report. A screen-only
	// entry has no view and no count.
	Screen string `json:"screen"`

	conds []query.Cond
	sort  []query.Sort
}

func cond(field string, op query.Op, v any) query.Cond {
	return query.Cond{Field: field, Op: op, Value: v}
}

// Sections returns the navigation in display order. It builds a fresh
// slice on every call.
func Sections() []Section {
	pageColumns := []string{"url", "status_code", "title", "title_length", "indexability_reason", "depth", "inlinks", "response_ms", "content_length"}
	html := []query.Cond{cond("is_internal", query.OpEq, true), cond("content_type", query.OpPrefix, "text/html")}
	byID := []query.Sort{{Field: "id"}}
	out := []Section{
		{ID: "overview", Label: "Overview", Group: GroupOverview, Screen: ScreenOverview},
		{ID: "all", Label: "All URLs", Group: GroupCrawl, View: query.ViewURLs, Columns: pageColumns, InspectField: "url", TypeFilters: true, sort: byID},
		{ID: "internal_html", Label: "Internal HTML", Group: GroupCrawl, View: query.ViewURLs, Columns: pageColumns, InspectField: "url", conds: html, sort: byID},
		{ID: "external", Label: "External", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url", TypeFilters: true,
			Columns: []string{"url", "status_code", "content_type", "inlinks", "error"},
			conds:   []query.Cond{cond("is_internal", query.OpEq, false)}, sort: byID},
		{ID: "redirects_3xx", Label: "Redirects (3xx)", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "status_code", "final_url", "redirect_target_status", "redirect_target_title", "redirect_count", "inlinks"},
			conds:   []query.Cond{cond("status_code", query.OpGe, 300), cond("status_code", query.OpLt, 400)}, sort: byID},
		{ID: "client_errors", Label: "Client errors (4xx)", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "status_code", "is_internal", "inlinks", "content_type"},
			conds:   []query.Cond{cond("status_code", query.OpGe, 400), cond("status_code", query.OpLt, 500)}, sort: byID},
		{ID: "server_errors", Label: "Server errors (5xx)", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "status_code", "is_internal", "inlinks", "response_ms"},
			conds:   []query.Cond{cond("status_code", query.OpGe, 500)}, sort: byID},
		{ID: "failed", Label: "Fetch errors", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "error", "is_internal", "inlinks"},
			conds:   []query.Cond{cond("error", query.OpNotNull, nil)}, sort: byID},
		{ID: "non_indexable", Label: "Not indexable", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "status_code", "indexability_reason", "canonical", "meta_robots", "x_robots_tag"},
			conds:   append(slices.Clone(html), cond("indexable", query.OpEq, false)), sort: byID},
		{ID: "titles", Label: "Page titles", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "title", "title_length", "rendered_title", "indexable"}, conds: html, sort: byID},
		{ID: "descriptions", Label: "Meta descriptions", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "meta_description", "description_length", "indexable"}, conds: html, sort: byID},
		{ID: "headings", Label: "Headings", Group: GroupCrawl, View: query.ViewHeadings, InspectField: "url",
			Columns: []string{"url", "source", "level", "text"}},
		{ID: "canonicals", Label: "Canonicals", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "canonical", "canonical_header", "rendered_canonical", "indexability_reason"}, conds: html, sort: byID},
		{ID: "directives", Label: "Directives", Group: GroupCrawl, View: query.ViewURLs, InspectField: "url",
			Columns: []string{"url", "meta_robots", "x_robots_tag", "rendered_meta_robots", "robots_allowed", "indexable"}, conds: html, sort: byID},
		{ID: "links", Label: "Links", Group: GroupCrawl, View: query.ViewLinks, InspectField: "source_url",
			Columns: []string{"source_url", "target_url", "target_status", "anchor", "nofollow", "position", "is_internal"}},
		{ID: "images", Label: "Images", Group: GroupCrawl, View: query.ViewImages, InspectField: "page_url",
			Columns: []string{"page_url", "src", "alt", "has_alt", "file_size"}},
		{ID: "hreflang", Label: "Hreflang", Group: GroupCrawl, View: query.ViewHreflang, InspectField: "url",
			Columns: []string{"url", "source", "lang", "href", "lang_valid", "has_return"}},
		{ID: "structured_data", Label: "Structured data", Group: GroupCrawl, View: query.ViewStructuredData, InspectField: "url",
			Columns: []string{"url", "source", "format", "types", "parse_ok"}},
		{ID: "rendering", Label: "JavaScript", Group: GroupCrawl, View: query.ViewRender, InspectField: "url",
			Columns: []string{"url", "status", "error", "load_ms", "console_errors", "failed_requests"}},
		{ID: "sitemaps", Label: "Sitemaps", Group: GroupCrawl, View: query.ViewSitemap, InspectField: "loc",
			Columns: []string{"sitemap_url", "loc", "lastmod", "status_code", "indexable", "url_state"}},
		{ID: "chains", Label: "Redirect chains", Group: GroupCrawl, View: query.ViewChains, InspectField: "url",
			Columns: []string{"url", "kind", "length", "final_url", "final_status", "is_loop"}},
		{ID: "agent", Label: "Agent signals", Group: GroupCrawl, View: query.ViewAgent, InspectField: "url",
			Columns: []string{"url", "tokens_raw_html", "tokens_markdown", "main_start_ratio", "negotiates_markdown", "served_from", "parity_coverage"}},
		{ID: "issues", Label: "Issues", Group: GroupAnalysis, View: query.ViewFindings, Screen: ScreenFindings,
			Columns: []string{"rule_id", "title", "severity", "category", "url_count"},
			conds:   []query.Cond{cond("kind", query.OpEq, "deterministic")}},
		{ID: "structure", Label: "Site structure", Group: GroupAnalysis, Screen: ScreenStructure},
		{ID: "duplicates", Label: "Duplicates", Group: GroupAnalysis, View: query.ViewDuplicateGroups, Screen: ScreenDuplicates,
			Columns: []string{"id", "kind", "size", "value"}},
		{ID: "ai_access", Label: "AI access audit", Group: GroupAnalysis, Screen: ScreenAIAccess},
		{ID: "report", Label: "Report", Group: GroupAnalysis, Screen: ScreenReport},
		{ID: "compare", Label: "Raw vs rendered", Group: GroupPage, Screen: ScreenCompare},
		{ID: "agent_view", Label: "Agent view", Group: GroupPage, Screen: ScreenAgent},
	}
	for i := range out {
		if out[i].Screen == "" {
			out[i].Screen = ScreenGrid
		}
	}
	return out
}

func sectionByID(id string) (Section, bool) {
	for _, s := range Sections() {
		if s.ID == id {
			return s, true
		}
	}
	return Section{}, false
}

// TypeFilter is one content-type chip of the URL lists.
type TypeFilter struct {
	ID    string `json:"id"`
	Label string `json:"label"`

	conds []query.Cond
}

// TypeFilters returns the chips in display order; "all" has no filter.
// "Other" is every content type the named chips do not cover; URLs with
// no content type (not fetched, or failed) appear under "All" only.
func TypeFilters() []TypeFilter {
	return []TypeFilter{
		{ID: "all", Label: "All"},
		{ID: "html", Label: "HTML", conds: []query.Cond{cond("content_type", query.OpPrefix, "text/html")}},
		{ID: "javascript", Label: "JavaScript", conds: []query.Cond{cond("content_type", query.OpContains, "javascript")}},
		{ID: "css", Label: "CSS", conds: []query.Cond{cond("content_type", query.OpPrefix, "text/css")}},
		{ID: "images", Label: "Images", conds: []query.Cond{cond("content_type", query.OpPrefix, "image/")}},
		{ID: "pdf", Label: "PDF", conds: []query.Cond{cond("content_type", query.OpPrefix, "application/pdf")}},
		{ID: "other", Label: "Other", conds: []query.Cond{
			cond("content_type", query.OpNotContains, "text/html"),
			cond("content_type", query.OpNotContains, "javascript"),
			cond("content_type", query.OpNotContains, "text/css"),
			cond("content_type", query.OpNotContains, "image/"),
			cond("content_type", query.OpNotContains, "application/pdf"),
		}},
	}
}

func typeFilterByID(id string) (TypeFilter, bool) {
	if id == "" {
		id = "all"
	}
	for _, t := range TypeFilters() {
		if t.ID == id {
			return t, true
		}
	}
	return TypeFilter{}, false
}
