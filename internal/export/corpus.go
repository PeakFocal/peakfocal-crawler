// SPDX-License-Identifier: Apache-2.0

package export

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cespare/xxhash/v2"
	"github.com/klauspost/compress/zstd"

	"github.com/PeakFocal/peakfocal-crawler/internal/store"
)

// ToFileWith writes a file with fn the way ToFile does: to a temporary
// name in the same directory, renamed into place when fn succeeds. fn
// returns the number of items it wrote.
func ToFileWith(ctx context.Context, path string, overwrite bool, fn func(ctx context.Context, w io.Writer) (int64, error)) (Result, error) {
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return Result{}, fmt.Errorf("export %s: %w", path, ErrExists)
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".export-*")
	if err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	defer os.Remove(tmp.Name())
	cw := &countWriter{w: tmp}
	n, err := fn(ctx, cw)
	if cerr := tmp.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return Result{}, fmt.Errorf("export %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	return Result{Path: path, Rows: n, Bytes: cw.n}, nil
}

// MaxSlug bounds the readable part of a corpus file name.
const MaxSlug = 80

// CorpusFileName is the corpus file name of a URL: a slug of its host and
// path (lower-case letters and digits, other runs replaced by "-", at
// most MaxSlug characters) and the first eight hex digits of the URL's
// xxhash64, so names are safe on every file system, stable across runs
// and unique per URL.
func CorpusFileName(raw string) string {
	slugSrc := raw
	if u, err := url.Parse(raw); err == nil {
		slugSrc = u.Host + "/" + u.Path
		if u.RawQuery != "" {
			slugSrc += "-" + u.RawQuery
		}
	}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(slugSrc) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= MaxSlug {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > MaxSlug {
		slug = strings.Trim(slug[:MaxSlug], "-")
	}
	if slug == "" {
		slug = "page"
	}
	return fmt.Sprintf("%s-%08x.md", slug, uint32(xxhash.Sum64String(raw)>>32))
}

// yamlString quotes s as a YAML double-quoted scalar (JSON string syntax
// is valid YAML).
func yamlString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(buf.String(), "\n")
}

// MarkdownCorpus writes one Markdown file per page with stored Markdown
// into dir (handoff section 9, E3): YAML front matter with the URL, the
// title, the crawl date of the page and how the Markdown was extracted,
// then the Markdown. Pages are written in URL order and the output
// depends only on the crawl file, so two exports of one file are
// identical. A directory that already holds files is refused unless
// overwrite is set; then files of the same names are replaced and others
// are left alone. Each file is written to a temporary name and renamed.
func MarkdownCorpus(ctx context.Context, st *store.Store, dir string, overwrite bool) (Result, error) {
	if fi, err := os.Stat(dir); err == nil && !fi.IsDir() {
		return Result{}, fmt.Errorf("export %s is a file, not a directory: %w", dir, ErrExists)
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 && !overwrite {
		return Result{}, fmt.Errorf("export %s: %w", dir, ErrExists)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	defer dec.Close()
	res := Result{Path: dir}
	used := map[string]bool{}
	err = st.EachMarkdownPage(ctx, func(p store.MarkdownPage) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("export: %w", err)
		}
		body := p.Body.Data
		if p.Body.Encoding == "zstd" {
			if body, err = dec.DecodeAll(p.Body.Data, nil); err != nil {
				return fmt.Errorf("export %s: %w", p.URL, err)
			}
		}
		var b bytes.Buffer
		b.WriteString("---\n")
		b.WriteString("url: " + yamlString(p.URL) + "\n")
		title := ""
		if p.Title != nil {
			title = *p.Title
		}
		b.WriteString("title: " + yamlString(title) + "\n")
		if p.FetchedAt != nil {
			b.WriteString("crawled: " + time.UnixMilli(*p.FetchedAt).UTC().Format(time.RFC3339) + "\n")
		}
		b.WriteString("extraction: " + yamlString(p.Extraction.Method+" "+p.Extraction.Version) + "\n")
		fmt.Fprintf(&b, "low_confidence: %t\n", p.Extraction.LowConfidence)
		b.WriteString("---\n\n")
		b.Write(body)
		if len(body) > 0 && body[len(body)-1] != '\n' {
			b.WriteByte('\n')
		}
		// Two URLs whose slugs and 32-bit hashes collide get numbered
		// names, in URL order, so no page overwrites another.
		name := CorpusFileName(p.URL)
		for n := 2; used[name]; n++ {
			name = strings.TrimSuffix(CorpusFileName(p.URL), ".md") + "-" + strconv.Itoa(n) + ".md"
		}
		used[name] = true
		path := filepath.Join(dir, name)
		r, err := ToFileWith(ctx, path, true, func(_ context.Context, w io.Writer) (int64, error) {
			_, err := w.Write(b.Bytes())
			return 1, err
		})
		if err != nil {
			return err
		}
		res.Rows++
		res.Bytes += r.Bytes
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}
