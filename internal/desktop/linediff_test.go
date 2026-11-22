// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func changed(lines []SideLine) []int {
	var out []int
	for _, l := range lines {
		if l.Changed {
			out = append(out, l.No)
		}
	}
	return out
}

func TestCompareDocs(t *testing.T) {
	raw := "<head>\n  <title>Old</title>\n  <meta name=robots content=index>\n</head>\n<body>\n<div id=app></div>\n</body>"
	rendered := "<head>\n<title>New</title>\n<meta name=robots content=index>\n<link rel=canonical href=/x>\n</head>\n<body>\n<div id=app><h1>Hi</h1></div>\n</body>"
	l, r, reformatted, cut := compareDocs(raw, rendered)
	assert.False(t, reformatted)
	assert.False(t, cut)
	assert.Equal(t, []int{2, 6}, changed(l), "the old title and the empty app root are gone")
	assert.Equal(t, []int{2, 4, 7}, changed(r), "the new title, the canonical and the filled root are new")
	assert.Equal(t, "  <title>Old</title>", l[1].Text, "text is kept as written")
	assert.False(t, l[2].Changed, "indentation alone is not a change")

	// Identical documents: nothing changed. Empty ones: no lines.
	l, r, _, _ = compareDocs(raw, raw)
	assert.Empty(t, changed(l))
	assert.Empty(t, changed(r))
	l, r, _, _ = compareDocs("", "")
	assert.Empty(t, l)
	assert.Empty(t, r)
	_, r, _, _ = compareDocs("", "<p>x</p>")
	assert.Equal(t, []int{1}, changed(r))
}

func TestCompareBreaksMinifiedDocuments(t *testing.T) {
	long := "<html><head><title>T</title></head><body>" + strings.Repeat("<p>x</p>", 100) + "</body></html>"
	l, r, reformatted, _ := compareDocs(long, strings.Replace(long, "<title>T</title>", "<title>U</title>", 1))
	assert.True(t, reformatted)
	assert.Greater(t, len(l), 100)
	assert.Equal(t, []int{3}, changed(l))
	assert.Equal(t, []int{3}, changed(r))
}

func TestCompareVeryDifferentDocuments(t *testing.T) {
	var a, b []string
	for i := range 3000 {
		a = append(a, fmt.Sprintf("<p>a%d</p>", i))
		b = append(b, fmt.Sprintf("<p>b%d</p>", i))
	}
	a = append(a, "<p>shared</p>")
	b = append([]string{"<p>shared</p>"}, b...)
	l, r, _, _ := compareDocs(strings.Join(a, "\n"), strings.Join(b, "\n"))
	require.Len(t, l, 3001)
	assert.False(t, l[3000].Changed, "beyond the bounded search, a line the other side has is not marked")
	assert.False(t, r[0].Changed)
	assert.True(t, l[0].Changed)
}

func TestCompareCapsLines(t *testing.T) {
	doc := strings.Repeat("x\n", MaxDiffLines+10)
	l, _, _, cut := compareDocs(doc, "")
	assert.True(t, cut)
	assert.Len(t, l, MaxDiffLines)
}
