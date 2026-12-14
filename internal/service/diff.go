// SPDX-License-Identifier: Apache-2.0

package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/report"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Diffs compare two crawl files (PRD F11, Proposed: pending the owner's
// approval, PRD section 12 question 1).
type Diffs interface {
	// Diff compares the deterministic findings of two crawl files by
	// rule and URL. It reads the files only; neither is changed.
	Diff(ctx context.Context, req DiffRequest) (DiffResult, error)
}

// DiffRequest names the two crawl files. They are opened read-only and
// privately, so they need not be open in the service and may share a
// base name.
type DiffRequest struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// DiffEntry is one finding on one URL.
type DiffEntry struct {
	RuleID   string   `json:"rule_id"`
	Title    string   `json:"title"`
	Category Category `json:"category"`
	Severity Severity `json:"severity"`
	URL      string   `json:"url"`
	// Reason says why a before entry was not rechecked.
	Reason string `json:"reason,omitempty"`
}

// DiffSide describes one of the two crawl files.
type DiffSide struct {
	Path     string `json:"path"`
	StartURL string `json:"start_url"`
	State    string `json:"state"`
	EndedAt  string `json:"ended_at,omitempty"`
	// Pairs counts (rule, URL) pairs among its deterministic findings.
	Pairs int `json:"pairs"`
}

// DiffCounts sums the lists.
type DiffCounts struct {
	New          int `json:"new"`
	Resolved     int `json:"resolved"`
	Unchanged    int `json:"unchanged"`
	NotRechecked int `json:"not_rechecked"`
}

// DiffResult is the findings-only diff. Every list is in severity order
// (most severe first), then by rule id and URL, so the same two files
// always give the same result.
type DiffResult struct {
	// Status marks the feature as proposed.
	Status string     `json:"status"`
	Before DiffSide   `json:"before"`
	After  DiffSide   `json:"after"`
	Counts DiffCounts `json:"counts"`
	// New are in the after file only.
	New []DiffEntry `json:"new"`
	// Resolved were in the before file, and the after file ran the same
	// rule on the same URL (by the conditions in rechecked) and found
	// nothing.
	Resolved []DiffEntry `json:"resolved"`
	// Unchanged are in both (the after file's severity and title).
	Unchanged []DiffEntry `json:"unchanged"`
	// NotRechecked were in the before file, but the after file did not
	// fetch the URL or did not run the rule, so whether they are fixed is
	// unknown.
	NotRechecked []DiffEntry `json:"not_rechecked"`
	Notes        []string    `json:"notes"`
}

// DiffStatus is the status line of the diff.
const DiffStatus = "proposed (PRD F11), pending owner approval"

type diffFile struct {
	side     DiffSide
	cat      *rules.Catalogue
	st       *store.Store
	cfg      config.CrawlConfig
	complete bool
	pairs    map[string]DiffEntry
}

func diffKey(rule, url string) string { return rule + "\x00" + url }

func (l *Local) openDiffFile(ctx context.Context, path string) (*diffFile, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: diff needs two crawl files", ErrInvalid)
	}
	st, err := store.OpenReadOnly(ctx, path, store.Options{ReadConns: 1})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("open %s: %w", path, ErrNotFound)
		}
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	cat, err := rules.Default()
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	f := &diffFile{st: st, cat: cat, pairs: map[string]DiffEntry{}, cfg: l.opts.Defaults()}
	meta, err := st.Meta(ctx)
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	if raw := meta[store.MetaConfig]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &f.cfg); err != nil {
			_ = st.Close()
			return nil, fmt.Errorf("diff %s: stored configuration: %w", path, err)
		}
	}
	f.complete = meta[store.MetaState] == "complete" && meta[store.MetaRulesState] != "running"
	f.side = DiffSide{Path: path, StartURL: meta[store.MetaStartURL], State: meta[store.MetaState], EndedAt: msTime(meta[store.MetaEndedAt])}
	if err := f.load(ctx); err != nil {
		_ = st.Close()
		return nil, err
	}
	f.side.Pairs = len(f.pairs)
	return f, nil
}

// load reads every (rule, URL) pair of the deterministic findings, all
// URLs of each finding, not the stored sample.
func (f *diffFile) load(ctx context.Context) error {
	for off := 0; ; {
		rows, total, err := f.st.Findings(ctx, store.FindingQuery{Kind: string(rules.KindDeterministic), Offset: off, Limit: 500})
		if err != nil {
			return err
		}
		for _, row := range rows {
			for uoff := 0; ; {
				urls, utotal, err := f.st.FindingURLs(ctx, row.ID, uoff, 1000)
				if err != nil {
					return err
				}
				for _, u := range urls {
					f.pairs[diffKey(row.RuleID, u.URL)] = DiffEntry{RuleID: row.RuleID, Title: deref(row.Title),
						Category: Category(row.Category), Severity: Severity(row.Severity), URL: u.URL}
				}
				uoff += len(urls)
				if len(urls) == 0 || int64(uoff) >= utotal {
					break
				}
			}
		}
		off += len(rows)
		if len(rows) == 0 || int64(off) >= total {
			return nil
		}
	}
}

// rechecked says why the after crawl cannot have checked rule on url,
// or "" when it did: a rule turned off, a URL not reached or fetched, a
// page check on a URL that no longer answers 200 with HTML, a check that
// needs rendering on a page that was not rendered, or a check whose
// probe the after crawl turned off. Only then is a missing pair called
// resolved.
func (f *diffFile) rechecked(ctx context.Context, e DiffEntry) (string, error) {
	cfg := f.cfg
	if slices.Contains(cfg.Rules.Disabled, e.RuleID) {
		return "the rule was turned off in the after crawl", nil
	}
	switch {
	case strings.HasPrefix(e.RuleID, "MARKDOWN_") && !cfg.Agent.MarkdownProbe:
		return "the after crawl did not probe for Markdown", nil
	case strings.HasPrefix(e.RuleID, "LLMS_TXT_") && !cfg.Agent.LLMsTxt:
		return "the after crawl did not check llms.txt", nil
	case (e.RuleID == "IMAGE_OVERSIZED" || e.RuleID == "IMAGE_BROKEN") && !cfg.Filters.CheckImages:
		return "the after crawl did not request images", nil
	case e.RuleID == "BROKEN_EXTERNAL_LINK" && !cfg.Filters.CheckExternal:
		return "the after crawl did not check external links", nil
	}
	row, err := f.st.URLByAddress(ctx, e.URL)
	if errors.Is(err, store.ErrNotFound) {
		return "the after crawl did not reach this URL", nil
	}
	if err != nil {
		return "", err
	}
	if row.FetchedAt == nil && row.StatusCode == nil {
		return "the after crawl did not fetch this URL", nil
	}
	if needsRender(e) && row.RenderState != store.RenderRendered {
		return "the after crawl did not render this page", nil
	}
	if needsIndexable(e.RuleID) && (row.Indexable == nil || !*row.Indexable) {
		return "in the after crawl the page is not indexable, so this check did not run on it", nil
	}
	if r, ok := f.cat.Get(e.RuleID); ok && !f.complete {
		if _, site := r.(rules.SiteRule); site {
			return "the after crawl is not complete, so the site checks did not run", nil
		}
	}
	if pageCheck(e) {
		html := row.ContentType != nil && strings.Contains(strings.ToLower(*row.ContentType), "html")
		if row.StatusCode == nil || *row.StatusCode < 200 || *row.StatusCode > 299 || !html {
			status := "no status"
			if row.StatusCode != nil {
				status = "status " + strconv.Itoa(*row.StatusCode)
			}
			return "in the after crawl the URL did not answer 2xx with HTML (" + status + "), so the page checks did not run on it", nil
		}
	}
	return "", nil
}

// needsIndexable reports rules that check indexable pages only.
func needsIndexable(rule string) bool {
	switch rule {
	case "LOW_WORD_COUNT", "STRUCTURED_DATA_MISSING", "NOT_IN_SITEMAP":
		return true
	}
	return false
}

// needsRender reports rules that read the rendered page or its
// accessibility tree.
func needsRender(e DiffEntry) bool {
	return e.Category == rules.CategoryJavaScript || strings.HasPrefix(e.RuleID, "AX_")
}

// pageCheck reports rules that read a page's HTML, which run only on
// pages that answer 2xx with HTML.
func pageCheck(e DiffEntry) bool {
	switch e.Category {
	case rules.CategoryOnPage, rules.CategoryImages, rules.CategoryStructuredData, rules.CategoryCanonicalsIntl, rules.CategoryJavaScript:
		return true
	}
	return e.RuleID == "MIXED_CONTENT" || strings.HasPrefix(e.RuleID, "AX_") || strings.HasPrefix(e.RuleID, "MARKDOWN_")
}

// Diff implements Diffs.
func (l *Local) Diff(ctx context.Context, req DiffRequest) (DiffResult, error) {
	before, err := l.openDiffFile(ctx, req.Before)
	if err != nil {
		return DiffResult{}, err
	}
	defer func() { _ = before.st.Close() }()
	after, err := l.openDiffFile(ctx, req.After)
	if err != nil {
		return DiffResult{}, err
	}
	defer func() { _ = after.st.Close() }()
	res := DiffResult{Status: DiffStatus, Before: before.side, After: after.side, New: []DiffEntry{}, Resolved: []DiffEntry{},
		Unchanged: []DiffEntry{}, NotRechecked: []DiffEntry{}, Notes: []string{}}
	for k, e := range after.pairs {
		if _, ok := before.pairs[k]; ok {
			res.Unchanged = append(res.Unchanged, e)
		} else {
			res.New = append(res.New, e)
		}
	}
	for k, e := range before.pairs {
		if _, ok := after.pairs[k]; ok {
			continue
		}
		reason, err := after.rechecked(ctx, e)
		if err != nil {
			return DiffResult{}, err
		}
		if reason != "" {
			e.Reason = reason
			res.NotRechecked = append(res.NotRechecked, e)
			continue
		}
		res.Resolved = append(res.Resolved, e)
	}
	for _, list := range [][]DiffEntry{res.New, res.Resolved, res.Unchanged, res.NotRechecked} {
		slices.SortFunc(list, func(a, b DiffEntry) int {
			return cmp.Or(b.Severity.Rank()-a.Severity.Rank(), strings.Compare(a.RuleID, b.RuleID), strings.Compare(a.URL, b.URL))
		})
	}
	res.Counts = DiffCounts{New: len(res.New), Resolved: len(res.Resolved), Unchanged: len(res.Unchanged), NotRechecked: len(res.NotRechecked)}
	if o1, o2 := originOf(before.side.StartURL), originOf(after.side.StartURL); o1 != o2 {
		res.Notes = append(res.Notes, fmt.Sprintf("The crawls start on different origins (%s and %s), so their URLs rarely match: most findings show as new and not rechecked.", o1, o2))
	}
	for _, f := range []*diffFile{before, after} {
		if !f.complete {
			res.Notes = append(res.Notes, fmt.Sprintf("%s is not a complete crawl (state %s) or its findings are incomplete; site-level findings may be missing.", f.side.Path, f.side.State))
		}
	}
	res.Notes = append(res.Notes, "Only deterministic findings are compared; inferred (LLM) assessments are never part of a diff.")
	return res, nil
}

// FailsOn counts new findings at or above sev (for a CI gate).
func (r DiffResult) FailsOn(sev Severity) int {
	n := 0
	for _, e := range r.New {
		if e.Severity.Rank() >= sev.Rank() {
			n++
		}
	}
	return n
}

// DiffMarkdown renders a diff as Markdown; crawled URLs are code spans.
func DiffMarkdown(r DiffResult) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	p("# Findings diff\n\nStatus: %s.\n\n", report.MarkdownText(r.Status))
	p("| | Crawl file | Start URL | State | Ended |\n| --- | --- | --- | --- | --- |\n")
	for _, s := range []struct {
		name string
		side DiffSide
	}{{"Before", r.Before}, {"After", r.After}} {
		p("| %s | %s | %s | %s | %s |\n", s.name, report.MarkdownCell(s.side.Path), report.MarkdownCell(s.side.StartURL),
			report.MarkdownText(s.side.State), report.MarkdownText(orDash(s.side.EndedAt)))
	}
	p("\n%d new, %d resolved, %d unchanged, %d not rechecked (finding and URL pairs).\n", r.Counts.New, r.Counts.Resolved, r.Counts.Unchanged, r.Counts.NotRechecked)
	for _, n := range r.Notes {
		p("\n> %s\n", report.MarkdownText(n))
	}
	for _, sec := range []struct {
		title   string
		list    []DiffEntry
		reasons bool
	}{{"New", r.New, false}, {"Resolved", r.Resolved, false}, {"Not rechecked", r.NotRechecked, true}, {"Unchanged", r.Unchanged, false}} {
		p("\n## %s (%d)\n\n", sec.title, len(sec.list))
		if len(sec.list) == 0 {
			p("None.\n")
			continue
		}
		if sec.reasons {
			p("| Severity | Rule | URL | Why not rechecked |\n| --- | --- | --- | --- |\n")
		} else {
			p("| Severity | Rule | URL |\n| --- | --- | --- |\n")
		}
		for _, e := range sec.list {
			line := fmt.Sprintf("| %s | %s: %s | %s |", e.Severity, e.RuleID, report.MarkdownText(e.Title), report.MarkdownCell(e.URL))
			if sec.reasons {
				line += " " + report.MarkdownText(e.Reason) + " |"
			}
			p("%s\n", line)
		}
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
