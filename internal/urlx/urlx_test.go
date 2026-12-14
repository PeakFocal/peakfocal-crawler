// SPDX-License-Identifier: Apache-2.0

package urlx

import (
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	require.NoError(t, err)
	return u
}

// TestNormalizeRules has one or more cases per documented rule (package
// comment), each with a case where the rule must not change the URL.
func TestNormalizeRules(t *testing.T) {
	base := "http://example.com/dir/page"
	cases := []struct {
		rule, in, want string
		strip          []string
	}{
		{"1 trim whitespace", "  http://example.com/a  ", "http://example.com/a", nil},
		{"1 remove tab and newline", "http://exa\tmple.com/a\nb", "http://example.com/ab", nil},
		{"2 relative path", "other", "http://example.com/dir/other", nil},
		{"2 absolute path", "/root", "http://example.com/root", nil},
		{"2 scheme-relative", "//cdn.example.com/x", "http://cdn.example.com/x", nil},
		{"2 query only", "?q=1", "http://example.com/dir/page?q=1", nil},
		{"4 lower-case scheme", "HTTP://example.com/", "http://example.com/", nil},
		{"4 lower-case host", "http://EXAMPLE.Com/Path", "http://example.com/Path", nil},
		{"4 path case kept", "http://example.com/CaseMatters", "http://example.com/CaseMatters", nil},
		{"5 IDN to punycode", "http://bücher.example/", "http://xn--bcher-kva.example/", nil},
		{"5 punycode kept", "http://xn--bcher-kva.example/", "http://xn--bcher-kva.example/", nil},
		{"6 default http port", "http://example.com:80/a", "http://example.com/a", nil},
		{"6 default https port", "https://example.com:443/a", "https://example.com/a", nil},
		{"6 empty port", "http://example.com:/a", "http://example.com/a", nil},
		{"6 other port kept", "http://example.com:8080/a", "http://example.com:8080/a", nil},
		{"6 port 443 on http kept", "http://example.com:443/a", "http://example.com:443/a", nil},
		{"7 fragment removed", "http://example.com/a#top", "http://example.com/a", nil},
		{"8 userinfo removed", "http://user:pw@example.com/a", "http://example.com/a", nil},
		{"9 empty path", "http://example.com", "http://example.com/", nil},
		{"9 empty path with query", "http://example.com?a=1", "http://example.com/?a=1", nil},
		{"10 upper-case hex", "http://example.com/caf%c3%a9", "http://example.com/caf%C3%A9", nil},
		{"10 decode unreserved", "http://example.com/%7Euser/%41b", "http://example.com/~user/Ab", nil},
		{"10 reserved stays encoded", "http://example.com/a%2Fb", "http://example.com/a%2Fb", nil},
		{"10 encode non-ASCII", "http://example.com/café", "http://example.com/caf%C3%A9", nil},
		{"10 encode space", "http://example.com/a b", "http://example.com/a%20b", nil},
		{"10 query hex case", "http://example.com/?q=%c3%a9", "http://example.com/?q=%C3%A9", nil},
		{"11 dot segments", "http://example.com/a/./b/../c", "http://example.com/a/c", nil},
		{"11 dot segments above root", "http://example.com/../../a", "http://example.com/a", nil},
		{"11 encoded dot", "http://example.com/a/%2E%2E/b", "http://example.com/b", nil},
		{"11 trailing dot dot", "http://example.com/a/b/..", "http://example.com/a/", nil},
		{"11 dots in names kept", "http://example.com/v1.2/file.tar.gz", "http://example.com/v1.2/file.tar.gz", nil},
		{"12 query order kept", "http://example.com/?b=2&a=1", "http://example.com/?b=2&a=1", nil},
		{"12 trailing slash kept", "http://example.com/a/", "http://example.com/a/", nil},
		{"12 empty query removed", "http://example.com/a?", "http://example.com/a", nil},
		{"12 tracking kept by default", "http://example.com/?utm_source=x&id=1", "http://example.com/?utm_source=x&id=1", nil},
		{"13 strip named", "http://example.com/?utm_source=x&id=1&utm_medium=y", "http://example.com/?id=1", []string{"utm_source", "utm_medium"}},
		{"13 strip all leaves no query", "http://example.com/?utm_source=x", "http://example.com/", []string{"utm_source"}},
		{"13 strip is exact", "http://example.com/?utm_sourced=x", "http://example.com/?utm_sourced=x", []string{"utm_source"}},
		{"IPv6 literal", "http://[2001:DB8::1]:8080/", "http://[2001:db8::1]:8080/", nil},
	}
	b := mustURL(t, base)
	for _, c := range cases {
		t.Run(c.rule, func(t *testing.T) {
			got, err := Normalize(c.in, b, Options{StripParams: c.strip})
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
			again, err := Normalize(got, nil, Options{StripParams: c.strip})
			require.NoError(t, err)
			assert.Equal(t, got, again, "normalisation must be idempotent")
		})
	}
}

func TestNormalizeRejects(t *testing.T) {
	for _, in := range []string{"mailto:a@example.com", "javascript:void(0)", "ftp://example.com/f", "tel:+1555"} {
		_, err := Normalize(in, nil, Options{})
		assert.ErrorIs(t, err, ErrScheme, in)
	}
	for _, in := range []string{"/relative/without/base", "http://", "http://%zz/", ""} {
		_, err := Normalize(in, nil, Options{})
		assert.Error(t, err, in)
		assert.False(t, errors.Is(err, ErrScheme), in)
	}
}

func TestHash(t *testing.T) {
	a, _ := Normalize("http://Example.com:80/a#x", nil, Options{})
	b, _ := Normalize("http://example.com/a", nil, Options{})
	assert.Equal(t, Hash(a), Hash(b))
	assert.NotEqual(t, Hash("http://example.com/a"), Hash("http://example.com/b"))
	// Stable across builds: the stored key must never change.
	assert.Equal(t, int64(-165090377989900879), Hash("http://example.com/"))
}

func TestScope(t *testing.T) {
	type tc struct {
		url string
		in  bool
	}
	cases := []struct {
		start string
		mode  config.Scope
		urls  []tc
	}{
		{"http://www.example.co.uk/blog/post", config.ScopeHost, []tc{
			{"http://www.example.co.uk/", true}, {"https://www.example.co.uk/x", true},
			{"http://blog.example.co.uk/", false}, {"http://www.example.co.uk:8080/", false}, {"http://other.co.uk/", false},
		}},
		{"http://www.example.co.uk/blog/post", config.ScopeSubdomains, []tc{
			{"http://www.example.co.uk/", true}, {"http://blog.example.co.uk/", true}, {"http://example.co.uk/", true},
			{"http://other.co.uk/", false}, {"http://example.com/", false}, {"http://blog.example.co.uk:81/", false},
		}},
		{"http://www.example.com/blog/post", config.ScopeFolder, []tc{
			{"http://www.example.com/blog/", true}, {"http://www.example.com/blog/a/b", true},
			{"http://www.example.com/blogger", false}, {"http://www.example.com/", false}, {"http://blog.example.com/blog/", false},
		}},
		{"http://www.example.com/blog", config.ScopeFolder, []tc{
			{"http://www.example.com/anything", true},
		}},
		{"http://127.0.0.1:8080/", config.ScopeSubdomains, []tc{
			{"http://127.0.0.1:8080/a", true}, {"http://127.0.0.1:8081/a", false}, {"http://10.0.0.1:8080/", false},
		}},
		{"http://localhost:3000/", config.ScopeSubdomains, []tc{
			{"http://localhost:3000/a", true}, {"http://other:3000/", false},
		}},
	}
	for _, c := range cases {
		start, err := Parse(c.start, nil, Options{})
		require.NoError(t, err)
		s := NewScope(start, c.mode)
		for _, u := range c.urls {
			nu, err := Parse(u.url, nil, Options{})
			require.NoError(t, err)
			assert.Equal(t, u.in, s.Contains(nu), "%s scope %s: %s", c.mode, c.start, u.url)
		}
	}
}

func TestSameHostAndOrigin(t *testing.T) {
	assert.True(t, SameHost(mustURL(t, "http://a.com/x"), mustURL(t, "http://A.com:80/y")))
	assert.False(t, SameHost(mustURL(t, "http://a.com/"), mustURL(t, "https://a.com/")))
	assert.False(t, SameHost(mustURL(t, "http://a.com/"), mustURL(t, "http://b.a.com/")))
	assert.Equal(t, "http://a.com:8080", Origin(mustURL(t, "HTTP://A.com:8080/x?y")))
}

func FuzzNormalize(f *testing.F) {
	for _, s := range []string{"http://example.com/a/../b?c=%2f#d", "https://xn--bcher-kva.example:443/%7e", "http://[::1]/"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, err := Normalize(s, nil, Options{})
		if err != nil {
			return
		}
		again, err := Normalize(got, nil, Options{})
		if err != nil {
			t.Fatalf("normalised %q to %q, which fails: %v", s, got, err)
		}
		if again != got {
			t.Fatalf("not idempotent: %q -> %q -> %q", s, got, again)
		}
	})
}
