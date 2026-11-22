// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/service"
)

// exportFormats are the formats export_report writes. The audit report
// (report_markdown, report_html) is added in Phase 4.
func exportFormats() []service.ExportFormat {
	return []service.ExportFormat{service.ExportCSV, service.ExportNDJSON, service.ExportXLSX, service.ExportMarkdownCorpus,
		service.ExportPageRecords, service.ExportFindingsMarkdown}
}

// extensions are added to a file name that has none.
var extensions = map[service.ExportFormat]string{
	service.ExportCSV: ".csv", service.ExportNDJSON: ".ndjson", service.ExportXLSX: ".xlsx",
	service.ExportPageRecords: ".ndjson", service.ExportFindingsMarkdown: ".md",
}

type exportIn struct {
	CrawlID   string   `json:"crawl_id" jsonschema:"The crawl to export."`
	Format    string   `json:"format" jsonschema:"csv, ndjson or xlsx write rows of a view; markdown_corpus writes one Markdown file per page into a folder; page_records_ndjson writes one structured page record per line; findings_markdown writes every finding as Markdown for a ticket or pull request."`
	FileName  string   `json:"file_name" jsonschema:"Name of the file (or folder, for markdown_corpus) to create in the operator's export directory: letters, digits, dot, dash and underscore only, no path. The format's extension is added when the name does not end with it."`
	View      string   `json:"view,omitempty" jsonschema:"csv, ndjson and xlsx: the view to export (default urls)."`
	Filter    []condIn `json:"filter,omitempty" jsonschema:"csv, ndjson and xlsx: conditions that must all hold."`
	Sort      []sortIn `json:"sort,omitempty" jsonschema:"csv, ndjson and xlsx: sort keys."`
	Fields    []string `json:"fields,omitempty" jsonschema:"csv, ndjson and xlsx: fields to write (default: the view's default fields)."`
	Overwrite bool     `json:"overwrite,omitempty" jsonschema:"Replace an existing file or a non-empty corpus folder of the same name."`
}

type exportOut struct {
	CrawlID  string `json:"crawl_id"`
	Format   string `json:"format"`
	FileName string `json:"file_name"`
	Path     string `json:"path"`
	Items    int64  `json:"items"`
	Bytes    int64  `json:"bytes"`
}

func (s *Server) addExportTool() error {
	no, yes := false, true
	return addTool(s, &sdk.Tool{
		Name:  "export_report",
		Title: "Export results",
		Description: "Write a crawl's results to a file in the operator's export directory and return where it is. " +
			"Use it when the user wants a file (spreadsheet, data dump, Markdown corpus for retrieval, findings list for a " +
			"ticket); to read results yourself use query, get_page and get_findings instead. The file name is a plain " +
			"name, never a path: the directory is fixed by the operator. Exports stream every matching row, so they are " +
			"not capped like answers; they can be cancelled. An existing file is replaced only with overwrite true. " +
			"The full audit report format arrives in a later version.",
		Annotations: &sdk.ToolAnnotations{Title: "Export results", ReadOnlyHint: false, DestructiveHint: &yes, OpenWorldHint: &no},
	}, func(sc *jsonschema.Schema) {
		prop(sc, "format").Enum = enum(exportFormats()...)
		prop(sc, "view").Enum = enum(query.Views()...)
		prop(sc, "filter", "op").Enum = enum(query.Ops()...)
		maxLen(prop(sc, "crawl_id"), maxNameLen)
		maxLen(prop(sc, "file_name"), maxNameLen)
		maxLen(prop(sc, "fields"), maxNameLen)
	}, s.export)
}

func (s *Server) export(ctx context.Context, in exportIn) ([]byte, error) {
	id, err := s.open(ctx, in.CrawlID)
	if err != nil {
		return nil, err
	}
	format := service.ExportFormat(in.Format)
	tabular := format == service.ExportCSV || format == service.ExportNDJSON || format == service.ExportXLSX
	known := false
	for _, f := range exportFormats() {
		known = known || f == format
	}
	switch {
	case !known:
		return nil, fmt.Errorf("%w: format %q", service.ErrInvalid, in.Format)
	case !tabular && (in.View != "" || len(in.Filter) > 0 || len(in.Sort) > 0 || len(in.Fields) > 0):
		return nil, fmt.Errorf("%w: view, filter, sort and fields apply to csv, ndjson and xlsx only", service.ErrInvalid)
	}
	name := in.FileName
	if ext := extensions[format]; ext != "" && !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext
	}
	path, err := s.exportPath(name)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(path); err == nil && !in.Overwrite && (!fi.IsDir() || format != service.ExportMarkdownCorpus) {
		return nil, fmt.Errorf("%w: %q already exists in the export directory; pass overwrite true to replace it, or another file_name",
			service.ErrInvalid, name)
	}
	req := service.ExportRequest{Format: format, Path: path, Overwrite: in.Overwrite}
	if tabular {
		req.Query = query.Request{View: query.View(in.View), Fields: in.Fields}
		if req.Query.View == "" {
			req.Query.View = query.ViewURLs
		}
		for _, c := range in.Filter {
			req.Query.Filter.Conds = append(req.Query.Filter.Conds, query.Cond{Field: c.Field, Op: query.Op(c.Op), Value: c.Value, Values: c.Values})
		}
		for _, o := range in.Sort {
			req.Query.Sort = append(req.Query.Sort, query.Sort{Field: o.Field, Desc: o.Desc})
		}
		if _, err := req.Query.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %w", service.ErrInvalid, err)
		}
	}
	var res service.ExportResult
	err = s.job(ctx, func(ctx context.Context) error {
		var err error
		res, err = s.svc.Export(ctx, id, req)
		return err
	})
	if err != nil {
		// The service's messages name the full path; the agent knows the
		// export by its file name.
		return nil, fmt.Errorf("export %s: %w", name, err)
	}
	return fit(exportOut{CrawlID: string(id), Format: string(format), FileName: strings.TrimPrefix(res.Path, s.exportDir+string(filepath.Separator)),
		Path: res.Path, Items: res.Items, Bytes: res.Bytes}, s.opts.MaxResponseBytes, nil)
}

// addTools registers the six tools.
func (s *Server) addTools() error {
	if err := s.addCrawlTools(); err != nil {
		return err
	}
	if err := s.addReadTools(); err != nil {
		return err
	}
	return s.addExportTool()
}
