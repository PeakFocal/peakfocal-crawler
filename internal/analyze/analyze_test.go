// SPDX-License-Identifier: Apache-2.0

package analyze

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

func TestGroupNear(t *testing.T) {
	base := uint64(0xF0F0_1234_ABCD_9876)
	pages := []store.SimHashPage{
		{URLID: 1, SimHash: base, ContentHash: "a"},
		{URLID: 2, SimHash: base ^ 0b101, ContentHash: "b"},                 // 2 bits from 1
		{URLID: 3, SimHash: base ^ (1 << 40), ContentHash: "c"},             // 1 bit from 1, 3 from 2
		{URLID: 4, SimHash: ^base, ContentHash: "d"},                        // far from all
		{URLID: 5, SimHash: base ^ 0b1111, ContentHash: "e"},                // 4 bits from 1
		{URLID: 6, SimHash: base, ContentHash: "a"},                         // exact duplicate of 1
		{URLID: 7, SimHash: ^base ^ (1 << 63), ContentHash: "f"},            // 1 bit from 4
		{URLID: 8, SimHash: base ^ 0xffff_0000_0000_0000, ContentHash: "g"}, // one band differs entirely
	}
	groups := groupNear(pages, 3)
	require.Len(t, groups, 2, "%v", groups)
	assert.Equal(t, []int64{1, 2, 3, 5, 6}, groups[0], "5 joins through 2 (2 bits apart), 6 through 2 and 3")
	assert.Equal(t, []int64{4, 7}, groups[1])

	// With distance 1 only the closest pairs join; 6 is an exact duplicate
	// of 1 and does not join it.
	groups = groupNear(pages, 1)
	assert.Equal(t, [][]int64{{1, 3, 6}, {4, 7}}, groups)

	assert.Empty(t, groupNear(nil, 3))
	assert.Empty(t, groupNear(pages[:1], 3))
}

func edge(url, target string, id int64) store.CanonicalEdge {
	return store.CanonicalEdge{URLID: id, URL: url, Target: target}
}

func TestWalkChains(t *testing.T) {
	code := 200
	tid := int64(9)
	edges := map[string]store.CanonicalEdge{
		"a": edge("a", "b", 1),
		"b": edge("b", "c", 2),
		"c": {URLID: 3, URL: "c", Target: "d", TargetID: &tid, TargetCode: &code},
		"x": edge("x", "y", 4),
		"y": edge("y", "x", 5),
		"s": edge("s", "t", 6), // one step only: not a chain
	}
	chains := walkChains(edges, []string{"a", "b", "c", "x", "y", "s"})
	byStart := map[int64]store.ChainRow{}
	for _, c := range chains {
		byStart[c.URLID] = c
	}
	require.Len(t, byStart, 4, "%+v", chains)
	a := byStart[1]
	assert.Equal(t, 3, a.Length)
	assert.False(t, a.IsLoop)
	assert.Equal(t, "d", *a.FinalURL)
	assert.Equal(t, int64(9), *a.FinalURLID)
	assert.Equal(t, 200, *a.FinalStatus)
	var path []string
	require.NoError(t, json.Unmarshal([]byte(a.Path), &path))
	assert.Equal(t, []string{"a", "b", "c", "d"}, path)
	assert.Equal(t, 2, byStart[2].Length)
	assert.True(t, byStart[4].IsLoop)
	assert.Equal(t, 2, byStart[4].Length, "x -> y -> x")
	assert.True(t, byStart[5].IsLoop)
	assert.NotContains(t, byStart, int64(3), "c -> d is one step")
	assert.NotContains(t, byStart, int64(6))

	// A long chain stops at maxChain.
	long := map[string]store.CanonicalEdge{}
	var order []string
	for i := range 30 {
		u := string(rune('A' + i))
		long[u] = edge(u, string(rune('A'+i+1)), int64(i+1))
		order = append(order, u)
	}
	c := walkChains(long, order[:1])
	require.Len(t, c, 1)
	assert.Equal(t, maxChain, c[0].Length)
}

func TestSitemapHreflangLanguages(t *testing.T) {
	ctx := context.Background()
	st, err := store.Create(ctx, filepath.Join(t.TempDir(), "h.test"), store.Options{})
	require.NoError(t, err)
	w, err := st.NewWriter(store.WriterOptions{})
	require.NoError(t, err)
	defer func() { _ = w.Close(); _ = st.Close() }()
	h := int64(1)
	require.NoError(t, w.Exec(ctx, store.EnqueueURLs{URLs: []store.NewURL{{URL: "http://h/a", Hash: h, Host: "h", IsInternal: true,
		DiscoveredVia: "start", State: store.StateQueued}}}))
	require.NoError(t, w.Exec(ctx, store.SaveSitemap{URL: "http://h/s.xml", Kind: "urlset", Entries: []store.SitemapEntryInput{{
		Loc: "http://h/a", Hash: &h, Alternates: []store.SitemapAlternateInput{
			{Lang: "fr", Href: "http://h/fr"}, {Lang: "english", Href: "http://h/en"}, {Lang: "x-default", Href: "http://h/a"}}}}}))
	code := 200
	require.NoError(t, w.Exec(ctx, store.Result{URLID: 1, State: store.StateDone, StatusCode: &code}))
	require.NoError(t, hreflang(ctx, st, w))
	r, err := st.Query(ctx, query.Request{View: query.ViewHreflang, Fields: []string{"lang", "lang_valid", "has_return"},
		Sort: []query.Sort{{Field: "lang"}}})
	require.NoError(t, err)
	require.Len(t, r.Rows, 3)
	assert.Equal(t, []any{"english", false, nil}, r.Rows[0], "not a language code")
	assert.Equal(t, []any{"fr", true, nil}, r.Rows[1], "the target was not crawled: no return verdict")
	assert.Equal(t, []any{"x-default", true, true}, r.Rows[2], "a self-reference counts as returned")
}
