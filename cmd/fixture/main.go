// SPDX-License-Identifier: Apache-2.0

// Command fixture runs the fixture site standalone, for CLI tests that
// kill and resume a crawl in a separate process, and for manual testing.
//
//	go run ./cmd/fixture -addr 127.0.0.1:8080 -external-addr 127.0.0.1:8081
//
// It prints one line, "main=<url> external=<url>", once both hosts listen,
// and runs until interrupted.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		slog.Error("fixture", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("fixture", flag.ContinueOnError)
	d := fixturesite.DefaultOptions()
	addr := fs.String("addr", "127.0.0.1:8080", "listen address of the main host")
	extAddr := fs.String("external-addr", "127.0.0.1:8081", "listen address of the external host")
	slow := fs.Duration("slow", d.SlowDelay, "delay of /slow/page")
	hang := fs.Duration("hang", d.HangDelay, "delay of /slow/hang")
	oversize := fs.Int64("oversize", d.OversizeBytes, "body size of /large/* in bytes")
	generated := fs.Int("generated", d.GeneratedPages, "number of /gen/N pages")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	site, err := fixturesite.Start(ctx, fixturesite.Options{
		SlowDelay: *slow, HangDelay: *hang, OversizeBytes: *oversize, GeneratedPages: *generated,
	}, *addr, *extAddr)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	defer site.Close()
	if _, err := fmt.Fprintf(out, "main=%s external=%s\n", site.URL, site.ExternalURL); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	<-ctx.Done()
	return nil
}
