// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/query"
	"github.com/PeakFocal/peakfocal-crawler/internal/service"
)

// crawlFlags are the crawl settings a command line can override. Only
// flags the user set replace values from --config or --profile.
type crawlFlags struct {
	configFile, profile           string
	listFile, sitemapURL          string
	scope                         string
	maxURLs, maxDepth             int
	include, exclude, stripParams []string
	noExternal                    bool
	workers, perHost, maxRetries  int
	rate                          float64
	maxBackoff, timeout           time.Duration
	userAgent, customUA           string
	headers                       []string
	robots, network               string
	maxBytes                      int64
	maxRedirects                  int
	storeHTML, cookies            bool
	basicUser, proxy              string
	output, failOn                string
	quiet                         bool

	render, viewport, browser              string
	renderTabs                             int
	renderTimeout, renderWaitCap, idleWait time.Duration
	loadMedia, storeRendered, screenshots  bool
	noSandbox, checkImages                 bool

	noMarkdown, noMarkdownProbe, noLLMsTxt bool
}

func (f *crawlFlags) register(cmd *cobra.Command) {
	fl := cmd.Flags()
	fl.StringVar(&f.configFile, "config", "", "TOML profile file with crawl settings (flags override it)")
	fl.StringVar(&f.profile, "profile", "", "saved profile name (flags override it)")
	fl.StringVar(&f.listFile, "list", "", "list mode: crawl the URLs in this file, one per line (- for stdin)")
	fl.StringVar(&f.sitemapURL, "sitemap", "", "sitemap mode: crawl the URLs of this sitemap or sitemap index")
	fl.StringVar(&f.scope, "scope", "", "what counts as internal: host, subdomains or folder (default host)")
	fl.IntVar(&f.maxURLs, "max-urls", 0, "stop after this many internal URLs (0: no limit)")
	fl.IntVar(&f.maxDepth, "max-depth", 0, "maximum clicks from the start URL (0: no limit)")
	fl.StringArrayVar(&f.include, "include", nil, "crawl only internal URLs matching this regular expression (repeatable)")
	fl.StringArrayVar(&f.exclude, "exclude", nil, "skip internal URLs matching this regular expression (repeatable)")
	fl.StringArrayVar(&f.stripParams, "strip-param", nil, "remove this query parameter from every URL, e.g. utm_source (repeatable)")
	fl.BoolVar(&f.noExternal, "no-external", false, "do not check the status of external links")
	fl.IntVar(&f.workers, "workers", 0, "parallel requests (default 5)")
	fl.IntVar(&f.perHost, "per-host", 0, "parallel requests per host (default 5)")
	fl.Float64Var(&f.rate, "rate", 0, "maximum URLs per second (0: no cap)")
	fl.IntVar(&f.maxRetries, "max-retries", 0, "retries after 429 or 503 (default 3)")
	fl.DurationVar(&f.maxBackoff, "max-backoff", 0, "longest wait before a retry (default 60s)")
	fl.StringVar(&f.userAgent, "user-agent", "", "user agent preset: "+presetNames()+", or custom")
	fl.StringVar(&f.customUA, "custom-user-agent", "", "user agent string (implies --user-agent custom)")
	fl.StringArrayVar(&f.headers, "header", nil, `request header "Name: value", sent to internal URLs only (repeatable)`)
	fl.StringVar(&f.robots, "robots", "", "robots.txt handling: respect (default) or ignore (still reported)")
	fl.StringVar(&f.network, "network-policy", "", "network policy: local (default) or strict")
	fl.DurationVar(&f.timeout, "timeout", 0, "request timeout (default 30s)")
	fl.Int64Var(&f.maxBytes, "max-response-bytes", 0, "largest response body read (default 20 MB)")
	fl.IntVar(&f.maxRedirects, "max-redirects", -1, "redirect hops to follow, at most 10 (default 10)")
	fl.BoolVar(&f.storeHTML, "store-html", false, "keep the raw HTML of each page in the crawl file (compressed)")
	fl.BoolVar(&f.cookies, "cookies", false, "keep cookies between requests (in memory only)")
	fl.StringVar(&f.basicUser, "basic-auth-user", "", "HTTP basic auth user for internal URLs; the password comes from "+brand.EnvPrefix+"BASIC_AUTH_PASSWORD")
	fl.StringVar(&f.proxy, "proxy", "", "http, https or socks5 proxy URL; credentials come from "+brand.EnvPrefix+"PROXY_USER and "+brand.EnvPrefix+"PROXY_PASSWORD")
	fl.StringVarP(&f.output, "output", "o", "", "crawl file to write (default <host>-<timestamp>"+brand.FileExt+" in the current directory)")
	fl.StringVar(&f.failOn, "fail-on", "", "exit with code 3 if findings at or above this severity exist: error, warning or notice")
	fl.BoolVarP(&f.quiet, "quiet", "q", false, "no progress on stderr")
	fl.StringVar(&f.render, "render", "", "JavaScript rendering: off (default), all, or auto (pages that look built by JavaScript)")
	fl.IntVar(&f.renderTabs, "render-tabs", 0, "pages rendered at once in the browser (default 4)")
	fl.StringVar(&f.viewport, "viewport", "", "rendering viewport: mobile (412x732, default) or desktop (1366x768)")
	fl.StringVar(&f.browser, "browser", "", "browser binary for rendering (default: installed Chrome, Chromium or Edge, then the managed one)")
	fl.DurationVar(&f.renderTimeout, "render-timeout", 0, "hard limit per rendered page (default 30s)")
	fl.DurationVar(&f.renderWaitCap, "render-wait-cap", 0, "longest wait for network idle after the load event (default 5s)")
	fl.DurationVar(&f.idleWait, "render-idle", 0, "how long at most two requests may be in flight to count as idle (default 500ms)")
	fl.BoolVar(&f.loadMedia, "load-media", false, "let rendered pages load images, fonts and media (blocked by default)")
	fl.BoolVar(&f.storeRendered, "store-rendered-html", false, "keep the rendered HTML of each page in the crawl file (compressed)")
	fl.BoolVar(&f.screenshots, "screenshots", false, "keep a PNG of the viewport of each rendered page")
	fl.BoolVar(&f.noSandbox, "no-sandbox", false, "run the browser without its sandbox; only for CI running as root (also "+service.EnvNoSandbox+"=1); never stored")
	fl.BoolVar(&f.checkImages, "check-images", false, "request each image with HEAD for its status and file size")
	fl.BoolVar(&f.noMarkdown, "no-markdown", false, "do not extract and keep the Markdown of each page's main content")
	fl.BoolVar(&f.noMarkdownProbe, "no-markdown-probe", false, "do not ask pages for Markdown (Accept: text/markdown, alternates, .md twins)")
	fl.BoolVar(&f.noLLMsTxt, "no-llms-txt", false, "do not fetch /llms.txt or check the URLs it lists")
}

func presetNames() string {
	var names []string
	for _, p := range config.UserAgentList() {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

// buildConfig assembles the configuration: defaults, then the profile or
// config file, then flags the user set, then the positional URL.
func (f *crawlFlags) buildConfig(ctx context.Context, cmd *cobra.Command, svc service.Service, args []string) (config.CrawlConfig, error) {
	c := svc.DefaultConfig(ctx)
	var err error
	switch {
	case f.configFile != "" && f.profile != "":
		return c, usageError{errors.New("use --config or --profile, not both")}
	case f.configFile != "":
		if c, err = config.LoadFile(ctx, f.configFile); err != nil {
			return c, usageError{err}
		}
	case f.profile != "":
		if c, err = svc.LoadProfile(ctx, f.profile); err != nil {
			return c, usageError{err}
		}
	}
	set := cmd.Flags().Changed
	modes := 0
	if len(args) == 1 {
		c.Mode, c.StartURL = config.ModeSpider, args[0]
		modes++
	}
	if f.listFile != "" {
		urls, err := readList(cmd.InOrStdin(), f.listFile)
		if err != nil {
			return c, usageError{err}
		}
		c.Mode, c.URLs = config.ModeList, urls
		modes++
	}
	if f.sitemapURL != "" {
		c.Mode, c.SitemapURL = config.ModeSitemap, f.sitemapURL
		modes++
	}
	if modes > 1 {
		return c, usageError{errors.New("give a start URL, --list or --sitemap, not more than one")}
	}
	if modes == 0 && c.StartURL == "" && len(c.URLs) == 0 && c.SitemapURL == "" {
		return c, usageError{errors.New("give a start URL, --list or --sitemap")}
	}
	if set("scope") {
		c.Scope = config.Scope(f.scope)
	}
	if set("max-urls") {
		c.Limits.MaxURLs = f.maxURLs
	}
	if set("max-depth") {
		c.Limits.MaxDepth = f.maxDepth
	}
	if set("include") {
		c.Filters.Include = f.include
	}
	if set("exclude") {
		c.Filters.Exclude = f.exclude
	}
	if set("strip-param") {
		c.Filters.StripParams = f.stripParams
	}
	if set("no-external") {
		c.Filters.CheckExternal = !f.noExternal
	}
	if set("workers") {
		c.Speed.Workers = f.workers
	}
	if set("per-host") {
		c.Speed.PerHost = f.perHost
	}
	if set("rate") {
		c.Speed.MaxURLsPerSecond = f.rate
	}
	if set("max-retries") {
		c.Speed.MaxRetries = f.maxRetries
	}
	if set("max-backoff") {
		c.Speed.MaxBackoff = config.Duration(f.maxBackoff)
	}
	if set("user-agent") {
		c.Request.UserAgent = f.userAgent
	}
	if set("custom-user-agent") {
		c.Request.UserAgent, c.Request.CustomUserAgent = "custom", f.customUA
	}
	if set("header") {
		h, err := parseHeaders(f.headers)
		if err != nil {
			return c, usageError{err}
		}
		if c.Request.Headers == nil {
			c.Request.Headers = map[string]string{}
		}
		for k, v := range h {
			c.Request.Headers[k] = v
		}
	}
	if set("robots") {
		switch f.robots {
		case "respect":
			c.Robots = config.RobotsRespect
		case "ignore", string(config.RobotsIgnoreReport):
			c.Robots = config.RobotsIgnoreReport
		default:
			return c, usageError{fmt.Errorf("--robots %q must be respect or ignore", f.robots)}
		}
	}
	if set("network-policy") {
		c.Network = config.NetworkPolicy(f.network)
	}
	if set("timeout") {
		c.Limits.RequestTimeout = config.Duration(f.timeout)
	}
	if set("max-response-bytes") {
		c.Limits.MaxResponseBytes = f.maxBytes
	}
	if set("max-redirects") {
		c.Limits.MaxRedirects = f.maxRedirects
	}
	if set("store-html") {
		c.Store.RawHTML = f.storeHTML
	}
	if set("cookies") {
		c.Request.Cookies = f.cookies
	}
	if set("basic-auth-user") {
		c.Request.BasicAuth.Username = f.basicUser
	}
	if set("proxy") {
		c.Request.Proxy = f.proxy
	}
	f.applyRender(&c, set)
	c.Request.BasicAuth.Password = os.Getenv(brand.EnvPrefix + "BASIC_AUTH_PASSWORD")
	c.Request.ProxyUsername = os.Getenv(brand.EnvPrefix + "PROXY_USER")
	c.Request.ProxyPassword = os.Getenv(brand.EnvPrefix + "PROXY_PASSWORD")
	if err := svc.ValidateConfig(ctx, c); err != nil {
		return c, usageError{err}
	}
	return c, nil
}

// applyRender copies the rendering flags the user set.
func (f *crawlFlags) applyRender(c *config.CrawlConfig, set func(string) bool) {
	if set("render") {
		c.Render.Mode = config.RenderMode(f.render)
	}
	if set("render-tabs") {
		c.Render.Tabs = f.renderTabs
	}
	if set("viewport") {
		c.Render.Viewport = config.Viewport(f.viewport)
	}
	if set("browser") {
		c.Render.BrowserPath = f.browser
	}
	if set("render-timeout") {
		c.Render.Timeout = config.Duration(f.renderTimeout)
	}
	if set("render-wait-cap") {
		c.Render.WaitCap = config.Duration(f.renderWaitCap)
	}
	if set("render-idle") {
		c.Render.IdleWait = config.Duration(f.idleWait)
	}
	if set("load-media") {
		c.Render.BlockMedia = !f.loadMedia
	}
	if set("store-rendered-html") {
		c.Store.RenderedHTML = f.storeRendered
	}
	if set("screenshots") {
		c.Render.Screenshot = f.screenshots
	}
	if set("check-images") {
		c.Filters.CheckImages = f.checkImages
	}
	if set("no-markdown") {
		c.Store.Markdown = !f.noMarkdown
	}
	if set("no-markdown-probe") {
		c.Agent.MarkdownProbe = !f.noMarkdownProbe
	}
	if set("no-llms-txt") {
		c.Agent.LLMsTxt = !f.noLLMsTxt
	}
	c.Render.NoSandbox = f.noSandbox || os.Getenv(service.EnvNoSandbox) == "1"
}

func readList(stdin io.Reader, path string) ([]string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("read --list: %w", err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("--list file has no URLs")
	}
	return out, nil
}

func parseHeaders(list []string) (map[string]string, error) {
	out := map[string]string{}
	for _, h := range list {
		k, v, ok := strings.Cut(h, ":")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("--header %q must be \"Name: value\"", h)
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out, nil
}

// severities from most to least severe.
var severityOrder = []string{"error", "warning", "notice"}

func checkFailOn(s string) error {
	if s == "" {
		return nil
	}
	for _, v := range severityOrder {
		if s == v {
			return nil
		}
	}
	return usageError{fmt.Errorf("--fail-on %q must be error, warning or notice", s)}
}

// failOnFindings returns a findingsError when findings at or above the
// severity exist.
func failOnFindings(ctx context.Context, svc service.Service, id service.CrawlID, sev string) error {
	if sev == "" {
		return nil
	}
	if st, err := svc.Status(ctx, id); err != nil {
		return fmt.Errorf("check findings: %w", err)
	} else if st.FindingsIncomplete {
		return errors.New("cannot check --fail-on: an earlier re-run of the rules did not finish, so the findings are incomplete")
	}
	var in []any
	for _, v := range severityOrder {
		in = append(in, v)
		if v == sev {
			break
		}
	}
	res, err := svc.Rows(ctx, id, query.Request{View: query.ViewFindings, Fields: []string{"id"},
		Filter: query.Filter{Conds: []query.Cond{{Field: "severity", Op: query.OpIn, Values: in},
			// Only measured findings gate a build: inferred (LLM)
			// assessments never do.
			{Field: "kind", Op: query.OpEq, Value: "deterministic"}}}, Limit: 1, CountTotal: true})
	if err != nil {
		return fmt.Errorf("check findings: %w", err)
	}
	if res.Total > 0 {
		return findingsError{count: int(res.Total)}
	}
	return nil
}

func newCrawlCmd(opts *globalOptions) *cobra.Command {
	f := &crawlFlags{}
	cmd := &cobra.Command{
		Use:   "crawl [url]",
		Short: "Crawl a site and write a crawl file",
		Long: "Crawl a site breadth-first from a start URL (or a --list of URLs, or a --sitemap) and write\n" +
			"everything to one crawl file. Progress goes to stderr; with --json, stdout gets the final\n" +
			"status as JSON. Interrupt with Ctrl-C to stop; resume later with \"" + brand.Binary + " resume <file>\".",
		Args: usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := checkFailOn(f.failOn); err != nil {
				return err
			}
			svc := opts.service()
			c, err := f.buildConfig(ctx, cmd, svc, args)
			if err != nil {
				return err
			}
			id, err := svc.Start(ctx, service.StartRequest{Config: c, Path: f.output})
			if err != nil {
				return mapErr(err)
			}
			return finishRun(ctx, cmd, opts, svc, id, f.quiet, f.failOn)
		},
	}
	f.register(cmd)
	return cmd
}

func newResumeCmd(opts *globalOptions) *cobra.Command {
	var headers []string
	var quiet, noSandbox bool
	var failOn, browser string
	cmd := &cobra.Command{
		Use:   "resume <file>",
		Short: "Resume a paused or interrupted crawl",
		Long: "Continue a crawl file from where it stopped. Settings come from the file; secrets are never\n" +
			"stored, so give them again: " + brand.EnvPrefix + "BASIC_AUTH_PASSWORD, " + brand.EnvPrefix + "PROXY_USER, " +
			brand.EnvPrefix + "PROXY_PASSWORD and --header for sensitive headers.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := checkFailOn(failOn); err != nil {
				return err
			}
			h, err := parseHeaders(headers)
			if err != nil {
				return usageError{err}
			}
			svc := opts.service()
			id, err := svc.Open(ctx, args[0], service.OpenReadWrite)
			if err != nil {
				return mapErr(err)
			}
			if err := svc.SetSecrets(id, service.Secrets{
				BasicAuthPassword: os.Getenv(brand.EnvPrefix + "BASIC_AUTH_PASSWORD"),
				ProxyUsername:     os.Getenv(brand.EnvPrefix + "PROXY_USER"),
				ProxyPassword:     os.Getenv(brand.EnvPrefix + "PROXY_PASSWORD"),
				Headers:           h,
				NoSandbox:         noSandbox || os.Getenv(service.EnvNoSandbox) == "1",
				BrowserPath:       browser,
			}); err != nil {
				_ = svc.Close(context.WithoutCancel(ctx), id)
				return mapErr(err)
			}
			if err := svc.Resume(ctx, id); err != nil {
				_ = svc.Close(context.WithoutCancel(ctx), id)
				return mapErr(err)
			}
			return finishRun(ctx, cmd, opts, svc, id, quiet, failOn)
		},
	}
	cmd.Flags().StringArrayVar(&headers, "header", nil, `request header "Name: value" to add again (repeatable)`)
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "no progress on stderr")
	cmd.Flags().StringVar(&failOn, "fail-on", "", "exit with code 3 if findings at or above this severity exist: error, warning or notice")
	cmd.Flags().BoolVar(&noSandbox, "no-sandbox", false, "run the browser without its sandbox; only for CI running as root; never stored")
	cmd.Flags().StringVar(&browser, "browser", "", "browser binary for rendering (browser paths are not stored in crawl files)")
	return cmd
}

// finishRun follows a running crawl to its end, printing progress to
// stderr, then prints the result and closes the file. If ctx ends (Ctrl-C
// or SIGTERM), the crawl is closed resumable and the command fails.
func finishRun(ctx context.Context, cmd *cobra.Command, opts *globalOptions, svc *service.Local, id service.CrawlID, quiet bool, failOn string) error {
	stderr := cmd.ErrOrStderr()
	watch, err := svc.Watch(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	var last service.Status
	lastPrint := time.Time{}
	for st := range watch {
		last = st
		if !quiet && time.Since(lastPrint) >= time.Second {
			lastPrint = time.Now()
			c := st.Counters
			rendered := ""
			if c.Rendered+c.RenderFailed > 0 {
				rendered = fmt.Sprintf(", %d rendered, %d render failures", c.Rendered, c.RenderFailed)
			}
			_, _ = fmt.Fprintf(stderr, "%s: %d done, %d failed, %d skipped, %d queued, %d in flight%s, %.1f URLs/s\n",
				st.State, c.Done, c.Failed, c.Skipped, c.Queued, c.InFlight, rendered, st.URLsPerSecond)
		}
		if st.State.Terminal() {
			break
		}
	}
	closeCtx := context.WithoutCancel(ctx)
	if ctx.Err() != nil {
		// Close cancels the run; URLs in flight go back to the queue.
		_ = svc.Close(closeCtx, id)
		_, _ = fmt.Fprintf(stderr, "interrupted; resume with: %s resume %s\n", brand.Binary, last.Path)
		return fmt.Errorf("crawl interrupted: %w", ctx.Err())
	}
	if err := svc.Wait(closeCtx, id); err != nil {
		return err
	}
	if final, err := svc.Status(closeCtx, id); err == nil {
		last = final
	}
	ferr := failOnFindings(closeCtx, svc, id, failOn)
	if err := svc.Close(closeCtx, id); err != nil {
		return err
	}
	if last.Error != "" {
		return fmt.Errorf("crawl failed: %s", last.Error)
	}
	out := cmd.OutOrStdout()
	if opts.json {
		enc := json.NewEncoder(out)
		if err := enc.Encode(last); err != nil {
			return fmt.Errorf("write status: %w", err)
		}
	} else {
		c := last.Counters
		_, _ = fmt.Fprintf(out, "Crawl %s: %s\n  %d URLs: %d done, %d failed, %d skipped, %d queued\n",
			last.State, last.Path, c.Discovered, c.Done, c.Failed, c.Skipped, c.Queued)
	}
	return ferr
}

// mapErr turns invalid-request errors into usage errors (exit code 2).
func mapErr(err error) error {
	if errors.Is(err, service.ErrInvalid) || errors.Is(err, service.ErrNotFound) {
		return usageError{err}
	}
	return err
}
