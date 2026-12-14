// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// Caps on crawl_start's lists.
const (
	maxListURLs = 500
	maxPatterns = 20
)

type crawlStartIn struct {
	URL       string   `json:"url" jsonschema:"The target: the start page (spider mode), the sitemap URL (sitemap mode) or the first URL of the list (list mode). http or https only."`
	Mode      string   `json:"mode,omitempty" jsonschema:"spider (default) follows links from url; sitemap reads the sitemap at url; list fetches url and urls only."`
	URLs      []string `json:"urls,omitempty" jsonschema:"More URLs for list mode (at most 500)."`
	Scope     string   `json:"scope,omitempty" jsonschema:"Which links a spider follows: host (default, the start host only), subdomains or folder (the start URL's path prefix)."`
	MaxURLs   int      `json:"max_urls,omitempty" jsonschema:"Cap on URLs fetched. Omitted or 0 uses the server's default; values above the operator's ceiling are lowered to it."`
	MaxDepth  int      `json:"max_depth,omitempty" jsonschema:"Cap on clicks from the start URL. Omitted or 0 uses the server's default; values above the operator's ceiling are lowered to it."`
	Render    string   `json:"render,omitempty" jsonschema:"JavaScript rendering with the installed Chrome or Chromium: off (default), auto (pages that look built by JavaScript) or all. Needed for the rendered, diff and accessibility_tree representations."`
	UserAgent string   `json:"user_agent,omitempty" jsonschema:"User-agent preset; robots.txt is obeyed for the preset's token."`
	Include   []string `json:"include,omitempty" jsonschema:"Regular expressions; when given, a URL must match one to be crawled (at most 20)."`
	Exclude   []string `json:"exclude,omitempty" jsonschema:"Regular expressions; a matching URL is skipped (at most 20)."`
}

type crawlStartOut struct {
	CrawlID       string   `json:"crawl_id"`
	State         string   `json:"state"`
	Target        string   `json:"target"`
	Mode          string   `json:"mode"`
	MaxURLs       int      `json:"max_urls"`
	MaxDepth      int      `json:"max_depth"`
	Render        string   `json:"render"`
	NetworkPolicy string   `json:"network_policy"`
	Notes         []string `json:"notes,omitempty"`
	Next          string   `json:"next"`
}

func presetNames() []string {
	var out []string
	for _, p := range config.UserAgentList() {
		out = append(out, p.Name)
	}
	return out
}

func (s *Server) addCrawlTools() error {
	ro, no, yes := false, false, true
	err := addTool(s, &sdk.Tool{
		Name:  "crawl_start",
		Title: "Start a crawl",
		Description: "Start crawling a website and return a crawl_id at once; the crawl runs in the background. " +
			"Use it when there is no crawl of the site yet (crawl_status with no crawl_id lists existing ones). " +
			"An explicit target URL is required. Crawls obey robots.txt, are rate limited and bounded: by default at most " +
			strconv.Itoa(s.opts.MaxURLs) + " URLs and depth " + strconv.Itoa(s.opts.MaxDepth) + ", which are also the ceilings. " +
			"The network policy is set by the operator and cannot be changed here; under the strict policy private, loopback " +
			"and link-local addresses are refused. At most " + strconv.Itoa(s.opts.MaxRunning) + " crawls run at once. " +
			"Nothing is ever written to the crawled site. Next: poll crawl_status until state is complete.",
		Annotations: &sdk.ToolAnnotations{Title: "Start a crawl", ReadOnlyHint: ro, DestructiveHint: &no, OpenWorldHint: &yes},
	}, func(sc *jsonschema.Schema) {
		prop(sc, "mode").Enum = enum(config.ModeSpider, config.ModeSitemap, config.ModeList)
		prop(sc, "scope").Enum = enum(config.ScopeHost, config.ScopeSubdomains, config.ScopeFolder)
		prop(sc, "render").Enum = enum(config.RenderOff, config.RenderAuto, config.RenderAll)
		prop(sc, "user_agent").Enum = enum(presetNames()...)
		bounds(prop(sc, "max_urls"), 0, 10_000_000)
		bounds(prop(sc, "max_depth"), 0, 1000)
		n, p := maxListURLs, maxPatterns
		prop(sc, "urls").MaxItems = &n
		prop(sc, "include").MaxItems = &p
		prop(sc, "exclude").MaxItems = &p
		maxLen(prop(sc, "url"), maxURLLen)
		maxLen(prop(sc, "urls"), maxURLLen)
		maxLen(prop(sc, "include"), maxTextLen)
		maxLen(prop(sc, "exclude"), maxTextLen)
	}, s.crawlStart)
	if err != nil {
		return err
	}
	return addTool(s, &sdk.Tool{
		Name:  "crawl_status",
		Title: "Crawl status",
		Description: "With a crawl_id: the crawl's state (running, paused, analysing, complete, ...), counters, progress " +
			"against its URL cap, findings so far and any error, including why the start URL failed. Poll it every few " +
			"seconds after crawl_start until state is complete; findings and the analysis views are final only then. " +
			"action stop ends a running crawl early and runs the analysis on what was fetched. " +
			"Without a crawl_id: lists the crawl files in the data directory (newest first, paged with offset and limit), " +
			"including crawls made with the command line; any of them can be read with the other tools.",
		Annotations: &sdk.ToolAnnotations{Title: "Crawl status", ReadOnlyHint: false, DestructiveHint: &no, IdempotentHint: true, OpenWorldHint: &no},
	}, func(sc *jsonschema.Schema) {
		prop(sc, "action").Enum = []any{"status", "stop"}
		bounds(prop(sc, "offset"), 0, 1<<31-1)
		bounds(prop(sc, "limit"), 0, 200)
		maxLen(prop(sc, "crawl_id"), maxNameLen)
	}, s.crawlStatus)
}

func (s *Server) crawlStart(ctx context.Context, in crawlStartIn) ([]byte, error) {
	cfg := s.svc.DefaultConfig(ctx)
	var notes []string
	target := strings.TrimSpace(in.URL)
	if target == "" {
		return nil, fmt.Errorf("%w: url is required", service.ErrInvalid)
	}
	mode := config.Mode(in.Mode)
	if mode == "" {
		mode = config.ModeSpider
	}
	cfg.Mode = mode
	switch mode {
	case config.ModeSpider:
		cfg.StartURL = target
	case config.ModeSitemap:
		cfg.SitemapURL = target
	case config.ModeList:
		cfg.URLs = append([]string{target}, in.URLs...)
	}
	if len(in.URLs) > 0 && mode != config.ModeList {
		return nil, fmt.Errorf("%w: urls is only for list mode", service.ErrInvalid)
	}
	if len(in.URLs) > maxListURLs || len(in.Include) > maxPatterns || len(in.Exclude) > maxPatterns {
		return nil, fmt.Errorf("%w: at most %d urls and %d include or exclude patterns", service.ErrInvalid, maxListURLs, maxPatterns)
	}
	if in.Scope != "" {
		cfg.Scope = config.Scope(in.Scope)
	}
	if in.Render != "" {
		cfg.Render.Mode = config.RenderMode(in.Render)
	}
	if in.UserAgent != "" {
		cfg.Request.UserAgent = in.UserAgent
	}
	cfg.Filters.Include, cfg.Filters.Exclude = in.Include, in.Exclude
	// The operator's limits are both the default and the ceiling.
	cfg.Limits.MaxURLs, notes = limit("max_urls", in.MaxURLs, s.opts.MaxURLs, notes)
	cfg.Limits.MaxDepth, notes = limit("max_depth", in.MaxDepth, s.opts.MaxDepth, notes)
	if mode == config.ModeList && cfg.Limits.MaxURLs > 0 && len(cfg.URLs) > cfg.Limits.MaxURLs {
		notes = append(notes, fmt.Sprintf("only the first %d of the %d listed URLs will be fetched (max_urls)", cfg.Limits.MaxURLs, len(cfg.URLs)))
	}
	if err := s.svc.ValidateConfig(ctx, cfg); err != nil {
		return nil, err
	}
	// The check, the start and the record of the crawl happen under one
	// lock, so concurrent calls cannot pass the cap together.
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if n := s.running(ctx); n >= s.opts.MaxRunning {
		return nil, fmt.Errorf("%d crawls are running, the most this server allows; wait for one to finish or stop it with crawl_status: %w",
			n, service.ErrState)
	}
	var id service.CrawlID
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		var path string
		if path, err = s.newCrawlPath(cfg); err != nil {
			return nil, err
		}
		id, err = s.svc.Start(ctx, service.StartRequest{Config: cfg, Path: path})
		if err == nil || !errors.Is(err, fs.ErrExist) && !strings.Contains(err.Error(), "exists") {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.started[id] = cfg.Limits.MaxURLs
	s.mu.Unlock()
	st, _ := s.svc.Status(ctx, id)
	out := crawlStartOut{CrawlID: string(id), State: string(st.State), Target: target, Mode: string(mode),
		MaxURLs: cfg.Limits.MaxURLs, MaxDepth: cfg.Limits.MaxDepth, Render: string(cfg.Render.Mode), NetworkPolicy: string(cfg.Network),
		Notes: notes, Next: "poll crawl_status with this crawl_id until state is complete"}
	return fit(&out, s.opts.MaxResponseBytes, func(size int) bool { return cutLongestOf(&out.Target) })
}

// limit applies an agent's requested cap: 0 means the operator's limit,
// more than it is lowered to it.
func limit(name string, asked, ceiling int, notes []string) (int, []string) {
	switch {
	case asked <= 0:
		return ceiling, notes
	case ceiling > 0 && asked > ceiling:
		return ceiling, append(notes, fmt.Sprintf("%s %d lowered to the operator's ceiling %d", name, asked, ceiling))
	}
	return asked, notes
}

// running counts the crawls this server started that are still running.
func (s *Server) running(ctx context.Context) int {
	s.mu.Lock()
	ids := make([]service.CrawlID, 0, len(s.started))
	for id := range s.started {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	n := 0
	for _, id := range ids {
		st, err := s.svc.Status(ctx, id)
		if err == nil && !st.State.Terminal() {
			n++
		}
	}
	return n
}

// newCrawlPath names a new crawl file in the data directory after the
// target host and the time, with a numeric suffix when that name is taken.
// The name is always a valid crawl ID: a long host is shortened and ".."
// collapsed.
func (s *Server) newCrawlPath(cfg config.CrawlConfig) (string, error) {
	now := time.Now()
	stamp := now.UTC().Format("20060102-150405")
	base := strings.TrimSuffix(service.DefaultFileName(cfg, now), brand.FileExt)
	host := strings.TrimSuffix(base, "-"+stamp)
	for strings.Contains(host, "..") {
		host = strings.ReplaceAll(host, "..", ".")
	}
	if len(host) > 100 {
		host = host[:100]
	}
	host = strings.Trim(host, "-.")
	base = host + "-" + stamp
	if checkName("crawl_id", base+"-100") != nil {
		base = "crawl-" + stamp
	}
	for i := 1; i <= 100; i++ {
		name := base
		if i > 1 {
			name = base + "-" + strconv.Itoa(i)
		}
		p := filepath.Join(s.dataDir, name+brand.FileExt)
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		}
	}
	return "", fmt.Errorf("no free crawl file name for %s: %w", base, service.ErrState)
}

type crawlStatusIn struct {
	CrawlID string `json:"crawl_id,omitempty" jsonschema:"The crawl to report on. Omit it to list the crawls in the data directory."`
	Action  string `json:"action,omitempty" jsonschema:"status (default) or stop: stop ends a running crawl early; what was fetched is analysed and kept."`
	Offset  int    `json:"offset,omitempty" jsonschema:"Listing only: crawls to skip."`
	Limit   int    `json:"limit,omitempty" jsonschema:"Listing only: crawls to return (default 50, at most 200)."`
}

type progress struct {
	Done     int64   `json:"done"`
	Cap      int     `json:"max_urls,omitempty"`
	Fraction float64 `json:"fraction"`
	Basis    string  `json:"basis"`
}

type statusOut struct {
	CrawlID            string           `json:"crawl_id"`
	State              string           `json:"state"`
	ReadOnly           bool             `json:"read_only"`
	StartURL           string           `json:"start_url,omitempty"`
	StartURLStatus     any              `json:"start_url_status,omitempty"`
	StartURLError      string           `json:"start_url_error,omitempty"`
	Counters           service.Counters `json:"counters"`
	Progress           progress         `json:"progress"`
	URLsPerSecond      float64          `json:"urls_per_second"`
	StartedAt          *time.Time       `json:"started_at,omitempty"`
	Error              string           `json:"error,omitempty"`
	FindingsIncomplete bool             `json:"findings_incomplete,omitempty"`
	Next               string           `json:"next"`
}

type crawlFile struct {
	CrawlID  string    `json:"crawl_id"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
	Open     bool      `json:"open"`
	State    string    `json:"state,omitempty"`
}

type crawlListOut struct {
	Crawls     []crawlFile `json:"crawls"`
	Offset     int         `json:"offset"`
	Total      int         `json:"total"`
	HasMore    bool        `json:"has_more"`
	NextOffset int         `json:"next_offset,omitempty"`
	Truncated  bool        `json:"truncated,omitempty"`
}

func (s *Server) crawlStatus(ctx context.Context, in crawlStatusIn) ([]byte, error) {
	if in.CrawlID == "" {
		if in.Action != "" && in.Action != "status" {
			return nil, fmt.Errorf("%w: action %s needs a crawl_id", service.ErrInvalid, in.Action)
		}
		return s.listCrawls(ctx, in.Offset, in.Limit)
	}
	id, err := s.open(ctx, in.CrawlID)
	if err != nil {
		return nil, err
	}
	stopping := false
	switch in.Action {
	case "", "status":
	case "stop":
		if err := s.svc.Stop(ctx, id); err != nil {
			return nil, err
		}
		stopping = true
	default:
		return nil, fmt.Errorf("%w: action %q must be status or stop", service.ErrInvalid, in.Action)
	}
	st, err := s.svc.Status(ctx, id)
	if err != nil {
		return nil, err
	}
	out := statusOut{CrawlID: string(id), State: string(st.State), ReadOnly: st.ReadOnly, StartURL: st.StartURL, Counters: st.Counters,
		URLsPerSecond: st.URLsPerSecond, Error: st.Error, FindingsIncomplete: st.FindingsIncomplete}
	if !st.StartedAt.IsZero() {
		t := st.StartedAt.UTC()
		out.StartedAt = &t
	}
	c := st.Counters
	out.Progress = progress{Done: c.Done + c.Failed}
	out.Progress.Cap = s.capOf(id)
	if pending := c.Queued + c.InFlight + c.Done + c.Failed; pending > 0 {
		out.Progress.Fraction = float64(c.Done+c.Failed) / float64(pending)
		out.Progress.Basis = "fetched / (fetched + queued + in flight); the queue grows as links are found"
	}
	if st.State == service.StateComplete {
		out.Progress.Fraction = 1
	}
	if st.StartURL != "" {
		res, err := s.svc.Rows(ctx, id, query.Request{View: query.ViewURLs, Limit: 1, Fields: []string{"status_code", "error"},
			Filter: query.Filter{Conds: []query.Cond{{Field: "url", Op: query.OpEq, Value: st.StartURL}}}})
		if err == nil && len(res.Rows) == 1 {
			out.StartURLStatus = res.Rows[0][0]
			if e, ok := res.Rows[0][1].(string); ok {
				out.StartURLError = e
			}
		}
	}
	switch {
	case stopping && st.State != service.StateComplete:
		out.Next = "stop requested: in-flight pages finish, then the analysis runs; poll crawl_status until state is complete"
	case st.State == service.StateComplete:
		out.Next = "read results with get_findings, query and get_page, or write files with export_report"
	case !st.State.Terminal():
		out.Next = "still working: call crawl_status again in a few seconds; partial results can already be read"
	case st.ReadOnly:
		out.Next = "opened read-only: this server did not start this crawl, and another process may still be writing it; " +
			"its results so far can be read with get_findings, query and get_page"
	default:
		out.Next = "not running; its results so far can be read with get_findings, query and get_page"
	}
	return fit(&out, s.opts.MaxResponseBytes, func(size int) bool { return cutLongestOf(&out.StartURL, &out.StartURLError, &out.Error) })
}

// capOf is the URL cap of a crawl this server started (0 otherwise).
func (s *Server) capOf(id service.CrawlID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started[id]
}

func (s *Server) listCrawls(ctx context.Context, offset, lim int) ([]byte, error) {
	switch {
	case offset < 0 || lim < 0 || lim > 200:
		return nil, fmt.Errorf("%w: offset must be 0 or more and limit 1 to 200", service.ErrInvalid)
	case lim == 0:
		lim = 50
	}
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		return nil, fmt.Errorf("list crawls: %w", err)
	}
	open := map[service.CrawlID]string{}
	if list, err := s.svc.List(ctx); err == nil {
		for _, st := range list {
			open[st.ID] = string(st.State)
		}
	}
	var files []crawlFile
	for _, e := range entries {
		name := e.Name()
		id := strings.TrimSuffix(name, brand.FileExt)
		if !e.Type().IsRegular() || id == name || checkName("crawl_id", id) != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		state, ok := open[service.CrawlID(id)]
		files = append(files, crawlFile{CrawlID: id, Bytes: info.Size(), Modified: info.ModTime().UTC(), Open: ok, State: state})
	}
	sort.SliceStable(files, func(i, j int) bool {
		if !files[i].Modified.Equal(files[j].Modified) {
			return files[i].Modified.After(files[j].Modified)
		}
		return files[i].CrawlID < files[j].CrawlID
	})
	out := crawlListOut{Offset: offset, Total: len(files)}
	if offset < len(files) {
		out.Crawls = slices.Clone(files[offset:min(len(files), offset+lim)])
	}
	out.HasMore = offset+len(out.Crawls) < len(files)
	if out.HasMore {
		out.NextOffset = offset + len(out.Crawls)
	}
	return fit(&out, s.opts.MaxResponseBytes, func(size int) bool {
		if len(out.Crawls) <= 1 {
			return false
		}
		out.Crawls = out.Crawls[:keep(len(out.Crawls), size, s.opts.MaxResponseBytes)]
		out.HasMore, out.Truncated, out.NextOffset = true, true, offset+len(out.Crawls)
		return true
	})
}
