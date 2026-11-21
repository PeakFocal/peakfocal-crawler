// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"database/sql"
	"path/filepath"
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

// TestVersion1FileMigrates opens a schema-1 crawl file (Phase 1) with
// data and brings it to the current schema without losing rows.
func TestVersion1FileMigrates(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "v1.test"))
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	require.NoError(t, migrateWith(ctx, db, migrations()[:1]))
	_, err = db.ExecContext(ctx, "INSERT INTO urls(url, url_hash, host, state) VALUES ('http://h/', 1, 'h', 'done')")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO page_fields(url_id, source, title) VALUES (1, 'raw', 'Home')")
	require.NoError(t, err)
	require.NoError(t, migrateWith(ctx, db, migrations()))
	v, err := userVersion(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, SchemaVersion(), v)
	var orphan, jsOnly, rendered int
	var sh sql.NullInt64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT orphan, linked_only_after_js, rendered_inlinks FROM urls WHERE id = 1").Scan(&orphan, &jsOnly, &rendered))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT simhash FROM page_fields WHERE url_id = 1").Scan(&sh))
	assert.Zero(t, orphan+jsOnly+rendered)
	assert.False(t, sh.Valid)
}
