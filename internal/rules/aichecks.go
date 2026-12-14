// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// AI access checks (handoff section 9, rule category "AI access"). The
// site checks read the robots.txt and llms.txt files the crawl stored; the
// page checks read the Markdown probe, the usage-preference headers and
// the accessibility-tree results stored with each page.

// AISiteData is what the AI access site checks read besides SiteData;
// *store.Store implements it.
type AISiteData interface {
	RobotsFiles(ctx context.Context) ([]store.RobotsFileRow, error)
	LLMsTxtFiles(ctx context.Context) ([]store.LLMsTxtRow, error)
	EachLLMsLink(ctx context.Context, fn func(store.LLMsLinkFact) error) error
	RootPage(ctx context.Context, origin, host string) (int64, string, bool, error)
}

var _ AISiteData = (*store.Store)(nil)

// agentData carries the AI user-agent list the runner resolved to the
// site checks.
type agentData struct {
	SiteData
	list aiaccess.List
}

func (d agentData) AIAgents() aiaccess.List { return d.list }

// agentsOf returns the user-agent list for the AI checks: the runner's,
// else the embedded list.
func agentsOf(data SiteData) aiaccess.List {
	if a, ok := data.(interface{ AIAgents() aiaccess.List }); ok {
		return a.AIAgents()
	}
	return aiaccess.DefaultList()
}

func aiData(data SiteData) (AISiteData, bool) {
	if a, ok := data.(agentData); ok {
		data = a.SiteData
	}
	d, ok := data.(AISiteData)
	return d, ok
}

// RobotsFileOf rebuilds the parsed robots.txt of a stored file.
func RobotsFileOf(row store.RobotsFileRow) *robots.File {
	switch row.Availability {
	case string(robots.Available):
		f := robots.Parse([]byte(deref(row.Body)))
		if row.StatusCode != nil {
			f.StatusCode = *row.StatusCode
		}
		return f
	case string(robots.Unreachable):
		f := &robots.File{Availability: robots.Unreachable, Err: deref(row.Error)}
		if row.StatusCode != nil {
			f.StatusCode = *row.StatusCode
		}
		return f
	}
	status := 404
	if row.StatusCode != nil {
		status = *row.StatusCode
	}
	return robots.FromResponse(status, nil, nil)
}

// eachRobots calls fn with every stored robots.txt file and the page a
// finding about its origin names.
func eachRobots(ctx context.Context, data SiteData, fn func(row store.RobotsFileRow, f *robots.File, id int64, page string) error) error {
	d, ok := aiData(data)
	if !ok {
		return nil
	}
	files, err := d.RobotsFiles(ctx)
	if err != nil {
		return err
	}
	for _, row := range files {
		u, err := url.Parse(row.Origin)
		if err != nil {
			continue
		}
		id, page, ok, err := d.RootPage(ctx, row.Origin, strings.ToLower(u.Host))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := fn(row, RobotsFileOf(row), id, page); err != nil {
			return err
		}
	}
	return nil
}

func checkAIFlag(kind string) func(context.Context, SiteData, Params, func(Hit) error) error {
	return func(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
		list := agentsOf(data)
		return eachRobots(ctx, data, func(row store.RobotsFileRow, f *robots.File, id int64, page string) error {
			m := aiaccess.Evaluate(f, row.Origin, list, nil)
			for _, fl := range m.Flags {
				if fl.Kind != kind {
					continue
				}
				var ev []Evidence
				for _, l := range fl.Lines {
					if len(ev) < maxEvidence {
						ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: row.URL, Value: l})
					}
				}
				ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: "user_agent_list",
					Value: "list " + list.Source + ", checked " + list.Checked})
				if err := emit(Hit{URLID: id, URL: page, Observed: fl.Message, Evidence: ev}); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

func checkUsagePrefUnrecognised(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachRobots(ctx, data, func(row store.RobotsFileRow, f *robots.File, id int64, page string) error {
		var ev []Evidence
		n := 0
		for _, s := range aiaccess.RobotsSignals(f) {
			if len(s.Problems) == 0 {
				continue
			}
			n++
			if len(ev) < maxEvidence {
				ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: row.URL,
					Value: fmt.Sprintf("line %d: %s: %s (%s)", s.Line, s.Vocabulary, s.Raw, strings.Join(s.Problems, "; "))})
			}
		}
		if n == 0 {
			return nil
		}
		return emit(Hit{URLID: id, URL: page, Evidence: ev,
			Observed: fmt.Sprintf("robots.txt has %d usage-preference line(s) with values that are not recognised.", n)})
	})
}

func checkUsagePrefConflict(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	return eachRobots(ctx, data, func(row store.RobotsFileRow, f *robots.File, id int64, page string) error {
		conflicts := aiaccess.Conflicts(f, aiaccess.RobotsSignals(f))
		if len(conflicts) == 0 {
			return nil
		}
		var ev []Evidence
		for _, c := range conflicts {
			if len(ev) < maxEvidence {
				lines := make([]string, len(c.Lines))
				for i, l := range c.Lines {
					lines[i] = strconv.Itoa(l)
				}
				ev = append(ev, Evidence{URL: page, Source: EvidenceRobots, Field: row.URL + " lines " + strings.Join(lines, ", "), Value: c.Message})
			}
		}
		return emit(Hit{URLID: id, URL: page, Evidence: ev,
			Observed: fmt.Sprintf("robots.txt has %d contradictory or ineffective usage preference(s).", len(conflicts))})
	})
}

func checkLLMsMalformed(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
	d, ok := aiData(data)
	if !ok {
		return nil
	}
	files, err := d.LLMsTxtFiles(ctx)
	if err != nil {
		return err
	}
	for _, row := range files {
		if row.StatusCode == nil || *row.StatusCode < 200 || *row.StatusCode > 299 {
			continue // a missing llms.txt is not reported
		}
		base, _ := url.Parse(row.URL)
		doc := aiaccess.ParseLLMsTxt(deref(row.Body), base, deref(row.ContentType))
		if doc.WellFormed() {
			continue
		}
		u, err := url.Parse(row.Origin)
		if err != nil {
			continue
		}
		id, page, ok, err := d.RootPage(ctx, row.Origin, strings.ToLower(u.Host))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		var ev []Evidence
		for _, p := range doc.Problems {
			if len(ev) < maxEvidence {
				v := p.Message
				if p.Line > 0 {
					v = fmt.Sprintf("line %d: %s", p.Line, p.Message)
				}
				ev = append(ev, Evidence{URL: page, Source: EvidenceResponse, Field: row.URL, Value: v})
			}
		}
		if err := emit(Hit{URLID: id, URL: page, Evidence: ev,
			Observed: fmt.Sprintf("%s does not follow the llms.txt format (%d problem(s)).", row.URL, len(doc.Problems))}); err != nil {
			return err
		}
	}
	return nil
}

// checkLLMsLinks reports llms.txt links whose URL the crawl fetched and
// found not answering 200 (wantIndexable false) or answering 200 but not
// indexable (wantIndexable true). Links the crawl did not fetch (outside
// the limits, blocked by robots.txt, external checks off) are not judged.
func checkLLMsLinks(wantIndexable bool) func(context.Context, SiteData, Params, func(Hit) error) error {
	return func(ctx context.Context, data SiteData, _ Params, emit func(Hit) error) error {
		d, ok := aiData(data)
		if !ok {
			return nil
		}
		seen := map[int64]bool{}
		return d.EachLLMsLink(ctx, func(f store.LLMsLinkFact) error {
			if f.URLID == nil || seen[*f.URLID] || f.State == nil {
				return nil
			}
			state := store.URLState(*f.State)
			line := Evidence{URL: f.URL, Source: EvidenceResponse, Field: f.LLMsURL, Value: fmt.Sprintf("listed as [%s](%s)", deref(f.Title), f.URL)}
			var hit *Hit
			switch {
			case !wantIndexable && state == store.StateFailed:
				hit = &Hit{Observed: "The URL listed in llms.txt could not be fetched: " + deref(f.Error),
					Evidence: []Evidence{{URL: f.URL, Source: EvidenceResponse, Field: "error", Value: deref(f.Error)}, line}}
			case !wantIndexable && state == store.StateDone && f.Status != nil && *f.Status != 200:
				obs := fmt.Sprintf("The URL listed in llms.txt answered %d, not 200.", *f.Status)
				if f.FinalURL != nil && *f.FinalURL != f.URL {
					obs = fmt.Sprintf("The URL listed in llms.txt answered %d and leads to %s.", *f.Status, *f.FinalURL)
				}
				hit = &Hit{Observed: obs, Evidence: []Evidence{{URL: f.URL, Source: EvidenceResponse, Field: "status", Value: strconv.Itoa(*f.Status)}, line}}
			case wantIndexable && state == store.StateDone && f.Status != nil && *f.Status == 200 && f.IsInternal &&
				f.Indexable != nil && !*f.Indexable:
				reason := deref(f.IndexabilityReason)
				hit = &Hit{Observed: "The URL listed in llms.txt answers 200 but is not indexable (" + reason + ").",
					Evidence: []Evidence{{URL: f.URL, Source: EvidenceResponse, Field: "indexability", Value: reason}, line}}
			}
			if hit == nil {
				return nil
			}
			seen[*f.URLID] = true
			hit.URLID, hit.URL = *f.URLID, f.URL
			return emit(*hit)
		})
	}
}

// Page checks.

func probeOf(in PageInput) *store.MarkdownProbeRow {
	if !in.IsHTML() {
		return nil
	}
	return in.R.Probe
}

func checkMarkdownNoVary(in PageInput, _ Params) []Hit {
	p := probeOf(in)
	if p == nil || !p.IsMarkdown || p.VaryAccept {
		return nil
	}
	return one(in, "The page answers Accept: text/markdown with Markdown but the response has no Vary: Accept.",
		Evidence{Source: EvidenceHeader, Field: "content-type (Accept: text/markdown)", Value: deref(p.ContentType)},
		Evidence{Source: EvidenceHeader, Field: "vary", Value: "(no Accept)"})
}

func checkMarkdownAlternate(in PageInput, _ Params) []Hit {
	p := probeOf(in)
	if p == nil || p.AlternateURL == nil || p.AlternateStatus == nil {
		return nil
	}
	s := *p.AlternateStatus
	ct := deref(p.AlternateType)
	// A redirect the probe could not follow (another host, a second hop,
	// robots.txt) is not judged: its target is unknown.
	if s >= 300 && s < 400 || s >= 200 && s < 300 && servedAsMarkdown(ct) {
		return nil
	}
	obs := fmt.Sprintf("The declared Markdown version %s answered %d.", *p.AlternateURL, s)
	if s >= 200 && s < 300 {
		obs = fmt.Sprintf("The declared Markdown version %s is served as %q, not as Markdown or plain text.", *p.AlternateURL, ct)
	}
	return one(in, obs, Evidence{Source: EvidenceRaw, Field: "link rel=alternate type=text/markdown", Value: *p.AlternateURL},
		Evidence{Source: EvidenceResponse, Field: "status of " + *p.AlternateURL, Value: strconv.Itoa(s) + " " + ct})
}

func servedAsMarkdown(ct string) bool {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	return mt == "text/markdown" || mt == "text/x-markdown" || mt == "text/plain"
}

func checkMarkdownParity(in PageInput, p Params) []Hit {
	pr := probeOf(in)
	if pr == nil || pr.ParityCoverage == nil {
		return nil
	}
	var missing []string
	if pr.ParityMissing != nil {
		_ = json.Unmarshal([]byte(*pr.ParityMissing), &missing) // written by the crawler as a JSON array
	}
	cov := *pr.ParityCoverage
	if cov >= p["min_coverage"] && len(missing) == 0 {
		return nil
	}
	obs := fmt.Sprintf("The Markdown served for the page (%s) contains %.0f%% of the main content's phrases", deref(pr.ServedFrom), cov*100)
	if len(missing) > 0 {
		obs += " and lacks the section(s) " + strings.Join(missing, ", ")
	}
	ev := []Evidence{{Source: EvidenceResponse, Field: "coverage", Value: strconv.FormatFloat(cov, 'f', 2, 64)}}
	for _, m := range missing {
		if len(ev) < maxEvidence {
			ev = append(ev, Evidence{Source: EvidenceRaw, Field: "missing section", Value: m})
		}
	}
	return one(in, obs+".", ev...)
}

func checkUsagePrefHeader(in PageInput, _ Params) []Hit {
	if !in.IsHTML() || in.R.Agent == nil {
		return nil
	}
	a := in.R.Agent
	var ev []Evidence
	for _, s := range aiaccess.HeaderSignals(deref(a.ContentUsage), deref(a.ContentSignal)) {
		if len(s.Problems) > 0 {
			ev = append(ev, Evidence{Source: EvidenceHeader, Field: s.Vocabulary, Value: s.Raw + " (" + strings.Join(s.Problems, "; ") + ")"})
		}
	}
	if len(ev) == 0 {
		return nil
	}
	return one(in, fmt.Sprintf("%d usage-preference response header(s) have values that are not recognised.", len(ev)), ev...)
}

// checkAX fires when the page's accessibility tree has issues of kind.
func checkAX(kind string) func(PageInput, Params) []Hit {
	return func(in PageInput, _ Params) []Hit {
		if !in.IsHTML() || in.R.Agent == nil || !in.R.Agent.AXChecked {
			return nil
		}
		a := in.R.Agent
		var n *int
		var what string
		switch kind {
		case aiaccess.AXUnnamed:
			n, what = a.AXUnnamed, "control(s) without an accessible name"
		case aiaccess.AXUnlabelled:
			n, what = a.AXUnlabelled, "form field(s) without a label"
		case aiaccess.AXClick:
			n, what = a.AXClick, "non-interactive element(s) with a click handler"
		}
		if n == nil || *n == 0 {
			return nil
		}
		var issues []aiaccess.AXIssue
		_ = json.Unmarshal([]byte(deref(a.AXIssues)), &issues) // written by the crawler
		var ev []Evidence
		for _, i := range issues {
			if i.Kind != kind || len(ev) >= maxEvidence {
				continue
			}
			v := "role " + i.Role
			if i.Role == "" {
				v = "no role"
			}
			if i.Tag != "" {
				v += ", element " + strings.ToLower(i.Tag)
			}
			if i.Name != "" {
				v += ", text " + quote(i.Name)
			}
			ev = append(ev, Evidence{Source: EvidenceRendered, Field: "accessibility tree node " + strconv.FormatInt(i.DOM, 10), Value: v})
		}
		if len(ev) == 0 {
			ev = append(ev, Evidence{Source: EvidenceRendered, Field: "accessibility tree", Value: strconv.Itoa(*n) + " " + what})
		}
		return one(in, fmt.Sprintf("The rendered page has %d %s.", *n, what), ev...)
	}
}
