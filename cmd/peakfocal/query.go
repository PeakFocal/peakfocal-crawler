// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// queryFlags select rows from a view, shared by query and export.
type queryFlags struct {
	view    string
	filters []string
	sorts   []string
	fields  string
}

func (q *queryFlags) register(cmd *cobra.Command) {
	views := make([]string, 0, len(query.Views()))
	for _, v := range query.Views() {
		views = append(views, string(v))
	}
	fl := cmd.Flags()
	fl.StringVar(&q.view, "view", string(query.ViewURLs), "view: "+strings.Join(views, ", "))
	fl.StringArrayVar(&q.filters, "filter", nil, "condition, e.g. status_code>=400, title~widget, url^=https://a/, canonical:null (repeatable; all must hold)")
	fl.StringArrayVar(&q.sorts, "sort", nil, "sort key, e.g. url or -status_code for descending (repeatable)")
	fl.StringVar(&q.fields, "fields", "", "comma-separated fields (default: the view's default fields)")
}

func (q *queryFlags) request() (query.Request, error) {
	req := query.Request{View: query.View(q.view)}
	for _, f := range q.filters {
		c, err := query.ParseCond(f)
		if err != nil {
			return req, usageError{err}
		}
		req.Filter.Conds = append(req.Filter.Conds, c)
	}
	for _, s := range q.sorts {
		for _, part := range strings.Split(s, ",") {
			srt, err := query.ParseSort(part)
			if err != nil {
				return req, usageError{err}
			}
			req.Sort = append(req.Sort, srt)
		}
	}
	if q.fields != "" {
		for _, f := range strings.Split(q.fields, ",") {
			req.Fields = append(req.Fields, strings.TrimSpace(f))
		}
	}
	return req, nil
}

// openRead opens a crawl file read-only and returns a closer.
func openRead(ctx context.Context, svc service.Service, path string) (service.CrawlID, func(), error) {
	id, err := svc.Open(ctx, path, service.OpenReadOnly)
	if err != nil {
		return "", nil, mapErr(err)
	}
	return id, func() { _ = svc.Close(context.WithoutCancel(ctx), id) }, nil
}

func newQueryCmd(opts *globalOptions) *cobra.Command {
	q := &queryFlags{}
	var offset, limit int
	var count bool
	cmd := &cobra.Command{
		Use:   "query <file>",
		Short: "Print rows from a view of a crawl file",
		Long: "Print one window of rows from a view, with filters, sort, fields, offset and limit.\n" +
			"Without --json the rows print as a tab-separated table with a header.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			req, err := q.request()
			if err != nil {
				return err
			}
			req.Offset, req.Limit, req.CountTotal = offset, limit, count
			svc := opts.service()
			id, closeFn, err := openRead(ctx, svc, args[0])
			if err != nil {
				return err
			}
			defer closeFn()
			res, err := svc.Rows(ctx, id, req)
			if err != nil {
				return mapErr(err)
			}
			out := cmd.OutOrStdout()
			if opts.json {
				enc := json.NewEncoder(out)
				enc.SetEscapeHTML(false)
				if err := enc.Encode(res); err != nil {
					return fmt.Errorf("write rows: %w", err)
				}
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			names := make([]string, len(res.Columns))
			for i, c := range res.Columns {
				names[i] = c.Name
			}
			_, _ = fmt.Fprintln(tw, strings.Join(names, "\t"))
			for _, row := range res.Rows {
				cells := make([]string, len(row))
				for i, v := range row {
					cells[i] = cell(v)
				}
				_, _ = fmt.Fprintln(tw, strings.Join(cells, "\t"))
			}
			if err := tw.Flush(); err != nil {
				return fmt.Errorf("write rows: %w", err)
			}
			if res.Total >= 0 {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%d matching rows\n", res.Total)
			}
			if res.HasMore {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "more rows follow; use --offset %d\n", res.Offset+len(res.Rows))
			}
			return nil
		},
	}
	q.register(cmd)
	cmd.Flags().IntVar(&offset, "offset", 0, "rows to skip")
	cmd.Flags().IntVar(&limit, "limit", query.DefaultLimit, fmt.Sprintf("rows to print, at most %d", query.MaxLimit))
	cmd.Flags().BoolVar(&count, "count", false, "also count every matching row")
	return cmd
}

// cell formats a value for the table: tabs and line breaks become spaces.
func cell(v any) string {
	if v == nil {
		return "-"
	}
	s := fmt.Sprint(v)
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
}

func newExportCmd(opts *globalOptions) *cobra.Command {
	q := &queryFlags{}
	var format, output string
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "export <file>",
		Short: "Export a view of a crawl file as CSV, NDJSON or XLSX, or the Markdown corpus or page records",
		Long: "Write every row of a view that matches the filters, in the given sort order, to a CSV,\n" +
			"NDJSON or XLSX file. Rows stream from the crawl file, so exports of any size use little memory.\n\n" +
			"--format markdown writes the Markdown corpus: one .md file per page with front matter (URL, title,\n" +
			"crawl date) into a directory. --format pages-ndjson writes one structured page record per line.\n" +
			"Both ignore the view and filter flags.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			req, err := q.request()
			if err != nil {
				return err
			}
			if format == "" {
				switch strings.ToLower(filepath.Ext(output)) {
				case ".csv":
					format = "csv"
				case ".ndjson", ".jsonl":
					format = "ndjson"
				case ".xlsx":
					format = "xlsx"
				default:
					format = "csv"
				}
			}
			svcFormat := service.ExportFormat(format)
			base := strings.TrimSuffix(args[0], filepath.Ext(args[0]))
			switch format {
			case "csv", "ndjson", "xlsx":
				if output == "" {
					output = base + "-" + q.view + "." + format
				}
			case "markdown":
				svcFormat = service.ExportMarkdownCorpus
				if output == "" {
					output = base + "-markdown"
				}
			case "pages-ndjson":
				svcFormat = service.ExportPageRecords
				if output == "" {
					output = base + "-pages.ndjson"
				}
			default:
				return usageError{fmt.Errorf("--format %q must be csv, ndjson, xlsx, markdown or pages-ndjson", format)}
			}
			svc := opts.service()
			id, closeFn, err := openRead(ctx, svc, args[0])
			if err != nil {
				return err
			}
			defer closeFn()
			res, err := svc.Export(ctx, id, service.ExportRequest{Format: svcFormat, Query: req, Path: output, Overwrite: overwrite})
			if err != nil {
				return mapErr(err)
			}
			out := cmd.OutOrStdout()
			if opts.json {
				if err := json.NewEncoder(out).Encode(res); err != nil {
					return fmt.Errorf("write result: %w", err)
				}
				return nil
			}
			unit := "rows"
			switch svcFormat {
			case service.ExportMarkdownCorpus:
				unit = "Markdown files"
			case service.ExportPageRecords:
				unit = "page records"
			}
			_, _ = fmt.Fprintf(out, "Wrote %d %s to %s\n", res.Items, unit, res.Path)
			return nil
		},
	}
	q.register(cmd)
	cmd.Flags().StringVar(&format, "format", "", "csv, ndjson, xlsx, markdown (corpus) or pages-ndjson (default from the output extension, else csv)")
	cmd.Flags().StringVarP(&output, "output", "o", "", "output file, or directory for markdown (default <crawl file>-<view>.<format>)")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace an existing output file (markdown: write into a non-empty directory)")
	return cmd
}
