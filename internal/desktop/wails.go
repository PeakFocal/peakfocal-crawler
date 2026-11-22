// SPDX-License-Identifier: Apache-2.0

//go:build desktop

package desktop

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The custom events and their payload types. Registering them lets the
// binding generator emit typed listeners and makes Wails check every
// payload. Wails keeps this registry itself; it is written once here.
func init() {
	application.RegisterEvent[CrawlStats](EventCrawlStats)
	application.RegisterEvent[StateChange](EventCrawlState)
	application.RegisterEvent[DataChanged](EventCrawlChanged)
	application.RegisterEvent[JobProgress](EventJobProgress)
	application.RegisterEvent[OpenFile](EventOpenFile)
	application.RegisterEvent[MenuAction](EventMenu)
}

// ShutdownTimeout bounds how long closing the open crawls may take when
// the app quits.
const ShutdownTimeout = 15 * time.Second

// WailsEmitter sends events on the Wails application's event bus. Bind
// it to the application after creating it; events emitted before are
// dropped (none are: the services start with the application).
type WailsEmitter struct {
	mu  sync.Mutex
	app *application.App
}

// Bind sets the application whose bus carries the events.
func (w *WailsEmitter) Bind(app *application.App) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.app = app
}

// Emit implements Emitter.
func (w *WailsEmitter) Emit(name string, data any) {
	w.mu.Lock()
	app := w.app
	w.mu.Unlock()
	if app != nil {
		app.Event.Emit(name, data)
	}
}

// Services returns the services the webview may call.
func Services(a *App) []application.Service {
	return []application.Service{
		application.NewService(NewCrawlAPI(a)),
		application.NewService(NewDataAPI(a)),
		application.NewService(NewSettingsAPI(a)),
		application.NewService(NewExportAPI(a)),
		application.NewService(NewAnalysisAPI(a)),
	}
}

// Menu builds the application menu. Items that act on the interface emit
// EventMenu with their action; the shortcuts are the menu's accelerators
// (CmdOrCtrl is Command on macOS and Control elsewhere).
func Menu(app *application.App, em Emitter) *application.Menu {
	act := func(action string) func(*application.Context) {
		return func(*application.Context) { em.Emit(EventMenu, MenuAction{Action: action}) }
	}
	m := application.NewMenu()
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	file := m.AddSubmenu("File")
	file.Add("New crawl…").SetAccelerator("CmdOrCtrl+N").OnClick(act(MenuNewCrawl))
	file.Add("Open crawl file…").SetAccelerator("CmdOrCtrl+O").OnClick(act(MenuOpen))
	file.Add("Export…").SetAccelerator("CmdOrCtrl+E").OnClick(act(MenuExport))
	file.Add("Close crawl").SetAccelerator("CmdOrCtrl+W").OnClick(act(MenuClose))
	file.AddSeparator()
	file.Add("Profiles…").OnClick(act(MenuProfiles))
	file.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(act(MenuSettings))
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.Add("Quit").SetAccelerator("CmdOrCtrl+Q").OnClick(func(*application.Context) { app.Quit() })
	}
	// The EditMenu role binds Backspace and Ctrl+A as menu accelerators on
	// Linux and Windows, which swallow them before the web view sees them (a
	// text field could not delete or select all). Only macOS needs the role:
	// elsewhere the web view handles editing keys natively.
	if runtime.GOOS == "darwin" {
		m.AddRole(application.EditMenu)
	}
	view := m.AddSubmenu("View")
	view.Add("Overview").SetAccelerator("CmdOrCtrl+0").OnClick(act(MenuViewOverview))
	view.Add("All URLs").SetAccelerator("CmdOrCtrl+1").OnClick(act(MenuViewURLs))
	view.Add("Issues").SetAccelerator("CmdOrCtrl+2").OnClick(act(MenuViewIssues))
	view.Add("Raw vs rendered").SetAccelerator("CmdOrCtrl+3").OnClick(act(MenuViewCompare))
	view.Add("Agent view").SetAccelerator("CmdOrCtrl+4").OnClick(act(MenuViewAgent))
	view.Add("AI access audit").SetAccelerator("CmdOrCtrl+5").OnClick(act(MenuViewAIAccess))
	view.Add("Report").SetAccelerator("CmdOrCtrl+6").OnClick(act(MenuViewReport))
	view.Add("Site structure").SetAccelerator("CmdOrCtrl+7").OnClick(act(MenuViewStructure))
	view.Add("Duplicates").SetAccelerator("CmdOrCtrl+8").OnClick(act(MenuViewDuplicates))
	help := m.AddSubmenu("Help")
	help.Add("Keyboard shortcuts").OnClick(act(MenuShortcuts))
	help.Add("About").OnClick(act(MenuAbout))
	return m
}

// ServiceStartup ties the app's background work to the application's
// lifetime (called by Wails).
func (c *CrawlAPI) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	c.app.Startup(ctx)
	return nil
}

// ServiceShutdown closes every open crawl (called by Wails at exit).
func (c *CrawlAPI) ServiceShutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), ShutdownTimeout)
	defer cancel()
	return c.app.Shutdown(ctx)
}
