// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/cnu/sitewise/internal/brand"
	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/service"
)

// findingsFlags are the flags of the findings command.
type findingsFlags struct {
	severity, kind, rule, url, format, failOn, urls string
	categories, thresholds, disable, enable         []string
	offset, limit                                   int
	rerun                                           bool
}

func (f *findingsFlags) filter() (service.FindingFilter, error) {
	ff := service.FindingFilter{MinSeverity: service.Severity(f.severity), Kind: service.Kind(f.kind), RuleID: f.rule, URL: f.url,
		Offset: f.offset, Limit: f.limit}
	if f.severity != "" && !ff.MinSeverity.Valid() {
		return ff, usageError{fmt.Errorf("--severity %q must be error, warning or notice", f.severity)}
	}
	for _, c := range f.categories {
		for _, part := range strings.Split(c, ",") {
			if part = strings.TrimSpace(part); part != "" {
				ff.Categories = append(ff.Categories, service.Category(part))
			}
		}
	}
	return ff, nil
}

func (f *findingsFlags) rulesRequest() (service.RulesRequest, error) {
	req := service.RulesRequest{Disable: f.disable, Enable: f.enable}
	for _, t := range f.thresholds {
		k, v, ok := strings.Cut(t, "=")
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if !ok || err != nil {
			return req, usageError{fmt.Errorf("--threshold %q must be RULE_ID.threshold_name=number", t)}
		}
		if req.Thresholds == nil {
			req.Thresholds = map[string]float64{}
		}
		req.Thresholds[strings.TrimSpace(k)] = n
	}
	return req, nil
}

func newFindingsCmd(opts *globalOptions) *cobra.Command {
	f := &findingsFlags{}
	cmd := &cobra.Command{
		Use:   "findings <file>",
		Short: "List the findings of a crawl file",
		Long: "List findings, most severe first, filtered by severity, category, rule or URL and windowed with\n" +
			"--offset and --limit. --urls <finding id> pages through one finding's URLs with their evidence.\n" +
			"--format md prints Markdown for tickets and pull requests (Proposed, F10). --rerun runs every rule\n" +
			"again on the file first, with --threshold, --disable and --enable changes, and stores the settings.\n" +
			"With --fail-on the command exits with code 3 when findings at or above that severity exist.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := checkFailOn(f.failOn); err != nil {
				return err
			}
			format := f.format
			if opts.json {
				format = "json"
			}
			switch format {
			case "text", "md", "json":
			default:
				return usageError{fmt.Errorf("--format %q must be text, md or json", f.format)}
			}
			filter, err := f.filter()
			if err != nil {
				return err
			}
			var findingID int64
			if f.urls != "" {
				if findingID, err = strconv.ParseInt(f.urls, 10, 64); err != nil || findingID <= 0 {
					return usageError{fmt.Errorf("--urls %q must be a finding id (a positive number)", f.urls)}
				}
			}
			rreq, err := f.rulesRequest()
			if err != nil {
				return err
			}
			if !f.rerun && (len(rreq.Thresholds) > 0 || len(rreq.Disable) > 0 || len(rreq.Enable) > 0) {
				return usageError{fmt.Errorf("--threshold, --disable and --enable take effect with --rerun")}
			}
			svc := opts.service()
			mode := service.OpenReadOnly
			if f.rerun {
				mode = service.OpenReadWrite
			}
			id, err := svc.Open(ctx, args[0], mode)
			if err != nil {
				return mapErr(err)
			}
			defer func() { _ = svc.Close(context.WithoutCancel(ctx), id) }()
			if f.rerun {
				res, err := svc.RerunRules(ctx, id, rreq)
				if err != nil {
					return mapErr(err)
				}
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "rules ran again: %d findings\n", res.Findings)
			}
			st, err := svc.Status(ctx, id)
			if err != nil {
				return mapErr(err)
			}
			if st.FindingsIncomplete {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: an earlier re-run of the rules did not finish, so these findings are incomplete; run %s findings %s --rerun\n",
					brand.Binary, args[0])
			}
			out := cmd.OutOrStdout()
			if findingID > 0 {
				err = printFindingURLs(ctx, out, cmd.ErrOrStderr(), svc, id, findingID, f, format)
			} else {
				err = printFindings(ctx, out, cmd.ErrOrStderr(), svc, id, filter, format, args[0])
			}
			if err != nil {
				return err
			}
			if f.failOn != "" && st.FindingsIncomplete {
				return fmt.Errorf("cannot check --fail-on: the findings are incomplete")
			}
			return failOnFindings(ctx, svc, id, f.failOn)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.severity, "severity", "", "minimum severity: error, warning or notice")
	fl.StringArrayVar(&f.categories, "category", nil, "category, e.g. on_page or response_links (repeatable or comma-separated)")
	fl.StringVar(&f.rule, "rule", "", "rule id, e.g. TITLE_MISSING")
	fl.StringVar(&f.url, "url", "", "only findings that name this URL")
	fl.StringVar(&f.kind, "kind", "", "deterministic or inferred")
	fl.IntVar(&f.offset, "offset", 0, "findings (or URLs) to skip")
	fl.IntVar(&f.limit, "limit", query.DefaultLimit, fmt.Sprintf("findings (or URLs) to print, at most %d", query.MaxLimit))
	fl.StringVar(&f.format, "format", "text", "text, md (Markdown) or json")
	fl.StringVar(&f.failOn, "fail-on", "", "exit with code 3 if findings at or above this severity exist: error, warning or notice")
	fl.StringVar(&f.urls, "urls", "", "print the URLs of this finding id, with their evidence")
	fl.BoolVar(&f.rerun, "rerun", false, "run every rule again on the file first (opens it read-write)")
	fl.StringArrayVar(&f.thresholds, "threshold", nil, "with --rerun: RULE_ID.threshold_name=value, e.g. TITLE_TOO_LONG.max_chars=70 (repeatable)")
	fl.StringArrayVar(&f.disable, "disable", nil, "with --rerun: turn a rule off (repeatable)")
	fl.StringArrayVar(&f.enable, "enable", nil, "with --rerun: turn a disabled rule back on (repeatable)")
	return cmd
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}
	return nil
}

func printFindings(ctx context.Context, out, stderr io.Writer, svc service.Service, id service.CrawlID, filter service.FindingFilter,
	format, file string) error {
	w, err := svc.Findings(ctx, id, filter)
	if err != nil {
		return mapErr(err)
	}
	switch format {
	case "json":
		return writeJSON(out, w)
	case "md":
		if err := writeFindingsMarkdown(out, w, filter, filepath.Base(file)); err != nil {
			return err
		}
	default:
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tSEVERITY\tRULE\tCATEGORY\tURLS\tOBSERVED")
		for _, f := range w.Items {
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%s\n", f.FindingID, f.Severity, f.ID, f.Category, f.URLCount, cell(f.Observed))
		}
		if err := tw.Flush(); err != nil {
			return fmt.Errorf("write findings: %w", err)
		}
	}
	if format != "json" {
		_, _ = fmt.Fprintf(stderr, "%d matching findings\n", w.Total)
		if w.HasMore {
			_, _ = fmt.Fprintf(stderr, "more findings follow; use --offset %d\n", w.Offset+len(w.Items))
		}
	}
	return nil
}

func printFindingURLs(ctx context.Context, out, stderr io.Writer, svc service.Service, id service.CrawlID, findingID int64,
	f *findingsFlags, format string) error {
	w, err := svc.FindingURLEvidence(ctx, id, findingID, f.offset, f.limit)
	if err != nil {
		return mapErr(err)
	}
	switch format {
	case "json":
		return writeJSON(out, w)
	case "md":
		fd, err := svc.Finding(ctx, id, findingID)
		if err != nil {
			return mapErr(err)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "## %s: URLs %d to %d of %d\n\n", fd.ID, w.Offset+1, w.Offset+len(w.Items), w.Total)
		for _, u := range w.Items {
			fmt.Fprintf(&b, "- %s: %s\n", mdURL(u.URL), mdURL(u.Observed))
			for _, e := range u.Evidence {
				fmt.Fprintf(&b, "  - %s %s: %s\n", mdText(e.Source), mdText(e.Field), mdURL(e.Value))
			}
		}
		if _, err := io.WriteString(out, b.String()); err != nil {
			return fmt.Errorf("write finding urls: %w", err)
		}
	default:
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "URL\tSOURCE\tOBSERVED")
		for _, u := range w.Items {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", cell(u.URL), cell(u.Source), cell(u.Observed))
		}
		if err := tw.Flush(); err != nil {
			return fmt.Errorf("write finding urls: %w", err)
		}
	}
	if format != "json" {
		_, _ = fmt.Fprintf(stderr, "%d URLs\n", w.Total)
		if w.HasMore {
			_, _ = fmt.Fprintf(stderr, "more URLs follow; use --offset %d\n", w.Offset+len(w.Items))
		}
	}
	return nil
}

// Markdown output (F10, Proposed): a findings list to paste into a ticket
// or pull request. Crawled text is untrusted, so it is escaped.

var mdEscaper = strings.NewReplacer("\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]",
	"<", "&lt;", ">", "&gt;", "|", "\\|", "#", "\\#", "\n", " ", "\r", " ")

func mdText(s string) string { return mdEscaper.Replace(s) }

// mdCode keeps a value inside an inline code span.
func mdCode(s string) string {
	return strings.NewReplacer("`", "'", "\n", " ", "\r", " ").Replace(s)
}

// mdURL prints crawled text (a URL, an observation) as a code span, so it
// can never turn into Markdown markup, a live link or a mention.
func mdURL(s string) string { return "`" + mdCode(s) + "`" }

// mdCell is mdURL for a table cell: GitHub splits cells on a pipe even
// inside a code span unless it is escaped.
func mdCell(s string) string { return "`" + strings.ReplaceAll(mdCode(s), "|", "\\|") + "`" }

func writeFindingsMarkdown(out io.Writer, w query.Window[service.StoredFinding], filter service.FindingFilter, file string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Findings: %s\n\n", mdText(file))
	fmt.Fprintf(&b, "%d findings", w.Total)
	var conds []string
	if filter.MinSeverity != "" {
		conds = append(conds, "severity "+string(filter.MinSeverity)+" or above")
	}
	for _, c := range filter.Categories {
		conds = append(conds, "category "+string(c))
	}
	if filter.RuleID != "" {
		conds = append(conds, "rule "+filter.RuleID)
	}
	if filter.URL != "" {
		conds = append(conds, "URL "+mdURL(filter.URL))
	}
	if len(conds) > 0 {
		b.WriteString(" (" + mdText(strings.Join(conds, ", ")) + ")")
	}
	if len(w.Items) > 0 && len(w.Items) < int(w.Total) {
		fmt.Fprintf(&b, "; this list shows %d to %d", w.Offset+1, w.Offset+len(w.Items))
	} else if len(w.Items) == 0 && w.Total > 0 {
		fmt.Fprintf(&b, "; none at offset %d", w.Offset)
	}
	fmt.Fprintf(&b, ". Generated by %s from the crawl file. Thresholds are configurable defaults, not facts.\n", brand.ProductName)
	for _, f := range w.Items {
		title := f.Title
		if title == "" {
			title = f.ID
		}
		fmt.Fprintf(&b, "\n## %s: %s\n\n", f.ID, mdText(title))
		fmt.Fprintf(&b, "- Severity: %s\n- Category: %s\n- Kind: %s\n- URLs: %d (finding id %d)\n", f.Severity, f.Category, f.Kind,
			f.URLCount, f.FindingID)
		if f.Rule.Threshold != "" {
			fmt.Fprintf(&b, "- Threshold: %s\n", mdText(f.Rule.Threshold))
		}
		fmt.Fprintf(&b, "\n**Observed:** %s\n\n**Why:** %s\n\n**Fix:** %s\n\n**Validate:** %s\n\n**Rationale:**", mdURL(f.Observed),
			mdText(f.Why), mdText(f.Fix), mdText(f.Validate))
		for _, l := range f.Rule.Rationale {
			fmt.Fprintf(&b, " [%s](%s)", mdText(l.Title), l.URL)
		}
		b.WriteString("\n\n**Example URLs:**\n\n")
		for _, u := range f.URLs {
			fmt.Fprintf(&b, "- %s\n", mdURL(u))
		}
		if len(f.Evidence) > 0 {
			b.WriteString("\n| URL | Source | Field | Value |\n| --- | --- | --- | --- |\n")
			for _, e := range f.Evidence {
				fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", mdCell(e.URL), mdText(e.Source), mdText(e.Field), mdCell(e.Value))
			}
		}
		if f.URLCount > len(f.URLs) {
			fmt.Fprintf(&b, "\nAll %d URLs: `%s findings <file> --urls %d`\n", f.URLCount, brand.Binary, f.FindingID)
		}
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}
	return nil
}
