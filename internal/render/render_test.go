// SPDX-License-Identifier: Apache-2.0

package render

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp/jsonv2"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

func TestIdleWaiter(t *testing.T) {
	load := time.Unix(100, 0)
	at := func(ms int) time.Time { return load.Add(time.Duration(ms) * time.Millisecond) }

	w := idleWaiter{idle: 500 * time.Millisecond, waitCap: 5 * time.Second}
	done, _ := w.settled(at(0), load, 2)
	assert.False(t, done, "two requests in flight count as quiet, but not for 500 ms yet")
	done, capped := w.settled(at(500), load, 1)
	assert.True(t, done)
	assert.False(t, capped)

	w = idleWaiter{idle: 500 * time.Millisecond, waitCap: 5 * time.Second}
	w.settled(at(0), load, 1)
	done, _ = w.settled(at(400), load, 3)
	assert.False(t, done, "three in flight resets the quiet period")
	done, _ = w.settled(at(800), load, 0)
	assert.False(t, done, "quiet again only since 800 ms")
	done, _ = w.settled(at(1300), load, 0)
	assert.True(t, done)

	w = idleWaiter{idle: 500 * time.Millisecond, waitCap: 5 * time.Second}
	for ms := 0; ms < 5000; ms += 100 {
		done, _ = w.settled(at(ms), load, 5)
		require.False(t, done, ms)
	}
	done, capped = w.settled(at(5000), load, 5)
	assert.True(t, done, "the cap after load ends a busy wait")
	assert.True(t, capped)
}

func val(v string) *accessibility.Value {
	b, _ := json.Marshal(v)
	return &accessibility.Value{Type: "string", Value: jsonv2.Value(b)}
}

func TestCompactAXTree(t *testing.T) {
	nodes := []*accessibility.Node{
		{NodeID: "1", Role: val("RootWebArea"), Name: val("Page"), ChildIDs: []accessibility.NodeID{"2"}},
		{NodeID: "2", ParentID: "1", Ignored: true, ChildIDs: []accessibility.NodeID{"3", "4"}},
		{NodeID: "3", ParentID: "2", Role: val("button"), Name: val(""), BackendDOMNodeID: 42,
			Properties: []*accessibility.Property{{Name: "focusable", Value: &accessibility.Value{Type: "booleanOrUndefined", Value: jsonv2.Value("true")}},
				{Name: "hiddenRoot", Value: &accessibility.Value{Type: "boolean", Value: jsonv2.Value("true")}}}},
		{NodeID: "4", ParentID: "2", Role: val("heading"), Name: val("Title")},
		nil,
	}
	tree := compactAXTree(nodes, []int64{42, 7, 42}, map[int64]string{42: "DIV", 99: "SPAN"})
	require.Len(t, tree.Nodes, 3, "ignored and nil nodes are dropped")
	assert.Equal(t, "1", tree.Nodes[1].Parent, "an ignored parent is skipped")
	assert.Equal(t, "button", tree.Nodes[1].Role)
	assert.Equal(t, int64(42), tree.Nodes[1].DOM)
	assert.Equal(t, json.RawMessage("true"), tree.Nodes[1].Props["focusable"])
	assert.NotContains(t, tree.Nodes[1].Props, "hiddenRoot", "only the listed properties are kept")
	assert.Equal(t, []int64{7, 42}, tree.ClickListeners)
	assert.Equal(t, map[int64]string{42: "DIV"}, tree.ClickTags, "only listener nodes are named")
	assert.False(t, tree.Truncated)

	many := make([]*accessibility.Node, MaxAXNodes+5)
	for i := range many {
		many[i] = &accessibility.Node{NodeID: accessibility.NodeID(strconv.Itoa(i))}
	}
	assert.True(t, compactAXTree(many, nil, nil).Truncated)
}

func TestDocumentHeaders(t *testing.T) {
	h := http.Header{"Content-Type": {"text/html; charset=iso-8859-1"}, "Content-Length": {"10"},
		"Content-Encoding": {"gzip"}, "X-Robots-Tag": {"noindex"}, "Link": {"<a>; rel=canonical", "<b>; rel=alternate"}}
	got := map[string][]string{}
	for _, e := range documentHeaders(h) {
		got[e.Name] = append(got[e.Name], e.Value)
	}
	assert.Equal(t, []string{"text/html; charset=utf-8"}, got["Content-Type"], "the body was decoded to UTF-8")
	assert.NotContains(t, got, "Content-Length")
	assert.NotContains(t, got, "Content-Encoding")
	assert.Equal(t, []string{"noindex"}, got["X-Robots-Tag"])
	assert.Len(t, got["Link"], 2)
	assert.Equal(t, "text/html; charset=utf-8", documentHeaders(nil)[0].Value)
}

func TestSameDocument(t *testing.T) {
	assert.True(t, sameDocument("http://a/p#x", "http://a/p"))
	assert.False(t, sameDocument("http://a/p", "http://a/q"))
	assert.False(t, sameDocument("http://a/p?x=1", "http://a/p"))
}

func TestConsoleText(t *testing.T) {
	args := []*runtime.RemoteObject{
		{Type: "string", Value: jsonv2.Value(`"hello"`)},
		{Type: "number", Value: jsonv2.Value("7")},
		{Type: "object", Description: "Error: boom"},
		{Type: "undefined"},
		nil,
	}
	assert.Equal(t, "hello 7 Error: boom undefined", consoleText(args))
}

func TestDecide(t *testing.T) {
	strict := netpolicy.New(config.PolicyStrict, netpolicy.Options{})
	robots := func(_ context.Context, u *url.URL) (bool, string) {
		return u.Path != "/private/x.js", "line 2: Disallow: /private/"
	}
	p := &Pool{opts: Options{Policy: strict, Allow: robots, BlockMedia: true}}
	u := func(s string) *url.URL {
		v, err := url.Parse(s)
		require.NoError(t, err)
		return v
	}
	ctx := context.Background()
	cases := []struct {
		typ     network.ResourceType
		url     string
		outcome string
		reason  string
	}{
		{network.ResourceTypeScript, "https://example.com/app.js", "", ""},
		{network.ResourceTypeImage, "https://example.com/a.png", OutcomeSkipped, ReasonResourceType},
		{network.ResourceTypeFont, "https://example.com/a.woff2", OutcomeSkipped, ReasonResourceType},
		{network.ResourceTypeMedia, "https://example.com/a.mp4", OutcomeSkipped, ReasonResourceType},
		{network.ResourceTypeStylesheet, "https://example.com/a.css", "", ""},
		{network.ResourceTypeScript, "http://127.0.0.1/x.js", OutcomeBlocked, ReasonNetworkPolicy},
		{network.ResourceTypeFetch, "http://169.254.169.254/latest/meta-data/", OutcomeBlocked, ReasonNetworkPolicy},
		{network.ResourceTypeScript, "http://localhost:8080/x.js", OutcomeBlocked, ReasonNetworkPolicy},
		{network.ResourceTypeScript, "https://example.com/private/x.js", OutcomeBlocked, ReasonRobots},
		{network.ResourceTypeOther, "data:text/plain,hi", "", ""},
		{network.ResourceTypeOther, "https://example.com/favicon.ico", OutcomeSkipped, ReasonResourceType},
	}
	for _, c := range cases {
		outcome, reason := p.decide(ctx, c.typ, u(c.url), nil)
		assert.Equal(t, c.outcome, outcome, c.url)
		if c.reason != "" {
			assert.Contains(t, reason, c.reason, c.url)
		}
	}
	outcome, _ := p.decide(ctx, network.ResourceTypeScript, nil, assert.AnError)
	assert.Equal(t, OutcomeBlocked, outcome)

	local := &Pool{opts: Options{Policy: netpolicy.New(config.PolicyLocal, netpolicy.Options{})}}
	outcome, _ = local.decide(ctx, network.ResourceTypeImage, u("http://127.0.0.1/a.png"), nil)
	assert.Empty(t, outcome, "local allows loopback, and media loads when not blocked")
}

func TestSweepStaleProfiles(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, profilePrefix()+"999999999-x")
	require.NoError(t, os.MkdirAll(filepath.Join(stale, "Default"), 0o700))
	alive := filepath.Join(dir, profilePrefix()+strconv.Itoa(os.Getppid())+"-x")
	require.NoError(t, os.MkdirAll(alive, 0o700))
	other := filepath.Join(dir, "unrelated-999999999-x")
	require.NoError(t, os.MkdirAll(other, 0o700))
	assert.Equal(t, 1, sweepStaleProfiles(dir))
	assert.NoDirExists(t, stale)
	assert.DirExists(t, alive, "a live process's profile stays")
	assert.DirExists(t, other)

	p, err := newProfileDir(dir)
	require.NoError(t, err)
	assert.Contains(t, filepath.Base(p), profilePrefix()+strconv.Itoa(os.Getpid())+"-")
	assert.Equal(t, 0, sweepStaleProfiles(dir), "this process's own profile is kept")
}

func TestStartNeedsBrowserAndPolicy(t *testing.T) {
	_, err := Start(context.Background(), Options{})
	require.ErrorIs(t, err, ErrNoBrowser)
	_, err = Start(context.Background(), Options{BrowserPath: "/bin/true"})
	require.ErrorContains(t, err, "network policy")
}
