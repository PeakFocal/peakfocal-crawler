// SPDX-License-Identifier: Apache-2.0

package crawl

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fetch"
	"github.com/PeakFocal/peakfocal-crawler/internal/sitemap"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
	"github.com/PeakFocal/peakfocal-crawler/internal/urlx"
)

// maxSitemapFiles bounds how many sitemap files one crawl reads.
const maxSitemapFiles = 1000

// Seed writes a new crawl's starting URLs: the start URL (spider mode),
// the list (list mode) or the sitemap's entries (sitemap mode). In spider
// mode the sitemaps named in the start host's robots.txt are read and
// recorded, so pages can be compared with them, but their entries are not
// crawled. Seeding is idempotent; when it finishes it records
// store.MetaSeeded, so a crawl interrupted while seeding is seeded again
// on resume. A pause or stop request ends it early.
func (e *Engine) Seed(ctx context.Context) error {
	if err := e.seed(ctx); err != nil {
		return err
	}
	if e.request.Load() != reqNone {
		return nil
	}
	if err := e.w.Exec(ctx, store.SetMeta{Key: store.MetaSeeded, Value: "1"}); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return nil
}

func (e *Engine) seed(ctx context.Context) error {
	switch e.cfg.Mode {
	case config.ModeSpider:
		start, err := urlx.Parse(e.cfg.StartURL, nil, e.norm)
		if err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		if err := e.enqueueSeeds(ctx, []*url.URL{start}, ViaStart); err != nil {
			return err
		}
		rf, err := e.robots.Get(ctx, start)
		if err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		if err := e.readSitemaps(ctx, rf.Sitemaps, false); err != nil {
			return err
		}
		if e.cfg.Agent.LLMsTxt && e.request.Load() == reqNone {
			return e.fetchLLMsTxt(ctx, start)
		}
		return nil
	case config.ModeList:
		var seeds []*url.URL
		for _, s := range e.cfg.URLs {
			u, err := urlx.Parse(s, nil, e.norm)
			if err != nil {
				return fmt.Errorf("seed: %w", err)
			}
			seeds = append(seeds, u)
		}
		return e.enqueueSeeds(ctx, seeds, ViaList)
	case config.ModeSitemap:
		return e.readSitemaps(ctx, []string{e.cfg.SitemapURL}, true)
	}
	return fmt.Errorf("seed: unknown mode %q", e.cfg.Mode)
}

func (e *Engine) enqueueSeeds(ctx context.Context, seeds []*url.URL, via string) error {
	op := store.EnqueueURLs{}
	for _, u := range seeds {
		s := u.String()
		n := store.NewURL{URL: s, Hash: urlx.Hash(s), Host: strings.ToLower(u.Host), IsInternal: e.internal(u),
			DiscoveredVia: via, State: store.StateQueued}
		if !n.IsInternal && !e.cfg.Filters.CheckExternal {
			n.State, n.SkipReason = store.StateSkipped, ptr(SkipExternalNotChecked)
		}
		op.URLs = append(op.URLs, n)
	}
	if err := e.w.Exec(ctx, op); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return nil
}

// readSitemaps reads sitemap files breadth-first through sitemap indexes
// and records each one. With enqueue set, the entries are seeded.
func (e *Engine) readSitemaps(ctx context.Context, roots []string, enqueue bool) error {
	type item struct {
		url    string
		parent *string
	}
	var queue []item
	seen := map[string]bool{}
	for _, r := range roots {
		if u, err := urlx.Normalize(r, nil, e.norm); err == nil && !seen[u] {
			seen[u] = true
			queue = append(queue, item{url: u})
		}
	}
	for files := 0; len(queue) > 0 && files < maxSitemapFiles; files++ {
		if e.request.Load() != reqNone {
			return nil
		}
		it := queue[0]
		queue = queue[1:]
		rec := store.SaveSitemap{URL: it.url, Kind: "unknown", ParentURL: it.parent}
		resp, err := e.client.Do(ctx, fetch.Request{URL: it.url, Accept: "application/xml,text/xml;q=0.9,*/*;q=0.5"})
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("sitemaps: %w", ctx.Err())
			}
			rec.Error = ptr(err.Error())
		} else {
			rec.StatusCode = ptr(resp.StatusCode)
			rec.FetchedAt = ptr(resp.FetchedAt.UnixMilli())
			switch {
			case resp.StatusCode != http.StatusOK:
				rec.Error = ptr(fmt.Sprintf("status %d", resp.StatusCode))
			default:
				doc, perr := sitemap.Parse(bytes.NewReader(resp.Body))
				rec.Truncated = doc.TruncatedBy
				switch {
				case perr != nil && resp.Truncated:
					// The fetch limit cut a valid file short: not a broken sitemap.
					rec.Truncated = sitemap.TruncFetchLimit
				case perr != nil:
					rec.Error = ptr(perr.Error())
				}
				switch doc.Kind {
				case sitemap.KindIndex:
					rec.Kind = "index"
					for _, ref := range doc.Sitemaps {
						if u, err := urlx.Normalize(ref.Loc, nil, e.norm); err == nil && !seen[u] {
							seen[u] = true
							queue = append(queue, item{url: u, parent: ptr(it.url)})
						}
					}
				case sitemap.KindURLSet:
					rec.Kind = "urlset"
				}
				var seeds []*url.URL
				for _, entry := range doc.URLs {
					in := store.SitemapEntryInput{Loc: entry.Loc, Lastmod: strPtr(entry.Lastmod), Changefreq: strPtr(entry.Changefreq), Priority: entry.Priority}
					if u, err := urlx.Parse(entry.Loc, nil, e.norm); err == nil {
						in.Loc = u.String()
						in.Hash = ptr(urlx.Hash(in.Loc))
						seeds = append(seeds, u)
					}
					for _, a := range entry.Alternates {
						href := a.Href
						if n, err := urlx.Normalize(a.Href, nil, e.norm); err == nil {
							href = n
						}
						in.Alternates = append(in.Alternates, store.SitemapAlternateInput{Lang: a.Lang, Href: href})
					}
					rec.Entries = append(rec.Entries, in)
				}
				if enqueue && len(seeds) > 0 {
					if err := e.enqueueSeeds(ctx, seeds, ViaSitemap); err != nil {
						return err
					}
				}
			}
		}
		if err := e.w.Submit(ctx, rec); err != nil {
			return fmt.Errorf("sitemaps: %w", err)
		}
	}
	return nil
}
