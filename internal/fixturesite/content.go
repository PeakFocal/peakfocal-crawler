// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"net/http"
	"strings"
)

// resp is a fully prepared response.
type resp struct {
	status int
	// ctype is the Content-Type header; noCtype suppresses the header and
	// Go's content sniffing.
	ctype   string
	noCtype bool
	header  http.Header
	body    []byte
}

func htmlResp(body string) resp {
	return resp{status: http.StatusOK, ctype: "text/html; charset=utf-8", body: []byte(body)}
}

func withStatus(r resp, status int) resp {
	r.status = status
	return r
}

func withHeader(r resp, kv ...string) resp {
	if r.header == nil {
		r.header = http.Header{}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		r.header.Add(kv[i], kv[i+1])
	}
	return r
}

// vocabText is the word list prose draws from. It is a constant so the
// package holds no mutable state.
const vocabText = "crawler index sitemap anchor canonical render browser signal widget " +
	"garden river mountain lantern harbour copper meadow orchard compass ledger " +
	"bicycle window kettle thunder velvet marble pencil quartz saddle timber " +
	"harvest beacon canyon falcon glacier island jungle kingdom lagoon meteor " +
	"nebula oasis prairie quiver rapids summit tundra valley willow yonder " +
	"amber basil cedar dahlia ember fennel ginger hazel iris juniper " +
	"kestrel lilac maple nutmeg olive pepper quince rosemary sage thyme"

// prose returns n deterministic words of filler text for a seed. Distinct
// seeds give distinct text, so content hashes differ between pages.
func prose(seed, n int) string {
	words := strings.Fields(vocabText)
	var b strings.Builder
	x := uint32(seed)*2654435761 + 12345
	for i := range n {
		x = x*1664525 + 1013904223
		w := words[int(x>>8)%len(words)]
		if i%12 == 0 {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		b.WriteString(w)
		if i%12 == 11 || i == n-1 {
			b.WriteString(".\n")
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

// para wraps prose in paragraphs of up to 60 words.
func para(seed, n int) string {
	var b strings.Builder
	for i := 0; n > 0; i++ {
		k := min(n, 60)
		b.WriteString("<p>" + prose(seed*31+i, k) + "</p>\n")
		n -= k
	}
	return b.String()
}

// doc describes a page in the standard layout.
type doc struct {
	lang    string // default "en"
	title   string
	desc    string
	head    string // extra head markup
	body    string // markup inside <main>
	noTitle bool
	noDesc  bool
	bare    bool // no header navigation or footer
}

const navHTML = `<header><nav aria-label="Main"><a href="/">Home</a> <a href="/about">About</a> <a href="/blog/">Blog</a> <a href="/products/">Products</a></nav></header>`

const footerHTML = `<footer><a href="/contact">Contact</a> <a href="/privacy">Privacy</a> <a href="{{EXT}}/ok">Partner site</a></footer>`

func (d doc) render() string {
	lang := d.lang
	if lang == "" {
		lang = "en"
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"" + lang + "\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	if !d.noTitle {
		b.WriteString("<title>" + d.title + "</title>\n")
	}
	if !d.noDesc {
		b.WriteString("<meta name=\"description\" content=\"" + d.desc + "\">\n")
	}
	if d.head != "" {
		b.WriteString(d.head + "\n")
	}
	b.WriteString("</head>\n<body>\n")
	if !d.bare {
		b.WriteString(navHTML + "\n")
	}
	b.WriteString("<main>\n" + d.body + "\n</main>\n")
	if !d.bare {
		b.WriteString(footerHTML + "\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// simple is a standard page with a title, description, H1 and prose.
func simple(seed int, title, desc, extraBody string) string {
	return doc{title: title, desc: desc, body: "<h1>" + title + "</h1>\n" + para(seed, 180) + extraBody}.render()
}

// latin1 encodes s, which must contain only code points below 256, as
// ISO-8859-1 bytes.
func latin1(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		out = append(out, byte(r))
	}
	return out
}
