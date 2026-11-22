// SPDX-License-Identifier: Apache-2.0

// Package parse turns an HTML document into PageData (handoff section 7,
// "Data captured per URL"). The same parser reads the raw HTML and the
// rendered DOM, and every PageData carries its Source, so raw and rendered
// observations stay separate (handoff section 8).
//
// Parse expects UTF-8 input: the fetcher decodes other charsets first
// (Phase 1) and records the declared charset.
package parse

// Source says which document a PageData came from.
type Source string

// Sources.
const (
	SourceRaw      Source = "raw"
	SourceRendered Source = "rendered"
)

// PageData is everything the parser extracts from one HTML document.
// Fields that can repeat are slices in document order, so rules can tell
// "missing" from "duplicated".
type PageData struct {
	Source Source `json:"source"`
	// URL is the document URL used to resolve relative references.
	URL string `json:"url"`

	Lang    string `json:"lang,omitempty"`
	Charset string `json:"charset,omitempty"` // declared in a meta tag

	// Titles holds the text of every <title> element; Title is the first.
	Title  string   `json:"title"`
	Titles []string `json:"titles,omitempty"`

	// Descriptions holds every meta description; MetaDescription is the
	// first.
	MetaDescription string   `json:"meta_description"`
	Descriptions    []string `json:"descriptions,omitempty"`

	// Canonicals are rel=canonical links in <head>, resolved. Links in
	// <body> are kept apart because search engines ignore them there.
	Canonicals     []string `json:"canonicals,omitempty"`
	BodyCanonicals []string `json:"body_canonicals,omitempty"`
	// HeaderCanonicals are rel=canonical targets from HTTP Link headers
	// (set by ApplyHeaders), resolved.
	HeaderCanonicals []string `json:"header_canonicals,omitempty"`
	// XRobotsTags holds every X-Robots-Tag header value as sent.
	XRobotsTags []string `json:"x_robots_tags,omitempty"`

	// Robots holds every robots meta tag (name="robots" or a named
	// crawler such as "googlebot"), in <head> or <body>.
	Robots      []RobotsMeta `json:"robots,omitempty"`
	MetaRefresh string       `json:"meta_refresh,omitempty"`

	Headings []Heading `json:"headings,omitempty"`
	Links    []Link    `json:"links,omitempty"`
	Images   []Image   `json:"images,omitempty"`

	Hreflang []Hreflang `json:"hreflang,omitempty"`
	// HeaderHreflang holds hreflang annotations from HTTP Link headers.
	HeaderHreflang []Hreflang `json:"header_hreflang,omitempty"`
	Pagination     Pagination `json:"pagination"`

	// MarkdownAlternates are <link rel="alternate" type="text/markdown">
	// targets (handoff section 9, Markdown negotiation probe).
	MarkdownAlternates []string `json:"markdown_alternates,omitempty"`

	StructuredData []StructuredBlock `json:"structured_data,omitempty"`

	// Subresources are the URLs the document loads as it is shown:
	// scripts, stylesheets, frames, embedded objects, images, media and
	// text tracks, resolved, http and https only, in document order and
	// capped at MaxSubresources. Blockable follows the W3C Mixed Content
	// categories: images, audio and video are upgradeable, the rest
	// blockable.
	Subresources []Subresource `json:"subresources,omitempty"`

	// WordCount counts whitespace-separated words of visible text.
	WordCount int `json:"word_count"`
	// ContentHash is the xxhash64, hex, of the visible text with
	// whitespace collapsed; equal hashes mean exact duplicate content.
	ContentHash string `json:"content_hash"`

	// SimHash is the 64-bit SimHash of the visible text (lower-cased
	// words weighted by frequency), for near-duplicate detection (Manku,
	// Jain and Das Sarma, "Detecting near-duplicates for web crawling",
	// WWW 2007).
	SimHash uint64 `json:"simhash,omitempty"`

	// ScriptCount counts <script> elements other than JSON-LD, inline or
	// external; ScriptBytes is the size of their inline text. AppRoot
	// names an empty element that looks like a client-side framework's
	// mount point ("#root", "#__next", "[data-reactroot]", ...). The
	// auto render mode uses them to spot pages built by JavaScript.
	ScriptCount int    `json:"script_count,omitempty"`
	ScriptBytes int    `json:"script_bytes,omitempty"`
	AppRoot     string `json:"app_root,omitempty"`

	// Warnings notes recoverable problems, such as an unparsable srcset.
	Warnings []string `json:"warnings,omitempty"`
}

// H1s returns the text of every H1.
func (p *PageData) H1s() []string {
	var out []string
	for _, h := range p.Headings {
		if h.Level == 1 {
			out = append(out, h.Text)
		}
	}
	return out
}

// RobotsMeta is one robots meta tag.
type RobotsMeta struct {
	Name    string `json:"name"` // lower case: robots, googlebot, ...
	Content string `json:"content"`
	InBody  bool   `json:"in_body,omitempty"`
}

// Heading is one H1 to H6.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}

// Position is the page region a link sits in.
type Position string

// Positions, from the nearest enclosing landmark element.
const (
	PositionHeader  Position = "header"
	PositionNav     Position = "nav"
	PositionMain    Position = "main"
	PositionAside   Position = "aside"
	PositionFooter  Position = "footer"
	PositionContent Position = "content"
)

// Link is one <a href> or <area href>.
type Link struct {
	// URL is the resolved absolute URL with the fragment removed; empty
	// when Href cannot be resolved or uses a non-HTTP scheme.
	URL  string `json:"url"`
	Href string `json:"href"`
	// Scheme is the scheme of the resolved URL (http, https, mailto, ...).
	Scheme    string   `json:"scheme,omitempty"`
	Anchor    string   `json:"anchor"`
	ImageAlt  string   `json:"image_alt,omitempty"` // alt of an image inside the link
	Rel       string   `json:"rel,omitempty"`
	Nofollow  bool     `json:"nofollow,omitempty"`
	Sponsored bool     `json:"sponsored,omitempty"`
	UGC       bool     `json:"ugc,omitempty"`
	Position  Position `json:"position"`
	Element   string   `json:"element"` // a or area
}

// Image is one <img>.
type Image struct {
	Src     string `json:"src"` // resolved
	Alt     string `json:"alt"`
	HasAlt  bool   `json:"has_alt"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Srcset  string `json:"srcset,omitempty"`
	Loading string `json:"loading,omitempty"`
	InLink  bool   `json:"in_link,omitempty"`
}

// MaxSubresources caps PageData.Subresources.
const MaxSubresources = 500

// Subresource elements.
const (
	SubScript     = "script"
	SubStylesheet = "stylesheet"
	SubIframe     = "iframe"
	SubFrame      = "frame"
	SubObject     = "object"
	SubEmbed      = "embed"
	SubImage      = "img"
	SubAudio      = "audio"
	SubVideo      = "video"
	SubSource     = "source"
	SubTrack      = "track"
	SubPreload    = "preload" // link rel=preload or modulepreload
)

// Subresource is one URL a document loads (W3C Mixed Content, section 3).
type Subresource struct {
	URL     string `json:"url"`     // resolved
	Element string `json:"element"` // one of the Sub* names
	// Blockable is false for upgradeable content (an image, audio or
	// video source), which browsers upgrade to https themselves; mixed
	// blockable content is blocked.
	Blockable bool `json:"blockable"`
}

// Hreflang is one <link rel="alternate" hreflang> annotation.
type Hreflang struct {
	Lang string `json:"lang"`
	Href string `json:"href"` // resolved
}

// Pagination holds rel=next and rel=prev links from <head>.
type Pagination struct {
	Next string `json:"next,omitempty"`
	Prev string `json:"prev,omitempty"`
}

// Structured data formats.
const (
	FormatJSONLD    = "json-ld"
	FormatMicrodata = "microdata"
	FormatRDFa      = "rdfa"
)

// StructuredBlock is one JSON-LD script, or one top-level microdata or
// RDFa item. Presence and parse errors only; no schema validation in v1
// (handoff section 15).
type StructuredBlock struct {
	Format     string   `json:"format"`
	Types      []string `json:"types,omitempty"`
	ParseOK    bool     `json:"parse_ok"`
	ParseError string   `json:"parse_error,omitempty"`
	Raw        string   `json:"raw,omitempty"` // JSON-LD text only
}
