// SPDX-License-Identifier: Apache-2.0

// Package config holds crawl settings (handoff sections 7, 8 and 12):
// the CrawlConfig struct with TOML tags, defaults, validation, and
// loading and saving profiles. The CLI, MCP server and desktop app read
// the same profiles.
//
// Secrets never leave memory: basic-auth and proxy passwords carry
// toml:"-" and json:"-", sensitive request headers are dropped by
// Persisted, and Persisted is what the crawl file and profiles store
// (handoff section 12, "Data handling").
package config

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// ErrInvalid wraps every validation error.
var ErrInvalid = errors.New("invalid crawl configuration")

// Mode chooses where URLs come from.
type Mode string

// Modes (handoff section 7).
const (
	ModeSpider  Mode = "spider"  // follow links from a start URL
	ModeList    Mode = "list"    // crawl a supplied list of URLs
	ModeSitemap Mode = "sitemap" // crawl the URLs of a sitemap or sitemap index
)

// Scope bounds which discovered URLs are crawled.
type Scope string

// Scopes.
const (
	ScopeSubdomains Scope = "subdomains" // the registrable domain and its subdomains
	ScopeHost       Scope = "host"       // the start host only
	ScopeFolder     Scope = "folder"     // the start URL's folder and below
)

// RobotsMode says how robots.txt is applied.
type RobotsMode string

// Robots modes. Ignoring is explicit and the report records it.
const (
	RobotsRespect      RobotsMode = "respect"
	RobotsIgnoreReport RobotsMode = "ignore_report"
)

// RenderMode selects JavaScript rendering (handoff section 8).
type RenderMode string

// Render modes.
const (
	RenderOff  RenderMode = "off"
	RenderAll  RenderMode = "all"
	RenderAuto RenderMode = "auto"
)

// Viewport is the rendering viewport.
type Viewport string

// Viewports: mobile is 412x732, desktop 1366x768.
const (
	ViewportMobile  Viewport = "mobile"
	ViewportDesktop Viewport = "desktop"
)

// NetworkPolicy is the netpolicy preset (handoff section 12).
type NetworkPolicy string

// Network policy presets.
const (
	PolicyLocal  NetworkPolicy = "local"
	PolicyStrict NetworkPolicy = "strict"
)

// Duration is a time.Duration written as text ("30s") in TOML and JSON.
type Duration time.Duration

// MarshalText implements encoding.TextMarshaler.
func (d Duration) MarshalText() ([]byte, error) { return []byte(time.Duration(d).String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return fmt.Errorf("duration %q: %w", b, err)
	}
	*d = Duration(v)
	return nil
}

// D returns the time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// CrawlConfig is every setting of one crawl.
type CrawlConfig struct {
	// Mode is where URLs come from: follow links from start_url, crawl the
	// urls list, or crawl the URLs of sitemap_url.
	Mode Mode `toml:"mode" json:"mode"`
	// StartURL is where a spider crawl starts.
	StartURL string `toml:"start_url,omitempty" json:"start_url,omitempty"`
	// URLs is the list a list-mode crawl fetches.
	URLs []string `toml:"urls,omitempty" json:"urls,omitempty"`
	// SitemapURL is the XML sitemap or sitemap index a sitemap-mode crawl
	// reads.
	SitemapURL string `toml:"sitemap_url,omitempty" json:"sitemap_url,omitempty"`
	// Scope bounds which discovered URLs are crawled: the registrable
	// domain and its subdomains, the start host only, or the start URL's
	// folder and below.
	Scope Scope `toml:"scope" json:"scope"`

	// Limits bound the crawl.
	Limits Limits `toml:"limits" json:"limits"`
	// Filters narrow which in-scope URLs are crawled.
	Filters Filters `toml:"filters" json:"filters"`
	// Speed controls politeness.
	Speed Speed `toml:"speed" json:"speed"`
	// Robots says how robots.txt is applied: respect it, or ignore it and
	// record that in the crawl file and the report.
	Robots RobotsMode `toml:"robots" json:"robots"`
	// Request shapes outgoing requests.
	Request Request `toml:"request" json:"request"`
	// Network is the network policy: local allows private and loopback
	// addresses, strict refuses them for every request, redirect and
	// renderer subrequest.
	Network NetworkPolicy `toml:"network_policy" json:"network_policy"`
	// Render configures JavaScript rendering.
	Render Render `toml:"render" json:"render"`
	// Store chooses what the crawl file keeps besides parsed fields.
	Store StoreOptions `toml:"store" json:"store"`
	// Rules overrides rule thresholds and disables rules.
	Rules RulesConfig `toml:"rules" json:"rules"`
	// Agent configures the agent-native checks that cost extra requests.
	Agent Agent `toml:"agent" json:"agent"`
	// Analysis tunes the cross-URL pass run when a crawl ends.
	Analysis Analysis `toml:"analysis" json:"analysis"`
}

// Analysis tunes the analysis pass.
type Analysis struct {
	// NearDuplicateDistance is the largest Hamming distance between two
	// pages' 64-bit SimHashes that makes them near duplicates (A6), from
	// 1 to 3 (the banded search is complete up to 3); 0 turns
	// near-duplicate detection off. The default, 3, is the value
	// Manku, Jain and Das Sarma found suitable for 64-bit SimHashes of web
	// pages ("Detecting near-duplicates for web crawling", WWW 2007). It
	// is a default, not a fact.
	NearDuplicateDistance int `toml:"near_duplicate_distance" json:"near_duplicate_distance"`
}

// Limits bound the crawl.
type Limits struct {
	// MaxURLs caps the URLs fetched; 0 means no cap.
	MaxURLs int `toml:"max_urls" json:"max_urls"`
	// MaxDepth caps clicks from the start URL; 0 means no cap.
	MaxDepth int `toml:"max_depth" json:"max_depth"`
	// MaxResponseBytes caps the bytes read of one response body; a larger
	// response is recorded as too large.
	MaxResponseBytes int64 `toml:"max_response_bytes" json:"max_response_bytes"`
	// RequestTimeout is the time limit of one request.
	RequestTimeout Duration `toml:"request_timeout" json:"request_timeout"`
	// MaxRedirects caps the hops followed from one URL.
	MaxRedirects int `toml:"max_redirects" json:"max_redirects"`
}

// Filters narrow which in-scope URLs are crawled.
type Filters struct {
	Include []string `toml:"include,omitempty" json:"include,omitempty"` // regular expressions; a URL must match one
	Exclude []string `toml:"exclude,omitempty" json:"exclude,omitempty"` // regular expressions; a match skips the URL
	// StripParams names query parameters removed during normalisation.
	// Query strings are kept as-is by default (handoff section 7).
	StripParams []string `toml:"strip_params,omitempty" json:"strip_params,omitempty"`
	// CheckExternal checks external links for status; they are never
	// crawled further.
	CheckExternal bool `toml:"check_external" json:"check_external"`
	// CheckImages requests each image found in raw HTML with HEAD, for
	// its status and file size (D6). Off by default: it adds a request
	// per image. Image checks never count toward max_urls.
	CheckImages bool `toml:"check_images" json:"check_images"`
}

// Speed controls politeness.
type Speed struct {
	// Workers is the number of parallel requests in total.
	Workers int `toml:"workers" json:"workers"`
	// PerHost caps parallel requests to one host.
	PerHost int `toml:"per_host" json:"per_host"`
	// MaxURLsPerSecond caps the request rate; 0 means no cap.
	MaxURLsPerSecond float64 `toml:"max_urls_per_second" json:"max_urls_per_second"`
	// MaxRetries bounds retries after 429 and 503 (Retry-After honoured).
	MaxRetries int `toml:"max_retries" json:"max_retries"`
	// MaxBackoff caps the wait before a retry.
	MaxBackoff Duration `toml:"max_backoff" json:"max_backoff"`
}

// Request shapes outgoing requests.
type Request struct {
	// UserAgent is a preset name ("default") or "custom".
	UserAgent string `toml:"user_agent" json:"user_agent"`
	// CustomUserAgent is the user agent string when user_agent is
	// "custom".
	CustomUserAgent string `toml:"custom_user_agent,omitempty" json:"custom_user_agent,omitempty"`
	// Headers are sent with every request. A header whose name mentions
	// auth, token, key, secret, password, session, cookie, credential or
	// signature is never saved.
	Headers map[string]string `toml:"headers,omitempty" json:"headers,omitempty"`
	// Cookies keeps cookies the site sets for the rest of the crawl.
	Cookies bool `toml:"cookies" json:"cookies"`
	// BasicAuth is HTTP basic authentication.
	BasicAuth BasicAuth `toml:"basic_auth" json:"basic_auth"`
	// Proxy is an http, https or socks5 URL without credentials; the
	// proxy user name and password are given per session, never saved.
	Proxy         string `toml:"proxy,omitempty" json:"proxy,omitempty"`
	ProxyUsername string `toml:"-" json:"-"`
	ProxyPassword string `toml:"-" json:"-"`
}

// BasicAuth credentials stay in memory only: the username is saved so a
// profile can prompt for the password, the password never is.
type BasicAuth struct {
	// Username is saved; the password is asked for and kept in memory.
	Username string `toml:"username,omitempty" json:"username,omitempty"`
	Password string `toml:"-" json:"-"`
}

// Render configures JavaScript rendering.
type Render struct {
	// Mode renders no pages, every page, or only pages that look built by
	// script.
	Mode RenderMode `toml:"mode" json:"mode"`
	// Tabs is the number of pages rendered at once in one browser.
	Tabs int `toml:"tabs" json:"tabs"`
	// Viewport is mobile (412 by 732) or desktop (1366 by 768).
	Viewport Viewport `toml:"viewport" json:"viewport"`
	// BrowserPath is a Chrome, Chromium or Edge binary to use instead of
	// discovery.
	BrowserPath string `toml:"browser_path,omitempty" json:"browser_path,omitempty"`
	// BlockMedia blocks images, fonts and media while rendering.
	BlockMedia bool `toml:"block_media" json:"block_media"`
	// IdleWait is how long the network must stay quiet (at most two
	// requests in flight) after load.
	IdleWait Duration `toml:"idle_wait" json:"idle_wait"`
	// WaitCap caps waiting for the network to go quiet after load.
	WaitCap Duration `toml:"wait_cap" json:"wait_cap"`
	// Timeout is the hard time limit of rendering one page.
	Timeout Duration `toml:"timeout" json:"timeout"`
	// Screenshot keeps a PNG of the viewport for each rendered page.
	Screenshot bool `toml:"screenshot" json:"screenshot"`
	// NoSandbox passes --no-sandbox. Only for CI running as root, so it is
	// a runtime flag that profiles and crawl files never carry.
	NoSandbox bool `toml:"-" json:"-"`
}

// StoreOptions chooses what the crawl file keeps besides parsed fields.
type StoreOptions struct {
	// RawHTML keeps each page's HTML as fetched (compressed).
	RawHTML bool `toml:"raw_html" json:"raw_html"`
	// RenderedHTML keeps each rendered page's DOM (compressed).
	RenderedHTML bool `toml:"rendered_html" json:"rendered_html"`
	// Markdown keeps each page's main-content Markdown.
	Markdown bool `toml:"markdown" json:"markdown"`
}

// Agent configures the agent-native checks that cost extra requests
// (handoff section 9). Both are on by default; each request they make goes
// through robots.txt, the network policy, the host's concurrency slot and
// the rate cap like any other. Probe requests never count toward max_urls;
// URLs that llms.txt lists are queued as ordinary pages and do.
type Agent struct {
	// MarkdownProbe asks each internal HTML page again with Accept:
	// text/markdown, fetches a declared Markdown alternate and otherwise
	// looks for a .md twin (G4, G5).
	MarkdownProbe bool `toml:"markdown_probe" json:"markdown_probe"`
	// LLMsTxt fetches /llms.txt of the start host and queues the URLs it
	// lists (G10).
	LLMsTxt bool `toml:"llms_txt" json:"llms_txt"`
}

// RulesConfig overrides rule thresholds ("RULE_ID.threshold" = value) and
// disables rules by id.
type RulesConfig struct {
	// Thresholds maps "RULE_ID.threshold" to a value (docs/RULES.md lists
	// each rule's thresholds and defaults).
	Thresholds map[string]float64 `toml:"thresholds,omitempty" json:"thresholds,omitempty"`
	// Disabled lists rule ids that do not run.
	Disabled []string `toml:"disabled,omitempty" json:"disabled,omitempty"`
}

// Default returns the defaults for the CLI and desktop app.
//
//go:generate go test -run TestConfigDoc -update .
func Default() CrawlConfig {
	return CrawlConfig{
		Mode:  ModeSpider,
		Scope: ScopeHost,
		Limits: Limits{
			MaxResponseBytes: 20 << 20,
			RequestTimeout:   Duration(30 * time.Second),
			MaxRedirects:     10,
		},
		Filters: Filters{CheckExternal: true},
		Speed: Speed{
			Workers: 5, PerHost: 5, MaxRetries: 3, MaxBackoff: Duration(60 * time.Second),
		},
		Robots:  RobotsRespect,
		Request: Request{UserAgent: "default"},
		Network: PolicyLocal,
		Render: Render{
			Mode: RenderOff, Tabs: 4, Viewport: ViewportMobile, BlockMedia: true,
			IdleWait: Duration(500 * time.Millisecond), WaitCap: Duration(5 * time.Second), Timeout: Duration(30 * time.Second),
		},
		Analysis: Analysis{NearDuplicateDistance: 3},
		Store:    StoreOptions{Markdown: true},
		Agent:    Agent{MarkdownProbe: true, LLMsTxt: true},
	}
}

// MCPDefaults returns the defaults for crawls an agent starts over MCP:
// bounded, and on the strict network policy unless the operator changes
// it (handoff section 11; decision log, PRD question 5).
func MCPDefaults() CrawlConfig {
	c := Default()
	c.Limits.MaxURLs = 500
	c.Limits.MaxDepth = 10
	c.Network = PolicyStrict
	// An agent inspects pages through get_page, whose raw and rendered
	// representations need the documents; crawls are bounded, so the
	// extra storage is too.
	c.Store.RawHTML = true
	c.Store.RenderedHTML = true
	return c
}

// UserAgentPreset is a named user agent. RobotsToken is the product token
// whose robots.txt group the crawl obeys when the preset is used.
type UserAgentPreset struct {
	Name        string `json:"name"`
	UserAgent   string `json:"user_agent"`
	RobotsToken string `json:"robots_token"`
	// Source documents the string.
	Source string `json:"source"`
}

// chromeVersion is the Chrome version written into the presets that carry
// one. Google documents "W.X.Y.Z" as the current Chrome version.
const chromeVersion = "142.0.0.0"

// UserAgentList returns the presets in display order. Search-engine
// presets obey that engine's robots.txt group, so a crawl shows what the
// engine may fetch; browser presets keep the crawler's own token, because
// the crawler is still the one fetching.
func UserAgentList() []UserAgentPreset {
	google := "https://developers.google.com/crawling/docs/crawlers-fetchers/google-common-crawlers"
	ua := "https://www.chromium.org/updates/ua-reduction/"
	return []UserAgentPreset{
		{Name: "default", UserAgent: brand.DefaultUserAgent(), RobotsToken: brand.UserAgentToken, Source: brand.BotInfoURL},
		{Name: "googlebot-smartphone", RobotsToken: "Googlebot", Source: google,
			UserAgent: "Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + chromeVersion + " Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"},
		{Name: "googlebot-desktop", RobotsToken: "Googlebot", Source: google,
			UserAgent: "Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; Googlebot/2.1; +http://www.google.com/bot.html) Chrome/" + chromeVersion + " Safari/537.36"},
		{Name: "chrome-desktop", RobotsToken: brand.UserAgentToken, Source: ua,
			UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + chromeVersion + " Safari/537.36"},
		{Name: "chrome-mobile", RobotsToken: brand.UserAgentToken, Source: ua,
			UserAgent: "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + chromeVersion + " Mobile Safari/537.36"},
	}
}

// UserAgentPresets maps preset names to user agents.
func UserAgentPresets() map[string]string {
	out := map[string]string{}
	for _, p := range UserAgentList() {
		out[p.Name] = p.UserAgent
	}
	return out
}

// RobotsToken returns the robots.txt product token the crawl obeys: the
// preset's token, or the crawler's own token for a custom user agent.
func (c CrawlConfig) RobotsToken() string {
	for _, p := range UserAgentList() {
		if p.Name == c.Request.UserAgent {
			return p.RobotsToken
		}
	}
	return brand.UserAgentToken
}

// UserAgent returns the user agent string the crawl sends.
func (c CrawlConfig) UserAgent() string {
	if c.Request.UserAgent == "custom" {
		return c.Request.CustomUserAgent
	}
	if ua, ok := UserAgentPresets()[c.Request.UserAgent]; ok {
		return ua
	}
	return brand.DefaultUserAgent()
}

// isSensitiveHeader reports whether a request header may carry a secret.
// It errs on the side of dropping: any name mentioning auth, token, key,
// secret, password, session or cookie is never persisted.
func isSensitiveHeader(name string) bool {
	n := strings.ToLower(name)
	for _, s := range []string{"auth", "token", "key", "secret", "passw", "session", "cookie", "credential", "signature"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// Persisted returns a copy safe to write to a crawl file or profile:
// passwords cleared, sensitive headers dropped, proxy credentials removed.
func (c CrawlConfig) Persisted() CrawlConfig {
	out := c
	out.Request.BasicAuth.Password = ""
	out.Request.ProxyUsername = ""
	out.Request.ProxyPassword = ""
	if u, err := url.Parse(c.Request.Proxy); err == nil && u.User != nil {
		u.User = nil
		out.Request.Proxy = u.String()
	}
	if c.Request.Headers != nil {
		out.Request.Headers = map[string]string{}
		for k, v := range c.Request.Headers {
			if !isSensitiveHeader(k) {
				out.Request.Headers[k] = v
			}
		}
	}
	out.URLs = slices.Clone(c.URLs)
	out.Filters.Include = slices.Clone(c.Filters.Include)
	out.Filters.Exclude = slices.Clone(c.Filters.Exclude)
	out.Filters.StripParams = slices.Clone(c.Filters.StripParams)
	out.Rules.Disabled = slices.Clone(c.Rules.Disabled)
	if c.Rules.Thresholds != nil {
		out.Rules.Thresholds = map[string]float64{}
		for k, v := range c.Rules.Thresholds {
			out.Rules.Thresholds[k] = v
		}
	}
	return out
}

var headerNameRE = regexp.MustCompile(`^[!#$%&'*+.^_|~0-9A-Za-z-]+$`)

func hopByHop(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Connection", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Host", "Content-Length":
		return true
	}
	return false
}

func checkHTTPURL(field, s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s %q must be an absolute http or https URL", field, s)
	}
	if u.User != nil {
		// Credentials in a URL would be stored in the crawl file; use
		// basic_auth instead (handoff section 12).
		return fmt.Errorf("%s must not contain credentials; use the basic-auth settings", field)
	}
	return nil
}

// Validate checks the configuration for a crawl. A profile without a
// target validates with ValidateProfile instead.
func (c CrawlConfig) Validate() error {
	errs := c.validateSettings()
	switch c.Mode {
	case ModeSpider:
		if err := checkHTTPURL("start_url", c.StartURL); err != nil {
			errs = append(errs, err)
		}
	case ModeList:
		if len(c.URLs) == 0 {
			errs = append(errs, errors.New("list mode needs urls"))
		}
		for _, u := range c.URLs {
			if err := checkHTTPURL("urls entry", u); err != nil {
				errs = append(errs, err)
			}
		}
	case ModeSitemap:
		if err := checkHTTPURL("sitemap_url", c.SitemapURL); err != nil {
			errs = append(errs, err)
		}
	}
	return wrap(errs)
}

// ValidateProfile checks every setting except the crawl target.
func (c CrawlConfig) ValidateProfile() error { return wrap(c.validateSettings()) }

func wrap(errs []error) error {
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (c CrawlConfig) validateSettings() []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	switch c.Mode {
	case ModeSpider, ModeList, ModeSitemap:
	default:
		bad("mode %q must be spider, list or sitemap", c.Mode)
	}
	switch c.Scope {
	case ScopeSubdomains, ScopeHost, ScopeFolder:
	default:
		bad("scope %q must be subdomains, host or folder", c.Scope)
	}
	l := c.Limits
	if l.MaxURLs < 0 || l.MaxDepth < 0 {
		bad("max_urls and max_depth must be 0 (no cap) or positive")
	}
	if l.MaxResponseBytes <= 0 {
		bad("max_response_bytes must be positive")
	}
	if l.RequestTimeout <= 0 {
		bad("request_timeout must be positive")
	}
	if l.MaxRedirects < 0 || l.MaxRedirects > 10 {
		bad("max_redirects must be between 0 and 10")
	}
	for _, list := range [][]string{c.Filters.Include, c.Filters.Exclude} {
		for _, re := range list {
			if _, err := regexp.Compile(re); err != nil {
				bad("regex %q: %v", re, err)
			}
		}
	}
	for _, p := range c.Filters.StripParams {
		if strings.TrimSpace(p) == "" || strings.ContainsAny(p, "&=?# ") {
			bad("strip_params entry %q is not a parameter name", p)
		}
	}
	s := c.Speed
	if s.Workers < 1 || s.Workers > 100 {
		bad("workers must be between 1 and 100")
	}
	if s.PerHost < 1 || s.PerHost > 100 {
		bad("per_host must be between 1 and 100")
	}
	if s.MaxURLsPerSecond < 0 {
		bad("max_urls_per_second must be 0 (no cap) or positive")
	}
	if s.MaxRetries < 0 || s.MaxRetries > 10 {
		bad("max_retries must be between 0 and 10")
	}
	if s.MaxBackoff < 0 {
		bad("max_backoff must not be negative")
	}
	switch c.Robots {
	case RobotsRespect, RobotsIgnoreReport:
	default:
		bad("robots %q must be respect or ignore_report", c.Robots)
	}
	switch c.Request.UserAgent {
	case "custom":
		if strings.TrimSpace(c.Request.CustomUserAgent) == "" || strings.ContainsAny(c.Request.CustomUserAgent, "\r\n") {
			bad("custom_user_agent must be a non-empty single line")
		}
	default:
		if _, ok := UserAgentPresets()[c.Request.UserAgent]; !ok {
			bad("user_agent %q is not a preset or \"custom\"", c.Request.UserAgent)
		}
	}
	for k, v := range c.Request.Headers {
		if !headerNameRE.MatchString(k) || hopByHop(k) || strings.EqualFold(k, "User-Agent") {
			bad("header %q cannot be set (invalid, hop-by-hop, or use user_agent)", k)
		}
		if strings.ContainsAny(v, "\r\n") {
			bad("header %q value contains a line break", k)
		}
	}
	if c.Request.Proxy != "" {
		u, err := url.Parse(c.Request.Proxy)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") {
			bad("proxy %q must be an http, https or socks5 URL", c.Request.Proxy)
		} else if u.User != nil {
			bad("proxy URL must not contain credentials; use the proxy username and password settings")
		}
	}
	switch c.Network {
	case PolicyLocal, PolicyStrict:
	default:
		bad("network_policy %q must be local or strict", c.Network)
	}
	if c.Network == PolicyStrict && c.Request.Proxy != "" {
		// A proxy resolves and connects on the crawler's behalf, so the
		// strict policy could not check the addresses it reaches.
		bad("a proxy cannot be used with the strict network policy")
	}
	r := c.Render
	switch r.Mode {
	case RenderOff, RenderAll, RenderAuto:
	default:
		bad("render mode %q must be off, all or auto", r.Mode)
	}
	if r.Tabs < 1 || r.Tabs > 32 {
		bad("render tabs must be between 1 and 32")
	}
	switch r.Viewport {
	case ViewportMobile, ViewportDesktop:
	default:
		bad("viewport %q must be mobile or desktop", r.Viewport)
	}
	if r.IdleWait <= 0 || r.WaitCap <= 0 || r.Timeout <= 0 || r.WaitCap > r.Timeout {
		bad("render waits must be positive and wait_cap must not exceed timeout")
	}
	if c.Analysis.NearDuplicateDistance < 0 || c.Analysis.NearDuplicateDistance > 3 {
		// The banded search finds every pair only up to 3 bits apart.
		bad("near_duplicate_distance must be between 0 (off) and 3")
	}
	for k := range c.Rules.Thresholds {
		if id, name, ok := strings.Cut(k, "."); !ok || id == "" || name == "" {
			bad("rule threshold key %q must be RULE_ID.threshold_name", k)
		}
	}
	return errs
}
