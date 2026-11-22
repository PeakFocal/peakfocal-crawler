// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/service"
)

// ExportAPI writes exports and reports in the background.
type ExportAPI struct{ app *App }

// NewExportAPI returns the export service of a.
func NewExportAPI(a *App) *ExportAPI { return &ExportAPI{app: a} }

// ExportFormatInfo describes one export for the export dialog.
type ExportFormatInfo struct {
	Format service.ExportFormat `json:"format"`
	Label  string               `json:"label"`
	// Ext is the file extension to suggest; empty for a directory.
	Ext string `json:"ext,omitempty"`
	// Directory is set when the export writes a folder.
	Directory bool `json:"directory,omitempty"`
	// Scoped is set when the export writes the rows of the current grid
	// section (with its filters); the others cover the whole crawl.
	Scoped bool `json:"scoped,omitempty"`
}

// Formats returns the exports in display order.
func (e *ExportAPI) Formats() []ExportFormatInfo {
	return []ExportFormatInfo{
		{Format: service.ExportCSV, Label: "Current view as CSV", Ext: ".csv", Scoped: true},
		{Format: service.ExportXLSX, Label: "Current view as Excel workbook", Ext: ".xlsx", Scoped: true},
		{Format: service.ExportNDJSON, Label: "Current view as NDJSON", Ext: ".ndjson", Scoped: true},
		{Format: service.ExportReportHTML, Label: "AI Readiness Audit (HTML)", Ext: ".html"},
		{Format: service.ExportReportMarkdown, Label: "AI Readiness Audit (Markdown)", Ext: ".md"},
		{Format: service.ExportFindingsMarkdown, Label: "Findings (Markdown)", Ext: ".md"},
		{Format: service.ExportPageRecords, Label: "Page records (NDJSON)", Ext: ".ndjson"},
		{Format: service.ExportMarkdownCorpus, Label: "Markdown corpus (folder)", Directory: true},
	}
}

// ExportInput asks for one export. For scoped formats Grid selects the
// rows (its offset, limit and count are ignored: exports stream every
// matching row).
type ExportInput struct {
	CrawlID   service.CrawlID      `json:"crawl_id"`
	Format    service.ExportFormat `json:"format"`
	Path      string               `json:"path"`
	Overwrite bool                 `json:"overwrite"`
	Grid      GridRequest          `json:"grid"`
}

func (e *ExportAPI) scoped(f service.ExportFormat) (ExportFormatInfo, bool) {
	for _, i := range e.Formats() {
		if i.Format == f {
			return i, true
		}
	}
	return ExportFormatInfo{}, false
}

// Start begins an export and returns its job id; progress and the result
// arrive as job events.
func (e *ExportAPI) Start(_ context.Context, in ExportInput) (string, error) {
	info, ok := e.scoped(in.Format)
	if !ok {
		return "", fmt.Errorf("export format %q: %w", in.Format, service.ErrInvalid)
	}
	if strings.TrimSpace(in.Path) == "" {
		return "", fmt.Errorf("export needs a file: %w", service.ErrInvalid)
	}
	req := service.ExportRequest{Format: in.Format, Path: in.Path, Overwrite: in.Overwrite}
	if info.Scoped {
		g := in.Grid
		g.CrawlID, g.Offset, g.Limit, g.CountTotal = in.CrawlID, 0, 0, false
		q, _, err := g.build(false)
		if err != nil {
			return "", err
		}
		q.Offset, q.Limit = 0, query.DefaultLimit
		req.Query = q
	}
	job, ctx := e.app.newJob(JobExport)
	if !e.app.spawn(func() {
		defer e.app.endJob(job)
		e.app.emitJob(JobProgress{JobID: job, Kind: JobExport, Stage: StageRunning, Total: -1, CrawlID: in.CrawlID, Path: in.Path})
		p := JobProgress{JobID: job, Kind: JobExport, Stage: StageDone, Total: -1, CrawlID: in.CrawlID, Path: in.Path}
		res, err := e.app.svc.Export(ctx, in.CrawlID, req)
		if err != nil {
			p.Stage, p.Error = StageFailed, err.Error()
		} else {
			p.Path, p.Items, p.Done, p.Total = res.Path, res.Items, res.Items, res.Items
		}
		e.app.emitJob(p)
	}) {
		e.app.endJob(job)
		return "", fmt.Errorf("export: %w", errClosed)
	}
	return job, nil
}

// Cancel cancels a running export.
func (e *ExportAPI) Cancel(id string) { e.app.CancelJob(id) }
