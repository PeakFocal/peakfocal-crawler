// SPDX-License-Identifier: Apache-2.0

package query

import (
	"fmt"
	"slices"
)

// View names a queryable set of rows. Each maps to tables in the crawl
// file; see docs/ARCHITECTURE.md.
type View string

// Views.
const (
	ViewURLs           View = "urls"
	ViewLinks          View = "links"
	ViewImages         View = "images"
	ViewRedirects      View = "redirects"
	ViewHeadings       View = "headings"
	ViewHreflang       View = "hreflang"
	ViewStructuredData View = "structured_data"
	ViewSitemap        View = "sitemap"
	ViewDuplicates     View = "duplicates"
	// ViewDuplicateGroups is one row per duplicate group (the duplicates
	// view lists their members).
	ViewDuplicateGroups View = "duplicate_groups"
	ViewFindings        View = "findings"
	ViewFindingURLs     View = "finding_urls"
	ViewRender          View = "render"
	ViewRenderDiff      View = "render_diff"
	ViewChains          View = "chains"
	// ViewAgent is one row per page with the agent-native facts: token
	// estimates, the Markdown negotiation probe and parity, usage
	// preference headers and the accessibility-tree counts.
	ViewAgent View = "agent"
	// ViewLLMsLinks lists the links of each crawled origin's llms.txt with
	// what the crawl found at each.
	ViewLLMsLinks View = "llms_links"
)

// Views lists every view in a stable order.
func Views() []View {
	return []View{ViewURLs, ViewLinks, ViewImages, ViewRedirects, ViewHeadings, ViewHreflang,
		ViewStructuredData, ViewSitemap, ViewDuplicates, ViewDuplicateGroups, ViewFindings, ViewFindingURLs, ViewRender, ViewRenderDiff, ViewChains,
		ViewAgent, ViewLLMsLinks}
}

// Type is the value type of a field.
type Type string

// Types. TypeTime values are Unix milliseconds (int64).
const (
	TypeString Type = "string"
	TypeInt    Type = "int"
	TypeFloat  Type = "float"
	TypeBool   Type = "bool"
	TypeTime   Type = "time"
)

// Field is one column a view exposes.
type Field struct {
	Name string `json:"name"`
	Type Type   `json:"type"`
	Doc  string `json:"doc"`
	// Sortable and Filterable fields are backed by an index in the store
	// (or are cheap enough without one, which the store's tests check).
	Sortable   bool `json:"sortable"`
	Filterable bool `json:"filterable"`
	// Default fields are returned when a request names none.
	Default bool `json:"default"`
}

// field flags, to keep the catalogue readable.
const (
	sf  = 1 << iota // sortable and filterable
	def             // in the default field set
	// fo is filterable but not sortable: no index backs the column, and
	// the views that use it hold at most one row per page, so a filter
	// scans few rows.
	fo
)

func fld(name string, t Type, flags int, doc string) Field {
	return Field{Name: name, Type: t, Doc: doc, Sortable: flags&sf != 0, Filterable: flags&(sf|fo) != 0, Default: flags&def != 0}
}

// Fields returns the field catalogue of a view. It builds a fresh slice on
// every call, so callers may modify it.
func Fields(v View) ([]Field, error) {
	switch v {
	case ViewURLs:
		return []Field{
			fld("id", TypeInt, sf, "Row id in the crawl file"),
			fld("url", TypeString, sf|def, "Normalised URL"),
			fld("host", TypeString, sf, "Host name"),
			fld("is_internal", TypeBool, sf, "Inside the crawl scope"),
			fld("state", TypeString, sf, "Frontier state: queued, fetching, done, failed, skipped"),
			fld("skip_reason", TypeString, sf, "Why the URL was not fetched: blocked_by_robots, max_depth, excluded_by_filter, not_included_by_filter, external_not_checked"),
			fld("discovered_via", TypeString, sf, "How the URL was found: start, link, sitemap, list, redirect, canonical, hreflang, pagination"),
			fld("depth", TypeInt, sf|def, "Clicks from the start URL"),
			fld("status_code", TypeInt, sf|def, "HTTP status of the first response"),
			fld("content_type", TypeString, sf|def, "Media type of the response"),
			fld("content_length", TypeInt, sf, "Body size in bytes after decoding"),
			fld("response_ms", TypeInt, sf, "Time to the full response, milliseconds"),
			fld("fetched_at", TypeTime, sf, "When the response arrived"),
			fld("final_url", TypeString, sf, "URL at the end of the redirect chain"),
			fld("redirect_count", TypeInt, sf, "Redirect hops followed"),
			fld("redirect_target_status", TypeInt, fo, "HTTP status of the URL the redirect leads to, once that URL is fetched"),
			fld("redirect_target_title", TypeString, fo, "Title of the URL the redirect leads to, once that URL is fetched"),
			fld("redirect_target_indexable", TypeBool, fo, "The URL the redirect leads to is indexable"),
			fld("robots_allowed", TypeBool, sf, "robots.txt allows the crawler"),
			fld("indexable", TypeBool, sf|def, "Indexable by the crawl's rules"),
			fld("indexability_reason", TypeString, sf|def, "Why not indexable: blocked_by_robots, fetch_error, redirected, client_error, server_error, non_200_status, noindex, canonicalised"),
			fld("error", TypeString, sf, "Fetch error, if any"),
			fld("in_sitemap", TypeBool, sf, "Listed in a crawled sitemap"),
			fld("inlinks", TypeInt, sf, "Internal links pointing here"),
			fld("unique_inlinks", TypeInt, sf, "Distinct pages linking here"),
			fld("outlinks", TypeInt, sf, "Links on this page"),
			fld("title", TypeString, sf|def, "Title (raw HTML)"),
			fld("title_length", TypeInt, sf, "Title length in characters (raw HTML)"),
			fld("meta_description", TypeString, sf, "Meta description (raw HTML)"),
			fld("description_length", TypeInt, sf, "Meta description length in characters"),
			fld("h1", TypeString, sf, "First H1 (raw HTML)"),
			fld("h1_count", TypeInt, sf, "Number of H1 elements (raw HTML)"),
			fld("canonical", TypeString, sf, "Canonical from HTML (raw)"),
			fld("canonical_header", TypeString, sf, "Canonical from the Link header"),
			fld("meta_robots", TypeString, sf, "Meta robots content (raw HTML)"),
			fld("x_robots_tag", TypeString, sf, "X-Robots-Tag header"),
			fld("word_count", TypeInt, sf, "Visible words (raw HTML)"),
			fld("content_hash", TypeString, sf, "Hash of the visible text, hex (raw HTML)"),
			fld("lang", TypeString, sf, "html lang attribute"),
			fld("render_state", TypeString, sf, "none, rendered or failed"),
			fld("rendered_title", TypeString, sf, "Title after rendering"),
			fld("rendered_canonical", TypeString, sf, "Canonical after rendering"),
			fld("rendered_meta_robots", TypeString, sf, "Meta robots after rendering"),
			fld("rendered_h1", TypeString, sf, "First H1 after rendering"),
			fld("rendered_word_count", TypeInt, sf, "Visible words after rendering"),
			fld("rendered_inlinks", TypeInt, sf, "Distinct pages linking here in their rendered DOM"),
			fld("linked_only_after_js", TypeBool, sf, "Linked only from rendered DOMs, never from raw HTML"),
			fld("orphan", TypeBool, sf, "Internal page no crawled page links to (spider and sitemap modes)"),
		}, nil
	case ViewLinks:
		return []Field{
			fld("id", TypeInt, sf, "Row id"),
			fld("source_url", TypeString, sf|def, "Page the link is on"),
			fld("target_url", TypeString, sf|def, "Resolved link target"),
			fld("target_status", TypeInt, sf|def, "Status of the target, if fetched"),
			fld("anchor", TypeString, sf|def, "Anchor text"),
			fld("alt", TypeString, 0, "Alt text of an image link"),
			fld("rel", TypeString, sf, "rel attribute"),
			fld("nofollow", TypeBool, sf|def, "rel contains nofollow"),
			fld("position", TypeString, sf|def, "Page region: header, nav, main, aside, footer, content"),
			fld("is_internal", TypeBool, sf|def, "Target is inside the crawl scope"),
			fld("element", TypeString, sf, "a or area"),
			fld("source", TypeString, sf, "raw or rendered"),
		}, nil
	case ViewImages:
		return []Field{
			fld("id", TypeInt, sf, "Row id"),
			fld("page_url", TypeString, sf|def, "Page the image is on"),
			fld("src", TypeString, sf|def, "Resolved image URL"),
			fld("alt", TypeString, sf|def, "Alt text"),
			fld("has_alt", TypeBool, sf|def, "alt attribute present"),
			fld("alt_length", TypeInt, sf, "Alt text length in characters"),
			fld("width", TypeInt, sf, "width attribute"),
			fld("height", TypeInt, sf, "height attribute"),
			fld("file_size", TypeInt, sf|def, "Image size in bytes, if fetched"),
			fld("status_code", TypeInt, sf, "Image status, if fetched"),
			fld("in_link", TypeBool, sf, "Image is inside a link"),
			fld("source", TypeString, sf, "raw or rendered"),
		}, nil
	case ViewRedirects:
		return []Field{
			fld("url", TypeString, sf|def, "URL that started the chain"),
			fld("hop", TypeInt, sf|def, "Hop number, from 1"),
			fld("from_url", TypeString, sf, "Hop source"),
			fld("to_url", TypeString, sf|def, "Hop target (Location)"),
			fld("status_code", TypeInt, sf|def, "Redirect status"),
			fld("redirect_count", TypeInt, sf|def, "Hops in the whole chain"),
			fld("final_url", TypeString, sf|def, "End of the chain"),
		}, nil
	case ViewHeadings:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("source", TypeString, sf|def, "raw or rendered"),
			fld("level", TypeInt, sf|def, "1 to 6"),
			fld("ordinal", TypeInt, sf|def, "Position in the document"),
			fld("text", TypeString, sf|def, "Heading text"),
		}, nil
	case ViewHreflang:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("source", TypeString, sf|def, "raw, rendered, header or sitemap"),
			fld("lang", TypeString, sf|def, "hreflang value"),
			fld("href", TypeString, sf|def, "Alternate URL"),
			fld("lang_valid", TypeBool, sf|def, "Valid language and region code"),
			fld("has_return", TypeBool, sf|def, "The alternate links back"),
			fld("target_status", TypeInt, sf, "Status of the alternate, if fetched"),
		}, nil
	case ViewStructuredData:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("source", TypeString, sf|def, "raw or rendered"),
			fld("format", TypeString, sf|def, "json-ld, microdata or rdfa"),
			fld("types", TypeString, sf|def, "Comma-separated @type values"),
			fld("parse_ok", TypeBool, sf|def, "Block parsed without errors"),
			fld("parse_error", TypeString, sf, "Parse error, if any"),
		}, nil
	case ViewSitemap:
		return []Field{
			fld("sitemap_url", TypeString, sf|def, "Sitemap file"),
			fld("loc", TypeString, sf|def, "Listed URL"),
			fld("lastmod", TypeString, sf|def, "lastmod as written"),
			fld("changefreq", TypeString, sf, "changefreq as written"),
			fld("priority", TypeFloat, sf, "priority as written"),
			fld("status_code", TypeInt, sf|def, "Status of the listed URL, if fetched"),
			fld("indexable", TypeBool, sf|def, "Listed URL is indexable"),
			fld("url_state", TypeString, sf|def, "Frontier state of the listed URL; empty when the crawl never found it"),
		}, nil
	case ViewDuplicates:
		return []Field{
			fld("group_id", TypeInt, sf|def, "Duplicate group"),
			fld("kind", TypeString, sf|def, "title, description, h1, content or near_content"),
			fld("value", TypeString, sf|def, "The shared value (empty for content)"),
			fld("size", TypeInt, sf|def, "URLs in the group"),
			fld("url", TypeString, sf|def, "Member URL"),
		}, nil
	case ViewDuplicateGroups:
		return []Field{
			fld("id", TypeInt, sf|def, "Duplicate group"),
			fld("kind", TypeString, fo|def, "title, description, h1, content or near_content"),
			fld("value", TypeString, sf|def, "The shared value (empty for content)"),
			fld("size", TypeInt, sf|def, "URLs in the group"),
		}, nil
	case ViewFindings:
		return []Field{
			fld("id", TypeInt, sf|def, "Finding id"),
			fld("rule_id", TypeString, sf|def, "Stable rule id"),
			fld("title", TypeString, sf, "Rule title"),
			fld("category", TypeString, sf|def, "Rule category"),
			fld("severity", TypeString, sf|def, "error, warning or notice"),
			fld("severity_rank", TypeInt, sf, "3 error, 2 warning, 1 notice: sort by it descending for the most severe first"),
			fld("kind", TypeString, sf|def, "deterministic or inferred"),
			fld("observed", TypeString, 0|def, "What was found"),
			fld("threshold", TypeString, 0, "Thresholds in force when the rule ran"),
			fld("url_count", TypeInt, sf|def, "Affected URLs"),
			fld("confidence", TypeFloat, sf, "Inferred findings only"),
		}, nil
	case ViewFindingURLs:
		return []Field{
			fld("finding_id", TypeInt, sf|def, "Finding id"),
			fld("rule_id", TypeString, sf|def, "Stable rule id"),
			fld("severity", TypeString, sf|def, "error, warning or notice"),
			fld("url", TypeString, sf|def, "Affected URL"),
			fld("source", TypeString, sf|def, "Where the evidence came from: raw, rendered, header, robots, sitemap or response"),
			fld("observed", TypeString, 0|def, "What was found on this URL"),
			fld("evidence", TypeString, 0, "Evidence for this URL (JSON)"),
			fld("kind", TypeString, fo, "deterministic or inferred (an LLM assessment, never in the score)"),
		}, nil
	case ViewRender:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("status", TypeString, sf|def, "ok, failed or timeout"),
			fld("error", TypeString, sf|def, "Failure reason"),
			fld("load_ms", TypeInt, sf|def, "Time to the load event"),
			fld("total_ms", TypeInt, sf, "Time until rendering finished"),
			fld("console_errors", TypeInt, sf|def, "Console errors"),
			fld("failed_requests", TypeInt, sf|def, "Failed subresource requests"),
			fld("blocked_requests", TypeInt, sf|def, "Subresource requests blocked by policy or robots.txt"),
			fld("final_url", TypeString, sf, "URL of the rendered document after JavaScript navigation"),
		}, nil
	case ViewRenderDiff:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("field", TypeString, sf|def, "title, description, canonical, meta_robots, h1, links or word_count"),
			fld("raw", TypeString, sf|def, "Value in the raw HTML (links: count)"),
			fld("rendered", TypeString, sf|def, "Value in the rendered DOM (links: count)"),
			fld("changed", TypeBool, sf|def, "Raw and rendered differ"),
			fld("only_rendered", TypeBool, sf|def, "Exists only after JavaScript (empty raw; links: links only in the rendered DOM)"),
			fld("detail", TypeString, 0, "JSON detail: links added and removed by rendering"),
		}, nil
	case ViewChains:
		return []Field{
			fld("url", TypeString, sf|def, "Page where the chain starts"),
			fld("kind", TypeString, sf|def, "redirect or canonical"),
			fld("length", TypeInt, sf|def, "Hops in the chain"),
			fld("final_url", TypeString, sf|def, "Where the chain ends"),
			fld("final_status", TypeInt, sf|def, "Status of the chain's end, if fetched"),
			fld("is_loop", TypeBool, sf|def, "The chain comes back to a URL already on it"),
			fld("path", TypeString, 0, "JSON array of the URLs in order"),
		}, nil
	case ViewAgent:
		return []Field{
			fld("url", TypeString, sf|def, "Page URL"),
			fld("tokens_raw_html", TypeInt, fo|def, "Estimated tokens of the raw HTML (characters / 4, an estimate)"),
			fld("tokens_raw_text", TypeInt, fo, "Estimated tokens of the raw HTML's visible text"),
			fld("tokens_rendered_text", TypeInt, fo, "Estimated tokens of the rendered DOM's visible text"),
			fld("tokens_markdown", TypeInt, fo|def, "Estimated tokens of the extracted Markdown"),
			fld("main_start_bytes", TypeInt, fo, "Byte offset in the raw HTML where the main content's text starts"),
			fld("main_start_tokens", TypeInt, fo, "Estimated tokens before the main content"),
			fld("main_start_ratio", TypeFloat, fo|def, "Share of the raw HTML before the main content (0 to 1)"),
			fld("content_usage", TypeString, fo, "Content-Usage response header (IETF aipref draft)"),
			fld("content_signal", TypeString, fo, "Content-Signal response header"),
			fld("vary", TypeString, fo, "Vary response header"),
			fld("link_markdown", TypeString, fo, "Markdown alternate named in a Link header"),
			fld("ax_checked", TypeBool, fo, "The accessibility tree was checked (rendered pages)"),
			fld("ax_unnamed_controls", TypeInt, fo|def, "Controls without an accessible name"),
			fld("ax_unlabelled_fields", TypeInt, fo|def, "Form fields without a label"),
			fld("ax_click_non_interactive", TypeInt, fo, "Click listeners on non-interactive elements"),
			fld("md_status_code", TypeInt, fo, "Status of the request with Accept: text/markdown"),
			fld("md_content_type", TypeString, fo, "Content type answered to Accept: text/markdown"),
			fld("negotiates_markdown", TypeBool, fo|def, "The page answers Accept: text/markdown with Markdown"),
			fld("vary_accept", TypeBool, fo, "The Markdown answer carries Vary: Accept"),
			fld("token_header", TypeString, fo, "Token-count response header, if any"),
			fld("alternate_url", TypeString, fo, "Declared Markdown alternate"),
			fld("alternate_status", TypeInt, fo, "Status of the declared alternate"),
			fld("twin_url", TypeString, fo, ".md twin URL probed"),
			fld("twin_status", TypeInt, fo, "Status of the .md twin"),
			fld("served_from", TypeString, fo|def, "Where served Markdown came from: negotiated, alternate or twin"),
			fld("parity_coverage", TypeFloat, fo|def, "Share of the main content's word 3-grams found in the served Markdown"),
			fld("parity_note", TypeString, fo, "Why parity was not compared, if it was not"),
		}, nil
	case ViewLLMsLinks:
		return []Field{
			fld("id", TypeInt, sf, "Row id"),
			fld("llms_url", TypeString, fo|def, "The llms.txt file"),
			fld("ordinal", TypeInt, fo, "Position in the file"),
			fld("section", TypeString, fo|def, "H2 section"),
			fld("title", TypeString, fo|def, "Link name"),
			fld("url", TypeString, fo|def, "Link target"),
			fld("optional", TypeBool, fo|def, "Listed under the Optional section"),
			fld("status_code", TypeInt, fo|def, "Status of the target, if crawled"),
			fld("indexable", TypeBool, fo|def, "The target is indexable, if crawled"),
			fld("url_state", TypeString, fo|def, "Frontier state of the target; empty when the crawl never queued it"),
		}, nil
	}
	return nil, fmt.Errorf("%w: unknown view %q (views: %v)", ErrInvalid, v, Views())
}

// DefaultFields returns the names of a catalogue's default fields.
func DefaultFields(cat []Field) []string {
	var out []string
	for _, f := range cat {
		if f.Default {
			out = append(out, f.Name)
		}
	}
	return out
}

// HasField reports whether a view exposes a field.
func HasField(v View, name string) bool {
	cat, err := Fields(v)
	return err == nil && slices.ContainsFunc(cat, func(f Field) bool { return f.Name == name })
}
