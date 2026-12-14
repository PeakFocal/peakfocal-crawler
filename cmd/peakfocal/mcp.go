// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"log/slog"
	"os"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/mcp"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// mcpFlags are the operator's settings of the MCP server. Each can also
// come from the environment (flag wins).
type mcpFlags struct {
	dataDir, exportDir, policy, logLevel string
	maxBytes, maxURLs, maxDepth, running int
}

// envOr returns the environment variable name (with the product prefix)
// or def.
func envOr(name, def string) string {
	if v, ok := os.LookupEnv(brand.EnvPrefix + name); ok && v != "" {
		return v
	}
	return def
}

func newMCPCmd(_ *globalOptions) *cobra.Command {
	f := &mcpFlags{}
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Start the MCP server on stdio",
		Long: "Start the MCP server for AI agents on standard input and output (six tools: crawl_start, crawl_status,\n" +
			"query, get_page, get_findings, export_report). Crawl files live in --data-dir; a crawl ID is a file's name\n" +
			"without " + brand.FileExt + ". Agents cannot change the network policy, the directories or the limits: they are\n" +
			"set here. The default network policy is strict (no private, loopback or link-local addresses); use\n" +
			"--network-policy local to let agents crawl localhost and private hosts. The server stops when stdin closes,\n" +
			"leaving running crawls resumable with '" + brand.Binary + " resume'. Environment: " + brand.EnvPrefix + "DATA_DIR,\n" +
			brand.EnvPrefix + "EXPORT_DIR, " + brand.EnvPrefix + "NETWORK_POLICY, " + brand.EnvPrefix + "MCP_MAX_RESPONSE_BYTES.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			policy := config.NetworkPolicy(f.policy)
			if policy != config.PolicyStrict && policy != config.PolicyLocal {
				return usageError{fmt.Errorf("--network-policy %q must be strict or local", f.policy)}
			}
			var level slog.Level
			if err := level.UnmarshalText([]byte(f.logLevel)); err != nil {
				return usageError{fmt.Errorf("--log-level %q: %w", f.logLevel, err)}
			}
			dataDir := f.dataDir
			if dataDir == "" {
				d, err := config.DefaultDataDir()
				if err != nil {
					return err
				}
				dataDir = d
			}
			// stdout carries the protocol; logs go to stderr.
			logger := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: level}))
			defaults := func() config.CrawlConfig {
				c := config.MCPDefaults()
				c.Network = policy
				return c
			}
			svc := service.New(service.Options{DataDir: dataDir, Defaults: defaults, Logger: logger})
			srv, err := mcp.New(svc, mcp.Options{Version: brand.Version, DataDir: dataDir, ExportDir: f.exportDir,
				MaxResponseBytes: f.maxBytes, MaxURLs: f.maxURLs, MaxDepth: f.maxDepth, MaxRunning: f.running, Logger: logger})
			if err != nil {
				return usageError{err}
			}
			logger.Info("MCP server ready", "data_dir", srv.DataDir(), "export_dir", srv.ExportDir(), "network_policy", policy)
			return srv.Run(cmd.Context(), &sdk.StdioTransport{})
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.dataDir, "data-dir", envOr("DATA_DIR", ""), "directory of crawl files (default <user config dir>/"+brand.Binary+"/crawls)")
	fl.StringVar(&f.exportDir, "export-dir", envOr("EXPORT_DIR", ""), "directory export_report writes to (default <data-dir>/exports)")
	fl.StringVar(&f.policy, "network-policy", envOr("NETWORK_POLICY", string(config.PolicyStrict)), "strict or local (local allows private and loopback addresses)")
	fl.IntVar(&f.maxBytes, "max-response-bytes", envInt("MCP_MAX_RESPONSE_BYTES", mcp.DefaultMaxResponseBytes),
		fmt.Sprintf("cap on each tool answer, %d to %d bytes", mcp.MinMaxResponseBytes, mcp.MaxMaxResponseBytes))
	fl.IntVar(&f.maxURLs, "max-urls", 0, "default and ceiling of a crawl's URLs (0: 500)")
	fl.IntVar(&f.maxDepth, "max-depth", 0, "default and ceiling of a crawl's depth (0: 10)")
	fl.IntVar(&f.running, "max-running", 0, fmt.Sprintf("crawls that may run at once (0: %d)", mcp.DefaultMaxRunning))
	fl.StringVar(&f.logLevel, "log-level", "warn", "stderr log level: debug, info, warn or error")
	return cmd
}

func envInt(name string, def int) int {
	var n int
	if _, err := fmt.Sscan(envOr(name, ""), &n); err == nil {
		return n
	}
	return def
}
