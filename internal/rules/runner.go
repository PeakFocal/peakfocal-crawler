// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// ErrConfig wraps every invalid rule setting (unknown rule ids or
// threshold names, bad values).
var ErrConfig = errors.New("invalid rule configuration")

// ValidateConfig checks rule settings against the catalogue: disabled
// ids and threshold keys ("RULE_ID.threshold_name") must name existing
// rules and thresholds, and values must be finite and not negative.
func ValidateConfig(c config.RulesConfig) error {
	cat, err := Default()
	if err != nil {
		return err
	}
	return validateConfig(cat, c)
}

func validateConfig(cat *Catalogue, c config.RulesConfig) error {
	var errs []error
	for _, id := range c.Disabled {
		if _, ok := cat.Get(id); !ok {
			errs = append(errs, fmt.Errorf("disabled rule %q does not exist", id))
		}
	}
	for k, v := range c.Thresholds {
		id, name, _ := strings.Cut(k, ".")
		r, ok := cat.Get(id)
		if !ok {
			errs = append(errs, fmt.Errorf("threshold %q: rule %q does not exist", k, id))
			continue
		}
		found := false
		for _, t := range r.Meta().Thresholds {
			found = found || t.Name == name
		}
		if !found {
			errs = append(errs, fmt.Errorf("threshold %q: rule %s has no threshold %q", k, id, name))
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			errs = append(errs, fmt.Errorf("threshold %q: %v must be a finite number, 0 or more", k, v))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrConfig, err)
	}
	return nil
}

// Runner runs the catalogue with one crawl's rule settings: page rules
// inline as results are written, site rules in the analysis pass, and
// both again on an existing crawl file.
type Runner struct {
	cat     *Catalogue
	params  map[string]Params
	specs   map[string]store.FindingSpec
	page    []PageRule
	site    []SiteRule
	pageIDs []string
	siteIDs []string
	// agents is the AI user-agent list the AI access checks evaluate.
	agents aiaccess.List
}

// NewRunner builds a runner for the given settings.
func NewRunner(c config.RulesConfig) (*Runner, error) {
	cat, err := Default()
	if err != nil {
		return nil, err
	}
	if err := validateConfig(cat, c); err != nil {
		return nil, err
	}
	disabled := map[string]bool{}
	for _, id := range c.Disabled {
		disabled[id] = true
	}
	// The AI user-agent list: a file named in the environment, the
	// user's edited copy, or the embedded list (internal/aiaccess).
	agents, err := aiaccess.ResolveList("")
	if err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	r := &Runner{cat: cat, params: map[string]Params{}, specs: map[string]store.FindingSpec{}, agents: agents}
	for _, rule := range cat.Rules() {
		m := rule.Meta()
		p := cat.Params(m.ID, c.Thresholds)
		r.params[m.ID] = p
		r.specs[m.ID] = specOf(m, p)
		switch rr := rule.(type) {
		case PageRule:
			r.pageIDs = append(r.pageIDs, m.ID)
			if !disabled[m.ID] {
				r.page = append(r.page, rr)
			}
		case SiteRule:
			r.siteIDs = append(r.siteIDs, m.ID)
			if !disabled[m.ID] {
				r.site = append(r.site, rr)
			}
		}
	}
	return r, nil
}

func specOf(m Meta, p Params) store.FindingSpec {
	rat, _ := json.Marshal(m.Rationale) // a slice of string pairs always marshals
	return store.FindingSpec{RuleID: m.ID, Title: m.Title, Category: string(m.Category), Severity: string(m.Severity),
		Kind: string(m.Kind), Threshold: thresholdText(m, p), Rationale: string(rat), Why: m.Why, Fix: m.Fix, Validate: m.Validate}
}

// toStored turns a hit into a stored hit; the source flag is that of
// its first evidence.
func toStored(urlID int64, h Hit) store.FindingHit {
	ev := h.Evidence
	if ev == nil {
		ev = []Evidence{}
	}
	b, _ := json.Marshal(ev) // plain strings always marshal
	src := ""
	if len(ev) > 0 {
		src = ev[0].Source
	}
	return store.FindingHit{URLID: urlID, Source: src, Observed: h.Observed, Evidence: string(b)}
}

func usable(h Hit) bool { return h.Observed != "" && len(h.Evidence) > 0 }

// Page runs the enabled page rules on one URL and returns what to store
// with its result. Rules lists every page rule, so findings of a rule
// that no longer fires (or was disabled) are cleared for the URL.
func (r *Runner) Page(ctx context.Context, urlID int64, in PageInput) *store.PageFindings {
	out := &store.PageFindings{Rules: r.pageIDs}
	for _, rule := range r.page {
		id := rule.Meta().ID
		var hits []store.FindingHit
		for _, h := range rule.CheckPage(ctx, in, r.params[id]) {
			if usable(h) {
				hits = append(hits, toStored(urlID, h))
				break // one hit per URL per rule
			}
		}
		if len(hits) > 0 {
			out.Hits = append(out.Hits, store.RuleHits{Spec: r.specs[id], Hits: hits})
		}
	}
	return out
}

// siteBatch is the number of hits a site rule writes per operation.
const siteBatch = 500

// Site replaces the findings of every site rule: it clears them, then
// runs the enabled ones and writes their hits in batches.
func (r *Runner) Site(ctx context.Context, data SiteData, w *store.Writer) error {
	if err := w.Exec(ctx, store.ClearFindings{Rules: r.siteIDs}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	for _, rule := range r.site {
		id := rule.Meta().ID
		// A URL emitted twice keeps its first hit (the store ignores the
		// second), so no per-rule set of URLs is held in memory.
		var batch []store.FindingHit
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			err := w.Exec(ctx, store.AddFindings{RuleHits: store.RuleHits{Spec: r.specs[id], Hits: batch}})
			batch = nil
			return err
		}
		err := rule.CheckSite(ctx, agentData{SiteData: data, list: r.agents}, r.params[id], func(h Hit) error {
			if !usable(h) || h.URLID <= 0 {
				return nil
			}
			batch = append(batch, toStored(h.URLID, h))
			if len(batch) >= siteBatch {
				return flush()
			}
			return nil
		})
		if err == nil {
			err = flush()
		}
		if err != nil {
			return fmt.Errorf("rule %s: %w", id, err)
		}
	}
	if err := w.Exec(ctx, store.RefreshFindings{Specs: r.allSpecs()}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	return nil
}

// allSpecs returns the finding data of every rule, in id order.
func (r *Runner) allSpecs() []store.FindingSpec {
	out := make([]store.FindingSpec, 0, len(r.specs))
	for _, rule := range r.cat.Rules() {
		out = append(out, r.specs[rule.Meta().ID])
	}
	return out
}

// Rerun runs every enabled rule again on a crawl file whose crawl has
// ended: it deletes the deterministic findings, runs the page rules on
// every stored URL, then the site rules. Running it twice gives the same
// findings.
//
// While it runs, crawl_meta.rules_state is "running"; an interrupted
// re-run leaves it so, and readers report the findings as incomplete
// until a re-run finishes. Findings keep their ids when their rule fires
// again.
func (r *Runner) Rerun(ctx context.Context, st *store.Store, w *store.Writer) error {
	if err := w.Exec(ctx, store.SetMeta{Key: store.MetaRulesState, Value: "running"}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	if err := w.Exec(ctx, store.ClearFindings{All: true}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	if err := st.EachStoredPage(ctx, func(p store.StoredPage) error {
		res := p.Result
		pf := r.Page(ctx, res.URLID, PageInput{URL: p.URL, Internal: p.IsInternal, DiscoveredVia: p.DiscoveredVia, R: &res})
		if len(pf.Hits) == 0 {
			return nil
		}
		return w.Submit(ctx, store.SavePageFindings{URLID: res.URLID, Findings: *pf})
	}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	if err := w.Flush(ctx); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	if err := r.Site(ctx, st, w); err != nil {
		return err
	}
	if err := w.Exec(ctx, store.SetMeta{Key: store.MetaRulesState, Value: "done"}); err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	return nil
}

// FromStored rebuilds a finding from its stored row and a sample of its
// URLs (in URL order, at most MaxSampleURLs).
func FromStored(row store.FindingRow, sample []store.FindingURL) (Finding, error) {
	f := Finding{ID: row.RuleID, Category: Category(row.Category), Severity: Severity(row.Severity), Kind: Kind(row.Kind),
		URLCount: row.URLCount, Observed: row.Observed, Why: row.Why, Fix: row.Fix, Validate: row.Validate,
		Confidence: row.Confidence, URLs: []string{}, Evidence: []Evidence{}}
	f.Rule.Threshold = deref(row.RuleThreshold)
	if err := json.Unmarshal([]byte(row.Rationale), &f.Rule.Rationale); err != nil {
		return Finding{}, fmt.Errorf("finding %d: rationale: %w", row.ID, err)
	}
	for _, u := range sample {
		f.URLs = append(f.URLs, u.URL)
		if u.Evidence == nil {
			continue
		}
		var e struct {
			Observed string     `json:"observed"`
			Evidence []Evidence `json:"evidence"`
		}
		if err := json.Unmarshal([]byte(*u.Evidence), &e); err != nil {
			return Finding{}, fmt.Errorf("finding %d: evidence of %s: %w", row.ID, u.URL, err)
		}
		f.Evidence = append(f.Evidence, e.Evidence...)
		if row.URLCount == 1 && e.Observed != "" {
			f.Observed = e.Observed
		}
	}
	if len(sample) == 0 && row.Evidence != "" {
		// The stored sample: evidence of the first URLs in URL order;
		// each item names its URL.
		if err := json.Unmarshal([]byte(row.Evidence), &f.Evidence); err != nil {
			return Finding{}, fmt.Errorf("finding %d: evidence: %w", row.ID, err)
		}
		for _, e := range f.Evidence {
			if e.URL != "" && !slices.Contains(f.URLs, e.URL) && len(f.URLs) < MaxSampleURLs {
				f.URLs = append(f.URLs, e.URL)
			}
		}
	}
	return f, nil
}

// URLEvidence decodes the evidence a finding stores for one URL.
func URLEvidence(u store.FindingURL) (observed string, ev []Evidence, err error) {
	if u.Evidence == nil {
		return "", nil, nil
	}
	var e struct {
		Observed string     `json:"observed"`
		Evidence []Evidence `json:"evidence"`
	}
	if err := json.Unmarshal([]byte(*u.Evidence), &e); err != nil {
		return "", nil, fmt.Errorf("evidence of %s: %w", u.URL, err)
	}
	return e.Observed, e.Evidence, nil
}
