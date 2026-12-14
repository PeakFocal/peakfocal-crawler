// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// LLMsTxtSpec is the proposal llms.txt checks follow.
const LLMsTxtSpec = "https://llmstxt.org/"

// byteOrderMark may start an llms.txt file.
const byteOrderMark = string(rune(0xFEFF))

// LLMsLink is one entry of an llms.txt file list: "- [name](url): notes".
type LLMsLink struct {
	Section  string `json:"section"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Notes    string `json:"notes,omitempty"`
	Line     int    `json:"line"`
	Optional bool   `json:"optional,omitempty"`
}

// LLMsProblem is one way a file departs from the format.
type LLMsProblem struct {
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// LLMsDoc is a parsed llms.txt file.
type LLMsDoc struct {
	Title    string        `json:"title"`
	Summary  string        `json:"summary,omitempty"`
	Sections []string      `json:"sections,omitempty"`
	Links    []LLMsLink    `json:"links,omitempty"`
	Problems []LLMsProblem `json:"problems,omitempty"`
}

// WellFormed reports whether the file follows the format.
func (d LLMsDoc) WellFormed() bool { return len(d.Problems) == 0 }

var (
	// headingRE is an ATX heading; a closing run of # counts only after
	// white space (CommonMark), so "# C#" is the heading "C#".
	headingRE = regexp.MustCompile(`^(#{1,6})(?:[ \t]+(.*?))??(?:[ \t]+#+)?[ \t]*$`)
)

// ParseLLMsTxt checks an llms.txt file against the format at llmstxt.org:
// an optional byte-order mark, then an H1 with the site's name (the only
// required section), an optional blockquote summary, optional Markdown
// sections that are not headings, then zero or more H2 sections whose
// list items are "- [name](url)" links, optionally followed by ": notes".
// The section named "Optional" holds links an agent may skip. base
// resolves relative links. contentType is the response's media type; a
// file served as HTML is reported, since that usually means an error
// page.
func ParseLLMsTxt(body string, base *url.URL, contentType string) LLMsDoc {
	var d LLMsDoc
	add := func(line int, format string, args ...any) {
		d.Problems = append(d.Problems, LLMsProblem{Line: line, Message: fmt.Sprintf(format, args...)})
	}
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if mt == "text/html" || mt == "application/xhtml+xml" {
		add(0, "served as %s, not as a text or Markdown file", mt)
	}
	body = strings.TrimPrefix(body, byteOrderMark)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	section := ""
	sawH1, inFence, reportedText := false, false, false
	for i, raw := range lines {
		n := i + 1
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		if m := headingRE.FindStringSubmatch(trimmed); m != nil {
			level, text := len(m[1]), m[2]
			switch {
			case level == 1 && !sawH1:
				sawH1, d.Title = true, text
				if text == "" {
					add(n, "the H1 title is empty")
				}
			case level == 1:
				add(n, "a second H1 heading; the format has one H1, the site's name")
			case !sawH1:
				add(n, "a heading before the H1 title")
			case level == 2:
				section = text
				d.Sections = append(d.Sections, text)
			default:
				add(n, "an H%d heading; after the title the format uses H2 headings for file lists only", level)
			}
			continue
		}
		if !sawH1 {
			if !reportedText {
				add(n, "text before the H1 title; the file must start with an H1 naming the site")
				reportedText = true
			}
			continue
		}
		if section == "" {
			if strings.HasPrefix(trimmed, ">") && d.Summary == "" {
				d.Summary = strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			}
			continue
		}
		if len(trimmed) < 2 || !strings.ContainsRune("-*+", rune(trimmed[0])) || (trimmed[1] != ' ' && trimmed[1] != '\t') {
			add(n, "text in the %q file list that is not a list item", section)
			continue
		}
		title, dest, notes, ok := parseLinkItem(trimmed[2:])
		if !ok {
			add(n, "a list item that is not a link of the form - [name](url): notes")
			continue
		}
		link := LLMsLink{Section: section, Title: title, Notes: notes, Line: n, Optional: strings.EqualFold(section, "Optional")}
		u, err := url.Parse(dest)
		if err != nil || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
			add(n, "the link %q is not an http or https URL", dest)
			continue
		}
		if base != nil {
			u = base.ResolveReference(u)
		}
		if !u.IsAbs() {
			add(n, "the link %q is relative and cannot be resolved", dest)
			continue
		}
		u.Fragment = ""
		link.URL = u.String()
		if strings.TrimSpace(link.Title) == "" {
			add(n, "a link with an empty name")
		}
		d.Links = append(d.Links, link)
	}
	if !sawH1 {
		add(0, "no H1 title; the H1 naming the site is the only required section")
	}
	return d
}

// parseLinkItem reads "[name](destination)" and an optional ": notes"
// after a list marker, as CommonMark inline links are written: the name
// may contain escaped brackets, the destination is either <...> or a run
// without spaces whose parentheses balance.
func parseLinkItem(s string) (title, dest, notes string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") {
		return "", "", "", false
	}
	i := 1
	var t strings.Builder
	depth := 0
	for ; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			i++
			t.WriteByte(s[i])
			continue
		}
		if c == ']' && depth == 0 {
			break
		}
		switch c {
		case '[':
			depth++
		case ']':
			depth--
		}
		t.WriteByte(c)
	}
	if i+1 >= len(s) || s[i+1] != '(' {
		return "", "", "", false
	}
	i += 2
	if i < len(s) && s[i] == '<' {
		end := strings.IndexByte(s[i:], '>')
		if end < 0 {
			return "", "", "", false
		}
		dest = s[i+1 : i+end]
		i += end + 1
	} else {
		start, depth := i, 0
		for ; i < len(s); i++ {
			c := s[i]
			if c == ' ' || c == '\t' || (c == ')' && depth == 0) {
				break
			}
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		dest = s[start:i]
	}
	if i >= len(s) || s[i] != ')' || dest == "" {
		return "", "", "", false
	}
	rest := strings.TrimSpace(s[i+1:])
	switch {
	case rest == "":
	case strings.HasPrefix(rest, ":"):
		notes = strings.TrimSpace(rest[1:])
	default:
		return "", "", "", false
	}
	return t.String(), dest, notes, true
}

// isASCIIPunct reports the characters CommonMark lets a backslash escape.
func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// DraftPage is a page offered to the llms.txt generator.
type DraftPage struct {
	URL         string
	Title       string
	Description string
	Depth       int
}

// DraftSite describes the site for the generator's header.
type DraftSite struct {
	Name    string
	Summary string
	// CrawledOn is the crawl date (YYYY-MM-DD) noted in the draft.
	CrawledOn string
	Origin    string
}

// Draft is a generated llms.txt.
type Draft struct {
	Text string `json:"text"`
	// Links is how many pages were listed, Omitted how many were left out
	// by the cap.
	Links   int `json:"links"`
	Omitted int `json:"omitted"`
}

// GenerateLLMsTxt writes a draft llms.txt from crawled pages, in the
// llmstxt.org format: the site name as H1, its description as the
// blockquote, a note that the file is a draft, then one H2 section per
// first path segment (pages at the root under "Pages"), each listing
// "- [title](url): description". Pages are taken in order of depth, then
// URL, up to maxLinks (0 for no cap); the output is deterministic for the
// same pages.
func GenerateLLMsTxt(site DraftSite, pages []DraftPage, maxLinks int) Draft {
	sorted := append([]DraftPage(nil), pages...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Depth != sorted[j].Depth {
			return sorted[i].Depth < sorted[j].Depth
		}
		return sorted[i].URL < sorted[j].URL
	})
	d := Draft{}
	if maxLinks > 0 && len(sorted) > maxLinks {
		d.Omitted = len(sorted) - maxLinks
		sorted = sorted[:maxLinks]
	}
	d.Links = len(sorted)
	groups := map[string][]DraftPage{}
	for _, p := range sorted {
		s := sectionOf(p.URL)
		groups[s] = append(groups[s], p)
	}
	names := make([]string, 0, len(groups))
	for s := range groups {
		if s != rootSection {
			names = append(names, s)
		}
	}
	sort.Strings(names)
	if _, ok := groups[rootSection]; ok {
		names = append([]string{rootSection}, names...)
	}
	var b strings.Builder
	name := oneLine(site.Name)
	if name == "" {
		name = site.Origin
	}
	b.WriteString("# " + name + "\n\n")
	if s := oneLine(site.Summary); s != "" {
		b.WriteString("> " + s + "\n\n")
	}
	on := ""
	if site.CrawledOn != "" {
		on = " on " + site.CrawledOn
	}
	fmt.Fprintf(&b, "Draft generated by %s from a crawl of %s%s. Review the sections, titles and notes before publishing.\n",
		brand.ProductName, site.Origin, on)
	for _, s := range names {
		b.WriteString("\n## " + s + "\n\n")
		for _, p := range groups[s] {
			title := oneLine(p.Title)
			if title == "" {
				title = p.URL
			}
			b.WriteString("- [" + escapeLinkText(title) + "](" + escapeURL(p.URL) + ")")
			if desc := oneLine(p.Description); desc != "" {
				b.WriteString(": " + desc)
			}
			b.WriteString("\n")
		}
	}
	d.Text = b.String()
	return d
}

const rootSection = "Pages"

// sectionOf names a page's section after its first path segment.
func sectionOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return rootSection
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 2 || segs[0] == "" {
		return rootSection
	}
	words := strings.FieldsFunc(segs[0], func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	if len(words) == 0 {
		return rootSection
	}
	return strings.Join(words, " ")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func escapeLinkText(s string) string {
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]").Replace(s)
}

func escapeURL(s string) string {
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(s)
}
