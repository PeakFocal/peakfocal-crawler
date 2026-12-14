// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// reportFlags are the flags of the report command.
type reportFlags struct {
	format, out, generatedAt, rubric string
	overwrite, includeAssessments    bool
}

// paths returns the Markdown and HTML paths to write. With both formats
// --out is a base name: a .md or .html extension is dropped and both
// are added; with one format --out is the file. The default base is the
// crawl file's name with "-report".
func (f *reportFlags) paths(file string) (md, html string, err error) {
	base := f.out
	if base == "" {
		// Drop the crawl file's extension, whatever it is.
		base = strings.TrimSuffix(file, filepath.Ext(file)) + "-report"
	}
	switch f.format {
	case "md":
		if f.out == "" {
			base += ".md"
		}
		return base, "", nil
	case "html":
		if f.out == "" {
			base += ".html"
		}
		return "", base, nil
	case "both":
		if ext := strings.ToLower(filepath.Ext(base)); ext == ".md" || ext == ".html" {
			base = strings.TrimSuffix(base, filepath.Ext(base))
		}
		return base + ".md", base + ".html", nil
	}
	return "", "", usageError{fmt.Errorf("--format %q must be md, html or both", f.format)}
}

func newReportCmd(opts *globalOptions) *cobra.Command {
	f := &reportFlags{}
	cmd := &cobra.Command{
		Use:   "report <file>",
		Short: "Write the crawl report of a crawl file: overview and AI Readiness Audit (Markdown and HTML)",
		Long: "Compute the AI Readiness score of a crawl file and write the crawl report (an overview of the crawl,\n" +
			"then the AI Readiness Audit) as Markdown, as one self-contained HTML file, or both. The score uses deterministic findings only; checks that could\n" +
			"not run are listed as not assessed. The rubric was approved by the owner (docs/RUBRIC.md).\n" +
			"The same file gives the same report; --generated-at (or SOURCE_DATE_EPOCH) fixes the one timestamp\n" +
			"that is not read from the file. --json prints the score summary and the files written.\n" +
			"--include-assessments adds the inferred (LLM) assessments stored by 'assess' to section 6, with the page\n" +
			"content that was sent to which provider; they never change the score.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			md, html, err := f.paths(args[0])
			if err != nil {
				return err
			}
			var at time.Time
			if f.generatedAt != "" {
				if at, err = time.Parse(time.RFC3339, f.generatedAt); err != nil {
					return usageError{fmt.Errorf("--generated-at %q must be an RFC 3339 time, e.g. 2026-11-22T12:00:00Z", f.generatedAt)}
				}
			}
			svc := opts.service()
			id, err := svc.Open(ctx, args[0], service.OpenReadOnly)
			if err != nil {
				return mapErr(err)
			}
			defer func() { _ = svc.Close(context.WithoutCancel(ctx), id) }()
			res, err := svc.Report(ctx, id, service.ReportRequest{MarkdownPath: md, HTMLPath: html, Overwrite: f.overwrite,
				Options: service.ReportOptions{GeneratedAt: at, RubricFile: f.rubric, IncludeAssessments: f.includeAssessments}})
			if err != nil {
				return mapErr(err)
			}
			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			sc := "not shown: " + res.Score.Withheld
			if res.Score.Score != nil {
				sc = strconv.Itoa(*res.Score.Score) + "/100"
			}
			_, _ = fmt.Fprintf(out, "AI Readiness score: %s (coverage %.0f%%, rubric version %s, %s)\n", sc, res.Score.Coverage*100,
				res.Score.RubricVersion, res.Score.RubricStatus)
			for _, c := range res.Score.Categories {
				cs := "not shown"
				if c.Score != nil {
					cs = strconv.Itoa(*c.Score)
				}
				_, _ = fmt.Fprintf(out, "  %-26s %s\n", c.Title, cs)
			}
			_, _ = fmt.Fprintf(out, "%d findings: %d blockers, %d quick wins; %d technical findings outside the score; %d checks not assessed\n",
				res.Findings, res.Blockers, res.QuickWins, res.Score.Technical.Findings, len(res.Score.NotAssessed))
			for _, w := range res.Files {
				_, _ = fmt.Fprintf(out, "wrote %s (%d bytes)\n", w.Path, w.Bytes)
			}
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.format, "format", "both", "md, html or both")
	fl.StringVarP(&f.out, "out", "o", "", "output file (one format) or base name (both); default <file>-report.md and .html")
	fl.BoolVar(&f.overwrite, "overwrite", false, "replace existing report files")
	fl.StringVar(&f.generatedAt, "generated-at", "", "fix the report's generated-at time (RFC 3339), for reproducible reports")
	fl.StringVar(&f.rubric, "rubric", "", "use this rubric JSON file instead of the built-in one (see docs/RUBRIC.md)")
	fl.BoolVar(&f.includeAssessments, "include-assessments", false, "include the stored inferred (LLM) assessments in section 5")
	return cmd
}
