// SPDX-License-Identifier: Apache-2.0

//go:build desktop

// The desktop app (Phase 5): a Wails v3 shell around the same service
// layer the CLI and MCP server use. It is built only with the desktop tag
// (wails3 build, or go build -tags desktop), so CGO_ENABLED=0 builds of
// the CLI and core never compile Wails (ADR 0008). On Linux without
// webkitgtk-6.0 add the gtk3 tag.
package main

import (
	"embed"
	"fmt"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/desktop"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// The built front end (frontend/dist), served to the webview from the
// binary: the webview loads nothing else.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	dataDir, err := desktop.DefaultDataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	svc := service.New(service.Options{DataDir: dataDir, Logger: logger})
	em := &desktop.WailsEmitter{}
	core, err := desktop.New(desktop.Options{Service: svc, Emitter: em, DataDir: dataDir, Logger: logger})
	if err != nil {
		return err
	}
	// A crawl file passed on the command line (the file association's
	// launch) is opened once the interface asks for pending opens.
	for _, p := range desktop.CrawlFilesIn("", os.Args[1:]) {
		core.RequestOpen(p)
	}
	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        brand.Name,
		Description: brand.ProductName,
		Services:    desktop.Services(core),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Crawl files open in this app (build/config.yml declares the
		// association for the installers).
		FileAssociations: []string{brand.FileExt},
		// A second launch (opening another crawl file from the file
		// manager) hands its files to the running app and exits.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: desktop.AppID,
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				for _, p := range desktop.CrawlFilesIn(d.WorkingDir, d.Args) {
					core.RequestOpen(p)
				}
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Logger: logger,
	})
	em.Bind(app)
	// macOS and the Linux and Windows argument path report the file
	// through this event.
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
		if p := e.Context().Filename(); p != "" {
			core.RequestOpen(p)
		}
	})
	menu := desktop.Menu(app, em)
	app.Menu.Set(menu)
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            brand.Name,
		Width:            1440,
		Height:           900,
		MinWidth:         1024,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(14, 16, 19),
		URL:              "/",
		Linux:            application.LinuxWindow{Menu: menu},
	})
	if err := app.Run(); err != nil {
		return fmt.Errorf("desktop app: %w", err)
	}
	return nil
}
