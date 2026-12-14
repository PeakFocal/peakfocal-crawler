// SPDX-License-Identifier: Apache-2.0

package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	st, err := store.Create(ctx, filepath.Join(t.TempDir(), "x.peakfocal"), store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	var urls []store.NewURL
	for i, u := range []string{"http://h/b", "http://h/a?x=1&y=<2>", "http://h/c"} {
		urls = append(urls, store.NewURL{URL: u, Hash: int64(i + 1), Host: "h", IsInternal: true, DiscoveredVia: "list", State: store.StateQueued})
	}
	require.NoError(t, w.Exec(ctx, store.EnqueueURLs{URLs: urls}))
	title := "=SUM(A1)"
	code := 200
	require.NoError(t, w.Exec(ctx, store.Result{URLID: 1, State: store.StateDone, StatusCode: &code,
		Raw: &store.PageFieldsRow{Source: store.SourceRaw, Title: &title}}))
	require.NoError(t, w.Close())
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCSV(t *testing.T) {
	st := newStore(t)
	var buf bytes.Buffer
	n, err := Write(context.Background(), st, query.Request{View: query.ViewURLs, Fields: []string{"url", "status_code", "title", "is_internal"},
		Sort: []query.Sort{{Field: "url"}}}, CSV, &buf)
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
	recs, err := csv.NewReader(&buf).ReadAll()
	require.NoError(t, err)
	assert.Equal(t, [][]string{
		{"url", "status_code", "title", "is_internal"},
		{"http://h/a?x=1&y=<2>", "", "", "true"},
		{"http://h/b", "200", "'=SUM(A1)", "true"},
		{"http://h/c", "", "", "true"},
	}, recs)
}

func TestCSVCell(t *testing.T) {
	for in, want := range map[any]string{
		nil: "", true: "true", int64(-3): "-3", 1.5: "1.5", "plain": "plain", "=1+1": "'=1+1", "+x": "'+x",
		"-x": "'-x", "@cmd": "'@cmd", "\tx": "'\tx", "-12.5": "-12.5", "+3": "+3", "": "",
	} {
		assert.Equal(t, want, CSVCell(in), "%v", in)
	}
}

func TestNDJSON(t *testing.T) {
	st := newStore(t)
	var buf bytes.Buffer
	n, err := Write(context.Background(), st, query.Request{View: query.ViewURLs, Fields: []string{"url", "status_code", "indexable"},
		Sort: []query.Sort{{Field: "url", Desc: true}}}, NDJSON, &buf)
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 3)
	assert.Equal(t, `{"url":"http://h/c","status_code":null,"indexable":null}`, lines[0], "keys in field order")
	assert.Contains(t, lines[2], `"http://h/a?x=1&y=<2>"`, "no HTML escaping")
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &m))
	assert.InDelta(t, 200, m["status_code"], 0)
}

func TestToFile(t *testing.T) {
	st := newStore(t)
	path := filepath.Join(t.TempDir(), "sub", "urls.csv")
	res, err := ToFile(context.Background(), st, query.Request{View: query.ViewURLs}, CSV, path, false)
	require.NoError(t, err)
	assert.Equal(t, int64(3), res.Rows)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, res.Bytes, info.Size())
	_, err = ToFile(context.Background(), st, query.Request{View: query.ViewURLs}, CSV, path, false)
	assert.ErrorIs(t, err, ErrExists)
	_, err = ToFile(context.Background(), st, query.Request{View: query.ViewURLs}, NDJSON, path, true)
	require.NoError(t, err)
	_, err = ToFile(context.Background(), st, query.Request{View: "bogus"}, CSV, filepath.Join(t.TempDir(), "x.csv"), false)
	require.ErrorIs(t, err, query.ErrInvalid)
	entries, _ := os.ReadDir(filepath.Dir(path))
	assert.Len(t, entries, 1, "no temporary files left behind")
	_, err = Write(context.Background(), st, query.Request{View: query.ViewURLs}, "xml", &bytes.Buffer{})
	assert.Error(t, err)
}
