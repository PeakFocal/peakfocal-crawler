// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEstimateTokens(t *testing.T) {
	assert.Equal(t, int64(0), EstimateTokens(""))
	assert.Equal(t, int64(1), EstimateTokens("abc"))
	assert.Equal(t, int64(1), EstimateTokens("abcd"))
	assert.Equal(t, int64(2), EstimateTokens("abcde"))
	assert.Equal(t, int64(1), EstimateTokens("héll"), "code points, not bytes")
	assert.Equal(t, EstimateTokens("hello world"), EstimateTokensBytes([]byte("hello world")))
	assert.Contains(t, TokenHeuristic, "estimate")
}

func TestVisibleText(t *testing.T) {
	doc := []byte(`<html><head><title>T</title><style>p{}</style></head><body><nav>Home  About</nav>
<script>var x = "hidden";</script><p>Hello <b>world</b></p><noscript>no</noscript></body></html>`)
	assert.Equal(t, "Home About Hello world", VisibleText(doc))
	// Optional end tags (a minifier's output): </head> and <body> omitted.
	assert.Equal(t, "Hello world", VisibleText([]byte(`<html><head><title>T</title><meta charset=utf-8><p>Hello <b>world</b></p>`)))
	assert.Equal(t, "Hi", VisibleText([]byte(`<head><title>T</title><body><p>Hi`)))
	assert.Equal(t, "Hi", VisibleText([]byte(`<title>T</title><p>Hi</p>`)))
	assert.Equal(t, "Hi", VisibleText([]byte(`<body><script src="a.js"/>var hidden = 1;</script><p>Hi</p>`)), "self-closing raw-text tags")
}

func TestMainStart(t *testing.T) {
	doc := []byte(`<html><head><title>Lemon cake</title></head><body><nav><a href="/">Home</a> <a href="/shop">Shop</a></nav>
<article><h1>Lemon cake</h1><p>Lemon cake is a simple bake that rewards patience.</p></article></body></html>`)
	off, ok := MainStart(doc, "Lemon cake Lemon cake is a simple bake that rewards patience.")
	require.True(t, ok)
	assert.Equal(t, "<h1>Lemon cake</h1>", string(doc[off-len("<h1>"):off+len("Lemon cake</h1>")]),
		"the start is the H1 in the body, not the title in the head")
	assert.Greater(t, off, strings.Index(string(doc), "Shop"), "navigation comes before the main content")

	_, ok = MainStart(doc, "Text that is not on the page at all")
	assert.False(t, ok)
	_, ok = MainStart(doc, "")
	assert.False(t, ok)
}

func TestLowConfidenceReasons(t *testing.T) {
	u, err := url.Parse("http://127.0.0.1/recipes/lemon-cake")
	require.NoError(t, err)
	res, err := ExtractWith(context.Background(), strings.NewReader(article), u, Hints{PageWords: 5000, PageHeadings: 1})
	require.NoError(t, err)
	assert.True(t, res.LowConfidence)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "of the page's 5000 words")
	assert.Positive(t, res.Words)
	assert.Contains(t, res.Text, "Lemon cake is a simple bake")

	short := `<html><body><article><h1>Hi</h1><p>Just a few words here, not many at all really.</p></article></body></html>`
	res, err = ExtractWith(context.Background(), strings.NewReader(short), u, Hints{PageHeadings: 4})
	require.NoError(t, err)
	assert.True(t, res.LowConfidence)
	joined := strings.Join(res.Warnings, "; ")
	assert.Contains(t, joined, "under 50")

	res, err = ExtractWith(context.Background(), strings.NewReader(article), u, Hints{PageWords: 120, PageHeadings: 1})
	require.NoError(t, err)
	assert.False(t, res.LowConfidence, "a page whose main content is most of its text")
	assert.Empty(t, res.Warnings)
}

func TestHeadings(t *testing.T) {
	md := "# One\n\ntext\n\n```\n# not a heading\n```\n\n## Two ##\n    #### Indented code is not a heading\n"
	assert.Equal(t, []string{"One", "Two"}, Headings(md))
	assert.Equal(t, []string{"C#", "F# notes"}, Headings("# C#\n\n## F# notes ##\n"), "a closing # run needs a space before it")
	assert.Equal(t, []string{"Two"}, Headings("## Two ##\r\n"), "CRLF line ends")
}

func TestParity(t *testing.T) {
	main := "# Markdown negotiation\n\nThis page is also served as Markdown.\n\n## Details\n\nThe HTML version and this Markdown version carry the same main content."
	same := Parity(main+"\n\nAn extra closing line the HTML lacks.", main)
	require.True(t, same.Compared)
	assert.InDelta(t, 1.0, same.Coverage, 1e-9)
	assert.Empty(t, same.Missing)

	fragment := Parity("# Markdown negotiation\n\nOnly a fragment of the HTML content.\n", main)
	require.True(t, fragment.Compared)
	assert.Less(t, fragment.Coverage, 0.3)
	assert.Equal(t, []string{"Details"}, fragment.Missing)

	linked := Parity("# Markdown negotiation\n\n[This page](http://x/) is also served as **Markdown**.\n\nDetails: the HTML version and "+
		"this Markdown version carry the same main content.", main)
	assert.InDelta(t, 1.0, linked.Coverage, 1e-9, "link targets and emphasis do not count")
	assert.Empty(t, linked.Missing, "a heading present as a phrase is not missing")

	empty := Parity("", main)
	assert.False(t, empty.Compared)
	assert.NotEmpty(t, empty.Note)
	assert.False(t, Parity("x", "").Compared)
	short := Parity("hello there", "hello world")
	assert.InDelta(t, 0.5, short.Coverage, 1e-9, "single words when there are fewer than three")
}

func TestWords(t *testing.T) {
	assert.Equal(t, []string{"see", "the", "docs", "and", "logo", "now"}, Words("See [the docs](https://x/y) and ![logo](a.png) <https://z/> now"))
}
