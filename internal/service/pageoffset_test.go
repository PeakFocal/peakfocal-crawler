// SPDX-License-Identifier: Apache-2.0

package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPageOffsetAndFindingsMarkdown pages through raw HTML by byte offset
// and exports the findings as Markdown.
func TestPageOffsetAndFindingsMarkdown(t *testing.T) {
	site := fixtureSite(t)
	l := newLocal(t)
	ctx := t.Context()
	c := goldenConfig(site)
	c.Limits.MaxDepth = 1
	c.Store.RawHTML = true
	id, err := l.Start(ctx, StartRequest{Config: c})
	require.NoError(t, err)
	st := waitDone(t, l, id)
	require.Equal(t, StateComplete, st.State, st.Error)

	full, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/", Representation: RepRaw})
	require.NoError(t, err)
	require.False(t, full.Truncated)
	require.Equal(t, len(full.Content), full.TotalBytes)
	var b strings.Builder
	off := 0
	for {
		v, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/", Representation: RepRaw, MaxBytes: 97, Offset: off})
		require.NoError(t, err)
		require.Equal(t, off, v.Offset)
		require.LessOrEqual(t, len(v.Content), 97)
		b.WriteString(v.Content)
		if !v.Truncated {
			break
		}
		off = v.Offset + len(v.Content)
	}
	assert.Equal(t, full.Content, b.String(), "pages join into the whole document")
	past, err := l.Page(ctx, id, PageRequest{URL: site.URL + "/", Representation: RepRaw, Offset: 1 << 30})
	require.NoError(t, err)
	assert.Empty(t, past.Content)
	assert.False(t, past.Truncated)
	_, err = l.Page(ctx, id, PageRequest{URL: site.URL + "/", Representation: RepRaw, Offset: -1})
	require.ErrorIs(t, err, ErrInvalid)

	out := filepath.Join(t.TempDir(), "findings.md")
	res, err := l.Export(ctx, id, ExportRequest{Format: ExportFindingsMarkdown, Path: out})
	require.NoError(t, err)
	assert.Equal(t, st.Counters.Findings, res.Items)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(data), "# Findings: "))
	assert.Contains(t, string(data), "**Why:**")
	assert.NotContains(t, string(data), "--urls", "the CLI hint is left out of the export")
	_, err = l.Export(ctx, id, ExportRequest{Format: ExportFindingsMarkdown, Path: out})
	require.ErrorIs(t, err, ErrInvalid, "an existing file needs overwrite")
	_, err = l.Export(ctx, id, ExportRequest{Format: ExportFindingsMarkdown})
	require.ErrorIs(t, err, ErrInvalid, "a path is required")
}
