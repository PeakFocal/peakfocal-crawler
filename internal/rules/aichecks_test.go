// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/aiaccess"
	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// The AI access rules' cases, merged into the shared tables.

func allPageCases() map[string][]pageCase {
	out := pageCases()
	maps.Copy(out, aiPageCases())
	maps.Copy(out, v02PageCases())
	return out
}

func allSiteCases() map[string][]siteCase {
	out := siteCases()
	maps.Copy(out, aiSiteCases())
	maps.Copy(out, v02SiteCases())
	return out
}

// AIAgents gives the AI checks a hand-made list when a case sets one.
func (d fakeData) AIAgents() aiaccess.List {
	if d.agents != nil {
		return *d.agents
	}
	return aiaccess.DefaultList()
}

func (d fakeData) RobotsFiles(context.Context) ([]store.RobotsFileRow, error) { return d.robots, nil }
func (d fakeData) LLMsTxtFiles(context.Context) ([]store.LLMsTxtRow, error)   { return d.llms, nil }
func (d fakeData) EachLLMsLink(_ context.Context, fn func(store.LLMsLinkFact) error) error {
	return each(d.llmsLinks, fn)
}
func (d fakeData) RootPage(_ context.Context, origin, _ string) (int64, string, bool, error) {
	if origin == "http://h.test" || origin == "https://h.test" {
		return 1, u(0), true, nil
	}
	return 0, "", false, nil
}

func robotsRow(body string) store.RobotsFileRow {
	return store.RobotsFileRow{Origin: "http://h.test", URL: "http://h.test/robots.txt", StatusCode: p(200), Availability: "available",
		Body: p(body)}
}

func llmsRow(status int, ctype, body string) store.LLMsTxtRow {
	return store.LLMsTxtRow{Origin: "http://h.test", URL: "http://h.test/llms.txt", StatusCode: p(status), ContentType: p(ctype),
		Body: p(body)}
}

func llmsLink(i int, state store.URLState, status int, indexable bool, reason string) store.LLMsLinkFact {
	f := store.LLMsLinkFact{LLMsURL: "http://h.test/llms.txt", Ordinal: i, Title: p("Page"), URL: u(i), URLID: p(int64(i)),
		IsInternal: true, State: p(string(state)), Indexable: p(indexable)}
	if status > 0 {
		f.Status = p(status)
	}
	if reason != "" {
		f.IndexabilityReason = p(reason)
	}
	return f
}

// searchPair is a vendor with a search engine crawler and an AI search
// crawler; the embedded list has none (Googlebot and Applebot vendors
// document no AI search crawler).
var searchPair = aiaccess.List{Source: "test", Checked: "2026-11-22", Agents: []aiaccess.Agent{
	{Token: "ExampleBot", Vendor: "Example", Purpose: aiaccess.PurposeSearch},
	{Token: "Example-AI", Vendor: "Example", Purpose: aiaccess.PurposeAISearch},
}}

func aiSiteCases() map[string][]siteCase {
	done := store.StateDone
	inverted := "User-agent: ClaudeBot\nAllow: /\n\nUser-agent: Claude-SearchBot\nDisallow: /\n"
	consistent := "User-agent: GPTBot\nUser-agent: OAI-SearchBot\nDisallow: /\n"
	allowList := "User-agent: Googlebot\nAllow: /\n\nUser-agent: *\nDisallow: /\n"
	return map[string][]siteCase{
		"AI_SEARCH_BLOCKED_TRAINING_ALLOWED": {
			{name: "search blocked, training allowed", data: fakeData{robots: []store.RobotsFileRow{robotsRow(inverted)}}, want: []string{u(0)}},
			{name: "both blocked", data: fakeData{robots: []store.RobotsFileRow{robotsRow(consistent)}}},
			{name: "origin never crawled", data: fakeData{robots: []store.RobotsFileRow{func() store.RobotsFileRow {
				r := robotsRow(inverted)
				r.Origin = "http://other.test"
				return r
			}()}}},
			{name: "no robots.txt", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test", URL: "http://h.test/robots.txt",
				StatusCode: p(404), Availability: "unavailable"}}}},
		},
		"AI_SEARCH_BLOCKED_SEARCH_ALLOWED": {
			{name: "search allowed, AI search blocked", data: fakeData{agents: &searchPair, robots: []store.RobotsFileRow{robotsRow(
				"User-agent: ExampleBot\nAllow: /\n\nUser-agent: Example-AI\nDisallow: /\n")}}, want: []string{u(0)}},
			{name: "both allowed", data: fakeData{agents: &searchPair, robots: []store.RobotsFileRow{robotsRow("User-agent: *\nAllow: /\n")}}},
			{name: "embedded list: no vendor has both", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: Googlebot\nAllow: /\n\nUser-agent: *\nDisallow: /\n")}}},
		},
		"AI_BOT_BLOCKED_BY_WILDCARD": {
			{name: "allow-list robots.txt", data: fakeData{robots: []store.RobotsFileRow{robotsRow(allowList)}}, want: []string{u(0)}},
			{name: "everyone blocked alike", data: fakeData{robots: []store.RobotsFileRow{robotsRow("User-agent: *\nDisallow: /\n")}}},
			{name: "unreachable robots.txt", data: fakeData{robots: []store.RobotsFileRow{{Origin: "http://h.test",
				URL: "http://h.test/robots.txt", StatusCode: p(503), Availability: "unreachable"}}}},
		},
		"USAGE_PREF_UNRECOGNISED": {
			{name: "maybe and an unknown label", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: *\nContent-Signal: ai-train=maybe\nContent-Usage: tdm=n\n")}}, want: []string{u(0)}},
			{name: "valid lines", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: *\nContent-Signal: search=yes, ai-input=no, ai-train=no\nContent-Usage: /docs/ train-ai=n\n")}}},
		},
		"USAGE_PREF_CONFLICT": {
			{name: "preference on a disallowed site", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: CCBot\nDisallow: /\nContent-Usage: train-ai=n\n")}}, want: []string{u(0)}},
			{name: "two values", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: *\nContent-Signal: ai-train=no\nContent-Signal: ai-train=yes\n")}}, want: []string{u(0)}},
			{name: "consistent", data: fakeData{robots: []store.RobotsFileRow{robotsRow(
				"User-agent: *\nDisallow: /tmp/\nContent-Signal: ai-train=no\n")}}},
		},
		"LLMS_TXT_MALFORMED": {
			{name: "no title", data: fakeData{llms: []store.LLMsTxtRow{llmsRow(200, "text/plain", "links\nhttp://x/\n")}}, want: []string{u(0)}},
			{name: "well formed", data: fakeData{llms: []store.LLMsTxtRow{llmsRow(200, "text/plain", "# Site\n\n## Docs\n\n- [A](/a)\n")}}},
			{name: "missing file is not reported", data: fakeData{llms: []store.LLMsTxtRow{llmsRow(404, "text/html", "<h1>Not found</h1>")}}},
		},
		"LLMS_TXT_LINK_ERROR": {
			{name: "404, redirect and failure", data: fakeData{llmsLinks: []store.LLMsLinkFact{
				llmsLink(1, done, 404, false, "client_error"), llmsLink(2, done, 301, false, "redirected"),
				llmsLink(3, store.StateFailed, 0, false, "fetch_error"), llmsLink(4, done, 200, true, "")}},
				want: []string{u(1), u(2), u(3)}},
			{name: "200, skipped or never crawled", data: fakeData{llmsLinks: []store.LLMsLinkFact{llmsLink(4, done, 200, true, ""),
				llmsLink(5, store.StateSkipped, 0, false, "blocked_by_robots"), {URL: u(6), LLMsURL: "http://h.test/llms.txt"}}}},
		},
		"LLMS_TXT_LINK_NOT_INDEXABLE": {
			{name: "noindex", data: fakeData{llmsLinks: []store.LLMsLinkFact{llmsLink(1, done, 200, false, "noindex"),
				llmsLink(2, done, 200, true, "")}}, want: []string{u(1)}},
			{name: "errors are another rule", data: fakeData{llmsLinks: []store.LLMsLinkFact{llmsLink(1, done, 404, false, "client_error")}}},
			{name: "external targets are not assessed", data: fakeData{llmsLinks: []store.LLMsLinkFact{func() store.LLMsLinkFact {
				f := llmsLink(1, done, 200, false, "")
				f.IsInternal, f.Indexable = false, nil
				return f
			}()}}},
		},
	}
}

func withProbe(mut func(p *store.MarkdownProbeRow)) PageInput {
	return with(func(r *store.Result) {
		r.Probe = &store.MarkdownProbeRow{StatusCode: p(200), ContentType: p("text/html")}
		mut(r.Probe)
	})
}

func withAX(unnamed, unlabelled, click int, issues string) PageInput {
	return with(func(r *store.Result) {
		r.Agent = &store.AgentPageRow{AXChecked: true, AXUnnamed: p(unnamed), AXUnlabelled: p(unlabelled), AXClick: p(click), AXIssues: p(issues)}
	})
}

func aiPageCases() map[string][]pageCase {
	negotiated := func(vary bool) PageInput {
		return withProbe(func(pr *store.MarkdownProbeRow) {
			pr.IsMarkdown, pr.VaryAccept, pr.ContentType = true, vary, p("text/markdown; charset=utf-8")
		})
	}
	external := negotiated(false)
	external.Internal = false
	issues := `[{"kind":"unnamed_control","role":"button","dom":10},{"kind":"unlabelled_field","role":"textbox","dom":11},
		{"kind":"click_on_non_interactive","role":"generic","tag":"DIV","name":"Open","dom":12}]`
	return map[string][]pageCase{
		"MARKDOWN_NO_VARY": {
			pos("Markdown without Vary", negotiated(false), "no Vary: Accept"),
			neg("Markdown with Vary", negotiated(true)),
			neg("HTML answer", withProbe(func(*store.MarkdownProbeRow) {})),
			neg("external URL", external),
		},
		"MARKDOWN_ALTERNATE_BROKEN": {
			pos("404", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.AlternateURL, pr.AlternateStatus, pr.AlternateType = p("http://h.test/p.md"), p(404), p("text/html")
			}), "answered 404"),
			pos("served as HTML", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.AlternateURL, pr.AlternateStatus, pr.AlternateType = p("http://h.test/p.md"), p(200), p("text/html")
			}), "not as Markdown"),
			neg("Markdown", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.AlternateURL, pr.AlternateStatus, pr.AlternateType = p("http://h.test/p.md"), p(200), p("text/markdown")
			})),
			neg("not fetched (another host)", withProbe(func(pr *store.MarkdownProbeRow) { pr.AlternateURL = p("http://x.test/p.md") })),
			neg("redirect not followed", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.AlternateURL, pr.AlternateStatus, pr.AlternateType = p("http://h.test/p.md"), p(301), p("text/html")
			})),
		},
		"MARKDOWN_PARITY_GAP": {
			pos("low coverage and a missing section", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.ServedFrom, pr.ParityCoverage, pr.ParityMissing = p("negotiated"), p(0.12), p(`["Details"]`)
			}), "lacks the section(s) Details"),
			pos("full coverage, missing section", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.ServedFrom, pr.ParityCoverage, pr.ParityMissing = p("twin"), p(1.0), p(`["Usage"]`)
			}), "Usage"),
			neg("parity", withProbe(func(pr *store.MarkdownProbeRow) {
				pr.ServedFrom, pr.ParityCoverage, pr.ParityMissing = p("negotiated"), p(0.95), p(`[]`)
			})),
			{name: "custom threshold", in: withProbe(func(pr *store.MarkdownProbeRow) {
				pr.ServedFrom, pr.ParityCoverage, pr.ParityMissing = p("negotiated"), p(0.7), p(`[]`)
			}), params: Params{"min_coverage": 0.5}},
			neg("not compared", withProbe(func(pr *store.MarkdownProbeRow) { pr.ParityNote = p("not compared") })),
		},
		"USAGE_PREF_HEADER_UNRECOGNISED": {
			pos("maybe", with(func(r *store.Result) {
				r.Agent = &store.AgentPageRow{ContentUsage: p("train-ai=maybe"), ContentSignal: p("ai-train=perhaps")}
			}), "2 usage-preference"),
			neg("valid", with(func(r *store.Result) {
				r.Agent = &store.AgentPageRow{ContentUsage: p("train-ai=n, search=y"), ContentSignal: p("ai-train=no")}
			})),
			neg("no headers", with(func(r *store.Result) { r.Agent = &store.AgentPageRow{} })),
		},
		"AX_UNNAMED_CONTROL": {
			pos("unnamed button", withAX(1, 1, 1, issues), "1 control(s)"),
			neg("named controls", withAX(0, 1, 1, issues)),
			neg("not rendered", with(func(r *store.Result) { r.Agent = &store.AgentPageRow{} })),
		},
		"AX_UNLABELLED_FIELD": {
			pos("unlabelled text box", withAX(1, 1, 1, issues), "form field(s) without a label"),
			neg("labelled", withAX(1, 0, 1, issues)),
		},
		"AX_CLICK_NON_INTERACTIVE": {
			pos("clickable div", withAX(0, 0, 1, issues), "non-interactive element(s)"),
			pos("issues cut from the list", withAX(0, 0, 3, "[]"), "3 non-interactive"),
			neg("none", withAX(1, 1, 0, issues)),
		},
	}
}

func TestAXEvidenceNamesTheElement(t *testing.T) {
	in := withAX(0, 0, 1, `[{"kind":"click_on_non_interactive","role":"generic","tag":"DIV","name":"Open","dom":12}]`)
	hits := checkAX(aiaccess.AXClick)(in, nil)
	require.Len(t, hits, 1)
	assert.Equal(t, "role generic, element div, text \"Open\"", hits[0].Evidence[0].Value)
	assert.Equal(t, EvidenceRendered, hits[0].Evidence[0].Source)
}

func TestRobotsFileOf(t *testing.T) {
	f := RobotsFileOf(robotsRow("User-agent: *\nDisallow: /x\n"))
	assert.Len(t, f.Groups, 1)
	assert.Equal(t, 200, f.StatusCode)
	un := RobotsFileOf(store.RobotsFileRow{Availability: "unreachable", StatusCode: p(503), Error: p("status 503")})
	assert.Equal(t, "unreachable", string(un.Availability))
	none := RobotsFileOf(store.RobotsFileRow{Availability: "unavailable", StatusCode: p(410)})
	assert.Equal(t, 410, none.StatusCode)
	assert.True(t, none.Match("GPTBot", nil).Allowed)
}

func TestRunnerResolvesAgentList(t *testing.T) {
	t.Setenv(aiaccess.EnvAgentsFile, t.TempDir()+"/missing.json")
	_, err := NewRunner(configRules(nil, nil))
	require.Error(t, err, "a list named in the environment must exist")
}
