// SPDX-License-Identifier: Apache-2.0

//go:build desktop

package desktop

import (
	"context"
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
	}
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
