// SPDX-License-Identifier: Apache-2.0

package export

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/xuri/excelize/v2"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// XLSX is the spreadsheet format (PRD E2). Rows stream into excelize's
// StreamWriter, which moves its buffer to a temporary file past 16 MB, so
// memory stays bounded. Text is always written as text cells, never as
// formulas, so a value starting with "=" cannot run in a spreadsheet
// program.
const XLSX Format = "xlsx"

// maxSheetRows is Excel's row limit per worksheet, header included; a
// longer export continues on another sheet.
const maxSheetRows = excelize.TotalRows

// writeXLSX streams the rows req selects into a workbook and writes it to
// w. rowLimit is the rows per sheet including the header (tests lower it).
func writeXLSX(ctx context.Context, st *store.Store, req query.Request, w io.Writer, rowLimit int) (int64, error) {
	f := excelize.NewFile()
	defer f.Close()
	base := string(req.View)
	if base == "" {
		base = string(query.ViewURLs)
	}
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return 0, fmt.Errorf("export xlsx: %w", err)
	}
	var (
		header []any
		sw     *excelize.StreamWriter
		sheets int
		row    int // next row number on the current sheet
		n      int64
	)
	newSheet := func() error {
		if sw != nil {
			if err := sw.Flush(); err != nil {
				return fmt.Errorf("export xlsx: %w", err)
			}
		}
		sheets++
		name := base
		if sheets == 1 {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return fmt.Errorf("export xlsx: %w", err)
			}
		} else {
			name = fmt.Sprintf("%s %d", base, sheets)
			if _, err := f.NewSheet(name); err != nil {
				return fmt.Errorf("export xlsx: %w", err)
			}
		}
		var err error
		if sw, err = f.NewStreamWriter(name); err != nil {
			return fmt.Errorf("export xlsx: %w", err)
		}
		if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
			return fmt.Errorf("export xlsx: %w", err)
		}
		if err := sw.SetRow("A1", header, excelize.RowOpts{StyleID: bold}); err != nil {
			return fmt.Errorf("export xlsx: %w", err)
		}
		row = 2
		return nil
	}
	err = st.QueryEach(ctx, req, func(cols []query.Column) error {
		for _, c := range cols {
			header = append(header, c.Name)
		}
		return newSheet()
	}, func(vals []any) error {
		if row > rowLimit {
			if err := newSheet(); err != nil {
				return err
			}
		}
		cells := make([]any, len(vals))
		for i, v := range vals {
			cells[i] = xlsxCell(v)
		}
		if err := sw.SetRow("A"+strconv.Itoa(row), cells); err != nil {
			return fmt.Errorf("export xlsx: %w", err)
		}
		row++
		n++
		return nil
	})
	if err != nil {
		return n, err
	}
	if err := sw.Flush(); err != nil {
		return n, fmt.Errorf("export xlsx: %w", err)
	}
	if err := f.Write(w); err != nil {
		return n, fmt.Errorf("export xlsx: %w", err)
	}
	return n, nil
}

// xlsxCell converts a value for a cell: NULL stays empty, and text longer
// than Excel's 32,767-character cell limit is cut.
func xlsxCell(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if r := []rune(x); len(r) > excelize.TotalCellChars {
			return string(r[:excelize.TotalCellChars-1]) + "…"
		}
		return x
	}
	return v
}
