// SPDX-License-Identifier: Apache-2.0

// Command sitewise is the CLI and MCP entry point. It is a thin interface:
// every command calls internal/service and nothing below it (ADR 0008).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
