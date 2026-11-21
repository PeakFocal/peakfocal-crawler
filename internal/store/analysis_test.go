// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalysisOpsRejectBadInput(t *testing.T) {
	ctx := context.Background()
	for name, op := range map[string]Op{
		"hreflang source": AnalyzeHreflang{Sitemap: []HreflangRow{{URLID: 1, Source: SourceRaw, Lang: "en", Href: "x"}}},
		"hreflang empty":  AnalyzeHreflang{Sitemap: []HreflangRow{{URLID: 1, Source: SourceSitemap}}},
		"chain path":      SaveCanonicalChains{Chains: []ChainRow{{URLID: 1, Length: 2, Path: "not json"}}},
	} {
		_, w, _ := newStore(t)
		require.Error(t, w.Exec(ctx, op), name)
	}
}

func TestAnalysisOnEmptyCrawl(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	for _, op := range []Op{Finalize{}, AnalyzeDuplicates{}, SaveNearDuplicates{Groups: [][]int64{{1}}}, AnalyzeRedirectChains{},
		SaveCanonicalChains{}, AnalyzeLinks{Orphans: true}, AnalyzeHreflang{}, AnalysisSummary{Spider: true}} {
		require.NoError(t, w.Exec(ctx, op))
	}
	sum, err := s.ReadSummary(ctx)
	require.NoError(t, err)
	assert.Zero(t, sum.Orphans)
	assert.Empty(t, sum.DuplicateGroups, "a one-member near group is not stored")
}

func TestReadSummaryMissing(t *testing.T) {
	s, _, _ := newStore(t)
	_, err := s.ReadSummary(context.Background())
	require.ErrorIs(t, err, ErrNotFound)
}
