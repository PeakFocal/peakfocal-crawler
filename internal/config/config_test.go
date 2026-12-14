// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

func valid() CrawlConfig {
	c := Default()
	c.StartURL = "https://example.test/"
	return c
}

func TestDefaultsMatchHandoff(t *testing.T) {
	c := Default()
	require.NoError(t, c.ValidateProfile())
	require.Equal(t, 5, c.Speed.Workers)
	require.Equal(t, 5, c.Speed.PerHost)
	require.Equal(t, int64(20<<20), c.Limits.MaxResponseBytes)
	require.Equal(t, 30*time.Second, c.Limits.RequestTimeout.D())
	require.Equal(t, 10, c.Limits.MaxRedirects)
	require.Equal(t, RobotsRespect, c.Robots)
	require.Equal(t, RenderOff, c.Render.Mode)
	require.Equal(t, 4, c.Render.Tabs)
	require.Equal(t, ViewportMobile, c.Render.Viewport)
	require.True(t, c.Render.BlockMedia)
	require.Equal(t, PolicyLocal, c.Network)
	require.Equal(t, brand.DefaultUserAgent(), c.UserAgent())

	m := MCPDefaults()
	require.Equal(t, PolicyStrict, m.Network)
	require.Positive(t, m.Limits.MaxURLs)
	require.Positive(t, m.Limits.MaxDepth)
	require.True(t, m.Store.RawHTML, "get_page raw needs the document")
	require.False(t, Default().Store.RawHTML, "the CLI keeps raw HTML only when asked")

	d, err := DefaultDataDir()
	require.NoError(t, err)
	require.Equal(t, "crawls", filepath.Base(d))
}

func TestValidateModes(t *testing.T) {
	require.NoError(t, valid().Validate())
	c := Default()
	require.ErrorIs(t, c.Validate(), ErrInvalid, "spider needs a start URL")
	c.StartURL = "ftp://example.test/"
	require.ErrorIs(t, c.Validate(), ErrInvalid)
	c.StartURL = "/relative"
	require.ErrorIs(t, c.Validate(), ErrInvalid)

	l := Default()
	l.Mode = ModeList
	require.ErrorIs(t, l.Validate(), ErrInvalid)
	l.URLs = []string{"https://a.test/", "https://b.test/x"}
	require.NoError(t, l.Validate())

	s := Default()
	s.Mode = ModeSitemap
	s.SitemapURL = "https://a.test/sitemap.xml"
	require.NoError(t, s.Validate())
}

func TestValidateRejects(t *testing.T) {
	for name, mutate := range map[string]func(*CrawlConfig){
		"mode":              func(c *CrawlConfig) { c.Mode = "walk" },
		"scope":             func(c *CrawlConfig) { c.Scope = "planet" },
		"negative max urls": func(c *CrawlConfig) { c.Limits.MaxURLs = -1 },
		"zero size limit":   func(c *CrawlConfig) { c.Limits.MaxResponseBytes = 0 },
		"zero timeout":      func(c *CrawlConfig) { c.Limits.RequestTimeout = 0 },
		"too many hops":     func(c *CrawlConfig) { c.Limits.MaxRedirects = 11 },
		"bad include":       func(c *CrawlConfig) { c.Filters.Include = []string{"("} },
		"bad exclude":       func(c *CrawlConfig) { c.Filters.Exclude = []string{"[a-"} },
		"bad strip param":   func(c *CrawlConfig) { c.Filters.StripParams = []string{"a=b"} },
		"zero workers":      func(c *CrawlConfig) { c.Speed.Workers = 0 },
		"zero per host":     func(c *CrawlConfig) { c.Speed.PerHost = 0 },
		"negative rate":     func(c *CrawlConfig) { c.Speed.MaxURLsPerSecond = -1 },
		"robots":            func(c *CrawlConfig) { c.Robots = "ignore" },
		"ua preset":         func(c *CrawlConfig) { c.Request.UserAgent = "nope" },
		"empty custom ua":   func(c *CrawlConfig) { c.Request.UserAgent = "custom" },
		"ua injection":      func(c *CrawlConfig) { c.Request.UserAgent, c.Request.CustomUserAgent = "custom", "a\r\nX: y" },
		"hop-by-hop header": func(c *CrawlConfig) { c.Request.Headers = map[string]string{"Connection": "close"} },
		"ua header":         func(c *CrawlConfig) { c.Request.Headers = map[string]string{"user-agent": "x"} },
		"bad header name":   func(c *CrawlConfig) { c.Request.Headers = map[string]string{"Bad Header": "x"} },
		"header newline":    func(c *CrawlConfig) { c.Request.Headers = map[string]string{"X-A": "a\nb"} },
		"proxy scheme":      func(c *CrawlConfig) { c.Request.Proxy = "ftp://proxy:1" },
		"proxy credentials": func(c *CrawlConfig) { c.Request.Proxy = "http://u:p@proxy:8080" },
		"policy":            func(c *CrawlConfig) { c.Network = "open" },
		"start credentials": func(c *CrawlConfig) { c.StartURL = "https://user:pass@example.test/" },
		"render mode":       func(c *CrawlConfig) { c.Render.Mode = "some" },
		"tabs":              func(c *CrawlConfig) { c.Render.Tabs = 0 },
		"viewport":          func(c *CrawlConfig) { c.Render.Viewport = "tv" },
		"wait cap":          func(c *CrawlConfig) { c.Render.WaitCap = Duration(time.Minute) },
		"threshold key":     func(c *CrawlConfig) { c.Rules.Thresholds = map[string]float64{"no_dot": 1} },
	} {
		c := valid()
		mutate(&c)
		require.ErrorIs(t, c.Validate(), ErrInvalid, name)
	}
}

func secretConfig() CrawlConfig {
	c := valid()
	c.Request.BasicAuth = BasicAuth{Username: "alice", Password: "hunter2-basic"}
	c.Request.Proxy = "http://proxy.test:8080"
	c.Request.ProxyUsername = "bob"
	c.Request.ProxyPassword = "hunter2-proxy"
	c.Request.Headers = map[string]string{"Authorization": "Bearer hunter2-token", "cookie": "s=hunter2-cookie",
		"X-API-Token": "hunter2-x", "Api-Key": "hunter2-y", "X-Session-Id": "hunter2-z", "X-Env": "staging"}
	c.Render.NoSandbox = true
	return c
}

func TestSecretsNeverPersist(t *testing.T) {
	c := secretConfig()
	var buf bytes.Buffer
	require.NoError(t, Encode(&buf, c))
	j, err := json.Marshal(c.Persisted())
	require.NoError(t, err)
	for _, out := range []string{buf.String(), string(j)} {
		require.NotContains(t, out, "hunter2")
		require.NotContains(t, out, "bob")
		require.Contains(t, out, "alice", "the basic-auth username is kept so the app can prompt")
		require.Contains(t, out, "X-Env")
		require.NotContains(t, out, "no_sandbox")
	}
	// Even marshalling the live config directly omits the password fields.
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "hunter2-basic")
	require.NotContains(t, string(raw), "hunter2-proxy")
	// Persisted does not alias the original.
	p := c.Persisted()
	p.Request.Headers["X-Env"] = "changed"
	require.Equal(t, "staging", c.Request.Headers["X-Env"])
	require.Equal(t, "hunter2-basic", c.Request.BasicAuth.Password, "the in-memory config keeps its credentials")
}

func TestDecodeRoundTrip(t *testing.T) {
	c := valid()
	c.Scope = ScopeFolder
	c.Limits.MaxURLs = 1000
	c.Filters.Exclude = []string{`\?sort=`}
	c.Filters.StripParams = []string{"utm_source", "gclid"}
	c.Speed.MaxURLsPerSecond = 2.5
	c.Render.Mode = RenderAll
	c.Rules.Thresholds = map[string]float64{"TITLE_TOO_LONG.max_chars": 70}
	var buf bytes.Buffer
	require.NoError(t, Encode(&buf, c))
	require.Contains(t, buf.String(), `request_timeout = '30s'`)
	got, err := Decode(&buf)
	require.NoError(t, err)
	require.Equal(t, c, got)
}

func TestDecodeErrors(t *testing.T) {
	_, err := Decode(strings.NewReader("unknown_key = 1\n"))
	require.ErrorIs(t, err, ErrInvalid)
	require.Contains(t, err.Error(), "unknown_key")
	_, err = Decode(strings.NewReader("[speed]\nworkers = 0\n"))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = Decode(strings.NewReader("[limits]\nrequest_timeout = 'soon'\n"))
	require.ErrorIs(t, err, ErrInvalid)
	// A partial profile keeps the other defaults.
	c, err := Decode(strings.NewReader("[speed]\nworkers = 10\n"))
	require.NoError(t, err)
	require.Equal(t, 10, c.Speed.Workers)
	require.Equal(t, 5, c.Speed.PerHost)
}

func TestProfiles(t *testing.T) {
	ctx := context.Background()
	p := Profiles{Dir: filepath.Join(t.TempDir(), "profiles")}
	names, err := p.List(ctx)
	require.NoError(t, err)
	require.Empty(t, names)

	require.NoError(t, p.Save(ctx, "staging", secretConfig()))
	require.NoError(t, p.Save(ctx, "agency-a", valid()))
	names, err = p.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"agency-a", "staging"}, names)

	b, err := os.ReadFile(filepath.Join(p.Dir, "staging.toml"))
	require.NoError(t, err)
	require.NotContains(t, string(b), "hunter2")
	fi, err := os.Stat(filepath.Join(p.Dir, "staging.toml"))
	require.NoError(t, err)
	if filepath.Separator == '/' {
		require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}

	got, err := p.Load(ctx, "staging")
	require.NoError(t, err)
	require.Equal(t, "alice", got.Request.BasicAuth.Username)
	require.Empty(t, got.Request.BasicAuth.Password)

	require.NoError(t, p.Delete(ctx, "agency-a"))
	for _, bad := range []string{"", "../etc", "Upper", strings.Repeat("a", 65), "a/b"} {
		require.ErrorIs(t, p.Save(ctx, bad, valid()), ErrProfileName, bad)
		_, err := p.Load(ctx, bad)
		require.ErrorIs(t, err, ErrProfileName, bad)
	}
	_, err = p.Load(ctx, "missing")
	require.ErrorIs(t, err, os.ErrNotExist)

	bad := valid()
	bad.Speed.Workers = 0
	require.ErrorIs(t, p.Save(ctx, "bad", bad), ErrInvalid)
}

func TestDefaultProfileDir(t *testing.T) {
	d, err := DefaultProfileDir()
	if err != nil {
		t.Skip("no user config dir on this machine")
	}
	require.True(t, strings.HasSuffix(filepath.ToSlash(d), brand.Binary+"/profiles"))
}

func TestUserAgentPresets(t *testing.T) {
	names := map[string]bool{}
	for _, p := range UserAgentList() {
		require.False(t, names[p.Name], "duplicate preset %s", p.Name)
		names[p.Name] = true
		require.NotEmpty(t, p.UserAgent)
		require.NotEmpty(t, p.RobotsToken)
		require.True(t, strings.HasPrefix(p.Source, "https://"), p.Name)
		c := Default()
		c.Request.UserAgent = p.Name
		require.NoError(t, c.ValidateProfile(), p.Name)
		require.Equal(t, p.UserAgent, c.UserAgent())
		require.Equal(t, p.RobotsToken, c.RobotsToken())
	}
	c := Default()
	c.Request.UserAgent = "googlebot-smartphone"
	require.Contains(t, c.UserAgent(), "Googlebot/2.1")
	require.Equal(t, "Googlebot", c.RobotsToken())
	c.Request.UserAgent, c.Request.CustomUserAgent = "custom", "MyBot/1.0"
	require.Equal(t, "MyBot/1.0", c.UserAgent())
	require.Equal(t, brand.UserAgentToken, c.RobotsToken(), "custom agents obey the crawler's own group")
}

func TestStrictPolicyRefusesProxy(t *testing.T) {
	c := Default()
	c.StartURL = "https://example.com/"
	c.Request.Proxy = "http://proxy.test:8080"
	require.NoError(t, c.Validate())
	c.Network = PolicyStrict
	require.ErrorIs(t, c.Validate(), ErrInvalid)
}

func TestNearDuplicateDistance(t *testing.T) {
	c := Default()
	c.StartURL = "https://example.com/"
	require.NoError(t, c.Validate())
	require.Equal(t, 3, c.Analysis.NearDuplicateDistance)
	for _, ok := range []int{0, 1, 3} {
		c.Analysis.NearDuplicateDistance = ok
		require.NoError(t, c.Validate(), ok)
	}
	for _, bad := range []int{-1, 4, 16} {
		c.Analysis.NearDuplicateDistance = bad
		require.ErrorIs(t, c.Validate(), ErrInvalid, bad)
	}
}

func TestRenderSettingsValidate(t *testing.T) {
	c := Default()
	c.StartURL = "https://example.com/"
	c.Render.Mode = RenderAuto
	c.Render.Screenshot = true
	c.Filters.CheckImages = true
	require.NoError(t, c.Validate())
	c.Render.Mode = "sometimes"
	require.ErrorIs(t, c.Validate(), ErrInvalid)
}
