// SPDX-License-Identifier: Apache-2.0

// Package markdown extracts the main content of a page and converts it to
// Markdown (handoff section 9). Main-content extraction uses
// codeberg.org/readeck/go-readability/v2 (ADR 0018); conversion uses
// github.com/JohannesKaufmann/html-to-markdown/v2 (ADR 0017).
//
// Besides the extraction itself the package holds the deterministic
// helpers the agent-native checks need: a low-confidence verdict with its
// reasons, token estimates (EstimateTokens, a documented heuristic, never
// a real tokenizer count), the visible text of an HTML document, where
// the main content starts in the raw HTML (MainStart) and the parity of a
// site-served Markdown file with the extracted main content (Parity).
package markdown

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"golang.org/x/net/html"
)

// Method names recorded with every extraction (handoff section 9: record
// the extraction method and its version).
const (
	MethodReadability = "readability"
	// ExtractorVersion is the pinned extractor and converter versions.
	ExtractorVersion = "go-readability/v2.1.3+html-to-markdown/v2.5.2"
)

// Low-confidence thresholds. They are this tool's defaults, chosen so a
// flag means "look at this page", not published values.
const (
	// MinWords: main content shorter than this is flagged.
	MinWords = 50
	// MinShare: main content under this share of the page's visible words
	// is flagged when the page has at least MinShareWords words.
	MinShare      = 0.25
	MinShareWords = 200
	// MinHeadings: a page with at least this many H2 to H6 headings whose
	// extraction kept none is flagged.
	MinHeadings = 3
)

// Size limits of main-content extraction. Readability and the Markdown
// converter each build a tree of the whole document, about ten times its
// size in memory (a 20 MB page held some 170 MB, measured in Phase 5b):
// larger documents are not extracted, and documents over LargeDocBytes
// are extracted one at a time by the crawler. These are this tool's
// limits, not published values; 4 MB is far above the HTML size of
// almost every web page.
const (
	MaxExtractBytes = 4 << 20
	LargeDocBytes   = 1 << 20
)

// TooLarge returns the warning for a document over MaxExtractBytes, or
// "" when it can be extracted.
func TooLarge(n int) string {
	if n <= MaxExtractBytes {
		return ""
	}
	return fmt.Sprintf("not extracted: the document is %.1f MB, over the %d MB limit of main-content extraction", float64(n)/(1<<20), MaxExtractBytes>>20)
}

// Result is the Markdown of a page's main content.
type Result struct {
	Title    string
	Markdown string
	Method   string
	Version  string
	// Text is the main content as plain text, Words its word count.
	Text  string
	Words int
	// LowConfidence is set when extraction looks unreliable; Warnings
	// says why.
	LowConfidence bool
	Warnings      []string
}

// Hints describe the whole page, so the extraction can be judged against
// it. Zero values skip the checks that need them.
type Hints struct {
	// PageWords is the visible word count of the page.
	PageWords int
	// PageHeadings is the number of H2 to H6 headings on the page.
	PageHeadings int
}

// Extract finds the main content of an HTML document and converts it to
// Markdown. pageURL resolves relative links.
func Extract(ctx context.Context, r io.Reader, pageURL *url.URL) (Result, error) {
	return ExtractWith(ctx, r, pageURL, Hints{})
}

// ExtractWith is Extract with hints about the page for the low-confidence
// checks.
func ExtractWith(ctx context.Context, r io.Reader, pageURL *url.URL, hints Hints) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, fmt.Errorf("extract markdown: %w", err)
	}
	parser := readability.NewParser()
	article, err := parser.Parse(r, pageURL)
	if err != nil {
		return Result{}, fmt.Errorf("extract main content: %w", err)
	}
	res := Result{Title: article.Title(), Method: MethodReadability, Version: ExtractorVersion}
	if article.Node == nil {
		res.LowConfidence = true
		res.Warnings = []string{"no main content was found"}
		return res, nil
	}
	var buf bytes.Buffer
	if err := article.RenderHTML(&buf); err != nil {
		return Result{}, fmt.Errorf("render main content: %w", err)
	}
	md, err := Convert(ctx, buf.String())
	if err != nil {
		return Result{}, err
	}
	res.Markdown = md
	var text bytes.Buffer
	if err := article.RenderText(&text); err != nil {
		return Result{}, fmt.Errorf("render main content text: %w", err)
	}
	res.Text = strings.Join(strings.Fields(text.String()), " ")
	res.Words = len(strings.Fields(res.Text))
	res.Warnings = judge(res, hints)
	res.LowConfidence = len(res.Warnings) > 0
	return res, nil
}

// judge lists the reasons an extraction looks unreliable.
func judge(res Result, hints Hints) []string {
	var w []string
	if strings.TrimSpace(res.Markdown) == "" {
		return []string{"no main content was found"}
	}
	if res.Words < MinWords {
		w = append(w, "the main content has "+strconv.Itoa(res.Words)+" words, under "+strconv.Itoa(MinWords))
	}
	if hints.PageWords >= MinShareWords && float64(res.Words) < MinShare*float64(hints.PageWords) {
		w = append(w, fmt.Sprintf("the main content holds %d of the page's %d words (under %d%%)", res.Words, hints.PageWords,
			int(MinShare*100)))
	}
	if hints.PageHeadings >= MinHeadings && len(Headings(res.Markdown)) == 0 {
		w = append(w, fmt.Sprintf("the page has %d section headings and the extraction kept none", hints.PageHeadings))
	}
	return w
}

// Convert turns an HTML fragment into Markdown.
func Convert(ctx context.Context, html string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("convert markdown: %w", err)
	}
	md, err := htmltomarkdown.ConvertString(html)
	if err != nil {
		return "", fmt.Errorf("convert markdown: %w", err)
	}
	return strings.TrimSpace(md), nil
}

// skipText lists elements whose text is not visible page text.
func skipText(tag string) bool {
	switch tag {
	case "script", "style", "noscript", "template", "title", "svg", "iframe", "object":
		return true
	}
	return false
}

// rawText lists the elements whose content the tokenizer reads as raw
// text even when the start tag is written self-closing.
func rawText(tag string) bool {
	switch tag {
	case "script", "style", "title", "iframe", "noscript", "noembed", "noframes", "xmp", "textarea":
		return true
	}
	return false
}

// inHead lists the elements that may appear in <head>; any other start
// tag ends the head even when </head> is omitted, which HTML allows.
func inHead(tag string) bool {
	switch tag {
	case "head", "title", "meta", "link", "style", "script", "base", "noscript", "template":
		return true
	}
	return false
}

// textRun is one visible text token of a document and its byte offset.
type textRun struct {
	offset int
	text   string // whitespace collapsed
}

// visibleRuns tokenises an HTML document and returns its visible text
// runs (text outside script, style, head and similar elements).
func visibleRuns(doc []byte) []textRun {
	z := html.NewTokenizer(bytes.NewReader(doc))
	var runs []textRun
	skip := 0
	head := false
	offset := 0
	for {
		tt := z.Next()
		raw := len(z.Raw())
		switch tt {
		case html.ErrorToken:
			return runs
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			switch {
			case tag == "head":
				head = true
			case head && !inHead(tag):
				head = false
			}
			// A self-closing raw-text element (<script/>) still makes
			// the tokenizer read raw text up to its end tag.
			if skipText(tag) && (tt == html.StartTagToken || rawText(tag)) {
				skip++
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "head" {
				head = false
			}
			if skipText(tag) && skip > 0 {
				skip--
			}
		case html.TextToken:
			if skip == 0 && !head {
				if t := strings.Join(strings.Fields(string(z.Text())), " "); t != "" {
					runs = append(runs, textRun{offset: offset, text: t})
				}
			}
		}
		offset += raw
	}
}

// VisibleText returns the visible text of an HTML document, runs joined by
// single spaces.
func VisibleText(doc []byte) string {
	runs := visibleRuns(doc)
	parts := make([]string, len(runs))
	for i, r := range runs {
		parts[i] = r.text
	}
	return strings.Join(parts, " ")
}

// MainStart finds where the main content's text begins in a raw HTML
// document: the byte offset of the first visible text run from which the
// document's text continues exactly as mainText starts (whitespace
// collapsed, at least the first 40 characters or all of mainText when it
// is shorter). ok is false when the start cannot be located, for example
// when the extraction reordered or rewrote the text.
func MainStart(doc []byte, mainText string) (offset int, ok bool) {
	want := strings.Join(strings.Fields(mainText), " ")
	if want == "" {
		return 0, false
	}
	if len(want) > 40 {
		want = want[:40]
	}
	runs := visibleRuns(doc)
	for i := range runs {
		if !strings.HasPrefix(want, firstWord(runs[i].text)) {
			continue
		}
		var b strings.Builder
		for j := i; j < len(runs) && b.Len() < len(want); j++ {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(runs[j].text)
		}
		if strings.HasPrefix(b.String(), want) {
			return runs[i].offset, true
		}
	}
	return 0, false
}

func firstWord(s string) string {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i]
	}
	return s
}
