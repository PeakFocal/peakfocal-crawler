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
		"chain path": SaveCanonicalChains{Chains: []ChainRow{{URLID: 1, Length: 2, Path: "not json"}}},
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

// TestLinkedOnlyAfterJS: a page linked only from rendered DOMs is flagged
// even when it links to itself (an in-page anchor), and not when another
// page links to it in raw HTML.
func TestLinkedOnlyAfterJS(t *testing.T) {
	s, w, _ := newStore(t)
	ctx := context.Background()
	h := func(v int64) *int64 { return &v }
	require.NoError(t, w.Exec(ctx, EnqueueURLs{URLs: []NewURL{nu("http://h/", 1, 0, true), nu("http://h/js", 2, 1, true), nu("http://h/raw", 3, 1, true)}}))
	code := 200
	link := func(target string, hash int64, src Source) LinkInput {
		return LinkInput{LinkRow: LinkRow{TargetURL: target, Source: src, Element: "a", IsInternal: true}, TargetHash: h(hash)}
	}
	require.NoError(t, w.Exec(ctx, Result{URLID: 1, State: StateDone, StatusCode: &code,
		Links: []LinkInput{link("http://h/js", 2, SourceRendered), link("http://h/raw", 3, SourceRaw), link("http://h/raw", 3, SourceRendered)}}))
	require.NoError(t, w.Exec(ctx, Result{URLID: 2, State: StateDone, StatusCode: &code, Links: []LinkInput{link("http://h/js", 2, SourceRaw)}}))
	require.NoError(t, w.Exec(ctx, Result{URLID: 3, State: StateDone, StatusCode: &code}))
	require.NoError(t, w.Exec(ctx, Finalize{}))
	require.NoError(t, w.Exec(ctx, AnalyzeLinks{Orphans: true}))
	js, err := s.URLByAddress(ctx, "http://h/js")
	require.NoError(t, err)
	assert.True(t, js.LinkedOnlyAfterJS, "a self-link does not count as a raw inlink")
	assert.Equal(t, 1, js.RenderedInlinks)
	raw, err := s.URLByAddress(ctx, "http://h/raw")
	require.NoError(t, err)
	assert.False(t, raw.LinkedOnlyAfterJS)
	assert.False(t, raw.Orphan)
}

// TestVersion6FileMigratesToV7: a file written by v0.1.0 (schema 6) gains
// the schema 7 columns as NULL, which the rules read as "not recorded",
// never as "none found".
func TestVersion6FileMigratesToV7(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "v6.test"))
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	require.NoError(t, migrateWith(ctx, db, migrations()[:6]))
	_, err = db.ExecContext(ctx, "INSERT INTO urls(url, url_hash, host, state) VALUES ('http://h/', 1, 'h', 'done')")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO page_fields(url_id, source, title) VALUES (1, 'raw', 'Home')")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO sitemaps(url, kind, status_code, entries) VALUES ('http://h/s.xml', 'urlset', 200, 3)")
	require.NoError(t, err)
	require.NoError(t, migrateWith(ctx, db, migrations()))
	v, err := userVersion(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, 7, v)
	var body, trunc sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, "SELECT body_canonicals FROM page_fields WHERE url_id = 1").Scan(&body))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT truncated FROM sitemaps WHERE url = 'http://h/s.xml'").Scan(&trunc))
	assert.False(t, body.Valid)
	assert.False(t, trunc.Valid)
}
