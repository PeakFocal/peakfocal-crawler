// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func newDiffCmd(opts *globalOptions) *cobra.Command {
	var format, failOnNew string
	cmd := &cobra.Command{
		Use:   "diff <before> <after>",
		Short: "Compare the findings of two crawl files",
		Long: "Compare the deterministic findings of two crawl files by\n" +
			"rule and URL: new, resolved, unchanged, and not rechecked (the after crawl did not fetch the URL or did\n" +
			"not run the rule, so whether it is fixed is unknown). Inferred (LLM) assessments are never compared.\n" +
			"--format md (default) or json (also --json). With --fail-on-new the command exits with code 3 when new\n" +
			"findings at or above that severity exist. A pair is resolved only when the after crawl ran the rule on the\n" +
			"URL the same way: URL fetched, rule on with the same threshold, findings not cleared by an interrupted\n" +
			"re-run, page answering 2xx with HTML (or 200) for page checks, indexable for indexable-only checks, rendered\n" +
			"for rendering checks, robots.txt obeyed and read, a sitemap read, links followed, the Markdown probe,\n" +
			"llms.txt, image and external-link checks on where a rule needs them, and a complete crawl for site checks.\n" +
			"Files made by an older build must be opened read-write once first (for example 'findings <file> --rerun').",
		Args: usageArgs(cobra.ExactArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "md" && format != "json" {
				return usageError{fmt.Errorf("--format %q must be md or json", format)}
			}
			sev := service.Severity(failOnNew)
			if failOnNew != "" && !sev.Valid() {
				return usageError{fmt.Errorf("--fail-on-new %q must be error, warning or notice", failOnNew)}
			}
			res, err := opts.service().Diff(cmd.Context(), service.DiffRequest{Before: args[0], After: args[1]})
			if err != nil {
				return mapErr(err)
			}
			out := cmd.OutOrStdout()
			if opts.json || format == "json" {
				if err := writeJSON(out, res); err != nil {
					return err
				}
			} else if _, err := fmt.Fprint(out, service.DiffMarkdown(res)); err != nil {
				return fmt.Errorf("write diff: %w", err)
			}
			if failOnNew != "" {
				if n := res.FailsOn(sev); n > 0 {
					return findingsError{count: n, what: "new findings at or above the --fail-on-new severity"}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "md", "md or json")
	cmd.Flags().StringVar(&failOnNew, "fail-on-new", "", "exit with code 3 if new findings at or above this severity exist: error, warning or notice")
	return cmd
}
