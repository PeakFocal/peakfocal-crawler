// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cnu/sitewise/internal/markdown"
	"github.com/cnu/sitewise/internal/parse"
)

func bigPage(n int) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><title>Big</title></head><body><main><h1>Big</h1>")
	p := "<p>" + strings.Repeat("word ", 200) + "</p>\n"
	for b.Len() < n {
		b.WriteString(p)
	}
	b.WriteString("</main></body></html>")
	return []byte(b.String())
}

// TestExtractSizeLimits checks that a document over the extraction limit
// is not extracted and says why, and that large documents take turns.
func TestExtractSizeLimits(t *testing.T) {
	e := &Engine{bigDoc: make(chan struct{}, 1)}
	u, _ := url.Parse("https://site.test/big")
	page := &parse.PageData{}
	ctx := context.Background()

	small := bigPage(64 << 10)
	m, err := e.extract(ctx, small, u, page)
	require.NoError(t, err)
	assert.NotEmpty(t, m.Markdown, "a normal page is extracted")
	assert.Greater(t, m.Words, 1000)

	huge := bigPage(markdown.MaxExtractBytes + 1)
	m, err = e.extract(ctx, huge, u, page)
	require.NoError(t, err)
	assert.Empty(t, m.Markdown)
	assert.True(t, m.LowConfidence)
	require.Len(t, m.Warnings, 1)
	assert.Contains(t, m.Warnings[0], "not extracted")

}

// TestLargeDocumentsTakeTurns checks that documents over LargeDocBytes
// are processed one at a time and smaller ones never wait.
func TestLargeDocumentsTakeTurns(t *testing.T) {
	e := &Engine{bigDoc: make(chan struct{}, 1)}
	ctx := context.Background()
	release, err := e.largeTurn(ctx, markdown.LargeDocBytes+1)
	require.NoError(t, err)
	done := make(chan func(), 1)
	go func() {
		r, err := e.largeTurn(ctx, markdown.LargeDocBytes+1)
		assert.NoError(t, err)
		done <- r
	}()
	select {
	case <-done:
		t.Fatal("a large document did not wait its turn")
	case <-time.After(100 * time.Millisecond):
	}
	small, err := e.largeTurn(ctx, markdown.LargeDocBytes)
	require.NoError(t, err, "a small document never waits")
	small()
	release()
	(<-done)()

	_, _ = e.largeTurn(ctx, markdown.LargeDocBytes+1)
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	_, err = e.largeTurn(cctx, markdown.LargeDocBytes+1)
	require.ErrorIs(t, err, context.Canceled)
	// Extraction of a large document takes its turn too, and gives the
	// slot back.
	u, _ := url.Parse("https://site.test/big")
	_, err = e.extract(cctx, bigPage(markdown.LargeDocBytes+1), u, &parse.PageData{})
	require.ErrorIs(t, err, context.Canceled, "the slot is still taken")
	<-e.bigDoc
	_, err = e.extract(ctx, bigPage(markdown.LargeDocBytes+1), u, &parse.PageData{})
	require.NoError(t, err)
	select {
	case e.bigDoc <- struct{}{}:
		<-e.bigDoc
	default:
		t.Fatal("extraction kept the slot")
	}
}
