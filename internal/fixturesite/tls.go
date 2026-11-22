// SPDX-License-Identifier: Apache-2.0

package fixturesite

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TLSSite is a small https host for the mixed-content case (Phase 4):
// pages served over https that load subresources from the plain-http
// main host. It uses httptest's self-signed certificate, so a crawler
// must be given CertPool to trust it; nothing outside tests does that.
type TLSSite struct {
	// URL is the https base URL, for example https://127.0.0.1:41235.
	URL string
	srv *httptest.Server
}

// CertPool returns a pool holding the host's self-signed certificate.
func (s *TLSSite) CertPool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(s.srv.Certificate())
	return pool
}

// TLSPaths lists the pages of the https host and whether each loads
// blockable mixed content (scripts, stylesheets, frames).
func TLSPaths() map[string]bool {
	return map[string]bool{"/": false, "/mixed/active": true, "/mixed/passive": false, "/mixed/clean": false}
}

// NewTLSServer starts the https host for a test and closes it when the
// test ends. insecureBase is the http origin the mixed pages load from
// (normally Site.URL); nothing is fetched from it by the pages' crawl.
func NewTLSServer(t testing.TB, insecureBase string) *TLSSite {
	t.Helper()
	pages := tlsPages(strings.TrimSuffix(insecureBase, "/"))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	srv.Config.ReadHeaderTimeout = 10 * time.Second
	srv.StartTLS()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return &TLSSite{URL: srv.URL, srv: srv}
}

func tlsPages(insecure string) map[string]string {
	page := func(seed int, title, head, body string) string {
		ld := `<script type="application/ld+json">{"@context":"https://schema.org","@type":"WebPage","name":"` + title + `"}</script>`
		return doc{title: title, desc: "A page of the https fixture host.", head: ld + head, bare: true,
			body: "<h1>" + title + "</h1>\n" + para(seed, 220) + body}.render()
	}
	return map[string]string{
		"/": page(901, "Secure home", "",
			`<p><a href="/mixed/active">Active mixed content</a> <a href="/mixed/passive">Passive mixed content</a> <a href="/mixed/clean">No mixed content</a></p>`),
		// Blockable mixed content: browsers block these requests.
		"/mixed/active": page(902, "Active mixed content",
			`<link rel="stylesheet" href="`+insecure+`/static/style.css"><script src="`+insecure+`/static/app.js"></script>`,
			`<iframe src="`+insecure+`/about" title="About"></iframe><img src="`+insecure+`/static/img/logo.png" alt="Logo"><p><a href="/">Home</a></p>`),
		// Upgradeable only: browsers upgrade images to https themselves.
		"/mixed/passive": page(903, "Passive mixed content", "",
			`<img src="`+insecure+`/static/img/photo.png" alt="Photo"><p><a href="/">Home</a></p>`),
		"/mixed/clean": page(904, "No mixed content", `<link rel="stylesheet" href="/static/style.css">`,
			`<img src="/static/img/logo.png" alt="Logo"><p><a href="/">Home</a></p>`),
	}
}
