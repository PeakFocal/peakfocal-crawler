// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/export"
	"github.com/PeakFocal/peakfocal-crawler/internal/report"
	"github.com/PeakFocal/peakfocal-crawler/internal/rules"
	"github.com/PeakFocal/peakfocal-crawler/internal/score"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// ScoreResult is the AI Readiness score of a crawl (internal/score).
type ScoreResult = score.Result

// ReportOptions shape a report.
type ReportOptions struct {
	// GeneratedAt is the time printed in the report's header. Zero means
	// the SOURCE_DATE_EPOCH environment variable (Unix seconds) when set,
	// else the current time; nothing else in a report depends on the
	// clock, so a fixed time gives a byte-identical report.
	GeneratedAt time.Time `json:"generated_at,omitzero"`
	// IncludeAssessments adds the stored inferred assessments (section
	// 5) and the record of what was sent to which provider. Without it a
	// report contains no LLM output; the score is the same either way.
	IncludeAssessments bool `json:"include_assessments,omitempty"`
	// RubricFile replaces the embedded rubric (a JSON file like
	// internal/score/rubric.json). A path on this machine: only the local
	// operator may set it; MCP never passes it from a client.
	RubricFile string `json:"-"`
}

// ReportRequest asks for the AI Readiness Audit of a crawl. Empty paths
// compute the score only.
type ReportRequest struct {
	MarkdownPath string        `json:"markdown_path,omitempty"`
	HTMLPath     string        `json:"html_path,omitempty"`
	Overwrite    bool          `json:"overwrite,omitempty"`
	Options      ReportOptions `json:"options"`
}

// ReportResult is the score summary and the files written.
type ReportResult struct {
	CrawlID   CrawlID        `json:"crawl_id"`
	Score     ScoreResult    `json:"score"`
	Findings  int            `json:"findings"`
	Blockers  int            `json:"blockers"`
	QuickWins int            `json:"quick_wins"`
	Files     []ExportResult `json:"files"`
}

// sourceDateEpoch is the reproducible-builds convention for a fixed time.
const sourceDateEpoch = "SOURCE_DATE_EPOCH"

func generatedAt(t time.Time) (time.Time, error) {
	if !t.IsZero() {
		return t.UTC(), nil
	}
	if v := os.Getenv(sourceDateEpoch); v != "" {
		sec, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("%w: %s must be Unix seconds: %w", ErrInvalid, sourceDateEpoch, err)
		}
		return time.Unix(sec, 0).UTC(), nil
	}
	return time.Now().UTC(), nil
}

// Report implements Reports.
func (l *Local) Report(ctx context.Context, id CrawlID, req ReportRequest) (ReportResult, error) {
	h, err := l.get(id)
	if err != nil {
		return ReportResult{}, err
	}
	if err := checkReportPaths(h.path, req.Overwrite, req.MarkdownPath, req.HTMLPath); err != nil {
		return ReportResult{}, err
	}
	rep, err := l.buildReport(ctx, h, req.Options)
	if err != nil {
		return ReportResult{}, err
	}
	res := ReportResult{CrawlID: id, Score: rep.Score, Findings: len(rep.Findings), Blockers: len(rep.Blockers),
		QuickWins: len(rep.QuickWins), Files: []ExportResult{}}
	for _, out := range []struct {
		path   string
		format ExportFormat
	}{{req.MarkdownPath, ExportReportMarkdown}, {req.HTMLPath, ExportReportHTML}} {
		if out.path == "" {
			continue
		}
		er, err := writeReport(ctx, rep, out.format, out.path, req.Overwrite)
		if err != nil {
			return res, err
		}
		res.Files = append(res.Files, er)
	}
	return res, nil
}

// exportReport serves the report formats of Export.
func (l *Local) exportReport(ctx context.Context, h *handle, req ExportRequest) (ExportResult, error) {
	if req.Path == "" {
		return ExportResult{}, fmt.Errorf("%w: export needs an output path", ErrInvalid)
	}
	if err := checkReportPaths(h.path, req.Overwrite, req.Path); err != nil {
		return ExportResult{}, err
	}
	rep, err := l.buildReport(ctx, h, req.Report)
	if err != nil {
		return ExportResult{}, err
	}
	return writeReport(ctx, rep, req.Format, req.Path, req.Overwrite)
}

func writeReport(ctx context.Context, rep *report.Report, f ExportFormat, path string, overwrite bool) (ExportResult, error) {
	res, err := export.ToFileWith(ctx, path, overwrite, func(_ context.Context, w io.Writer) (int64, error) {
		if f == ExportReportHTML {
			return int64(len(rep.Findings)), report.WriteHTML(w, rep)
		}
		return int64(len(rep.Findings)), report.WriteMarkdown(w, rep)
	})
	if err != nil {
		if errors.Is(err, export.ErrExists) {
			return ExportResult{}, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return ExportResult{}, err
	}
	sc := rep.Score
	return ExportResult{Path: res.Path, Format: f, Items: res.Rows, Bytes: res.Bytes, Score: &sc}, nil
}

func msTime(v string) string {
	ms, err := strconv.ParseInt(v, 10, 64)
	if err != nil || ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05Z")
}

// originOf normalises a URL's origin the same way on both sides of a
// comparison: lower-case scheme and host, default port dropped. The
// stored start URL is the configured text, which may differ in case or
// name the default port.
func originOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return scheme + "://" + host
}

// checkReportPaths refuses a report path that is the crawl file (or one
// of its companion files) and, without overwrite, any path that already
// exists, before anything is written, so a refused request writes
// nothing.
func checkReportPaths(crawlPath string, overwrite bool, paths ...string) error {
	crawlAbs, err := filepath.Abs(crawlPath)
	if err != nil {
		return fmt.Errorf("report: %w", err)
	}
	cfi, cerr := os.Stat(crawlPath)
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("report: %w", err)
		}
		for _, own := range []string{crawlAbs, crawlAbs + "-wal", crawlAbs + "-shm", crawlAbs + "-journal", crawlAbs + ".lock"} {
			if abs == own {
				return fmt.Errorf("%w: the report path %s is the crawl file or one of its companion files", ErrInvalid, p)
			}
		}
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if cerr == nil && os.SameFile(fi, cfi) {
			return fmt.Errorf("%w: the report path %s is the crawl file", ErrInvalid, p)
		}
		if !overwrite {
			return fmt.Errorf("%w: %s already exists; pass overwrite to replace it", ErrInvalid, p)
		}
	}
	return nil
}

// buildReport reads everything the score and the report need from the
// crawl file. Only stored facts are used, so the same file always gives
// the same report.
func (l *Local) buildReport(ctx context.Context, h *handle, opts ReportOptions) (*report.Report, error) {
	switch st := l.status(ctx, h).State; st {
	case StateRunning, StatePausing, StateStopping, StateAnalysing:
		return nil, fmt.Errorf("report: the crawl is %s; pause or stop it first: %w", st, ErrState)
	}
	at, err := generatedAt(opts.GeneratedAt)
	if err != nil {
		return nil, err
	}
	rub, err := score.Load(opts.RubricFile)
	if err != nil {
		if errors.Is(err, score.ErrInvalidRubric) {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return nil, err
	}
	cat, err := rules.Default()
	if err != nil {
		return nil, err
	}
	st := h.st
	meta, err := st.Meta(ctx)
	if err != nil {
		return nil, err
	}
	cfg := l.opts.Defaults()
	if raw := meta[store.MetaConfig]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, fmt.Errorf("report: stored configuration: %w", err)
		}
	}
	counts, err := st.Counts(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := st.PageCounts(ctx)
	if err != nil {
		return nil, err
	}
	sitemapURLs, err := st.SitemapURLCount(ctx)
	if err != nil {
		return nil, err
	}
	robotsFiles, err := st.RobotsFiles(ctx)
	if err != nil {
		return nil, err
	}
	startURL := meta[store.MetaStartURL]
	robotsTxt := ""
	for _, rf := range robotsFiles {
		if o := originOf(startURL); o != "" && originOf(rf.Origin) == o {
			robotsTxt = rf.Availability
		}
	}
	findings, counted, err := reportFindings(ctx, st, cat, rub)
	if err != nil {
		return nil, err
	}
	ov, err := overview(ctx, st, cat)
	if err != nil {
		return nil, err
	}
	inferred, inferredStored, err := inferredSection(ctx, st, opts.IncludeAssessments)
	if err != nil {
		return nil, err
	}
	facts := score.Facts{
		FindingsIncomplete: meta[store.MetaRulesState] == "running",
		// A resumed crawl keeps the summary of an earlier analysis pass;
		// site findings count only once the crawl is complete again.
		AnalysisDone: meta[store.MetaAnalysis] != "" && meta[store.MetaState] == "complete",
		RobotsTxt:    robotsTxt,
		SitemapURLs:  sitemapURLs,
		Spider:       cfg.Mode == config.ModeSpider,
		Disabled:     slices.Clone(cfg.Rules.Disabled),
		Populations: map[string]int64{
			score.PopPages: pages.Pages, score.PopHTMLPages: pages.HTML, score.PopIndexable: pages.Indexable,
			score.PopRendered: pages.Rendered, score.PopAccessibility: pages.Accessibility,
			score.PopMarkdown: pages.Markdown, score.PopHTTPS: pages.HTTPS,
		},
	}
	thresholds := make([]string, 0, len(cfg.Rules.Thresholds))
	for k, v := range cfg.Rules.Thresholds {
		thresholds = append(thresholds, k+" = "+strconv.FormatFloat(v, 'f', -1, 64))
	}
	slices.Sort(thresholds)
	disabled := slices.Clone(cfg.Rules.Disabled)
	slices.Sort(disabled)
	in := report.Input{
		GeneratedAt: at,
		Tool:        report.Tool{Name: brand.ProductName, Version: brand.Version, Commit: brand.Commit},
		Crawl: report.Crawl{
			Name: strings.TrimSuffix(filepath.Base(h.path), brand.FileExt), StartURL: startURL,
			Mode: string(cfg.Mode), Scope: string(cfg.Scope), State: meta[store.MetaState],
			CrawledBy: strings.TrimSpace(meta[store.MetaToolName] + " " + meta[store.MetaToolVersion]),
			CreatedAt: msTime(meta[store.MetaCreatedAt]), StartedAt: msTime(meta[store.MetaStartedAt]), EndedAt: msTime(meta[store.MetaEndedAt]),
			RobotsMode: string(cfg.Robots), RobotsIgnored: cfg.Robots == config.RobotsIgnoreReport, RobotsTxt: robotsTxt,
			RenderMode: string(cfg.Render.Mode), UserAgent: userAgentText(cfg), NetworkPolicy: string(cfg.Network),
			MaxURLs: cfg.Limits.MaxURLs, MaxDepth: cfg.Limits.MaxDepth,
			MarkdownProbe: cfg.Agent.MarkdownProbe, LLMsTxt: cfg.Agent.LLMsTxt,
			CheckImages: cfg.Filters.CheckImages, CheckExternal: cfg.Filters.CheckExternal,
			Disabled: disabled, Thresholds: thresholds,
			Pages: pages.Pages, HTMLPages: pages.HTML, Rendered: pages.Rendered, Failed: counts.Failed, Skipped: counts.Skipped,
			SitemapURLs: sitemapURLs, FindingsIncomplete: facts.FindingsIncomplete,
		},
		Rubric:         rub,
		Score:          score.Compute(rub, facts, counted),
		Findings:       findings,
		Overview:       ov,
		Inferred:       inferred,
		InferredStored: inferredStored,
	}
	rep := report.Build(in)
	return &rep, nil
}

// reportFindings reads every stored finding: the deterministic ones with
// their example URLs (in URL order) and path groups, and the counts the
// score reads (inferred findings included, so the score can be shown to
// ignore them).
func reportFindings(ctx context.Context, st *store.Store, cat *rules.Catalogue, rub *score.Rubric) ([]report.Finding, []score.FindingCount, error) {
	var out []report.Finding
	var counted []score.FindingCount
	for off := 0; ; {
		rows, total, err := st.Findings(ctx, store.FindingQuery{Offset: off, Limit: 500})
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			counted = append(counted, score.FindingCount{RuleID: row.RuleID, Kind: rules.Kind(row.Kind),
				Severity: rules.Severity(row.Severity), URLCount: int64(row.URLCount)})
			if rules.Kind(row.Kind) != rules.KindDeterministic {
				continue
			}
			sample, _, err := st.FindingURLs(ctx, row.ID, 0, report.MaxExampleURLs)
			if err != nil {
				return nil, nil, err
			}
			f, err := rules.FromStored(row, sample)
			if err != nil {
				return nil, nil, err
			}
			all, _, err := st.FindingURLs(ctx, row.ID, 0, score.MaxGroupURLs)
			if err != nil {
				return nil, nil, err
			}
			urls := make([]string, len(all))
			for i, u := range all {
				urls[i] = u.URL
			}
			rf := report.Finding{Finding: f, Title: deref(row.Title), ScoreCategory: rub.CategoryOf(row.RuleID),
				Groups: report.GroupURLs(urls), GroupedURLs: len(urls)}
			if r, ok := cat.Get(row.RuleID); ok {
				m := r.Meta()
				rf.Effort, rf.Impact = m.Effort, m.Impact
				if rf.Title == "" {
					rf.Title = m.Title
				}
			}
			out = append(out, rf)
		}
		off += len(rows)
		if len(rows) == 0 || int64(off) >= total {
			break
		}
	}
	return out, counted, nil
}

// userAgentText names the crawl's user agent without the reporting
// build's version: the preset, or the custom string the file stores.
func userAgentText(cfg config.CrawlConfig) string {
	if cfg.Request.UserAgent == "custom" {
		return "custom: " + cfg.Request.CustomUserAgent
	}
	if cfg.Request.UserAgent == "" {
		return "default"
	}
	return cfg.Request.UserAgent + " preset"
}
