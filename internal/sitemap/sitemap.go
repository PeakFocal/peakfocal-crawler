// SPDX-License-Identifier: Apache-2.0

// Package sitemap reads XML sitemaps and sitemap index files in the
// sitemaps.org protocol (https://www.sitemaps.org/protocol.html), plain
// or gzip-compressed, including hreflang alternates declared with
// xhtml:link (https://developers.google.com/search/docs/specialty/international/localized-versions).
//
// Parsing is lenient: elements are matched by local name whatever their
// namespace prefix, and a malformed file returns the entries read before
// the error together with the error. Values are not validated here; the
// crawl normalises each loc and later rules judge lastmod and priority.
package sitemap

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Protocol limits (sitemaps.org): at most 50,000 URLs and 50 MB
// (52,428,800 bytes) uncompressed per file.
const (
	MaxEntries = 50000
	MaxBytes   = 52428800
)

// Limits that can truncate a file (Document.TruncatedBy).
const (
	TruncEntries = "entries"
	TruncBytes   = "bytes"
	// TruncFetchLimit is not a protocol limit: the crawl's response size
	// limit cut the file before the parser saw all of it.
	TruncFetchLimit = "fetch_limit"
)

// Kind is the root element of a sitemap file.
type Kind string

// Kinds.
const (
	KindURLSet  Kind = "urlset"
	KindIndex   Kind = "index"
	KindUnknown Kind = "unknown"
)

// Alternate is one xhtml:link rel="alternate" hreflang annotation.
type Alternate struct {
	Lang string `json:"lang"`
	Href string `json:"href"`
}

// URL is one url entry of a urlset.
type URL struct {
	Loc        string      `json:"loc"`
	Lastmod    string      `json:"lastmod,omitempty"`
	Changefreq string      `json:"changefreq,omitempty"`
	Priority   *float64    `json:"priority,omitempty"`
	Alternates []Alternate `json:"alternates,omitempty"`
}

// Ref is one sitemap entry of a sitemap index.
type Ref struct {
	Loc     string `json:"loc"`
	Lastmod string `json:"lastmod,omitempty"`
}

// Document is a parsed sitemap file.
type Document struct {
	Kind     Kind
	URLs     []URL
	Sitemaps []Ref
	// Gzipped reports that the file was gzip-compressed.
	Gzipped bool
	// Truncated reports that the file exceeded MaxEntries or MaxBytes;
	// only the entries within the limits were kept.
	Truncated bool
	// TruncatedBy says which limit cut the file: TruncEntries or
	// TruncBytes. Empty when Truncated is false.
	TruncatedBy string
	// Warnings note entries that were skipped, such as a url without loc.
	Warnings []string
}

// ErrNotSitemap is returned when the root element is neither urlset nor
// sitemapindex.
var ErrNotSitemap = errors.New("not a sitemap: root element must be urlset or sitemapindex")

// Parse reads one sitemap or sitemap index. Gzip input is detected by its
// magic bytes, since servers often send .xml.gz files as
// application/gzip without a Content-Encoding. On a syntax error Parse
// returns the document read so far and the error.
func Parse(r io.Reader) (*Document, error) {
	br := bufio.NewReader(r)
	doc := &Document{Kind: KindUnknown}
	if magic, err := br.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return doc, fmt.Errorf("sitemap: gzip: %w", err)
		}
		defer zr.Close()
		doc.Gzipped = true
		br = bufio.NewReader(zr)
	}
	lim := &limitReader{r: br, n: MaxBytes}
	dec := xml.NewDecoder(lim)
	dec.Strict = false
	dec.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if strings.EqualFold(label, "utf-8") || strings.EqualFold(label, "us-ascii") {
			return input, nil
		}
		return nil, fmt.Errorf("unsupported sitemap encoding %q", label)
	}

	var (
		inEntry bool
		field   string
		text    strings.Builder
		cur     URL
		ref     Ref
	)
	entries := func() int { return len(doc.URLs) + len(doc.Sitemaps) }
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if lim.hit {
				doc.Truncated, doc.TruncatedBy = true, TruncBytes
				return doc, nil
			}
			return doc, fmt.Errorf("sitemap: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case doc.Kind == KindUnknown:
				switch name {
				case "urlset":
					doc.Kind = KindURLSet
				case "sitemapindex":
					doc.Kind = KindIndex
				default:
					return doc, ErrNotSitemap
				}
			case !inEntry && (name == "url" && doc.Kind == KindURLSet || name == "sitemap" && doc.Kind == KindIndex):
				inEntry, cur, ref = true, URL{}, Ref{}
			case inEntry && name == "link":
				var rel, lang, href string
				for _, a := range t.Attr {
					switch strings.ToLower(a.Name.Local) {
					case "rel":
						rel = a.Value
					case "hreflang":
						lang = a.Value
					case "href":
						href = a.Value
					}
				}
				if strings.EqualFold(strings.TrimSpace(rel), "alternate") && lang != "" && href != "" {
					cur.Alternates = append(cur.Alternates, Alternate{Lang: strings.TrimSpace(lang), Href: strings.TrimSpace(href)})
				}
			case inEntry:
				field = name
				text.Reset()
			}
		case xml.CharData:
			if field != "" {
				text.Write(t)
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case inEntry && name == field:
				v := strings.TrimSpace(text.String())
				switch field {
				case "loc":
					cur.Loc, ref.Loc = v, v
				case "lastmod":
					cur.Lastmod, ref.Lastmod = v, v
				case "changefreq":
					cur.Changefreq = v
				case "priority":
					if p, err := strconv.ParseFloat(v, 64); err == nil {
						cur.Priority = &p
					} else {
						doc.Warnings = append(doc.Warnings, fmt.Sprintf("priority %q is not a number", v))
					}
				}
				field = ""
			case inEntry && (name == "url" || name == "sitemap"):
				inEntry = false
				if entries() >= MaxEntries {
					doc.Truncated, doc.TruncatedBy = true, TruncEntries
					continue
				}
				if cur.Loc == "" {
					doc.Warnings = append(doc.Warnings, "entry without loc skipped")
					continue
				}
				if doc.Kind == KindURLSet {
					doc.URLs = append(doc.URLs, cur)
				} else {
					doc.Sitemaps = append(doc.Sitemaps, ref)
				}
			}
		}
	}
	if doc.Kind == KindUnknown {
		return doc, ErrNotSitemap
	}
	return doc, nil
}

// limitReader stops after n bytes and records that it did.
type limitReader struct {
	r   io.Reader
	n   int64
	hit bool
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		l.hit = true
		return 0, io.ErrUnexpectedEOF
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}
