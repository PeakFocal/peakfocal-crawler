// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// Exit codes (handoff section 11).
const (
	exitOK       = 0
	exitRuntime  = 1
	exitUsage    = 2
	exitFindings = 3
)

// usageError marks an error caused by how the command was invoked.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// findingsError reports that findings at or above --fail-on (or, for
// diff, new findings at or above --fail-on-new) exist.
type findingsError struct {
	count int
	what  string // default: "findings at or above the --fail-on severity"
}

func (e findingsError) Error() string {
	if e.what != "" {
		return fmt.Sprintf("%d %s", e.count, e.what)
	}
	return fmt.Sprintf("%d findings at or above the --fail-on severity", e.count)
}

// globalOptions are flags shared by every command, and the service the
// commands call.
type globalOptions struct {
	json bool
	svc  *service.Local
	// svcOpts configure the service; tests set its Go-only options (a
	// fake LLM endpoint).
	svcOpts service.Options
}

// service returns the in-process service, created on first use.
func (o *globalOptions) service() *service.Local {
	if o.svc == nil {
		o.svc = service.New(o.svcOpts)
	}
	return o.svc
}

// newRootCmdWith builds the command tree on a service with these
// options. It holds no package-level state, so tests can build as many
// independent trees as they need.
func newRootCmdWith(stdout, stderr io.Writer, svcOpts service.Options) *cobra.Command {
	opts := &globalOptions{svcOpts: svcOpts}
	root := &cobra.Command{
		Use:           brand.Binary,
		Short:         brand.ProductName + ": an agent-native SEO and AI-readiness crawler",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.PersistentFlags().BoolVar(&opts.json, "json", false, "print machine-readable JSON only; progress goes to stderr")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	root.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return usageError{fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())}
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }

	root.AddCommand(newVersionCmd(opts), newCrawlCmd(opts), newResumeCmd(opts), newQueryCmd(opts), newExportCmd(opts),
		newBrowserCmd(opts), newFindingsCmd(opts), newReportCmd(opts), newAssessCmd(opts), newDiffCmd(opts), newAIAccessCmd(opts), newLLMsTxtCmd(opts), newMCPCmd(opts))
	return root
}

// usageArgs wraps a cobra argument validator so its errors exit with the
// usage code.
func usageArgs(v cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := v(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}

// run executes the CLI and maps errors to exit codes.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runWith(ctx, args, stdout, stderr, service.Options{})
}

// runWith is run on a service with these options.
func runWith(ctx context.Context, args []string, stdout, stderr io.Writer, svcOpts service.Options) int {
	root := newRootCmdWith(stdout, stderr, svcOpts)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintf(stderr, "%s: %v\n", brand.Binary, err)
	var ue usageError
	var fe findingsError
	switch {
	case errors.As(err, &ue):
		return exitUsage
	case errors.As(err, &fe):
		return exitFindings
	default:
		return exitRuntime
	}
}
