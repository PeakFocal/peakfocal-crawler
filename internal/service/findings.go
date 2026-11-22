// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/cnu/sitewise/internal/config"
	"github.com/cnu/sitewise/internal/query"
	"github.com/cnu/sitewise/internal/rules"
	"github.com/cnu/sitewise/internal/store"
)

// RulesRequest changes a crawl's rule settings before its rules run again.
// Thresholds are merged into the stored ones ("RULE_ID.threshold_name" =
// value); Disable and Enable add rules to or remove them from the
// disabled list.
type RulesRequest struct {
	Thresholds map[string]float64 `json:"thresholds,omitempty"`
	Disable    []string           `json:"disable,omitempty"`
	Enable     []string           `json:"enable,omitempty"`
}

// RulesResult says what a re-run found.
type RulesResult struct {
	Findings int64              `json:"findings"`
	Rules    config.RulesConfig `json:"rules"`
}

func validateRules(c config.RulesConfig) error {
	if err := rules.ValidateConfig(c); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// ValidateConfig implements Profiles: the configuration and its rule
// settings.
func (l *Local) ValidateConfig(_ context.Context, c config.CrawlConfig) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return validateRules(c.Rules)
}

func findingQuery(f FindingFilter) (store.FindingQuery, error) {
	q := store.FindingQuery{Kind: string(f.Kind), RuleID: f.RuleID}
	if f.MinSeverity != "" {
		if !f.MinSeverity.Valid() {
			return q, fmt.Errorf("%w: severity %q must be error, warning or notice", ErrInvalid, f.MinSeverity)
		}
		q.MinRank = f.MinSeverity.Rank()
	}
	for _, c := range f.Categories {
		if !c.Valid() {
			return q, fmt.Errorf("%w: unknown category %q", ErrInvalid, c)
		}
		q.Categories = append(q.Categories, string(c))
	}
	if f.Kind != "" && !f.Kind.Valid() {
		return q, fmt.Errorf("%w: kind %q must be deterministic or inferred", ErrInvalid, f.Kind)
	}
	return q, nil
}

// stored builds a StoredFinding from its row and its first URLs.
func stored(ctx context.Context, st *store.Store, row store.FindingRow) (StoredFinding, error) {
	sample, _, err := st.FindingURLs(ctx, row.ID, 0, rules.MaxSampleURLs)
	if err != nil {
		return StoredFinding{}, err
	}
	f, err := rules.FromStored(row, sample)
	if err != nil {
		return StoredFinding{}, err
	}
	return StoredFinding{FindingID: row.ID, Title: deref(row.Title), Finding: f}, nil
}

// Findings implements FindingQueries: most severe first, then by rule id.
func (l *Local) Findings(ctx context.Context, id CrawlID, f FindingFilter) (query.Window[StoredFinding], error) {
	h, err := l.get(id)
	if err != nil {
		return query.Window[StoredFinding]{}, err
	}
	offset, limit, err := query.Page(f.Offset, f.Limit)
	if err != nil {
		return query.Window[StoredFinding]{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	q, err := findingQuery(f)
	if err != nil {
		return query.Window[StoredFinding]{}, err
	}
	w := query.Window[StoredFinding]{Items: []StoredFinding{}, Offset: offset, Limit: limit}
	if f.URL != "" {
		row, err := l.lookup(ctx, h, f.URL)
		if errors.Is(err, ErrNotFound) {
			return w, nil // a URL the crawl never saw has no findings
		}
		if err != nil {
			return w, err
		}
		q.URLID = &row.ID
	}
	q.Offset, q.Limit = offset, limit
	rows, total, err := h.st.Findings(ctx, q)
	if err != nil {
		return w, err
	}
	for _, r := range rows {
		sf, err := stored(ctx, h.st, r)
		if err != nil {
			return w, err
		}
		w.Items = append(w.Items, sf)
	}
	w.Total, w.HasMore = total, int64(offset+len(rows)) < total
	return w, nil
}

// Finding implements FindingQueries.
func (l *Local) Finding(ctx context.Context, id CrawlID, findingID int64) (StoredFinding, error) {
	h, err := l.get(id)
	if err != nil {
		return StoredFinding{}, err
	}
	row, err := h.st.FindingByID(ctx, findingID)
	if errors.Is(err, store.ErrNotFound) {
		return StoredFinding{}, fmt.Errorf("finding %d: %w", findingID, ErrNotFound)
	}
	if err != nil {
		return StoredFinding{}, err
	}
	return stored(ctx, h.st, row)
}

// FindingURLs implements FindingQueries: the finding's URLs in URL order,
// windowed like the grid.
func (l *Local) FindingURLs(ctx context.Context, id CrawlID, findingID int64, offset, limit int) (query.Window[string], error) {
	w, err := l.FindingURLEvidence(ctx, id, findingID, offset, limit)
	if err != nil {
		return query.Window[string]{}, err
	}
	out := query.Window[string]{Items: make([]string, 0, len(w.Items)), Offset: w.Offset, Limit: w.Limit, Total: w.Total, HasMore: w.HasMore}
	for _, u := range w.Items {
		out.Items = append(out.Items, u.URL)
	}
	return out, nil
}

// FindingURL is one URL a finding names, with what was observed there and
// its evidence.
type FindingURL struct {
	URL      string           `json:"url"`
	Source   string           `json:"source,omitempty"`
	Observed string           `json:"observed,omitempty"`
	Evidence []rules.Evidence `json:"evidence"`
}

// FindingURLEvidence returns a window of a finding's URLs with the
// evidence of each.
func (l *Local) FindingURLEvidence(ctx context.Context, id CrawlID, findingID int64, offset, limit int) (query.Window[FindingURL], error) {
	h, err := l.get(id)
	if err != nil {
		return query.Window[FindingURL]{}, err
	}
	offset, limit, err = query.Page(offset, limit)
	if err != nil {
		return query.Window[FindingURL]{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err := h.st.FindingByID(ctx, findingID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return query.Window[FindingURL]{}, fmt.Errorf("finding %d: %w", findingID, ErrNotFound)
		}
		return query.Window[FindingURL]{}, err
	}
	urls, total, err := h.st.FindingURLs(ctx, findingID, offset, limit)
	if err != nil {
		return query.Window[FindingURL]{}, err
	}
	w := query.Window[FindingURL]{Items: make([]FindingURL, 0, len(urls)), Offset: offset, Limit: limit, Total: total,
		HasMore: int64(offset+len(urls)) < total}
	for _, u := range urls {
		obs, ev, err := rules.URLEvidence(u)
		if err != nil {
			return w, err
		}
		if ev == nil {
			ev = []rules.Evidence{}
		}
		w.Items = append(w.Items, FindingURL{URL: u.URL, Source: deref(u.Source), Observed: obs, Evidence: ev})
	}
	return w, nil
}

// RerunRules runs every rule again on a crawl whose crawl is not running,
// with the request's changes to its rule settings, and stores the
// settings it used in the crawl file. Running it twice gives the same
// findings.
func (l *Local) RerunRules(ctx context.Context, id CrawlID, req RulesRequest) (RulesResult, error) {
	h, err := l.get(id)
	if err != nil {
		return RulesResult{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.readOnly || h.w == nil {
		return RulesResult{}, fmt.Errorf("crawl %q is open read-only: %w", id, ErrState)
	}
	if h.running || !h.state.Terminal() {
		return RulesResult{}, fmt.Errorf("crawl %q is %s; rules run again only on a crawl that is not running: %w", id, h.state, ErrState)
	}
	rc := config.RulesConfig{Disabled: slices.Clone(h.cfg.Rules.Disabled), Thresholds: maps.Clone(h.cfg.Rules.Thresholds)}
	if len(req.Thresholds) > 0 && rc.Thresholds == nil {
		rc.Thresholds = map[string]float64{}
	}
	maps.Copy(rc.Thresholds, req.Thresholds)
	for _, d := range req.Disable {
		if !slices.Contains(rc.Disabled, d) {
			rc.Disabled = append(rc.Disabled, d)
		}
	}
	rc.Disabled = slices.DeleteFunc(rc.Disabled, func(d string) bool { return slices.Contains(req.Enable, d) })
	for _, e := range req.Enable {
		if err := validateRules(config.RulesConfig{Disabled: []string{e}}); err != nil {
			return RulesResult{}, err
		}
	}
	run, err := rules.NewRunner(rc)
	if err != nil {
		return RulesResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := run.Rerun(ctx, h.st, h.w); err != nil {
		return RulesResult{}, fmt.Errorf("rerun rules: %w", err)
	}
	h.cfg.Rules = rc
	b, err := json.Marshal(h.cfg)
	if err != nil {
		return RulesResult{}, fmt.Errorf("rerun rules: %w", err)
	}
	if err := h.w.Exec(ctx, store.SetMeta{Key: store.MetaConfig, Value: string(b)}); err != nil {
		return RulesResult{}, fmt.Errorf("rerun rules: %w", err)
	}
	_, total, err := h.st.Findings(ctx, store.FindingQuery{})
	if err != nil {
		return RulesResult{}, err
	}
	return RulesResult{Findings: total, Rules: rc}, nil
}
