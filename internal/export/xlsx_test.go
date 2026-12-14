// SPDX-License-Identifier: Apache-2.0

package export

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
)

func TestXLSX(t *testing.T) {
	st := newStore(t)
	path := filepath.Join(t.TempDir(), "urls.xlsx")
	res, err := ToFile(context.Background(), st, query.Request{View: query.ViewURLs, Fields: []string{"url", "status_code", "title", "is_internal"},
		Sort: []query.Sort{{Field: "url"}}}, XLSX, path, false)
	require.NoError(t, err)
	assert.Equal(t, int64(3), res.Rows)

	f, err := excelize.OpenFile(path)
	require.NoError(t, err)
	defer f.Close()
	assert.Equal(t, []string{"urls"}, f.GetSheetList())
	rows, err := f.GetRows("urls")
	require.NoError(t, err)
	require.Len(t, rows, 4)
	assert.Equal(t, []string{"url", "status_code", "title", "is_internal"}, rows[0])
	assert.Equal(t, []string{"http://h/b", "200", "=SUM(A1)", "TRUE"}, rows[2])
	formula, err := f.GetCellFormula("urls", "C3")
	require.NoError(t, err)
	assert.Empty(t, formula, "text starting with = is stored as text, never as a formula")
	typ, err := f.GetCellType("urls", "B3")
	require.NoError(t, err)
	assert.NotEqual(t, excelize.CellTypeSharedString, typ, "numbers stay numbers")
	assert.Empty(t, rows[1][1], "NULL is an empty cell")
}

func TestXLSXSplitsSheets(t *testing.T) {
	st := newStore(t)
	var buf bytes.Buffer
	n, err := writeXLSX(context.Background(), st, query.Request{View: query.ViewURLs, Fields: []string{"url"},
		Sort: []query.Sort{{Field: "url"}}}, &buf, 3) // header + 2 rows per sheet
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
	f, err := excelize.OpenReader(&buf)
	require.NoError(t, err)
	defer f.Close()
	assert.Equal(t, []string{"urls", "urls 2"}, f.GetSheetList())
	second, err := f.GetRows("urls 2")
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"url"}, {"http://h/c"}}, second, "each sheet repeats the header")
}

func TestXLSXCell(t *testing.T) {
	assert.Nil(t, xlsxCell(nil))
	assert.Equal(t, int64(5), xlsxCell(int64(5)))
	long := strings.Repeat("x", excelize.TotalCellChars+10)
	got, _ := xlsxCell(long).(string)
	assert.Len(t, []rune(got), excelize.TotalCellChars)
}
