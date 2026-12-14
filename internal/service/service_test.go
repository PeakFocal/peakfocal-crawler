// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

func TestStateMachine(t *testing.T) {
	allowed := map[State][]State{
		StateIdle:      {StateRunning, StateAnalysing},
		StateRunning:   {StatePausing, StateStopping, StateAnalysing},
		StatePausing:   {StatePaused, StateStopping},
		StatePaused:    {StateRunning, StateStopping},
		StateStopping:  {StateAnalysing},
		StateAnalysing: {StateComplete},
		StateComplete:  {StateRunning},
	}
	for _, from := range States() {
		for _, to := range States() {
			want := false
			for _, a := range allowed[from] {
				if a == to {
					want = true
				}
			}
			require.Equal(t, want, CanTransition(from, to), "%s -> %s", from, to)
		}
	}
	require.False(t, CanTransition("bogus", StateRunning))
	require.True(t, StatePaused.Terminal())
	require.False(t, StateRunning.Terminal())
}

func TestUnimplemented(t *testing.T) {
	ctx := context.Background()
	var s Service = Unimplemented{}
	_, err := s.Start(ctx, StartRequest{})
	require.ErrorIs(t, err, ErrNotImplemented)
	_, err = s.Report(ctx, "x", ReportRequest{})
	require.ErrorIs(t, err, ErrNotImplemented)
	_, err = s.InstallBrowser(ctx, InstallRequest{})
	require.ErrorIs(t, err, ErrConsent, "consent is checked before anything else")
	require.Equal(t, config.Default(), s.DefaultConfig(ctx))
	require.ErrorIs(t, s.ValidateConfig(ctx, config.Default()), ErrInvalid, "no start URL")
	c := config.Default()
	c.StartURL = "https://example.test/"
	require.NoError(t, s.ValidateConfig(ctx, c))
}

func TestRepresentationsMatchMCP(t *testing.T) {
	// handoff section 11, get_page
	want := []string{"metadata", "markdown", "raw", "rendered", "diff", "accessibility_tree", "links"}
	var got []string
	for _, r := range Representations() {
		got = append(got, string(r))
	}
	require.Equal(t, want, got)
}

func TestStoredFindingJSON(t *testing.T) {
	b, err := json.Marshal(StoredFinding{FindingID: 7, Finding: Finding{ID: "TITLE_MISSING"}})
	require.NoError(t, err)
	require.Contains(t, string(b), `"finding_id":7`)
	require.Contains(t, string(b), `"id":"TITLE_MISSING"`, "the finding's fields are inlined")
}

func TestStatusJSON(t *testing.T) {
	b, err := json.Marshal(Status{ID: "crawl", State: StateRunning})
	require.NoError(t, err)
	require.NotContains(t, string(b), "started_at", "zero times are omitted")
	require.Contains(t, string(b), `"state":"running"`)
}
