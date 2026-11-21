// SPDX-License-Identifier: Apache-2.0

package parse

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/cespare/xxhash/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Parse reads an HTML document and extracts PageData. base is the
// document URL; src records whether the input is raw HTML or a rendered
// DOM. Malformed HTML is parsed the way browsers parse it (HTML5 tree
// construction), so it never fails on bad markup; it fails only when the
// reader fails or ctx is done.
func Parse(ctx context.Context, r io.Reader, base *url.URL, src Source) (*PageData, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	root, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", base, err)
	}
	p := &PageData{Source: src, URL: base.String()}
	w := walker{p: p, base: base}
	w.walk(root, ctxState{})
	text := strings.Join(w.words, " ")
	p.WordCount = len(w.words)
	p.ContentHash = fmt.Sprintf("%016x", xxhash.Sum64String(text))
	p.SimHash = SimHash(w.words)
	if len(p.Titles) > 0 {
		p.Title = p.Titles[0]
	}
	if len(p.Descriptions) > 0 {
		p.MetaDescription = p.Descriptions[0]
	}
	return p, nil
}

type ctxState struct {
	inHead   bool
	inBody   bool
	hidden   bool // script, style, template, noscript: no visible text
	position Position
	link     int // index+1 of the enclosing link in PageData.Links; 0 for none
}

type walker struct {
	p     *PageData
	base  *url.URL
	words []string
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func relTokens(n *html.Node) []string {
	v, _ := attr(n, "rel")
	return strings.Fields(strings.ToLower(v))
}

// resolve resolves href against the base URL and drops the fragment.
func (w *walker) resolve(href string) (string, string) {
	href = strings.TrimSpace(href)
	if href == "" {
		return "", ""
	}
	u, err := w.base.Parse(href)
	if err != nil {
		return "", ""
	}
	u.Fragment = ""
	u.RawFragment = ""
	return u.String(), strings.ToLower(u.Scheme)
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// textOf returns the collapsed text content of n, skipping scripts.
func textOf(n *html.Node) string {
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(c *html.Node) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
			b.WriteByte(' ')
			return
		}
		if c.Type == html.ElementNode && (c.DataAtom == atom.Script || c.DataAtom == atom.Style || c.DataAtom == atom.Template) {
			return
		}
		for k := c.FirstChild; k != nil; k = k.NextSibling {
			rec(k)
		}
	}
	rec(n)
	return collapse(b.String())
}

func (w *walker) walk(n *html.Node, st ctxState) {
	switch n.Type {
	case html.TextNode:
		if !st.hidden && !st.inHead {
			w.words = append(w.words, strings.Fields(n.Data)...)
		}
		return
	case html.ElementNode:
		st = w.element(n, st)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.walk(c, st)
	}
}

func (w *walker) element(n *html.Node, st ctxState) ctxState {
	p := w.p
	switch n.DataAtom {
	case atom.Html:
		if v, ok := attr(n, "lang"); ok && p.Lang == "" {
			p.Lang = strings.TrimSpace(v)
		}
	case atom.Head:
		st.inHead = true
	case atom.Body:
		st.inBody = true
		st.inHead = false
	case atom.Script, atom.Style, atom.Template, atom.Noscript:
		st.hidden = true
		if n.DataAtom == atom.Script {
			if t, _ := attr(n, "type"); strings.EqualFold(strings.TrimSpace(t), "application/ld+json") {
				raw := ""
				if n.FirstChild != nil {
					raw = n.FirstChild.Data
				}
				b := jsonLD(raw)
				b.Raw = raw
				p.StructuredData = append(p.StructuredData, b)
			} else {
				p.ScriptCount++
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						p.ScriptBytes += len(c.Data)
					}
				}
			}
		}
	case atom.Title:
		// Only titles outside <svg> count; the HTML parser puts a stray
		// <title> in <body> into the head anyway, matching browsers.
		if n.Namespace == "" {
			p.Titles = append(p.Titles, textOf(n))
		}
	case atom.Meta:
		w.meta(n, st)
	case atom.Link:
		w.linkTag(n, st)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		level := int(n.Data[1] - '0')
		p.Headings = append(p.Headings, Heading{Level: level, Text: textOf(n)})
	case atom.Header:
		st.position = PositionHeader
	case atom.Nav:
		st.position = PositionNav
	case atom.Footer:
		st.position = PositionFooter
	case atom.Aside:
		st.position = PositionAside
	case atom.Main:
		st.position = PositionMain
	case atom.A, atom.Area:
		if href, ok := attr(n, "href"); ok {
			l := w.anchor(n, href, st)
			p.Links = append(p.Links, l)
			st.link = len(p.Links)
		}
	case atom.Img:
		w.image(n, st)
	}
	if p.AppRoot == "" && st.inBody {
		p.AppRoot = appRoot(n)
	}
	if _, ok := attr(n, "itemscope"); ok {
		if _, nested := attr(n, "itemprop"); !nested {
			t, _ := attr(n, "itemtype")
			p.StructuredData = append(p.StructuredData, StructuredBlock{Format: FormatMicrodata, Types: strings.Fields(t), ParseOK: t != "", ParseError: emptyIf(t != "", "itemscope without itemtype")})
		}
	}
	if t, ok := attr(n, "typeof"); ok {
		if _, nested := attr(n, "property"); !nested {
			p.StructuredData = append(p.StructuredData, StructuredBlock{Format: FormatRDFa, Types: strings.Fields(t), ParseOK: strings.TrimSpace(t) != ""})
		}
	}
	return st
}

func emptyIf(cond bool, s string) string {
	if cond {
		return ""
	}
	return s
}

func (w *walker) meta(n *html.Node, st ctxState) {
	p := w.p
	if cs, ok := attr(n, "charset"); ok && p.Charset == "" {
		p.Charset = strings.ToLower(strings.TrimSpace(cs))
	}
	content, _ := attr(n, "content")
	if he, ok := attr(n, "http-equiv"); ok {
		switch strings.ToLower(strings.TrimSpace(he)) {
		case "content-type":
			if i := strings.Index(strings.ToLower(content), "charset="); i >= 0 && p.Charset == "" {
				p.Charset = strings.ToLower(strings.Trim(strings.TrimSpace(content[i+len("charset="):]), "\"'"))
			}
		case "refresh":
			p.MetaRefresh = strings.TrimSpace(content)
		}
	}
	name, ok := attr(n, "name")
	if !ok {
		return
	}
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case name == "description":
		p.Descriptions = append(p.Descriptions, collapse(content))
	case name == "robots" || strings.HasSuffix(name, "bot") || strings.Contains(name, "bot-"):
		p.Robots = append(p.Robots, RobotsMeta{Name: name, Content: collapse(content), InBody: st.inBody})
	}
}

func (w *walker) linkTag(n *html.Node, st ctxState) {
	p := w.p
	rels := relTokens(n)
	href, _ := attr(n, "href")
	abs, _ := w.resolve(href)
	if abs == "" {
		return
	}
	for _, rel := range rels {
		switch rel {
		case "canonical":
			if st.inBody {
				p.BodyCanonicals = append(p.BodyCanonicals, abs)
			} else {
				p.Canonicals = append(p.Canonicals, abs)
			}
		case "alternate":
			if hl, ok := attr(n, "hreflang"); ok {
				p.Hreflang = append(p.Hreflang, Hreflang{Lang: strings.TrimSpace(hl), Href: abs})
			}
			if t, _ := attr(n, "type"); strings.EqualFold(strings.TrimSpace(t), "text/markdown") {
				p.MarkdownAlternates = append(p.MarkdownAlternates, abs)
			}
		case "next":
			if p.Pagination.Next == "" {
				p.Pagination.Next = abs
			}
		case "prev", "previous":
			if p.Pagination.Prev == "" {
				p.Pagination.Prev = abs
			}
		}
	}
}

func (w *walker) anchor(n *html.Node, href string, st ctxState) Link {
	abs, scheme := w.resolve(href)
	rels := relTokens(n)
	pos := st.position
	if pos == "" {
		pos = PositionContent
	}
	l := Link{
		URL: abs, Href: href, Scheme: scheme, Anchor: textOf(n), Rel: strings.Join(rels, " "),
		Nofollow: slices.Contains(rels, "nofollow"), Sponsored: slices.Contains(rels, "sponsored"),
		UGC: slices.Contains(rels, "ugc"), Position: pos, Element: n.Data,
	}
	if n.DataAtom == atom.Area {
		l.Anchor, _ = attr(n, "alt")
	}
	return l
}

func (w *walker) image(n *html.Node, st ctxState) {
	src, _ := attr(n, "src")
	abs, _ := w.resolve(src)
	alt, hasAlt := attr(n, "alt")
	img := Image{Src: abs, Alt: collapse(alt), HasAlt: hasAlt, InLink: st.link > 0}
	img.Srcset, _ = attr(n, "srcset")
	img.Loading, _ = attr(n, "loading")
	if v, ok := attr(n, "width"); ok {
		img.Width, _ = strconv.Atoi(strings.TrimSpace(v))
	}
	if v, ok := attr(n, "height"); ok {
		img.Height, _ = strconv.Atoi(strings.TrimSpace(v))
	}
	w.p.Images = append(w.p.Images, img)
	if st.link > 0 && w.p.Links[st.link-1].ImageAlt == "" {
		w.p.Links[st.link-1].ImageAlt = img.Alt
	}
}

// jsonLD parses one JSON-LD block and lists its @type values, including
// those inside @graph.
func jsonLD(text string) StructuredBlock {
	b := StructuredBlock{Format: FormatJSONLD}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		b.ParseError = err.Error()
		return b
	}
	b.ParseOK = true
	seen := map[string]bool{}
	var collect func(any)
	collect = func(x any) {
		switch t := x.(type) {
		case []any:
			for _, e := range t {
				collect(e)
			}
		case map[string]any:
			switch tv := t["@type"].(type) {
			case string:
				seen[tv] = true
			case []any:
				for _, e := range tv {
					if s, ok := e.(string); ok {
						seen[s] = true
					}
				}
			}
			if g, ok := t["@graph"]; ok {
				collect(g)
			}
		}
	}
	collect(v)
	for t := range seen {
		b.Types = append(b.Types, t)
	}
	slices.Sort(b.Types)
	return b
}

// appRootIDs are element ids client-side frameworks mount into (React and
// Create React App, Vue, Next.js, Nuxt, Gatsby, Svelte templates).
var appRootIDs = []string{"root", "app", "__next", "__nuxt", "___gatsby", "svelte"}

// appRoot returns a label when n is an empty element that looks like a
// framework's mount point, or "".
func appRoot(n *html.Node) string {
	label := ""
	if id, ok := attr(n, "id"); ok && slices.Contains(appRootIDs, id) {
		label = "#" + id
	}
	for _, a := range []string{"data-reactroot", "ng-version", "data-v-app"} {
		if _, ok := attr(n, a); ok && label == "" {
			label = "[" + a + "]"
		}
	}
	if label == "" || textOf(n) != "" {
		return ""
	}
	return label
}

// SimHash returns the 64-bit SimHash of a word list: each lower-cased
// word 3-gram (or the words themselves when there are fewer than three)
// is hashed with xxhash64 and votes on every bit. Texts that differ in a
// few words have hashes a few bits apart.
func SimHash(words []string) uint64 {
	if len(words) == 0 {
		return 0
	}
	var v [64]int
	add := func(s string) {
		h := xxhash.Sum64String(s)
		for i := range 64 {
			if h&(1<<uint(i)) != 0 {
				v[i]++
			} else {
				v[i]--
			}
		}
	}
	lower := make([]string, len(words))
	for i, w := range words {
		lower[i] = strings.ToLower(w)
	}
	if len(lower) < 3 {
		for _, w := range lower {
			add(w)
		}
	} else {
		for i := 0; i+3 <= len(lower); i++ {
			add(lower[i] + " " + lower[i+1] + " " + lower[i+2])
		}
	}
	var out uint64
	for i := range 64 {
		if v[i] > 0 {
			out |= 1 << uint(i)
		}
	}
	return out
}
