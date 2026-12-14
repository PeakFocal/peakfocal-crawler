// SPDX-License-Identifier: Apache-2.0

// Package analyze is the analysis pass that runs when a crawl's frontier
// empties or the crawl is stopped (handoff sections 5 and 7, lifecycle
// state "analysing"). It links what single pages could not: sitemap
// entries, link targets and inlink counts (store.Finalize), exact and
// near duplicates (A1, A6), redirect and canonical chains (A2), rendered
// inlinks, pages linked only after JavaScript (G3) and orphans (A3), the
// sitemap comparison (A4, as store.Summary counts and the sitemap view),
// sitemap hreflang and hreflang return links (D5, A5), and finally the
// site rules (handoff section 10). Every step
// rebuilds its results, so the pass can run again on a resumed crawl.
//
// SQL stays in internal/store: this package orders the steps and does
// the work that is easier in Go (SimHash grouping, chain walking,
// language-code checks).
package analyze

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/bits"
	"slices"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/parse"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Run runs the whole analysis pass on a crawl file. The writer must be
// the store's writer; Run waits for each step to commit.
func Run(ctx context.Context, st *store.Store, w *store.Writer, cfg config.CrawlConfig, log *slog.Logger) error {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	start := time.Now()
	spider := cfg.Mode == config.ModeSpider
	steps := []struct {
		name string
		run  func() error
	}{
		{"finalize", func() error { return w.Exec(ctx, store.Finalize{}) }},
		{"duplicates", func() error { return w.Exec(ctx, store.AnalyzeDuplicates{}) }},
		{"near duplicates", func() error { return nearDuplicates(ctx, st, w, cfg.Analysis.NearDuplicateDistance) }},
		{"redirect chains", func() error { return w.Exec(ctx, store.AnalyzeRedirectChains{}) }},
		{"canonical chains", func() error { return canonicalChains(ctx, st, w) }},
		{"links", func() error { return w.Exec(ctx, store.AnalyzeLinks{Orphans: cfg.Mode != config.ModeList}) }},
		{"hreflang", func() error { return hreflang(ctx, st, w) }},
		{"summary", func() error { return w.Exec(ctx, store.AnalysisSummary{Spider: spider}) }},
		// Site rules read what the steps above computed (handoff
		// section 10); page rules ran as each result was written.
		{"site rules", func() error { return siteRules(ctx, st, w, cfg) }},
	}
	for _, s := range steps {
		t := time.Now()
		if err := s.run(); err != nil {
			return fmt.Errorf("analysis: %s: %w", s.name, err)
		}
		log.Debug("analysis step", "step", s.name, "ms", time.Since(t).Milliseconds())
	}
	log.Info("analysis done", "ms", time.Since(start).Milliseconds())
	return nil
}

// maxBucket bounds the pages compared pairwise within one SimHash band
// value, so a degenerate bucket cannot make the pass quadratic.
const maxBucket = 2000

// nearDuplicates groups pages whose SimHashes are at most distance bits
// apart (A6). Candidate pairs come from four 16-bit bands: two 64-bit
// hashes within 3 bits share at least one band exactly (pigeonhole), as
// in Manku, Jain and Das Sarma (WWW 2007). For distances above 3 a pair
// sharing no band can be missed; the default is 3. Pairs that are exact
// duplicates (same content hash) are left to the exact groups.
func nearDuplicates(ctx context.Context, st *store.Store, w *store.Writer, distance int) error {
	if distance <= 0 {
		return w.Exec(ctx, store.SaveNearDuplicates{})
	}
	var pages []store.SimHashPage
	if err := st.EachSimHash(ctx, func(p store.SimHashPage) error {
		pages = append(pages, p)
		return nil
	}); err != nil {
		return err
	}
	return w.Exec(ctx, store.SaveNearDuplicates{Groups: groupNear(pages, distance)})
}

// groupNear returns the groups of near-duplicate pages, each sorted by
// URL id, ordered by their first id.
func groupNear(pages []store.SimHashPage, distance int) [][]int64 {
	parent := make([]int, len(pages))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	joined := make([]bool, len(pages))
	idx := make([]int, len(pages))
	for band := range 4 {
		shift := uint(16 * band)
		key := func(i int) uint64 { return (pages[i].SimHash >> shift) & 0xffff }
		for i := range idx {
			idx[i] = i
		}
		slices.SortFunc(idx, func(a, b int) int {
			if ka, kb := key(a), key(b); ka != kb {
				if ka < kb {
					return -1
				}
				return 1
			}
			return a - b
		})
		for lo := 0; lo < len(idx); {
			hi := lo + 1
			for hi < len(idx) && key(idx[hi]) == key(idx[lo]) {
				hi++
			}
			bucket := idx[lo:min(hi, lo+maxBucket)]
			for x := 0; x < len(bucket); x++ {
				for y := x + 1; y < len(bucket); y++ {
					a, b := pages[bucket[x]], pages[bucket[y]]
					if a.ContentHash != "" && a.ContentHash == b.ContentHash {
						continue
					}
					if bits.OnesCount64(a.SimHash^b.SimHash) <= distance {
						ra, rb := find(bucket[x]), find(bucket[y])
						if ra != rb {
							parent[ra] = rb
						}
						joined[bucket[x]], joined[bucket[y]] = true, true
					}
				}
			}
			lo = hi
		}
	}
	byRoot := map[int][]int64{}
	for i, p := range pages {
		if joined[i] {
			r := find(i)
			byRoot[r] = append(byRoot[r], p.URLID)
		}
	}
	var out [][]int64
	for _, g := range byRoot {
		if len(g) > 1 {
			slices.Sort(g)
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b []int64) int { return int(a[0] - b[0]) })
	return out
}

// maxChain bounds how far a canonical chain is followed.
const maxChain = 10

// canonicalChains walks canonical links (A2): page A names B as
// canonical, B names C, and so on. A chain of two or more steps, or one
// that comes back to a page already on it, is recorded.
func canonicalChains(ctx context.Context, st *store.Store, w *store.Writer) error {
	edges := map[string]store.CanonicalEdge{} // page URL -> its canonical edge
	var order []string
	if err := st.EachCanonicalEdge(ctx, func(e store.CanonicalEdge) error {
		edges[e.URL] = e
		order = append(order, e.URL)
		return nil
	}); err != nil {
		return err
	}
	return w.Exec(ctx, store.SaveCanonicalChains{Chains: walkChains(edges, order)})
}

func walkChains(edges map[string]store.CanonicalEdge, order []string) []store.ChainRow {
	var out []store.ChainRow
	for _, start := range order {
		e := edges[start]
		path := []string{start}
		seen := map[string]bool{start: true}
		loop := false
		cur := e
		for len(path) <= maxChain {
			path = append(path, cur.Target)
			if seen[cur.Target] {
				loop = true
				break
			}
			seen[cur.Target] = true
			next, ok := edges[cur.Target]
			if !ok {
				break
			}
			cur = next
		}
		hops := len(path) - 1
		if hops < 2 && !loop {
			continue
		}
		b, _ := json.Marshal(path)
		c := store.ChainRow{Kind: "canonical", URLID: e.URLID, Length: hops, IsLoop: loop, Path: string(b)}
		last := path[len(path)-1]
		c.FinalURL = &last
		if !loop {
			c.FinalURLID, c.FinalStatus = cur.TargetID, cur.TargetCode
		}
		out = append(out, c)
	}
	return out
}

// hreflang stores the sitemap's hreflang annotations of crawled entries,
// checks their language values and computes return links.
func hreflang(ctx context.Context, st *store.Store, w *store.Writer) error {
	if err := w.Exec(ctx, store.AnalyzeHreflang{}); err != nil {
		return err
	}
	langs, err := st.SitemapHreflangLangs(ctx)
	if err != nil {
		return err
	}
	var valid []string
	for _, l := range langs {
		if parse.ValidHreflang(l) {
			valid = append(valid, l)
		}
	}
	return w.Exec(ctx, store.SetSitemapHreflangValid{Valid: valid})
}

// siteRules replaces the findings of the site rules (and refreshes every
// finding's evidence sample).
func siteRules(ctx context.Context, st *store.Store, w *store.Writer, cfg config.CrawlConfig) error {
	run, err := rules.NewRunner(cfg.Rules)
	if err != nil {
		return err
	}
	return run.Site(ctx, st, w)
}
