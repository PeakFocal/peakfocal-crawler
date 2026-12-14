// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// assessFlags are the flags of the assess command.
type assessFlags struct {
	llm, dryRun, showPrompts bool
	model                    string
	limits                   service.AssessLimits
}

func newAssessCmd(opts *globalOptions) *cobra.Command {
	f := &assessFlags{}
	cmd := &cobra.Command{
		Use:   "assess <file>",
		Short: "Run the optional inferred (LLM) assessments on a crawl file",
		Long: "Ask a language model for three inferred assessments of sampled pages (entity clarity, citation and\n" +
			"evidence readiness, content usefulness), from each page's stored main-content Markdown. Off by default:\n" +
			"--llm sends page content to the provider (Anthropic) with your own key, read from ANTHROPIC_API_KEY or\n" +
			"the OS keychain (never stored). --dry-run prints exactly what would be sent and sends nothing; it needs\n" +
			"no key. Every page sent is recorded in the crawl file; the assessments kept replace earlier ones; they never\n" +
			"change the score, are not listed by 'findings' unless --kind inferred, never trip --fail-on, and appear\n" +
			"in 'report --include-assessments' with the content sent. Every quoted passage is checked to be part of\n" +
			"the page text sent.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !f.llm && !f.dryRun {
				return usageError{errors.New("inferred assessments are off by default: pass --llm to send page content to the LLM provider, or --dry-run to see what would be sent")}
			}
			ctx := cmd.Context()
			svc := opts.service()
			mode := service.OpenReadWrite
			if f.dryRun {
				mode = service.OpenReadOnly
			}
			id, err := svc.Open(ctx, args[0], mode)
			if err != nil {
				return mapErr(err)
			}
			defer func() { _ = svc.Close(context.WithoutCancel(ctx), id) }()
			if !f.dryRun && !opts.json {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "sending page content to the LLM provider; this can take a while")
			}
			res, err := svc.Assess(ctx, id, service.AssessRequest{Enable: f.llm, DryRun: f.dryRun, Model: f.model, Limits: f.limits,
				IncludePrompts: f.showPrompts})
			if err != nil {
				if res.Note != "" {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: %s\n", res.Note)
				}
				return mapErr(err)
			}
			if opts.json {
				return writeJSON(cmd.OutOrStdout(), res)
			}
			printAssess(cmd.OutOrStdout(), res, f.showPrompts)
			return nil
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.llm, "llm", false, "send page content to the LLM provider (the explicit opt-in)")
	fl.BoolVar(&f.dryRun, "dry-run", false, "print what would be sent and send nothing (no key needed)")
	fl.BoolVar(&f.showPrompts, "show-prompts", false, "with --dry-run, print the exact request text of each page")
	fl.StringVar(&f.model, "model", "", "provider model (default claude-sonnet-5-5)")
	fl.IntVar(&f.limits.MaxPages, "max-pages", 0, "most pages to send (default 10, at most 500)")
	fl.IntVar(&f.limits.MaxCharsPerPage, "max-chars", 0, "cut each page's Markdown to this many characters (default 12000)")
	fl.IntVar(&f.limits.MinChars, "min-chars", 0, "skip pages with less Markdown than this (default 200)")
	fl.Int64Var(&f.limits.TokenBudget, "token-budget", 0, "cost cap: estimated input plus output tokens of every call, retries included (default 100000)")
	fl.IntVar(&f.limits.MaxOutputTokens, "max-output-tokens", 0, "cap on each answer (default 4096)")
	fl.IntVar(&f.limits.MaxAttempts, "max-attempts", 0, "asks per page when an answer is malformed (default 3, at most 5)")
	return cmd
}

func printAssess(w io.Writer, r service.AssessResult, prompts bool) {
	p := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
	if r.DryRun {
		p("Dry run: nothing was sent. Provider %s, model %s, prompt version %s.\n", r.Provider, r.Model, r.PromptVersion)
		p("%d pages would be sent, reserving %d of the %d-token budget:\n", len(r.Pages), r.ReservedTokens, r.Limits.TokenBudget)
	} else {
		p("Provider %s, model %s, prompt version %s; key from the %s.\n", r.Provider, r.Model, r.PromptVersion, r.KeySource)
		p("%d pages sent: %d assessments kept, %d rejected; %d input and %d output tokens reported.\n", len(r.Pages), r.Assessed, r.Rejected,
			r.InputTokens, r.OutputTokens)
	}
	for _, pg := range r.Pages {
		p("  %s\n    %s, about %d tokens, input sha256 %s\n", pg.URL, pg.What, pg.EstimatedTokens, pg.InputHash)
		if pg.Outcome != "" {
			p("    %s\n", pg.Outcome)
		}
		if prompts && pg.Prompt != nil {
			p("    --- system prompt ---\n%s\n    --- user message ---\n%s\n    --- end ---\n", pg.Prompt.System, pg.Prompt.User)
		}
	}
	for _, s := range r.NotSent {
		p("  not sent: %s (%s)\n", s.URL, s.Reason)
	}
	if r.SkippedTotal > 0 {
		p("%d candidate pages skipped", r.SkippedTotal)
		for i, s := range r.Skipped {
			if i == 5 {
				p("; ...")
				break
			}
			p("; %s (%s)", s.URL, s.Reason)
		}
		p("\n")
	}
	if r.Note != "" {
		p("Note: %s.\n", r.Note)
	}
	if r.Stored {
		p("Stored as inferred findings; they never change the score. See them with 'report --include-assessments'.\n")
	}
}
