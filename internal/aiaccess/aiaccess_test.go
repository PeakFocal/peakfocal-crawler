// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/render"
	"github.com/PeakFocal/peakfocal-crawler/internal/robots"
)

func TestDefaultListIsValid(t *testing.T) {
	l := DefaultList()
	require.NoError(t, l.Validate())
	assert.Equal(t, SourceEmbedded, l.Source)
	for _, p := range []Purpose{PurposeTraining, PurposeAISearch, PurposeUserTriggered} {
		assert.NotEmpty(t, l.ByPurpose(p), p)
	}
	for _, a := range l.Agents {
		assert.Equal(t, "2026-11-22", a.Checked, a.Token)
		assert.True(t, strings.HasPrefix(a.SourceURL, "https://"), a.Token)
		assert.NotEmpty(t, a.Description, a.Token)
		low := strings.ToLower(a.Robots + " " + a.Description)
		assert.NotContains(t, low, "guarantee", "no entry claims a guarantee")
	}
}

func TestParseListRejectsBadEntries(t *testing.T) {
	good := `{"version":1,"checked":"2026-11-22","agents":[{"token":"ExampleBot","vendor":"Example","purpose":"training",
		"description":"d","source_url":"https://example.com/bot","checked":"2026-11-22"}]}`
	_, err := ParseList([]byte(good))
	require.NoError(t, err)
	for name, bad := range map[string]string{
		"purpose":   strings.Replace(good, `"training"`, `"scraping"`, 1),
		"http url":  strings.Replace(good, "https://example.com", "http://example.com", 1),
		"date":      strings.Replace(good, `"checked":"2026-11-22"}`, `"checked":"yesterday"}`, 1),
		"token":     strings.Replace(good, "ExampleBot", "Example Bot/1.0", 1),
		"unknown":   strings.Replace(good, `"vendor"`, `"vendr"`, 1),
		"empty":     `{"version":1,"agents":[]}`,
		"duplicate": strings.Replace(good, "}]}", `},{"token":"examplebot","vendor":"E","purpose":"training","description":"d","source_url":"https://e/","checked":"2026-11-22"}]}`, 1),
	} {
		_, err := ParseList([]byte(bad))
		require.ErrorIs(t, err, ErrInvalidList, name)
	}
}

func TestResolveList(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "agents.json")
	require.NoError(t, os.WriteFile(custom, []byte(`{"version":1,"checked":"2026-11-22","agents":[{"token":"OnlyBot","vendor":"V",
		"purpose":"ai_search","description":"d","source_url":"https://v.example/bot","checked":"2026-11-22"}]}`), 0o600))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv(EnvAgentsFile, "")

	l, err := ResolveList(custom)
	require.NoError(t, err)
	assert.Equal(t, custom, l.Source)
	require.Len(t, l.Agents, 1)

	_, err = ResolveList(filepath.Join(dir, "missing.json"))
	require.Error(t, err, "an explicit path must exist")

	t.Setenv(EnvAgentsFile, custom)
	l, err = ResolveList("")
	require.NoError(t, err)
	assert.Equal(t, custom, l.Source, "the environment names a file")

	t.Setenv(EnvAgentsFile, "")
	l, err = ResolveList("")
	require.NoError(t, err)
	assert.Equal(t, SourceEmbedded, l.Source, "no user copy")

	p, err := UserListPath()
	require.NoError(t, err)
	if strings.HasPrefix(p, dir) {
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
		b, err := os.ReadFile(custom)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(p, b, 0o600))
		l, err = ResolveList("")
		require.NoError(t, err)
		assert.Equal(t, p, l.Source, "the user's copy replaces the embedded list")
	}
}

func agent(token, vendor string, p Purpose) Agent {
	return Agent{Token: token, Vendor: vendor, Purpose: p, Description: "d", SourceURL: "https://x.example/", Checked: "2026-11-22"}
}

var testList = List{Agents: []Agent{
	agent("GPTBot", "OpenAI", PurposeTraining), agent("OAI-SearchBot", "OpenAI", PurposeAISearch),
	agent("ChatGPT-User", "OpenAI", PurposeUserTriggered),
	agent("ClaudeBot", "Anthropic", PurposeTraining), agent("Claude-SearchBot", "Anthropic", PurposeAISearch),
	agent("Googlebot", "Google", PurposeSearch),
}}

func access(m Matrix, token string) AgentAccess {
	for _, a := range m.Agents {
		if a.Token == token {
			return a
		}
	}
	return AgentAccess{}
}

func TestEvaluateMatrixAndVendorFlag(t *testing.T) {
	f := robots.Parse([]byte(`User-agent: *
Disallow: /private/

User-agent: GPTBot
User-agent: OAI-SearchBot
Disallow: /

User-agent: ClaudeBot
Disallow: /blog/

User-agent: Claude-SearchBot
Disallow: /
`))
	m := Evaluate(f, "https://example.com", testList, []string{"/blog/post", "/private/x?a=1", "/"})
	assert.Equal(t, "https://example.com/robots.txt", m.RobotsURL)
	gpt := access(m, "GPTBot")
	assert.False(t, gpt.RootAllowed)
	assert.True(t, gpt.OwnGroup)
	assert.Equal(t, "line 6: Disallow: /", gpt.RootRule)
	claude := access(m, "ClaudeBot")
	assert.True(t, claude.RootAllowed)
	assert.Equal(t, 3, claude.PathsChecked)
	assert.Equal(t, 1, claude.PathsBlocked)
	assert.Equal(t, []string{"/blog/post"}, claude.BlockedSample)
	chat := access(m, "ChatGPT-User")
	assert.Equal(t, "*", chat.Group)
	assert.False(t, chat.OwnGroup)
	assert.Equal(t, []string{"/private/x?a=1"}, chat.BlockedSample)

	require.Len(t, m.Flags, 1, "OpenAI blocks both its crawlers, which is consistent; Anthropic does not")
	fl := m.Flags[0]
	assert.Equal(t, FlagSearchBlockedTrainingAllowed, fl.Kind)
	assert.Equal(t, []string{"Claude-SearchBot", "ClaudeBot"}, fl.Tokens)
	assert.Contains(t, fl.Message, "may be unintended")
}

func TestSearchAllowedAISearchBlockedFlag(t *testing.T) {
	list := List{Agents: []Agent{agent("ExampleBot", "Example", PurposeSearch), agent("Example-AI", "Example", PurposeAISearch),
		agent("OtherBot", "Other", PurposeSearch), agent("Other-AI", "Other", PurposeAISearch)}}
	f := robots.Parse([]byte("User-agent: ExampleBot\nAllow: /\n\nUser-agent: Example-AI\nDisallow: /\n\n" +
		"User-agent: OtherBot\nUser-agent: Other-AI\nDisallow: /\n"))
	m := Evaluate(f, "https://example.com", list, nil)
	require.Len(t, m.Flags, 1, "Other blocks both crawlers alike")
	assert.Equal(t, FlagAISearchBlockedSearchAllowed, m.Flags[0].Kind)
	assert.Equal(t, []string{"Example-AI", "ExampleBot"}, m.Flags[0].Tokens)
	assert.Contains(t, m.Flags[0].Message, "may be unintended")
	assert.Empty(t, Evaluate(robots.Parse([]byte("User-agent: *\nAllow: /\n")), "https://example.com", list, nil).Flags)
}

func TestWildcardFlag(t *testing.T) {
	allowList := robots.Parse([]byte("User-agent: Googlebot\nAllow: /\n\nUser-agent: *\nDisallow: /\n"))
	m := Evaluate(allowList, "https://example.com", testList, nil)
	require.Len(t, m.Flags, 1)
	assert.Equal(t, FlagBlockedByWildcard, m.Flags[0].Kind)
	assert.Equal(t, []string{"OAI-SearchBot", "ChatGPT-User", "Claude-SearchBot"}, m.Flags[0].Tokens)
	assert.Contains(t, m.Flags[0].Message, "Googlebot")

	fallback := testList
	fallback.Agents = append(append([]Agent(nil), testList.Agents...), Agent{Token: "Amzn-SearchBot", Vendor: "Amazon",
		Purpose: PurposeAISearch, SearchFallback: true})
	m = Evaluate(allowList, "https://example.com", fallback, nil)
	require.Len(t, m.Flags, 1)
	assert.NotContains(t, m.Flags[0].Tokens, "Amzn-SearchBot", "its vendor says it follows the rules for other search bots")
	assert.Contains(t, m.Flags[0].Message, "site root (/)")

	all := robots.Parse([]byte("User-agent: *\nDisallow: /\n"))
	assert.Empty(t, Evaluate(all, "https://example.com", testList, nil).Flags, "blocking everyone names no exception")
	open := robots.Parse([]byte("User-agent: Googlebot\nAllow: /\n\nUser-agent: *\nDisallow: /tmp/\n"))
	assert.Empty(t, Evaluate(open, "https://example.com", testList, nil).Flags)
}

func TestEvaluateUnavailableAndUnreachable(t *testing.T) {
	m := Evaluate(robots.FromResponse(404, nil, nil), "https://e.example", testList, []string{"/a"})
	for _, a := range m.Agents {
		assert.True(t, a.RootAllowed, a.Token)
	}
	assert.Empty(t, m.Flags)
	m = Evaluate(robots.FromResponse(503, nil, nil), "https://e.example", testList, nil)
	for _, a := range m.Agents {
		assert.False(t, a.RootAllowed, a.Token)
	}
	assert.Empty(t, m.Flags, "an unreachable file is not an accidental block")
}

func TestParseContentSignal(t *testing.T) {
	prefs, problems := ParseContentSignal("search=yes, ai-input=YES, ai-train=no")
	assert.Empty(t, problems)
	require.Len(t, prefs, 3)
	assert.True(t, *prefs[0].Allow)
	assert.True(t, *prefs[1].Allow)
	assert.False(t, *prefs[2].Allow)

	prefs, problems = ParseContentSignal("ai-train=maybe, train=no, search,")
	require.Len(t, problems, 4)
	assert.Contains(t, problems[0], "must be yes or no")
	assert.Contains(t, problems[1], "not a Content-Signal key")
	assert.Contains(t, problems[2], "no value")
	assert.Nil(t, prefs[0].Allow)
	assert.Nil(t, prefs[1].Allow)
	_, problems = ParseContentSignal(" ")
	assert.NotEmpty(t, problems)
}

func TestParseContentUsage(t *testing.T) {
	prefs, problems, ignored := ParseContentUsage("train-ai=n, search=y, ai-use=n")
	assert.Empty(t, problems)
	assert.Empty(t, ignored)
	require.Len(t, prefs, 3)
	assert.False(t, *prefs[0].Allow)
	assert.True(t, *prefs[1].Allow)

	prefs, problems, ignored = ParseContentUsage("train-ai=maybe, tdm=n, search, ai-use=\"n\"")
	require.Len(t, problems, 3)
	for _, p := range prefs {
		assert.Nil(t, p.Allow, p.Key)
	}
	assert.Equal(t, []string{"tdm"}, ignored, "unknown labels are ignored, not errors (vocab-08 section 6.4)")

	_, problems, ignored = ParseContentUsage("train-ai=n, foo=y, exp=@1735689600, label=%\"caf%c3%a9\"")
	assert.Empty(t, problems, "RFC 9651 dates and display strings parse")
	assert.Equal(t, []string{"foo", "exp", "label"}, ignored)

	prefs, problems, _ = ParseContentUsage("train-ai=n;reason=1, train-ai=y")
	assert.Empty(t, problems)
	require.Len(t, prefs, 1, "a later duplicate key overrides the earlier one")
	assert.True(t, *prefs[0].Allow)

	for _, bad := range []string{"train-ai=n,", "Train-AI=n", "train-ai=n search=y", "train-ai=(", "train-ai=\"x",
		"train-ai=n, x=-.5", "train-ai=n, x=1234567890123456", "train-ai=n, x=:a*b:", "train-ai=n;\tq=1", "\ttrain-ai=n"} {
		prefs, problems, _ = ParseContentUsage(bad)
		assert.Nil(t, prefs, bad)
		require.Len(t, problems, 1, bad)
		assert.Contains(t, problems[0], "every preference is unknown", bad)
	}
	path, prefs, problems, _ := ParseContentUsageRule("/ai-ok/ train-ai=y")
	assert.Equal(t, "/ai-ok/", path)
	assert.Empty(t, problems)
	assert.True(t, *prefs[0].Allow)
	_, _, problems, _ = ParseContentUsageRule("/only-a-path")
	assert.NotEmpty(t, problems)
}

func TestParseDictionaryItems(t *testing.T) {
	m, err := parseDictionary(`a=1, b=-2.5, c="s\"q", d=tok/x:y, e=:YWJj:, f=?0, g=(1 "x" y);p, h;q=1`)
	require.NoError(t, err)
	require.Len(t, m, 8)
	assert.Equal(t, "s\"q", m[2].value)
	assert.True(t, m[3].token)
	assert.Equal(t, "?1", m[7].value, "a bare key is true")
	empty, err := parseDictionary("")
	require.NoError(t, err)
	assert.Empty(t, empty)
	m, err = parseDictionary("d=@-62135596800, s=%\"a%22b\", n=123456789012345, x=123456789012.123")
	require.NoError(t, err)
	assert.Equal(t, "@-62135596800", m[0].value)
	assert.Equal(t, "a\"b", m[1].value)
	for _, bad := range []string{"1a=1", "a=1.", "a=?2", "a=:abc", "a=(1", "a=1,,b=2", "a==1", "a=@1.5", "a=%\"%ZZ\"", "a=%\"%ff\"",
		"a=1234567890123.1", "a=1.1234", "a=:=:", "a=:a=b:"} {
		_, err := parseDictionary(bad)
		assert.Error(t, err, bad)
	}
}

const signalsRobots = `Content-Signal: search=yes
User-agent: *
Disallow: /private/
Content-Signal: search=yes, ai-input=yes, ai-train=no
Content-Signal: ai-train=yes

User-agent: PerplexityBot
User-agent: CCBot
Disallow: /
Content-Usage: train-ai=n

User-agent: Applebot-Extended
Disallow: /private/
Content-Usage: /private/ train-ai=y
Content-Usage: /public/ train-ai=y
Content-Signal: ai-train=maybe
`

func TestRobotsSignalsAndConflicts(t *testing.T) {
	f := robots.Parse([]byte(signalsRobots))
	s := RobotsSignals(f)
	require.Len(t, s, 7)
	assert.Equal(t, 1, s[0].Line)
	assert.Contains(t, s[0].Problems, "outside any user-agent group, so it applies to no crawler")
	assert.Equal(t, []string{"*"}, s[1].Agents)
	assert.Empty(t, s[1].Problems)
	assert.Equal(t, []string{"PerplexityBot", "CCBot"}, s[3].Agents)
	assert.Equal(t, VocabContentUsage, s[3].Vocabulary)
	assert.Equal(t, "/private/", s[4].Path)
	assert.NotEmpty(t, s[6].Problems, "ai-train=maybe")

	c := Conflicts(f, s)
	var msgs []string
	for _, x := range c {
		msgs = append(msgs, x.Message)
	}
	joined := strings.Join(msgs, "\n")
	require.Len(t, c, 3, joined)
	assert.Contains(t, c[0].Message, "ai-train both no and yes")
	assert.Equal(t, []int{4, 5}, c[0].Lines)
	assert.Contains(t, c[1].Message, "the whole site")
	assert.Contains(t, c[1].Message, "has no effect")
	assert.Contains(t, c[2].Message, "/private/")
	assert.NotContains(t, joined, "/public/", "a preference on an allowed path is fine")
}

func TestConflictsNegative(t *testing.T) {
	f := robots.Parse([]byte("User-agent: *\nDisallow: /tmp/\nContent-Signal: search=yes, ai-train=no\nContent-Usage: train-ai=n\n"))
	assert.Empty(t, Conflicts(f, RobotsSignals(f)))
	for _, body := range []string{
		"User-agent: *\nDisallow: /$\nContent-Usage: train-ai=n\n",                                    // only the home page
		"User-agent: *\nDisallow: /\nAllow: /blog/\nContent-Usage: train-ai=n\n",                      // part of the site stays open
		"User-agent: *\nDisallow: /docs/\nAllow: /docs/open/\nContent-Usage: /docs/ train-ai=y\n",     // an Allow inside the path
		"User-agent: *\nDisallow: /docs/$\nContent-Usage: /docs/ train-ai=n\n",                        // only the folder page itself
		"User-agent: *\nDisallow: /private/\nAllow: /*/public\nContent-Usage: /private/ train-ai=y\n", // a wildcard Allow
	} {
		f := robots.Parse([]byte(body))
		assert.Empty(t, Conflicts(f, RobotsSignals(f)), body)
	}
	usage := robots.Parse([]byte("User-agent: *\nContent-Usage: /a/ train-ai=n\nContent-Usage: /a/ train-ai=y\n"))
	c := Conflicts(usage, RobotsSignals(usage))
	require.Len(t, c, 1)
	assert.Contains(t, c[0].Message, "combines them as disallowed")
}

func TestHeaderSignals(t *testing.T) {
	s := HeaderSignals("train-ai=n", "ai-train=no, search=yes")
	require.Len(t, s, 2)
	assert.Equal(t, SourceHeader, s[0].Source)
	assert.Empty(t, s[0].Problems)
	assert.Empty(t, s[1].Problems)
	assert.Empty(t, HeaderSignals("", ""))
	bad := HeaderSignals("train-ai=maybe", "")
	assert.NotEmpty(t, bad[0].Problems)
}

const goodLLMs = "# Acme Widgets\n\n> Widgets for everyone.\n\nSome details.\n\n## Docs\n\n- [About](/about): who we are\n" +
	"- [Products](https://acme.example/products/)\n\n## Optional\n\n- [Old](https://acme.example/old#top): archive\n"

func TestParseLLMsTxt(t *testing.T) {
	base, err := url.Parse("https://acme.example/llms.txt")
	require.NoError(t, err)
	d := ParseLLMsTxt(goodLLMs, base, "text/plain; charset=utf-8")
	assert.True(t, d.WellFormed(), "%v", d.Problems)
	assert.Equal(t, "Acme Widgets", d.Title)
	assert.Equal(t, "Widgets for everyone.", d.Summary)
	assert.Equal(t, []string{"Docs", "Optional"}, d.Sections)
	require.Len(t, d.Links, 3)
	assert.Equal(t, "https://acme.example/about", d.Links[0].URL)
	assert.Equal(t, "who we are", d.Links[0].Notes)
	assert.True(t, d.Links[2].Optional)
	assert.Equal(t, "https://acme.example/old", d.Links[2].URL, "fragments are dropped")

	bom := ParseLLMsTxt(byteOrderMark+goodLLMs, base, "text/markdown")
	assert.True(t, bom.WellFormed())

	bad := ParseLLMsTxt("partner links without a title\nhttp://example.invalid/\n", base, "text/plain")
	assert.False(t, bad.WellFormed())
	assert.Contains(t, bad.Problems[0].Message, "before the H1")

	messy := "# A\n# B\n### Deep\n## List\nloose text\n- plain item\n- [x](ftp://a/b)\n- [](https://a/)\n"
	m := ParseLLMsTxt(messy, base, "text/html")
	var got []string
	for _, p := range m.Problems {
		got = append(got, p.Message)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"served as text/html", "second H1", "H3 heading", "not a list item", "not a link of the form",
		"not an http or https URL", "empty name"} {
		assert.Contains(t, joined, want)
	}
	none := ParseLLMsTxt("", nil, "")
	assert.Contains(t, none.Problems[0].Message, "no H1 title")

	common := ParseLLMsTxt("# C#\n\n## Links\n\n- [Go](https://en.wikipedia.org/wiki/Go_(language)): the language\n"+
		"- [Spaced](<https://a.example/x y>)\n- [Esc \\] ok](https://a.example/e)\n", nil, "text/plain")
	assert.True(t, common.WellFormed(), "%v", common.Problems)
	assert.Equal(t, "C#", common.Title, "a # without a space before it is part of the title")
	require.Len(t, common.Links, 3)
	assert.Equal(t, "https://en.wikipedia.org/wiki/Go_(language)", common.Links[0].URL)
	assert.Equal(t, "the language", common.Links[0].Notes)
	assert.Equal(t, "Esc ] ok", common.Links[2].Title)
	more := ParseLLMsTxt("# S\n## L\n-\t[C:\\dir](https://a.example/c)\n- [a [b]](https://a.example/b)\n", nil, "")
	assert.True(t, more.WellFormed(), "%v", more.Problems)
	require.Len(t, more.Links, 2)
	assert.Equal(t, "C:\\dir", more.Links[0].Title, "a backslash before a letter is kept")
	assert.Equal(t, "a [b]", more.Links[1].Title, "balanced brackets in the name")
	closing := ParseLLMsTxt("# Site ##\n", nil, "")
	assert.Equal(t, "Site", closing.Title)
	broken := ParseLLMsTxt("# S\n## L\n- [x](https://a/) trailing\n- [y](https://a/\n", nil, "")
	assert.Len(t, broken.Problems, 2)
}

func TestGenerateLLMsTxt(t *testing.T) {
	pages := []DraftPage{
		{URL: "https://acme.example/products/b", Title: "Widget B", Depth: 2},
		{URL: "https://acme.example/", Title: "Home", Description: "Welcome", Depth: 0},
		{URL: "https://acme.example/products/a", Title: "Widget [A]", Description: "The first\nwidget", Depth: 1},
		{URL: "https://acme.example/about", Title: "About", Depth: 1},
		{URL: "https://acme.example/blog-posts/x(1)", Title: "", Depth: 1},
	}
	site := DraftSite{Name: "Acme", Summary: "Widgets.", CrawledOn: "2026-11-22", Origin: "https://acme.example"}
	d := GenerateLLMsTxt(site, pages, 0)
	assert.Equal(t, 5, d.Links)
	again := GenerateLLMsTxt(site, []DraftPage{pages[4], pages[3], pages[2], pages[1], pages[0]}, 0)
	assert.Equal(t, d.Text, again.Text, "order of input does not matter")
	want := "# Acme\n\n> Widgets.\n\n"
	assert.True(t, strings.HasPrefix(d.Text, want), d.Text)
	assert.Contains(t, d.Text, "## Pages\n\n- [Home](https://acme.example/): Welcome\n- [About](https://acme.example/about)\n")
	assert.Contains(t, d.Text, "## Blog Posts\n\n- [https://acme.example/blog-posts/x(1)](https://acme.example/blog-posts/x%281%29)\n")
	assert.Contains(t, d.Text, "- [Widget \\[A\\]](https://acme.example/products/a): The first widget\n")
	assert.Less(t, strings.Index(d.Text, "## Blog Posts"), strings.Index(d.Text, "## Products"))
	parsed := ParseLLMsTxt(d.Text, nil, "text/plain")
	assert.True(t, parsed.WellFormed(), "%v", parsed.Problems)
	assert.Len(t, parsed.Links, 5)

	odd := GenerateLLMsTxt(DraftSite{Origin: "https://acme.example"}, []DraftPage{{URL: "https://acme.example/c", Title: "C:\\ [x]"}}, 0)
	assert.NotContains(t, odd.Text, " on .", "no date when the crawl date is unknown")
	p := ParseLLMsTxt(odd.Text, nil, "")
	assert.True(t, p.WellFormed(), "%v", p.Problems)
	require.Len(t, p.Links, 1)
	assert.Equal(t, "C:\\ [x]", p.Links[0].Title, "backslashes and brackets survive the round trip")

	capped := GenerateLLMsTxt(site, pages, 2)
	assert.Equal(t, 2, capped.Links)
	assert.Equal(t, 3, capped.Omitted)
}

func TestCheckAXTree(t *testing.T) {
	tree := render.AXTree{Nodes: []render.AXNode{
		{ID: "1", Role: "RootWebArea", Name: "Page", DOM: 1},
		{ID: "2", Role: "button", Name: "", DOM: 10},
		{ID: "3", Role: "link", Name: "Home", DOM: 11},
		{ID: "4", Role: "textbox", Name: "", DOM: 12},
		{ID: "5", Role: "textbox", Name: "Email", DOM: 13},
		{ID: "6", Role: "generic", Name: "", DOM: 14},
		{ID: "7", Role: "button", Name: "Buy", DOM: 15},
		{ID: "8", Role: "StaticText", Name: "Click me", DOM: 16},
	},
		ClickListeners: []int64{1, 2, 14, 15, 16, 17, 99},
		ClickTags:      map[int64]string{1: "#document", 2: "BODY", 14: "DIV", 15: "BUTTON", 17: "SPAN"},
	}
	r := CheckAXTree(tree)
	assert.Equal(t, 1, r.Unnamed)
	assert.Equal(t, 1, r.Unlabelled)
	assert.Equal(t, 3, r.Click, "the DIV, the text node and the SPAN outside the tree")
	kinds := map[string]int{}
	for _, i := range r.Issues {
		kinds[i.Kind]++
	}
	assert.Equal(t, map[string]int{AXUnnamed: 1, AXUnlabelled: 1, AXClick: 3}, kinds)

	clean := CheckAXTree(render.AXTree{Nodes: []render.AXNode{{Role: "button", Name: "OK", DOM: 3}}, ClickListeners: []int64{3},
		ClickTags: map[int64]string{3: "BUTTON"}})
	assert.Equal(t, AXReport{}, clean)

	var many render.AXTree
	for i := range MaxAXIssues + 10 {
		many.Nodes = append(many.Nodes, render.AXNode{Role: "button", DOM: int64(i + 1)})
	}
	r = CheckAXTree(many)
	assert.Equal(t, MaxAXIssues+10, r.Unnamed)
	assert.Len(t, r.Issues, MaxAXIssues)
}
