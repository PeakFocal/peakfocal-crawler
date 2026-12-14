// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func TestFolders(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	require.NoError(t, w.Exec(ctx, rawExec{sql: `INSERT INTO urls(url, url_hash, host, is_internal, state, depth, status_code, content_type, indexable) VALUES
		('https://a.test/', 1, 'a.test', 1, 'done', 0, 200, 'text/html', 1),
		('https://a.test/about', 2, 'a.test', 1, 'done', 1, 200, 'text/html', 1),
		('https://a.test/?q=x/y', 3, 'a.test', 1, 'done', 1, 200, 'text/html', 0),
		('https://a.test/blog/', 4, 'a.test', 1, 'done', 1, 200, 'text/html', 1),
		('https://a.test/blog/one', 5, 'a.test', 1, 'done', 2, 404, 'text/html', 0),
		('https://a.test/blog/two', 6, 'a.test', 1, 'done', 2, 200, 'text/html', 1),
		('https://a.test/blog/2026/three', 7, 'a.test', 1, 'done', 3, 200, 'text/html', 1),
		('https://a.test/img/x.png', 8, 'a.test', 1, 'done', 2, 200, 'image/png', NULL),
		('https://a.test/img/big.png', 13, 'a.test', 1, 'done', 2, 200, 'image/png', NULL),
		('https://a.test/img/gone.png', 14, 'a.test', 1, 'failed', 2, NULL, NULL, NULL),
		('https://a.test/queued', 9, 'a.test', 1, 'queued', 1, NULL, NULL, NULL),
		('https://b.test/', 10, 'b.test', 1, 'done', 1, 200, 'text/html', 1),
		('https://ext.test/', 11, 'ext.test', 0, 'done', 1, 200, 'text/html', 1),
		('https://a.testing/x', 12, 'a.testing', 1, 'done', 1, 200, 'text/html', 1)`}))
	require.NoError(t, w.Exec(ctx, rawExec{sql: `UPDATE urls SET error = CASE url_hash WHEN 13 THEN 'response exceeded the size limit' ELSE 'connection refused' END
		WHERE url_hash IN (13, 14)`}))

	root, total, err := s.Folders(ctx, "", 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total, "two origins and a third host; external URLs are left out")
	assert.Equal(t, "https://a.test/", root[0].Path)
	assert.Equal(t, int64(11), root[0].URLs)

	a, total, err := s.Folders(ctx, "https://a.test/", 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	byPath := map[string]Folder{}
	for _, f := range a {
		byPath[f.Path] = f
	}
	leaf := byPath["https://a.test/"]
	assert.True(t, leaf.Leaf)
	assert.Equal(t, int64(4), leaf.URLs, "the root, /about, the query URL (a slash in the query is not a folder) and the queued URL")
	assert.Equal(t, int64(3), leaf.HTML)
	assert.Equal(t, int64(1), leaf.NotIndexable)
	blog := byPath["https://a.test/blog/"]
	assert.Equal(t, int64(4), blog.URLs)
	assert.Equal(t, int64(1), blog.Errors)
	assert.Equal(t, int64(1), blog.MinDepth)
	assert.Equal(t, int64(3), blog.MaxDepth)
	assert.Equal(t, "https://a.test/", a[0].Path, "largest first (a tie of 4), then by path")
	assert.Equal(t, "https://a.test/img/", a[2].Path)
	img := byPath["https://a.test/img/"]
	assert.Equal(t, int64(3), img.URLs)
	assert.Equal(t, int64(1), img.Errors, "a 200 with a note is not an error; a fetch that failed is")

	sub, _, err := s.Folders(ctx, "https://a.test/blog/", 0, 10)
	require.NoError(t, err)
	got := map[string]int64{}
	for _, f := range sub {
		got[f.Path] = f.URLs
	}
	assert.Equal(t, map[string]int64{"https://a.test/blog/": 3, "https://a.test/blog/2026/": 1}, got)

	win, total, err := s.Folders(ctx, "https://a.test/", 1, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, win, 1)
	past, total, err := s.Folders(ctx, "https://a.test/", 10, 5)
	require.NoError(t, err)
	assert.Empty(t, past)
	assert.Equal(t, int64(-1), total)

	_, _, err = s.Folders(ctx, "https://a.test", 0, 5)
	assert.ErrorIs(t, err, query.ErrInvalid)
	_, _, err = s.Folders(ctx, "", 0, 0)
	assert.ErrorIs(t, err, query.ErrInvalid)
}
