// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// versionInfo is the JSON shape of "peakfocal version --json".
type versionInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Date    string `json:"date,omitempty"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

func currentVersion() versionInfo {
	return versionInfo{
		Name:    brand.ProductName,
		Version: brand.Version,
		Commit:  brand.Commit,
		Date:    brand.Date,
		Go:      runtime.Version(),
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
	}
}

func newVersionCmd(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version and build information",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			v := currentVersion()
			out := cmd.OutOrStdout()
			if opts.json {
				enc := json.NewEncoder(out)
				if err := enc.Encode(v); err != nil {
					return fmt.Errorf("encode version: %w", err)
				}
				return nil
			}
			line := fmt.Sprintf("%s %s (%s, %s/%s)", v.Name, v.Version, v.Go, v.OS, v.Arch)
			if v.Commit != "" {
				line += " commit " + v.Commit
			}
			if v.Date != "" {
				line += " built " + v.Date
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	}
}
