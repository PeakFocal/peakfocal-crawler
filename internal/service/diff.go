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
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// Diffs compare two crawl files (PRD F11, the findings-only diff).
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

type diffFile struct {
	side     DiffSide
	cat      *rules.Catalogue
	st       *store.Store
	cfg      config.CrawlConfig
	complete bool
	// rulesIncomplete is set while a re-run of the rules has not finished
	// (rules_state "running"): the re-run cleared every finding first.
	rulesIncomplete bool
	pairs           map[string]DiffEntry
	// thresholds holds the threshold text each finding recorded, by rule.
	thresholds map[string]string
	// Loaded on first use by rechecked: the sitemap URL count, and the
	// robots.txt availability and llms.txt answer per origin.
	sitemapURLs *int64
	robotsFiles map[string]string
	llmsFiles   map[string]bool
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
	f := &diffFile{st: st, cat: cat, pairs: map[string]DiffEntry{}, thresholds: map[string]string{}, cfg: l.opts.Defaults()}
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
	f.rulesIncomplete = meta[store.MetaRulesState] == "running"
	f.complete = meta[store.MetaState] == "complete" && !f.rulesIncomplete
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
			f.thresholds[row.RuleID] = deref(row.RuleThreshold)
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

// recheckNeed is one condition the after crawl must meet on a URL before
// a finding missing from it can count as resolved.
type recheckNeed uint16

// The conditions, mirroring each rule's own guard in internal/rules.
const (
	// needHTML: the URL answered 2xx with HTML, so its fields, links,
	// images and annotations were read (PageInput.IsHTML).
	needHTML recheckNeed = 1 << iota
	// need200: the URL answered exactly 200.
	need200
	// needIndexable: the page is indexable.
	needIndexable
	// needRender: the page was rendered.
	needRender
	// needProbe: the crawl probed for Markdown.
	needProbe
	// needLLMsTxt: the crawl checked llms.txt and got an HTTP answer for
	// the URL's origin.
	needLLMsTxt
	// needImages: the crawl requested images.
	needImages
	// needExternal: the crawl checked external links.
	needExternal
	// needRobotsObeyed: the crawl obeyed robots.txt.
	needRobotsObeyed
	// needRobotsFile: the crawl read robots.txt of the URL's origin (or
	// it answered 4xx, which means no restrictions).
	needRobotsFile
	// needSitemap: the crawl read at least one sitemap URL.
	needSitemap
	// needLinkGraph: the crawl followed links (not list mode), so orphans
	// were counted.
	needLinkGraph
)

// recheckNeeds declares, for every rule in the catalogue, what the after
// crawl needs before a missing (rule, URL) pair is resolved. On top of
// these, every rule needs the URL fetched, the rule on, the same
// threshold and finished rules; page rules need an internal URL and site
// rules a complete crawl. TestDiffRecheckNeedsCoverCatalogue fails when a
// rule is missing here, so a new rule cannot default to "resolved".
var recheckNeeds = map[string]recheckNeed{
	// Response and links. Broken link rules name the linking page, whose
	// links are read only from a 2xx HTML answer.
	"BROKEN_INTERNAL_LINK": needHTML,
	"BROKEN_EXTERNAL_LINK": needHTML | needExternal,
	"CLIENT_ERROR_4XX":     0,
	"SERVER_ERROR_5XX":     0,
	"REDIRECT_CHAIN":       0,
	"REDIRECT_LOOP":        0,
	"REDIRECT_TO_ERROR":    0,
	"MIXED_CONTENT":        needHTML,
	// Indexability. A noindex or canonical is only read from a 200
	// answer (indexability order in internal/crawl).
	"NOINDEX":                       need200,
	"BLOCKED_BY_ROBOTS":             needRobotsObeyed,
	"CANONICALISED":                 needHTML | need200,
	"CANONICAL_TO_NON_200":          needHTML,
	"CONFLICTING_CANONICALS":        needHTML,
	"CONFLICTING_ROBOTS_DIRECTIVES": needHTML,
	// On-page. Duplicates are grouped among indexable 2xx pages only.
	"TITLE_MISSING":         needHTML,
	"TITLE_DUPLICATE":       needHTML | needIndexable,
	"TITLE_TOO_LONG":        needHTML,
	"TITLE_TOO_SHORT":       needHTML,
	"DESCRIPTION_MISSING":   needHTML | need200,
	"DESCRIPTION_DUPLICATE": needHTML | needIndexable,
	"DESCRIPTION_TOO_LONG":  needHTML,
	"H1_MISSING":            needHTML,
	"H1_MULTIPLE":           needHTML,
	"HTML_LANG_MISSING":     needHTML,
	"LOW_WORD_COUNT":        needHTML | need200 | needIndexable,
	"CONTENT_DUPLICATE":     needHTML | needIndexable,
	// Canonicals and international.
	"CANONICAL_CHAIN":       needHTML,
	"HREFLANG_NO_RETURN":    needHTML,
	"HREFLANG_INVALID_LANG": needHTML,
	"HREFLANG_MISSING_SELF": needHTML,
	// Images: the rules name the page the image is on.
	"IMAGE_MISSING_ALT": needHTML,
	"IMAGE_OVERSIZED":   needHTML | needImages,
	"IMAGE_BROKEN":      needHTML | needImages,
	// Sitemaps.
	"SITEMAP_NON_200":       needSitemap,
	"SITEMAP_NON_INDEXABLE": needSitemap,
	"ORPHAN_PAGE":           needLinkGraph,
	"NOT_IN_SITEMAP":        needSitemap | needIndexable,
	// JavaScript.
	"TITLE_CHANGED_BY_JS":     needHTML | needRender,
	"CANONICAL_CHANGED_BY_JS": needHTML | needRender,
	"ROBOTS_CHANGED_BY_JS":    needHTML | needRender,
	"H1_CHANGED_BY_JS":        needHTML | needRender,
	"LINKS_ONLY_AFTER_JS":     needHTML | needRender,
	"JS_CONSOLE_ERRORS":       needHTML | needRender,
	"BLOCKED_RESOURCES":       needHTML | needRender | needRobotsObeyed,
	// Structured data.
	"STRUCTURED_DATA_MISSING":     needHTML | need200 | needIndexable,
	"STRUCTURED_DATA_PARSE_ERROR": needHTML,
	// AI access. robots.txt rules name the origin's root page.
	"AI_SEARCH_BLOCKED_TRAINING_ALLOWED": needRobotsFile,
	"AI_SEARCH_BLOCKED_SEARCH_ALLOWED":   needRobotsFile,
	"AI_BOT_BLOCKED_BY_WILDCARD":         needRobotsFile,
	"USAGE_PREF_UNRECOGNISED":            needRobotsFile,
	"USAGE_PREF_CONFLICT":                needRobotsFile,
	"USAGE_PREF_HEADER_UNRECOGNISED":     needHTML,
	"LLMS_TXT_MALFORMED":                 needLLMsTxt,
	"LLMS_TXT_LINK_ERROR":                needLLMsTxt,
	"LLMS_TXT_LINK_NOT_INDEXABLE":        needLLMsTxt,
	"MARKDOWN_NO_VARY":                   needHTML | needProbe,
	"MARKDOWN_ALTERNATE_BROKEN":          needHTML | needProbe,
	"MARKDOWN_PARITY_GAP":                needHTML | needProbe,
	"AX_UNNAMED_CONTROL":                 needHTML | needRender,
	"AX_UNLABELLED_FIELD":                needHTML | needRender,
	"AX_CLICK_NON_INTERACTIVE":           needHTML | needRender,
}

// rechecked says why the after crawl cannot have checked e's rule on
// e's URL the way the before crawl did, or "" when it did. Only then is a
// missing pair resolved; anything the after file cannot show (a rule
// off, unknown or with another threshold, findings cleared by an
// interrupted re-run, a URL not reached or fetched, or a condition in
// recheckNeeds that the after crawl does not meet) is not rechecked.
func (f *diffFile) rechecked(ctx context.Context, before *diffFile, e DiffEntry) (string, error) {
	cfg := f.cfg
	if f.rulesIncomplete {
		return "a re-run of the rules in the after file was interrupted, so its findings are incomplete", nil
	}
	if slices.Contains(cfg.Rules.Disabled, e.RuleID) {
		return "the rule was turned off in the after crawl", nil
	}
	r, known := f.cat.Get(e.RuleID)
	needs, declared := recheckNeeds[e.RuleID]
	if !known || !declared {
		return "this build cannot tell whether the after crawl ran the rule", nil
	}
	if was, is := before.thresholds[e.RuleID], f.cat.ThresholdText(e.RuleID, cfg.Rules.Thresholds); was != is {
		return fmt.Sprintf("the after crawl used another threshold (%s, before %s)", orDash(is), orDash(was)), nil
	}
	switch {
	case needs&needProbe != 0 && !cfg.Agent.MarkdownProbe:
		return "the after crawl did not probe for Markdown", nil
	case needs&needLLMsTxt != 0 && !cfg.Agent.LLMsTxt:
		return "the after crawl did not check llms.txt", nil
	case needs&needImages != 0 && !cfg.Filters.CheckImages:
		return "the after crawl did not request images", nil
	case needs&needExternal != 0 && !cfg.Filters.CheckExternal:
		return "the after crawl did not check external links", nil
	case needs&needRobotsObeyed != 0 && cfg.Robots != config.RobotsRespect:
		return "the after crawl ignored robots.txt", nil
	case needs&needLinkGraph != 0 && cfg.Mode == config.ModeList:
		return "the after crawl fetched a list of URLs, so it did not count links to pages", nil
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
	if _, page := r.(rules.PageRule); page && (!row.IsInternal || row.DiscoveredVia == "image") {
		return "in the after crawl this URL is not an internal page, so the page checks did not run on it", nil
	}
	if _, site := r.(rules.SiteRule); site && !f.complete {
		return "the after crawl is not complete, so the site checks did not run", nil
	}
	if needs&(needHTML|need200) != 0 {
		// urls.h1_count is set only when the raw HTML was parsed, which
		// is what PageInput.IsHTML asks besides the status.
		parsed := row.State == store.StateDone && row.H1Count != nil
		status := "no status"
		if row.StatusCode != nil {
			status = "status " + strconv.Itoa(*row.StatusCode)
		}
		if !parsed {
			status += ", not parsed as HTML"
		}
		switch {
		case needs&needHTML != 0 && (row.StatusCode == nil || *row.StatusCode < 200 || *row.StatusCode > 299 || !parsed):
			return "in the after crawl the URL did not answer 2xx with HTML (" + status + "), so the page checks did not run on it", nil
		case needs&need200 != 0 && (row.StatusCode == nil || *row.StatusCode != 200):
			return "in the after crawl the URL did not answer 200 (" + status + "), so this check did not run on it", nil
		}
	}
	if needs&needRender != 0 && row.RenderState != store.RenderRendered {
		return "the after crawl did not render this page", nil
	}
	if needs&needIndexable != 0 && (row.Indexable == nil || !*row.Indexable) {
		return "in the after crawl the page is not indexable, so this check did not run on it", nil
	}
	if needs&needSitemap != 0 {
		n, err := f.sitemapCount(ctx)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "the after crawl read no sitemap URLs, so the sitemap checks did not run", nil
		}
	}
	if needs&needRobotsFile != 0 {
		ok, err := f.robotsRead(ctx, e.URL)
		if err != nil {
			return "", err
		}
		if !ok {
			return "the after crawl could not read robots.txt of this origin", nil
		}
	}
	if needs&needLLMsTxt != 0 {
		ok, err := f.llmsAnswered(ctx, e.URL)
		if err != nil {
			return "", err
		}
		if !ok {
			return "the after crawl got no answer for llms.txt of this origin", nil
		}
	}
	return "", nil
}

func (f *diffFile) sitemapCount(ctx context.Context) (int64, error) {
	if f.sitemapURLs == nil {
		n, err := f.st.SitemapURLCount(ctx)
		if err != nil {
			return 0, fmt.Errorf("diff: sitemap URLs: %w", err)
		}
		f.sitemapURLs = &n
	}
	return *f.sitemapURLs, nil
}

// robotsRead reports whether the crawl read robots.txt of u's origin: it
// answered (available) or answered 4xx (no restrictions). Unreachable,
// or never asked, it did not.
func (f *diffFile) robotsRead(ctx context.Context, u string) (bool, error) {
	if f.robotsFiles == nil {
		rows, err := f.st.RobotsFiles(ctx)
		if err != nil {
			return false, fmt.Errorf("diff: robots.txt: %w", err)
		}
		f.robotsFiles = map[string]string{}
		for _, r := range rows {
			f.robotsFiles[originOf(r.Origin)] = r.Availability
		}
	}
	a := f.robotsFiles[originOf(u)]
	return a == string(robots.Available) || a == string(robots.Unavailable), nil
}

// llmsAnswered reports whether llms.txt of u's origin got an HTTP answer
// (a missing file is an answer; a network error is not).
func (f *diffFile) llmsAnswered(ctx context.Context, u string) (bool, error) {
	if f.llmsFiles == nil {
		rows, err := f.st.LLMsTxtFiles(ctx)
		if err != nil {
			return false, fmt.Errorf("diff: llms.txt: %w", err)
		}
		f.llmsFiles = map[string]bool{}
		for _, r := range rows {
			f.llmsFiles[originOf(r.Origin)] = r.StatusCode != nil
		}
	}
	return f.llmsFiles[originOf(u)], nil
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
	res := DiffResult{Before: before.side, After: after.side, New: []DiffEntry{}, Resolved: []DiffEntry{},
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
		reason, err := after.rechecked(ctx, before, e)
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
	p("# Findings diff\n\n")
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
