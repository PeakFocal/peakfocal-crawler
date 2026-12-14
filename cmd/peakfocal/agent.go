// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func newAIAccessCmd(opts *globalOptions) *cobra.Command {
	var agents string
	var maxPaths int
	cmd := &cobra.Command{
		Use:   "ai-access <file>",
		Short: "Show the AI access audit of a crawl: bot matrix, usage preferences and llms.txt",
		Long: "Evaluate the robots.txt of each crawled origin for every user agent in the AI user-agent list,\n" +
			"grouped by purpose (model training, AI search indexing, user-triggered fetching), flag blocks that\n" +
			"may be unintended, parse Content-Signal and Content-Usage preferences in robots.txt and response\n" +
			"headers, and check llms.txt and the URLs it lists.\n\n" +
			"robots.txt and usage preferences are requests to crawlers: the audit shows what the site asks, not\n" +
			"what any provider does. The user-agent list is the embedded one unless --agents, the\n" +
			brand.EnvPrefix + "AI_AGENTS environment variable or a user copy names another.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if maxPaths < 0 {
				return usageError{fmt.Errorf("--max-paths must be 0 or more")}
			}
			svc := opts.service()
			id, closeFn, err := openRead(ctx, svc, args[0])
			if err != nil {
				return err
			}
			defer closeFn()
			rep, err := svc.AIAccess(ctx, id, service.AIAccessRequest{AgentsFile: agents, MaxPaths: maxPaths})
			if err != nil {
				return mapErr(err)
			}
			if opts.json {
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			return printAIAccess(cmd.OutOrStdout(), args[0], rep)
		},
	}
	cmd.Flags().StringVar(&agents, "agents", "", "AI user-agent list file (JSON) to use instead of the default")
	cmd.Flags().IntVar(&maxPaths, "max-paths", 0, "crawled paths to evaluate per agent besides the root (default 10000)")
	return cmd
}

func yesNo(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}

// printAIAccess writes the audit as text. Values from the crawled site
// are printed as plain text on one line each.
func printAIAccess(out io.Writer, file string, rep service.AIAccessReport) error {
	w := &errWriter{w: out}
	w.printf("AI access audit: %s\n", file)
	w.printf("User-agent list: %s (%d agents, checked %s)\n", rep.AgentList.Source, rep.AgentList.Agents, rep.AgentList.Checked)
	if len(rep.Origins) == 0 {
		w.printf("\nNo robots.txt was recorded for this crawl (crawled before this version, or no internal origin).\n")
	}
	for _, o := range rep.Origins {
		status := o.Availability
		if o.StatusCode != 0 {
			status = strconv.Itoa(o.StatusCode) + ", " + status
		}
		w.printf("\n%s (%s)\n", o.RobotsURL, status)
		var purposes []service.AIPurpose
		groups := map[service.AIPurpose][]service.AIAgentAccess{}
		for _, a := range o.Agents {
			if _, ok := groups[a.Purpose]; !ok {
				purposes = append(purposes, a.Purpose)
			}
			groups[a.Purpose] = append(groups[a.Purpose], a)
		}
		for _, p := range purposes {
			w.printf("\n  %s\n", p.Label())
			tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
			for _, a := range groups[p] {
				root := yesNo(a.RootAllowed, "allowed", "blocked")
				group := "no group applies"
				switch {
				case a.OwnGroup:
					group = "own group"
				case a.Group == "*":
					group = "\"*\" group"
				}
				paths := ""
				if a.PathsChecked > 0 {
					paths = fmt.Sprintf("%d of %d paths blocked", a.PathsBlocked, a.PathsChecked)
				}
				_, _ = fmt.Fprintf(tw, "    %s\t%s\t%s\t%s\t%s\t%s\n", clean(a.Token), clean(a.Vendor), root, group, clean(a.RootRule), paths)
			}
			if err := tw.Flush(); err != nil {
				return fmt.Errorf("write: %w", err)
			}
		}
		for _, a := range o.Agents {
			if a.Robots != "" && a.Purpose == "user_triggered" {
				w.printf("  Note on %s (%s): %s\n", a.Token, a.Vendor, a.Robots)
			}
		}
		if len(o.Flags) > 0 {
			w.printf("\n  May be unintended:\n")
			for _, f := range o.Flags {
				w.printf("    - %s\n", f.Message)
			}
		}
		if len(o.Signals) > 0 {
			w.printf("\n  Usage preferences in robots.txt:\n")
			for _, s := range o.Signals {
				who := strings.Join(s.Agents, ", ")
				if who == "" {
					who = "no group"
				}
				if s.Path != "" {
					w.printf("    line %d (%s): %s: %s %s\n", s.Line, who, s.Vocabulary, s.Path, s.Raw)
				} else {
					w.printf("    line %d (%s): %s: %s\n", s.Line, who, s.Vocabulary, s.Raw)
				}
				for _, p := range s.Problems {
					w.printf("      not recognised: %s\n", p)
				}
				if len(s.Ignored) > 0 {
					w.printf("      ignored (not in the vocabulary): %s\n", strings.Join(s.Ignored, ", "))
				}
			}
		}
		if len(o.Conflicts) > 0 {
			w.printf("\n  Contradictions:\n")
			for _, c := range o.Conflicts {
				w.printf("    - %s\n", c.Message)
			}
		}
	}
	for _, l := range rep.LLMsTxt {
		w.printf("\nllms.txt %s: ", l.URL)
		if !l.Exists {
			w.printf("not found")
			if l.Note != "" {
				w.printf(" (%s)", l.Note)
			}
			w.printf("\n")
			continue
		}
		w.printf("%s, %d links\n", yesNo(l.WellFormed, "well formed", "not well formed"), len(l.Links))
		for _, p := range l.Problems {
			if p.Line > 0 {
				w.printf("  line %d: %s\n", p.Line, p.Message)
			} else {
				w.printf("  %s\n", p.Message)
			}
		}
		for _, ln := range l.Links {
			if ln.Note != "" {
				w.printf("  %s: %s\n", ln.URL, ln.Note)
			}
		}
	}
	if len(rep.Headers) > 0 {
		w.printf("\nPages sending usage-preference headers (%d):\n", len(rep.Headers))
		for _, h := range rep.Headers {
			for _, s := range h.Signals {
				w.printf("  %s: %s: %s\n", h.URL, s.Vocabulary, oneLine(s.Raw))
				for _, p := range s.Problems {
					w.printf("    not recognised: %s\n", p)
				}
				if len(s.Ignored) > 0 {
					w.printf("    ignored (not in the vocabulary): %s\n", strings.Join(s.Ignored, ", "))
				}
			}
		}
	}
	w.printf("\nNotes:\n")
	for _, n := range rep.Notes {
		w.printf("  - %s\n", n)
	}
	return w.err
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// errWriter keeps the first write error.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	n, err := e.w.Write(p)
	if err != nil {
		e.err = fmt.Errorf("write: %w", err)
	}
	return n, err
}

// printf writes like fmt.Fprintf; string arguments, which may come from
// the crawled site, are put on one line with control characters removed,
// so a site cannot drive the terminal.
func (e *errWriter) printf(format string, args ...any) {
	for i, a := range args {
		if s, ok := a.(string); ok {
			args[i] = clean(s)
		}
	}
	_, _ = fmt.Fprintf(e, format, args...)
}

// clean removes control characters and collapses white space.
func clean(s string) string {
	return oneLine(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s))
}

func newLLMsTxtCmd(opts *globalOptions) *cobra.Command {
	var output string
	var maxLinks int
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "llms-txt <file>",
		Short: "Generate a draft llms.txt from a crawl",
		Long: "Write a draft llms.txt (llmstxt.org format) listing the crawl's indexable HTML pages that answer 200,\n" +
			"grouped by their first path segment, shallowest pages first. It is a draft: review it before\n" +
			"publishing. Evidence that llms.txt affects how any system uses a site is weak.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if maxLinks < 0 {
				return usageError{fmt.Errorf("--max-links must be 0 or more")}
			}
			svc := opts.service()
			id, closeFn, err := openRead(ctx, svc, args[0])
			if err != nil {
				return err
			}
			defer closeFn()
			d, err := svc.DraftLLMsTxt(ctx, id, service.LLMsTxtRequest{MaxLinks: maxLinks})
			if err != nil {
				return mapErr(err)
			}
			if output != "" {
				if !overwrite {
					if _, err := os.Stat(output); err == nil {
						return usageError{fmt.Errorf("%s exists; use --overwrite to replace it", output)}
					}
				}
				if err := os.WriteFile(output, []byte(d.Text), 0o644); err != nil { //nolint:gosec // a text file the user asked for
					return fmt.Errorf("write %s: %w", output, err)
				}
			}
			out := cmd.OutOrStdout()
			switch {
			case opts.json:
				return writeJSON(out, struct {
					service.LLMsTxtDraft
					Path string `json:"path,omitempty"`
				}{d, output})
			case output != "":
				_, err = fmt.Fprintf(out, "Wrote %s: %d links", output, d.Links)
				if err == nil && d.Omitted > 0 {
					_, err = fmt.Fprintf(out, " (%d more pages left out; raise --max-links)", d.Omitted)
				}
				if err == nil {
					_, err = fmt.Fprintln(out)
				}
			default:
				_, err = io.WriteString(out, d.Text)
				if err == nil && d.Omitted > 0 {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%d more pages left out; raise --max-links\n", d.Omitted)
				}
			}
			if err != nil {
				return fmt.Errorf("write: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "write the draft to this file instead of stdout")
	cmd.Flags().IntVar(&maxLinks, "max-links", 0, "most pages to list (default 100, at most 1000)")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace an existing output file")
	return cmd
}
