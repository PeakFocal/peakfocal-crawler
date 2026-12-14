// SPDX-License-Identifier: Apache-2.0

// Package export writes crawl data to files (handoff section 7, PRD E1
// and E2): CSV, NDJSON and XLSX of any view, with the view's filter, sort
// and fields.
// Rows stream from the crawl file through store.QueryEach, so an export of
// a million rows holds one row in memory at a time. Files are written to
// a temporary name and renamed into place, so a failed export never
// leaves half a file under the requested name.
package export

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Format is an export file format.
type Format string

// Formats.
const (
	CSV    Format = "csv"
	NDJSON Format = "ndjson"
)

// ErrExists is returned when the output exists and overwriting was not
// allowed.
var ErrExists = errors.New("output file exists")

// Result says what was written.
type Result struct {
	Path  string
	Rows  int64
	Bytes int64
}

// ToFile exports the rows req selects to path.
func ToFile(ctx context.Context, st *store.Store, req query.Request, f Format, path string, overwrite bool) (Result, error) {
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return Result{}, fmt.Errorf("export %s: %w", path, ErrExists)
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".export-*")
	if err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	defer os.Remove(tmp.Name())
	cw := &countWriter{w: tmp}
	n, err := Write(ctx, st, req, f, cw)
	if cerr := tmp.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return Result{}, fmt.Errorf("export %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	return Result{Path: path, Rows: n, Bytes: cw.n}, nil
}

// Write streams the rows req selects to w and returns the row count.
func Write(ctx context.Context, st *store.Store, req query.Request, f Format, w io.Writer) (int64, error) {
	bw := bufio.NewWriterSize(w, 64<<10)
	var n int64
	var err error
	switch f {
	case CSV:
		n, err = writeCSV(ctx, st, req, bw)
	case NDJSON:
		n, err = writeNDJSON(ctx, st, req, bw)
	case XLSX:
		n, err = writeXLSX(ctx, st, req, bw, maxSheetRows)
	default:
		return 0, fmt.Errorf("export: unknown format %q", f)
	}
	if err != nil {
		return n, err
	}
	if err := bw.Flush(); err != nil {
		return n, fmt.Errorf("export: %w", err)
	}
	return n, nil
}

func writeCSV(ctx context.Context, st *store.Store, req query.Request, w io.Writer) (int64, error) {
	cw := csv.NewWriter(w)
	var n int64
	err := st.QueryEach(ctx, req, func(cols []query.Column) error {
		names := make([]string, len(cols))
		for i, c := range cols {
			names[i] = c.Name
		}
		return cw.Write(names)
	}, func(row []any) error {
		rec := make([]string, len(row))
		for i, v := range row {
			rec[i] = CSVCell(v)
		}
		n++
		return cw.Write(rec)
	})
	if err != nil {
		return n, err
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return n, fmt.Errorf("export csv: %w", err)
	}
	return n, nil
}

// CSVCell formats one value for CSV: empty for NULL, true or false, the
// shortest decimal form of a number, and text as it is, except that text
// starting with =, +, -, @, a tab or a carriage return gets a leading
// apostrophe so spreadsheet programs do not run it as a formula (OWASP,
// https://community.owasp.org/attacks/CSV_Injection).
func CSVCell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		return strconv.FormatBool(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		if x != "" && strings.ContainsRune("=+-@\t\r", rune(x[0])) {
			if _, err := strconv.ParseFloat(x, 64); err != nil {
				return "'" + x
			}
		}
		return x
	default:
		return fmt.Sprint(x)
	}
}

func writeNDJSON(ctx context.Context, st *store.Store, req query.Request, w io.Writer) (int64, error) {
	var names []string
	var n int64
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	err := st.QueryEach(ctx, req, func(cols []query.Column) error {
		for _, c := range cols {
			names = append(names, c.Name)
		}
		return nil
	}, func(row []any) error {
		obj := make(orderedRow, len(row))
		for i, v := range row {
			obj[i] = kv{k: names[i], v: v}
		}
		n++
		return enc.Encode(obj)
	})
	return n, err
}

type kv struct {
	k string
	v any
}

// orderedRow encodes as a JSON object with keys in column order, so
// exports diff cleanly.
type orderedRow []kv

func (o orderedRow) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, e := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := marshal(e.k)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		v, err := marshal(e.v)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// marshal encodes v without escaping <, > and &, so URLs and HTML
// snippets stay readable.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
