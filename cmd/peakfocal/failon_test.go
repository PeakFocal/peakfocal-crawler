// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// incompleteSvc reports findings left incomplete by an interrupted re-run.
type incompleteSvc struct{ service.Unimplemented }

func (incompleteSvc) Status(context.Context, service.CrawlID) (service.Status, error) {
	return service.Status{State: service.StateComplete, FindingsIncomplete: true}, nil
}

// TestFailOnRefusesIncompleteFindings: --fail-on (crawl, resume and
// findings share it) fails rather than passing on partial findings.
func TestFailOnRefusesIncompleteFindings(t *testing.T) {
	err := failOnFindings(context.Background(), incompleteSvc{}, "c", "error")
	require.Error(t, err)
	require.Contains(t, err.Error(), "incomplete")
	var fe findingsError
	require.NotErrorAs(t, err, &fe, "not exit 3: the check could not be made")
	require.NoError(t, failOnFindings(context.Background(), incompleteSvc{}, "c", ""), "no --fail-on, no check")
}
