// SPDX-License-Identifier: Apache-2.0

package robots

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/temoto/robotstxt"
)

func u(t *testing.T, s string) *url.URL {
	t.Helper()
	p, err := url.Parse("http://example.com" + s)
	require.NoError(t, err)
	return p
}

// TestGooglePathMatching checks the path-matching examples of Google's
// robots.txt specification
// (https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec,
// "URL matching based on path values").
func TestGooglePathMatching(t *testing.T) {
	cases := []struct {
		pattern string
		match   []string
		noMatch []string
	}{
		{"/", []string{"/", "/fish", "/a/b?c"}, nil},
		{"/*", []string{"/", "/fish"}, nil},
		{"/$", []string{"/"}, []string{"/fish", "/a/b"}},
		{"/fish", []string{"/fish", "/fish.html", "/fish/salmon.html", "/fishheads", "/fishheads/yummy.html", "/fish.php?id=anything"},
			[]string{"/Fish.asp", "/catfish", "/?id=fish", "/desert/fish"}},
		{"/fish*", []string{"/fish", "/fish.html", "/fish/salmon.html", "/fishheads", "/fish.php?id=anything"},
			[]string{"/Fish.asp", "/catfish", "/?id=fish", "/desert/fish"}},
		{"/fish/", []string{"/fish/", "/fish/?id=anything", "/fish/salmon.htm"},
			[]string{"/fish", "/fish.html", "/animals/fish/", "/Fish/Salmon.asp"}},
		{"/*.php", []string{"/index.php", "/filename.php", "/folder/filename.php", "/folder/filename.php?parameters", "/folder/any.php.file.html", "/filename.php/"},
			[]string{"/", "/windows.PHP"}},
		{"/*.php$", []string{"/filename.php", "/folder/filename.php"},
			[]string{"/filename.php?parameters", "/filename.php/", "/filename.php5", "/windows.PHP"}},
		{"/fish*.php", []string{"/fish.php", "/fishheads/catfish.php?parameters"}, []string{"/Fish.PHP"}},
	}
	for _, c := range cases {
		f := Parse([]byte("User-agent: *\nDisallow: " + c.pattern + "\n"))
		for _, p := range c.match {
			assert.False(t, f.Match("anybot", u(t, p)).Allowed, "%s should match %s", c.pattern, p)
		}
		for _, p := range c.noMatch {
			assert.True(t, f.Match("anybot", u(t, p)).Allowed, "%s should not match %s", c.pattern, p)
		}
	}
}

// TestGooglePrecedence checks the order-of-precedence examples of the same
// page: the longest rule wins and, when rules conflict with equal length,
// the least restrictive (allow) wins, whatever their order in the file.
func TestGooglePrecedence(t *testing.T) {
	cases := []struct {
		rules, path string
		allowed     bool
	}{
		{"Allow: /p\nDisallow: /", "/page", true},
		{"Disallow: /\nAllow: /p", "/page", true},
		{"Allow: /folder\nDisallow: /folder", "/folder/page", true},
		{"Disallow: /folder\nAllow: /folder", "/folder/page", true},
		{"Allow: /page\nDisallow: /*.htm", "/page.htm", false},
		{"Allow: /page\nDisallow: /*.ph", "/page.php5", true},
		{"Allow: /$\nDisallow: /", "/", true},
		{"Allow: /$\nDisallow: /", "/page.htm", false},
	}
	for _, c := range cases {
		f := Parse([]byte("User-agent: *\n" + c.rules + "\n"))
		assert.Equal(t, c.allowed, f.Match("anybot", u(t, c.path)).Allowed, "%q on %s", c.rules, c.path)
	}
}

func TestGroupSelection(t *testing.T) {
	f := Parse([]byte(strings.Join([]string{
		"# comment",
		"Disallow: /ignored-before-any-group",
		"User-agent: *",
		"Disallow: /star",
		"",
		"User-agent: MyBot",
		"User-agent: OtherBot",
		"Disallow: /shared",
		"",
		"user-agent: mybot/2.1",
		"Disallow: /merged # trailing comment",
		"Crawl-delay: 5",
		"Content-Signal: ai-train=no",
		"Sitemap: https://example.com/Sitemap.xml",
	}, "\n")))
	v := f.Match("MYBOT", u(t, "/shared/x"))
	assert.False(t, v.Allowed)
	assert.Equal(t, "mybot", v.Group, "case-insensitive token match")
	assert.Equal(t, 8, v.Line)
	assert.Equal(t, "line 8: Disallow: /shared", v.String())
	assert.False(t, f.Match("mybot", u(t, "/merged")).Allowed, "groups for one agent are combined")
	assert.True(t, f.Match("mybot", u(t, "/star")).Allowed, "a specific group replaces the * group")
	assert.True(t, f.Match("otherbot", u(t, "/merged")).Allowed)
	assert.False(t, f.Match("someone", u(t, "/star/x")).Allowed, "unknown agents use *")
	assert.True(t, f.Match("someone", u(t, "/ignored-before-any-group")).Allowed)
	assert.True(t, f.Match("mybotx", u(t, "/shared")).Allowed, "tokens must match exactly, not by prefix")
	assert.Equal(t, []string{"https://example.com/Sitemap.xml"}, f.Sitemaps)
	require.Len(t, f.Other, 2)
	assert.Equal(t, Line{Key: "content-signal", Value: "ai-train=no", Line: 13, Group: 2}, f.Other[1])

	none := Parse([]byte("User-agent: SomeBot\nDisallow: /\n"))
	v = none.Match("mybot", u(t, "/x"))
	assert.True(t, v.Allowed)
	assert.Equal(t, "no group applies", v.Rule)
	assert.True(t, Parse(nil).Match("mybot", u(t, "/")).Allowed)
}

func TestSpecialCases(t *testing.T) {
	f := Parse([]byte("\xef\xbb\xbfUser-agent: *\nDisallow: /\nDisallow:\n"))
	assert.False(t, f.Match("x", u(t, "/a")).Allowed, "byte-order mark is skipped")
	assert.True(t, f.Match("x", u(t, "/robots.txt")).Allowed, "/robots.txt is always allowed")

	enc := Parse([]byte("User-agent: *\nDisallow: /café\nDisallow: /a%3cd\n"))
	assert.False(t, enc.Match("x", u(t, "/caf%C3%A9")).Allowed, "UTF-8 in a pattern matches its percent-encoding")
	assert.False(t, enc.Match("x", u(t, "/a%3Cd")).Allowed, "percent-encoding case is ignored")
	assert.True(t, enc.Match("x", u(t, "/cafe")).Allowed)

	big := Parse([]byte("User-agent: *\n" + strings.Repeat("# padding\n", MaxBytes/10) + "Disallow: /late\n"))
	assert.True(t, big.Truncated)
	assert.True(t, big.Match("x", u(t, "/late")).Allowed, "content past 500 KiB is not parsed")
}

func TestFromResponse(t *testing.T) {
	for _, s := range []int{400, 401, 403, 404, 410} {
		f := FromResponse(s, []byte("User-agent: *\nDisallow: /"), nil)
		v := f.Match("x", u(t, "/a"))
		assert.True(t, v.Allowed, "status %d: no restrictions", s)
		assert.Contains(t, v.String(), "unavailable")
	}
	for _, s := range []int{429, 500, 503} {
		v := FromResponse(s, nil, nil).Match("x", u(t, "/a"))
		assert.False(t, v.Allowed, "status %d: full disallow", s)
		assert.Contains(t, v.String(), "unreachable")
	}
	v := FromResponse(0, nil, errors.New("connection refused")).Match("x", u(t, "/a"))
	assert.False(t, v.Allowed)
	assert.Contains(t, v.String(), "connection refused")
	assert.False(t, FromResponse(200, []byte("User-agent: *\nDisallow: /a"), nil).Match("x", u(t, "/a")).Allowed)
}

// TestTemotoDivergence documents why the pinned github.com/temoto/robotstxt
// is not used for matching: each case is one where it disagrees with RFC
// 9309 and Google's rules, and our matcher's answer.
func TestTemotoDivergence(t *testing.T) {
	cases := []struct {
		name, body, path string
		want             bool
	}{
		{"wildcard pattern matched anywhere instead of from the start", "User-agent: *\nDisallow: /a*b\n", "/x/a/b", true},
		{"equal-length tie decided by file order instead of allow", "User-agent: *\nDisallow: /folder\nAllow: /folder\n", "/folder/page", true},
	}
	for _, c := range cases {
		ours := Parse([]byte(c.body)).Match("anybot", u(t, c.path)).Allowed
		assert.Equal(t, c.want, ours, "ours: %s", c.name)
		data, err := robotstxt.FromString(c.body)
		require.NoError(t, err)
		assert.NotEqual(t, c.want, data.TestAgent(c.path, "anybot"), "temoto no longer diverges (%s); reconsider using it", c.name)
	}
}

func TestCache(t *testing.T) {
	var calls atomic.Int32
	c := NewCache(func(_ context.Context, robotsURL string) (int, []byte, error) {
		calls.Add(1)
		assert.Equal(t, "http://example.com:8080/robots.txt", robotsURL)
		return 200, []byte("User-agent: *\nDisallow: /x\n"), nil
	})
	base, _ := url.Parse("http://example.com:8080/a")
	done := make(chan struct{})
	for range 8 {
		go func() {
			f, err := c.Get(t.Context(), base)
			assert.NoError(t, err)
			assert.NotNil(t, f)
			done <- struct{}{}
		}()
	}
	for range 8 {
		<-done
	}
	assert.Equal(t, int32(1), calls.Load(), "one fetch per origin")
	assert.Len(t, c.Files(), 1)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cc := NewCache(func(ctx context.Context, _ string) (int, []byte, error) { return 0, nil, ctx.Err() })
	_, err := cc.Get(ctx, base)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, cc.Files(), "a cancelled fetch is not cached as unreachable")
}

// TestProblems checks the lines the parser reports without changing any
// verdict: a linter reads Problems, the matcher never does.
func TestProblems(t *testing.T) {
	body := "Disallow: /early\nUser-agent: *\nDisallow /missing-colon\nDisallow: private\nDisallow: /ok\nDisallow:\nAllow: *.pdf\nUser-agent:\n# Disallow /commented\n"
	f := Parse([]byte(body))
	var got []Problem
	got = append(got, f.Problems...)
	assert.Equal(t, []Problem{
		{Kind: ProblemRuleOutside, Line: 1, Text: "Disallow: /early"},
		{Kind: ProblemNoSeparator, Line: 3, Text: "Disallow /missing-colon"},
		{Kind: ProblemPatternNoSlash, Line: 4, Text: "Disallow: private"},
		{Kind: ProblemEmptyAgent, Line: 8, Text: "User-agent:"},
	}, got)

	clean := Parse([]byte("# comment\nUser-agent: *\nDisallow: /a\nAllow: /a/b\nSitemap: https://x.test/s.xml\nCrawl-delay: 5\n"))
	assert.Empty(t, clean.Problems, "a well-formed file, including unknown but well-formed directives, has no problems")
}
