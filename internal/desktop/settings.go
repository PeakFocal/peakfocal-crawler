// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// Licence is the licence of this tool.
const Licence = "Apache-2.0"

// SettingsAPI holds the app information, crawl settings and profiles,
// the browser status and the recent crawls.
type SettingsAPI struct{ app *App }

// NewSettingsAPI returns the settings service of a.
func NewSettingsAPI(a *App) *SettingsAPI { return &SettingsAPI{app: a} }

// AppInfo describes the running build.
type AppInfo struct {
	Name        string `json:"name"`
	ProductName string `json:"product_name"`
	Version     string `json:"version"`
	Commit      string `json:"commit,omitempty"`
	Date        string `json:"date,omitempty"`
	// Platform is the operating system and architecture, Go the Go
	// version the app was built with.
	Platform string `json:"platform"`
	Go       string `json:"go"`
	FileExt  string `json:"file_ext"`
	Licence  string `json:"licence"`
	// DataDir is where new crawl files are created.
	DataDir string `json:"data_dir"`
}

// AppInfo returns the product name, version and data directory.
func (s *SettingsAPI) AppInfo() AppInfo {
	return AppInfo{Name: brand.Name, ProductName: brand.ProductName, Version: brand.Version, Commit: brand.Commit,
		Date: brand.Date, Platform: runtime.GOOS + "/" + runtime.GOARCH, Go: runtime.Version(),
		FileExt: brand.FileExt, Licence: Licence, DataDir: s.app.dataDir}
}

// DefaultConfig returns the default crawl settings.
func (s *SettingsAPI) DefaultConfig(ctx context.Context) config.CrawlConfig {
	return s.app.svc.DefaultConfig(ctx)
}

// ValidateConfig checks a configuration for a crawl.
func (s *SettingsAPI) ValidateConfig(ctx context.Context, c config.CrawlConfig) error {
	if err := s.app.svc.ValidateConfig(ctx, c); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// UserAgents returns the user-agent presets in display order.
func (s *SettingsAPI) UserAgents() []config.UserAgentPreset { return config.UserAgentList() }

// Profiles returns the saved profile names.
func (s *SettingsAPI) Profiles(ctx context.Context) ([]string, error) {
	l, err := s.app.svc.ListProfiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("profiles: %w", err)
	}
	return l, nil
}

// LoadProfile returns a saved profile.
func (s *SettingsAPI) LoadProfile(ctx context.Context, name string) (config.CrawlConfig, error) {
	c, err := s.app.svc.LoadProfile(ctx, name)
	if err != nil {
		return config.CrawlConfig{}, fmt.Errorf("profile %s: %w", name, err)
	}
	return c, nil
}

// SaveProfile saves the settings of c as a profile. A profile holds
// settings, not a target: the start URL, URL list and sitemap URL are
// left out, so loading a profile never replaces the URL being crawled.
func (s *SettingsAPI) SaveProfile(ctx context.Context, name string, c config.CrawlConfig) error {
	c.StartURL, c.URLs, c.SitemapURL = "", nil, ""
	if err := s.app.svc.SaveProfile(ctx, name, c); err != nil {
		return fmt.Errorf("save profile %s: %w", name, err)
	}
	return nil
}

// DeleteProfile deletes a saved profile; when it was the active one, the
// defaults become active.
func (s *SettingsAPI) DeleteProfile(ctx context.Context, name string) error {
	if err := s.app.svc.DeleteProfile(ctx, name); err != nil {
		return fmt.Errorf("delete profile %s: %w", name, err)
	}
	return s.app.state.update(func(st *appState) {
		if st.ActiveProfile == name {
			st.ActiveProfile = ""
		}
	})
}

// RenameProfile renames a saved profile, keeping it active if it was.
func (s *SettingsAPI) RenameProfile(ctx context.Context, from, to string) error {
	to = strings.TrimSpace(to)
	if to == "" || to == from {
		return fmt.Errorf("rename profile: a new name is needed: %w", service.ErrInvalid)
	}
	names, err := s.app.svc.ListProfiles(ctx)
	if err != nil {
		return fmt.Errorf("rename profile: %w", err)
	}
	if slices.Contains(names, to) {
		return fmt.Errorf("rename profile: %q exists: %w", to, service.ErrInvalid)
	}
	c, err := s.app.svc.LoadProfile(ctx, from)
	if err != nil {
		return fmt.Errorf("rename profile %s: %w", from, err)
	}
	if err := s.app.svc.SaveProfile(ctx, to, c); err != nil {
		return fmt.Errorf("rename profile %s: %w", from, err)
	}
	if err := s.app.svc.DeleteProfile(ctx, from); err != nil {
		return fmt.Errorf("rename profile %s: %w", from, err)
	}
	return s.app.state.update(func(st *appState) {
		if st.ActiveProfile == from {
			st.ActiveProfile = to
		}
	})
}

// ActiveProfile is the profile the start screen crawls with.
type ActiveProfile struct {
	// Name is empty for the defaults.
	Name   string             `json:"name"`
	Config config.CrawlConfig `json:"config"`
	// Note explains a fallback to the defaults (the saved profile is gone
	// or no longer valid).
	Note string `json:"note,omitempty"`
}

// ActiveProfile returns the active profile and its settings.
func (s *SettingsAPI) ActiveProfile(ctx context.Context) (ActiveProfile, error) {
	st, err := s.app.state.read()
	if err != nil {
		return ActiveProfile{}, err
	}
	if st.ActiveProfile == "" {
		return ActiveProfile{Config: s.app.svc.DefaultConfig(ctx)}, nil
	}
	c, err := s.app.svc.LoadProfile(ctx, st.ActiveProfile)
	if err != nil {
		return ActiveProfile{Config: s.app.svc.DefaultConfig(ctx),
			Note: fmt.Sprintf("profile %q could not be loaded, so the defaults are used: %v", st.ActiveProfile, err)}, nil
	}
	return ActiveProfile{Name: st.ActiveProfile, Config: c}, nil
}

// SetActiveProfile makes a saved profile (or, with an empty name, the
// defaults) the active one.
func (s *SettingsAPI) SetActiveProfile(ctx context.Context, name string) error {
	if name != "" {
		if _, err := s.app.svc.LoadProfile(ctx, name); err != nil {
			return fmt.Errorf("profile %s: %w", name, err)
		}
	}
	return s.app.state.update(func(st *appState) { st.ActiveProfile = name })
}

// Recent returns the recent crawls, newest first, marking files that no
// longer exist.
func (s *SettingsAPI) Recent() ([]Recent, error) {
	st, err := s.app.state.read()
	if err != nil {
		return nil, err
	}
	for i := range st.Recent {
		if _, err := os.Stat(st.Recent[i].Path); errors.Is(err, os.ErrNotExist) {
			st.Recent[i].Missing = true
		}
	}
	return st.Recent, nil
}

// ForgetRecent removes a file from the recent list (not from disk).
func (s *SettingsAPI) ForgetRecent(path string) error {
	return s.app.state.update(func(st *appState) { st.Recent = forget(st.Recent, path) })
}

// Browser returns the browser rendering would use, without downloading.
func (s *SettingsAPI) Browser(ctx context.Context) (service.BrowserInfo, error) {
	b, err := s.app.svc.DetectBrowser(ctx)
	if err != nil {
		return service.BrowserInfo{}, fmt.Errorf("browser: %w", err)
	}
	return b, nil
}

// InstallBrowser downloads the managed browser in the background. Calling
// it is the user's consent: the interface calls it only from an explicit
// download button. Progress arrives as job events; it returns the job id.
func (s *SettingsAPI) InstallBrowser(_ context.Context) (string, error) {
	job, ctx := s.app.newJob(JobBrowser)
	if !s.app.spawn(func() {
		defer s.app.endJob(job)
		s.app.emitJob(JobProgress{JobID: job, Kind: JobBrowser, Stage: StageRunning, Total: -1})
		b, err := s.app.svc.InstallBrowser(ctx, service.InstallRequest{Consent: true, Progress: func(p service.Progress) {
			s.app.emitJob(JobProgress{JobID: job, Kind: JobBrowser, Stage: StageRunning, Detail: p.Stage, Done: p.Done, Total: p.Total})
		}})
		done := JobProgress{JobID: job, Kind: JobBrowser, Stage: StageDone, Total: -1, Path: b.Path, Detail: b.Version}
		if err != nil {
			done.Stage, done.Error = StageFailed, err.Error()
		}
		s.app.emitJob(done)
	}) {
		s.app.endJob(job)
		return "", fmt.Errorf("install browser: %w", errClosed)
	}
	return job, nil
}

// CancelJob cancels a running export or download.
func (s *SettingsAPI) CancelJob(id string) { s.app.CancelJob(id) }
