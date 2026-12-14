// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

func printBrowser(cmd *cobra.Command, opts *globalOptions, info service.BrowserInfo, verb string) error {
	out := cmd.OutOrStdout()
	if opts.json {
		if err := json.NewEncoder(out).Encode(info); err != nil {
			return fmt.Errorf("write result: %w", err)
		}
		return nil
	}
	if info.Source == service.BrowserNone {
		_, _ = fmt.Fprintf(out, "No browser found.\n")
	} else {
		_, _ = fmt.Fprintf(out, "%s %s browser: %s\n", verb, info.Source, info.Path)
		if info.Version != "" {
			_, _ = fmt.Fprintf(out, "  version: %s\n", info.Version)
		}
	}
	if info.Note != "" {
		_, _ = fmt.Fprintf(out, "  %s\n", info.Note)
	}
	return nil
}

func newBrowserCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "browser",
		Short: "Detect, install or remove the browser used for rendering",
		Long: "Rendering uses, in order: the browser given with --browser or " + service.EnvBrowser + ", an installed\n" +
			"Chrome, Chromium or Edge, then a chrome-headless-shell this command downloaded from Chrome for\n" +
			"Testing. Nothing is downloaded without \"" + brand.Binary + " browser install --yes\".",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	detect := &cobra.Command{
		Use:   "detect",
		Short: "Show the browser rendering would use, without downloading anything",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, err := opts.service().DetectBrowser(cmd.Context())
			if err != nil {
				return mapErr(err)
			}
			return printBrowser(cmd, opts, info, "Using")
		},
	}
	var yes bool
	install := &cobra.Command{
		Use:   "install",
		Short: "Download chrome-headless-shell from Chrome for Testing (needs --yes)",
		Long: "Download the Stable chrome-headless-shell for this platform from the official Chrome for Testing\n" +
			"endpoint over HTTPS into the user cache directory. This is the only download the tool makes\n" +
			"besides the crawl itself, and it happens only with --yes.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !yes {
				return usageError{errors.New("downloading a browser needs consent: run again with --yes")}
			}
			stderr := cmd.ErrOrStderr()
			last := int64(-1)
			info, err := opts.service().InstallBrowser(cmd.Context(), service.InstallRequest{Consent: true,
				Progress: func(p service.Progress) { last = reportDownload(stderr, p, last) }})
			if err != nil {
				return mapErr(err)
			}
			return printBrowser(cmd, opts, info, "Installed")
		},
	}
	install.Flags().BoolVarP(&yes, "yes", "y", false, "consent to the download")
	remove := &cobra.Command{
		Use:   "remove",
		Short: "Delete the managed browser (installed browsers are never touched)",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := opts.service().RemoveBrowser(cmd.Context()); err != nil {
				return mapErr(err)
			}
			if opts.json {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), `{"removed":true}`)
				return nil
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Removed the managed browser.")
			return nil
		},
	}
	cmd.AddCommand(detect, install, remove)
	return cmd
}

// reportDownload prints download progress to stderr at most every 5 %.
func reportDownload(w io.Writer, p service.Progress, last int64) int64 {
	if p.Total <= 0 {
		_, _ = fmt.Fprintf(w, "downloaded %d MB\n", p.Done>>20)
		return p.Done
	}
	pct := p.Done * 100 / p.Total
	if pct/5 == last/5 && pct != 100 {
		return last
	}
	_, _ = fmt.Fprintf(w, "downloading %d%% (%d of %d MB)\n", pct, p.Done>>20, p.Total>>20)
	return pct
}
