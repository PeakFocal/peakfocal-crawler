// SPDX-License-Identifier: Apache-2.0

// Package markdown extracts the main content of a page and converts it to
// Markdown (handoff section 9). Main-content extraction uses
// codeberg.org/readeck/go-readability/v2 (ADR 0018); conversion uses
// github.com/JohannesKaufmann/html-to-markdown/v2 (ADR 0017).
//
// Phase 0 ships the library wiring and a smoke test; Phase 3 adds the
// low-confidence heuristics, token estimates and parity checks.
package markdown

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
)

// Method names recorded with every extraction (handoff section 9: record
// the extraction method and its version).
const (
	MethodReadability = "readability"
	// ExtractorVersion is the pinned extractor and converter versions.
	ExtractorVersion = "go-readability/v2.1.3+html-to-markdown/v2.5.2"
)

// Result is the Markdown of a page's main content.
type Result struct {
	Title    string
	Markdown string
	Method   string
	Version  string
	// LowConfidence is set when extraction looks unreliable. Phase 0 sets it
	// only when no main content was found.
	LowConfidence bool
}

// Extract finds the main content of an HTML document and converts it to
// Markdown. pageURL resolves relative links.
func Extract(ctx context.Context, r io.Reader, pageURL *url.URL) (Result, error) {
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
	res.LowConfidence = strings.TrimSpace(md) == ""
	return res, nil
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
