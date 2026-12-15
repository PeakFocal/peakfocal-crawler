// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/language"

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Site checks run in the analysis pass, after the steps whose results
// they read. They stream facts from SiteData and emit one hit per URL.

type siteRule struct {
	m     Meta
	check func(ctx context.Context, data SiteData, p Params, emit func(Hit) error) error
}

func (r siteRule) Meta() Meta { return r.m }

func (r siteRule) CheckSite(ctx context.Context, data SiteData, p Params, emit func(Hit) error) error {
	return r.check(ctx, data, p, emit)
}

// site declares a site rule; the scope and kind are filled in.
func site(m Meta, check func(context.Context, SiteData, Params, func(Hit) error) error) Rule {
	m.Scope, m.Kind = ScopeSite, KindDeterministic
	m.Effort, m.Impact = priorityOf(m.ID)
	return siteRule{m: m, check: check}
}

// grouper collects consecutive facts of one URL into one hit. Facts are
// counted once per key (a link target, an image source, an hreflang
// annotation), so the copy of a raw link or image that the rendered DOM
// holds too is not counted twice; the store streams raw facts before
// rendered ones, so the raw copy is the one shown.
type grouper struct {
	emit     func(Hit) error
	cur      Hit
	keys     map[string]bool
	observed func(n int, first Evidence) string
}

func (g *grouper) add(id int64, url, key string, ev Evidence) error {
	if len(g.keys) > 0 && id != g.cur.URLID {
		if err := g.flush(); err != nil {
			return err
		}
	}
	if len(g.keys) == 0 {
		g.cur, g.keys = Hit{URLID: id, URL: url}, map[string]bool{}
	}
	if g.keys[key] {
		return nil
	}
	g.keys[key] = true
	if len(g.cur.Evidence) < maxEvidence {
		g.cur.Evidence = append(g.cur.Evidence, ev)
	}
	return nil
}

func (g *grouper) flush() error {
	if len(g.keys) == 0 {
		return nil
	}
	g.cur.Observed = g.observed(len(g.keys), g.cur.Evidence[0])
	g.keys = nil
	return g.emit(g.cur)
}

func statusText(state store.URLState, status *int, errText *string) string {
	if state == store.StateFailed || status == nil {
		if e := deref(errText); e != "" {
			return "fetch failed: " + e
		}
		return "fetch failed"
	}
	return strconv.Itoa(*status)
}

func brokenLinks(internal bool) func(context.Context, SiteData, Params, func(Hit) error) error {
	return func(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
		g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
			return fmt.Sprintf("The page links to %d URL(s) that answer with an error, first: %s.", n, e.Value)
		}}
		err := data.EachLinkToError(ctx, func(l store.LinkToError) error {
			if l.TargetInternal != internal {
				return nil
			}
			if l.TargetState != store.StateFailed && (l.TargetStatus == nil || *l.TargetStatus < 400) {
				return nil
			}
			return g.add(l.SourceID, l.SourceURL, l.TargetURL, Evidence{URL: l.SourceURL, Source: string(l.Source), Field: "link",
				Value: l.TargetURL + " (" + statusText(l.TargetState, l.TargetStatus, l.TargetError) + ")"})
		})
		if err != nil {
			return err
		}
		return g.flush()
	}
}

var (
	checkBrokenInternalLinks = brokenLinks(true)
	checkBrokenExternalLinks = brokenLinks(false)
)

func isLoop(errText *string) bool { return strings.Contains(deref(errText), "redirect loop") }

// isTooMany reports a chain the crawler stopped at its hop limit. The URL
// where it stopped is fetched on its own, so that URL's status (another
// 3xx) is not the failure: the length of the chain is.
func isTooMany(errText *string) bool { return strings.Contains(deref(errText), "too many redirects") }

func checkRedirectChain(ctx context.Context, data SiteData, p Params, emit func(Hit) error) error {
	limit := int(p["max_hops"])
	return data.EachRedirect(ctx, func(r store.RedirectFact) error {
		if r.Hops <= limit || isLoop(r.Error) {
			return nil
		}
		final := deref(r.FinalURL)
		return emit(Hit{URLID: r.URLID, URL: r.URL,
			Observed: fmt.Sprintf("The URL takes %d redirects to reach %s (maximum %d).", r.Hops, final, limit),
			Evidence: []Evidence{{URL: r.URL, Source: EvidenceResponse, Field: "redirect_hops", Value: strconv.Itoa(r.Hops)},
				{URL: r.URL, Source: EvidenceResponse, Field: "final_url", Value: final}}})
	})
}

func checkRedirectLoop(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachChain(ctx, "redirect", func(c store.ChainFact) error {
		if !c.IsLoop {
			return nil
		}
		return emit(Hit{URLID: c.URLID, URL: c.URL, Observed: "The URL's redirects loop: " + chainText(c.Path) + ".",
			Evidence: []Evidence{{URL: c.URL, Source: EvidenceResponse, Field: "redirect_path", Value: chainText(c.Path)}}})
	})
}

func chainText(path string) string {
	var p []string
	if err := json.Unmarshal([]byte(path), &p); err != nil {
		return path
	}
	return strings.Join(p, " -> ")
}

func checkRedirectToError(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachRedirect(ctx, func(r store.RedirectFact) error {
		if isLoop(r.Error) {
			return nil
		}
		final := deref(r.FinalURL)
		var why string
		switch {
		case deref(r.Error) != "" && (r.FinalState == nil || final == "" || isTooMany(r.Error)):
			why = "the redirect fails: " + deref(r.Error)
		case r.FinalState != nil && *r.FinalState == store.StateFailed:
			why = final + " could not be fetched"
		case r.FinalStatus != nil && (*r.FinalStatus < 200 || *r.FinalStatus >= 300):
			why = fmt.Sprintf("%s answers %d", final, *r.FinalStatus)
		default:
			return nil
		}
		return emit(Hit{URLID: r.URLID, URL: r.URL, Observed: "The URL redirects, and " + why + ".",
			Evidence: []Evidence{{URL: r.URL, Source: EvidenceResponse, Field: "redirect", Value: why}}})
	})
}

func checkCanonicalToNon200(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachCanonicalEdge(ctx, func(e store.CanonicalEdge) error {
		if e.TargetID == nil || e.TargetState == nil {
			return nil
		}
		var got string
		switch {
		case *e.TargetState == string(store.StateFailed):
			got = "could not be fetched"
		case e.TargetCode != nil && *e.TargetCode != 200:
			got = "answers " + strconv.Itoa(*e.TargetCode)
		default:
			return nil
		}
		src := EvidenceRaw
		if e.FromHeader {
			src = EvidenceHeader
		}
		return emit(Hit{URLID: e.URLID, URL: e.URL, Observed: "The canonical URL " + e.Target + " " + got + ".",
			Evidence: []Evidence{{URL: e.URL, Source: src, Field: "canonical", Value: e.Target + " (" + got + ")"}}})
	})
}

// checkDuplicate reports members of the duplicate groups of one kind
// (built by the analysis among indexable pages).
func checkDuplicate(kind, field string) func(context.Context, SiteData, Params, func(Hit) error) error {
	return func(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
		return data.EachDuplicateMember(ctx, kind, func(m store.DuplicateMember) error {
			if m.Size < 2 {
				return nil
			}
			var observed string
			ev := Evidence{URL: m.URL, Source: EvidenceRaw, Field: field, Value: deref(m.Value)}
			if field == "" {
				observed = fmt.Sprintf("The page has the same visible text as %d other indexable page(s).", m.Size-1)
				ev.Field, ev.Value = "content_group", strconv.FormatInt(m.GroupID, 10)
			} else {
				observed = fmt.Sprintf("%d other indexable page(s) have the same %s: %s.", m.Size-1, strings.ReplaceAll(field, "_", " "), quote(deref(m.Value)))
			}
			return emit(Hit{URLID: m.URLID, URL: m.URL, Observed: observed, Evidence: []Evidence{ev}})
		})
	}
}

func checkCanonicalChain(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachChain(ctx, "canonical", func(c store.ChainFact) error {
		observed := fmt.Sprintf("The canonical URL names another canonical URL: %s.", chainText(c.Path))
		if c.IsLoop {
			observed = fmt.Sprintf("The canonical URLs loop: %s.", chainText(c.Path))
		}
		return emit(Hit{URLID: c.URLID, URL: c.URL, Observed: observed,
			Evidence: []Evidence{{URL: c.URL, Source: EvidenceRaw, Field: "canonical_path", Value: chainText(c.Path)}}})
	})
}

func hreflangEvidence(h store.HreflangFact) Evidence {
	return Evidence{URL: h.URL, Source: string(h.Source), Field: "hreflang", Value: h.Lang + " " + h.Href}
}

func checkHreflangNoReturn(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
		return fmt.Sprintf("%d hreflang alternate(s) do not link back to the page, first: %s.", n, e.Value)
	}}
	if err := data.EachHreflang(ctx, func(h store.HreflangFact) error {
		if h.HasReturn == nil || *h.HasReturn {
			return nil
		}
		return g.add(h.URLID, h.URL, h.Lang+" "+h.Href, hreflangEvidence(h))
	}); err != nil {
		return err
	}
	return g.flush()
}

// googleHreflang reports whether an hreflang value has a form Google's
// localized-versions page supports: x-default, or an ISO 639-1 language
// code, optionally followed by an ISO 15924 script ("zh-Hant") and an
// officially assigned ISO 3166-1 Alpha 2 region ("Only language codes
// listed in ISO 639-1 and region codes listed in ISO 3166-1 Alpha 2 are
// supported; ... es-419, aren't supported"; reserved codes such as EU,
// UN or UK have no effect). Case does not matter. This is stricter than
// BCP 47 well-formedness (hreflang.lang_valid).
func googleHreflang(v string) bool {
	v = strings.TrimSpace(v)
	if strings.EqualFold(v, "x-default") {
		return true
	}
	parts := strings.Split(v, "-")
	if len(parts) > 3 || len(parts[0]) != 2 {
		return false
	}
	b, err := language.ParseBase(parts[0])
	if err != nil || b.String() != strings.ToLower(parts[0]) || withdrawnLanguage(strings.ToLower(parts[0])) {
		return false // not a current ISO 639-1 code
	}
	rest := parts[1:]
	if len(rest) > 0 && len(rest[0]) == 4 {
		if _, err := language.ParseScript(rest[0]); err != nil {
			return false
		}
		rest = rest[1:]
	}
	switch len(rest) {
	case 0:
		return true
	case 1:
		reg := strings.ToUpper(rest[0])
		if len(reg) != 2 || notAssignedRegion(reg) {
			return false
		}
		r, err := language.ParseRegion(reg)
		return err == nil && r.String() == reg && r.IsCountry()
	}
	return false
}

// withdrawnLanguage lists ISO 639-1 codes withdrawn from the standard
// (replaced by he, id, yi, jv and ro), which the language package still
// parses.
func withdrawnLanguage(l string) bool {
	switch l {
	case "iw", "in", "ji", "jw", "mo":
		return true
	}
	return false
}

// notAssignedRegion lists two-letter codes that ISO 3166-1 reserves
// (exceptionally or transitionally) or leaves user-assigned rather than
// assigning to a country; Google says reserved codes have no effect.
func notAssignedRegion(r string) bool {
	switch r {
	case "AC", "CP", "DG", "EA", "EU", "EZ", "FX", "IC", "SU", "TA", "UK", "UN", // exceptionally reserved
		"AN", "BU", "CS", "NT", "TP", "YU", "ZR", // transitionally reserved
		"XK": // user-assigned
		return true
	}
	return false
}

func checkHreflangInvalid(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
		return fmt.Sprintf("%d hreflang value(s) are not language codes Google supports, first: %s.", n, e.Value)
	}}
	if err := data.EachHreflang(ctx, func(h store.HreflangFact) error {
		if googleHreflang(h.Lang) {
			return nil
		}
		return g.add(h.URLID, h.URL, h.Lang+" "+h.Href, hreflangEvidence(h))
	}); err != nil {
		return err
	}
	return g.flush()
}

// hreflangMethod groups hreflang sources by annotation method: the raw
// HTML and the rendered DOM are one method.
func hreflangMethod(s store.Source) string {
	if s == store.SourceRendered {
		return string(store.SourceRaw)
	}
	return string(s)
}

func checkHreflangMissingSelf(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	type method struct {
		self bool
		ev   Evidence
	}
	var cur int64
	var url string
	methods := map[string]*method{}
	var order []string
	flush := func() error {
		var missing []Evidence
		for _, m := range order {
			if !methods[m].self {
				missing = append(missing, methods[m].ev)
			}
		}
		if len(missing) > 0 {
			names := make([]string, 0, len(missing))
			for _, e := range missing {
				names = append(names, e.Source)
			}
			if err := emit(Hit{URLID: cur, URL: url, Evidence: missing,
				Observed: "The page's hreflang annotations (" + strings.Join(names, ", ") + ") do not include the page itself."}); err != nil {
				return err
			}
		}
		methods, order = map[string]*method{}, nil
		return nil
	}
	if err := data.EachHreflang(ctx, func(h store.HreflangFact) error {
		if h.URLID != cur {
			if err := flush(); err != nil {
				return err
			}
			cur, url = h.URLID, h.URL
		}
		k := hreflangMethod(h.Source)
		m, ok := methods[k]
		if !ok {
			m = &method{ev: Evidence{URL: h.URL, Source: k, Field: "hreflang", Value: h.Lang + " " + h.Href}}
			methods[k] = m
			order = append(order, k)
		}
		if (h.TargetID != nil && *h.TargetID == h.URLID) || h.Href == h.URL {
			m.self = true
		}
		return nil
	}); err != nil {
		return err
	}
	return flush()
}

func checkImageOversized(ctx context.Context, data SiteData, p Params, emit func(Hit) error) error {
	limit := int64(p["max_kb"] * 1024)
	g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
		return fmt.Sprintf("%d image(s) on the page are larger than %s KB, first: %s.", n, strconv.FormatFloat(p["max_kb"], 'f', -1, 64), e.Value)
	}}
	if err := data.EachCheckedImage(ctx, func(im store.ImageFact) error {
		if im.SrcState != store.StateDone || im.SrcBytes == nil || *im.SrcBytes <= limit {
			return nil
		}
		return g.add(im.PageID, im.PageURL, im.Src, Evidence{URL: im.PageURL, Source: string(im.Source), Field: "img_src",
			Value: fmt.Sprintf("%s (%d bytes)", im.Src, *im.SrcBytes)})
	}); err != nil {
		return err
	}
	return g.flush()
}

func checkImageBroken(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	g := &grouper{emit: emit, observed: func(n int, e Evidence) string {
		return fmt.Sprintf("%d image(s) on the page answer with an error, first: %s.", n, e.Value)
	}}
	if err := data.EachCheckedImage(ctx, func(im store.ImageFact) error {
		if im.SrcState != store.StateFailed && (im.SrcStatus == nil || *im.SrcStatus < 400) {
			return nil
		}
		return g.add(im.PageID, im.PageURL, im.Src, Evidence{URL: im.PageURL, Source: string(im.Source), Field: "img_src",
			Value: im.Src + " (" + statusText(im.SrcState, im.SrcStatus, im.SrcError) + ")"})
	}); err != nil {
		return err
	}
	return g.flush()
}

func checkSitemapNon200(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachSitemapPage(ctx, func(f store.PageFact) error {
		if f.State == store.StateDone && f.Status != nil && *f.Status == 200 {
			return nil
		}
		got := statusText(f.State, f.Status, f.Error)
		return emit(Hit{URLID: f.URLID, URL: f.URL, Observed: "A sitemap lists this URL, which answers " + got + ".",
			Evidence: []Evidence{{URL: f.URL, Source: EvidenceSitemap, Field: "status", Value: got}}})
	})
}

func checkSitemapNonIndexable(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachSitemapPage(ctx, func(f store.PageFact) error {
		reason := deref(f.IndexabilityReason)
		if f.Status == nil || *f.Status != 200 || (reason != "noindex" && reason != "canonicalised") {
			return nil
		}
		return emit(Hit{URLID: f.URLID, URL: f.URL, Observed: "A sitemap lists this URL, which is not indexable (" + reason + ").",
			Evidence: []Evidence{{URL: f.URL, Source: EvidenceSitemap, Field: "indexability", Value: reason}}})
	})
}

func checkOrphan(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return data.EachPage(ctx, func(f store.PageFact) error {
		if !f.Orphan {
			return nil
		}
		return emit(Hit{URLID: f.URLID, URL: f.URL, Observed: "No crawled page links to this page.",
			Evidence: []Evidence{{URL: f.URL, Source: EvidenceRaw, Field: "inlinks", Value: "0"}}})
	})
}

func checkNotInSitemap(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	n, err := data.SitemapURLCount(ctx)
	if err != nil || n == 0 {
		// Without a sitemap the check does not apply.
		return err
	}
	return data.EachPage(ctx, func(f store.PageFact) error {
		if f.InSitemap || f.Indexable == nil || !*f.Indexable {
			return nil
		}
		return emit(Hit{URLID: f.URLID, URL: f.URL, Observed: "The indexable page is not listed in any sitemap.",
			Evidence: []Evidence{{URL: f.URL, Source: EvidenceSitemap, Field: "in_sitemap", Value: "false"}}})
	})
}
