// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"fmt"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// UpdateSettings is the update-check setting (PRD question 9: the
// desktop app checks, with a visible setting to turn it off; the CLI
// never checks).
type UpdateSettings struct {
	// Enabled is the user's choice; on by default.
	Enabled bool `json:"enabled"`
	// Endpoint is where the check reads the latest release, and
	// Configured says whether it is a real address: this build has only a
	// placeholder, so nothing is ever contacted.
	Endpoint   string `json:"endpoint"`
	Configured bool   `json:"configured"`
}

// UpdateSettings returns the update-check setting.
func (s *SettingsAPI) UpdateSettings() (UpdateSettings, error) {
	st, err := s.app.state.read()
	if err != nil {
		return UpdateSettings{}, err
	}
	return UpdateSettings{Enabled: st.updateCheck(), Endpoint: s.app.updateURL,
		Configured: service.UpdateEndpointConfigured(s.app.updateURL)}, nil
}

// SetUpdateCheck turns the update check on or off.
func (s *SettingsAPI) SetUpdateCheck(enabled bool) error {
	return s.app.state.update(func(st *appState) { st.UpdateCheck = &enabled })
}

// CheckForUpdate checks for a newer release when the setting is on. With
// the setting off it contacts nothing and says so.
func (s *SettingsAPI) CheckForUpdate(ctx context.Context) (service.UpdateInfo, error) {
	st, err := s.app.state.read()
	if err != nil {
		return service.UpdateInfo{}, err
	}
	if !st.updateCheck() {
		return service.UpdateInfo{Current: brand.Version, Note: "the update check is turned off"}, nil
	}
	info, err := s.app.svc.CheckUpdate(ctx, service.UpdateRequest{Endpoint: s.app.updateURL, Current: brand.Version})
	if err != nil {
		return service.UpdateInfo{}, fmt.Errorf("update check: %w", err)
	}
	return info, nil
}
