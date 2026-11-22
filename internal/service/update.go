// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Updates is the desktop app's update check (PRD question 9: desktop
// only, with a visible setting to turn it off; the CLI never checks).
// The interface decides whether to call it; the service only fetches.
type Updates interface {
	// CheckUpdate reads the latest release from req.Endpoint and compares
	// it with req.Current. An endpoint that is empty or on the reserved
	// .invalid domain is "not configured": nothing is contacted.
	CheckUpdate(ctx context.Context, req UpdateRequest) (UpdateInfo, error)
}

// UpdateRequest asks for the latest release.
type UpdateRequest struct {
	// Endpoint is an https URL of a JSON document {"version", "url",
	// "notes"}; plain http is accepted on loopback addresses only.
	Endpoint string `json:"endpoint"`
	// Current is the running version, such as v1.2.3 or dev.
	Current string `json:"current"`
}

// UpdateInfo is the result of an update check.
type UpdateInfo struct {
	// Configured is false when the endpoint is a placeholder: no check
	// was made.
	Configured bool   `json:"configured"`
	Current    string `json:"current"`
	Latest     string `json:"latest,omitempty"`
	// URL is the release page to show; it is never opened by the app.
	URL   string `json:"url,omitempty"`
	Notes string `json:"notes,omitempty"`
	// Newer is set when Latest is a higher version than Current; a
	// development build is never told it is out of date.
	Newer     bool      `json:"newer"`
	CheckedAt time.Time `json:"checked_at,omitzero"`
	Note      string    `json:"note,omitempty"`
}

// MaxUpdateBytes caps the update document.
const MaxUpdateBytes = 64 << 10

// UpdateTimeout bounds one check.
const UpdateTimeout = 10 * time.Second

// UpdateEndpointConfigured reports whether an update endpoint is a real
// address rather than empty or a placeholder on the .invalid domain.
func UpdateEndpointConfigured(endpoint string) bool {
	_, ok, err := updateConfigured(endpoint)
	return ok && err == nil
}

// updateConfigured reports whether an endpoint is a real one.
func updateConfigured(endpoint string) (*url.URL, bool, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, false, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, false, fmt.Errorf("%w: update endpoint %q is not a URL", ErrInvalid, endpoint)
	}
	host := strings.ToLower(u.Hostname())
	if host == "invalid" || strings.HasSuffix(host, ".invalid") {
		return nil, false, nil
	}
	switch u.Scheme {
	case "https":
	case "http":
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, false, fmt.Errorf("%w: update endpoint must use https", ErrInvalid)
		}
	default:
		return nil, false, fmt.Errorf("%w: update endpoint must use https", ErrInvalid)
	}
	return u, true, nil
}

// CheckUpdate implements Updates.
func (l *Local) CheckUpdate(ctx context.Context, req UpdateRequest) (UpdateInfo, error) {
	out := UpdateInfo{Current: req.Current}
	u, ok, err := updateConfigured(req.Endpoint)
	if err != nil {
		return out, err
	}
	if !ok {
		out.Note = "no update endpoint is configured in this build, so nothing was checked"
		return out, nil
	}
	out.Configured = true
	ctx, cancel := context.WithTimeout(ctx, UpdateTimeout)
	defer cancel()
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, fmt.Errorf("update check: %w", err)
	}
	hreq.Header.Set("Accept", "application/json")
	client := l.opts.UpdateClient
	if client == nil {
		client = &http.Client{Timeout: UpdateTimeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if r.URL.Scheme != "https" {
				return errors.New("redirect away from https")
			}
			return nil
		}}
	}
	resp, err := client.Do(hreq)
	if err != nil {
		return out, fmt.Errorf("update check: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("update check: %s answered %d", u.Host, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxUpdateBytes+1))
	if err != nil {
		return out, fmt.Errorf("update check: %w", err)
	}
	if len(body) > MaxUpdateBytes {
		return out, fmt.Errorf("update check: the document is over %d bytes", MaxUpdateBytes)
	}
	var doc struct {
		Version string `json:"version"`
		URL     string `json:"url"`
		Notes   string `json:"notes"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return out, fmt.Errorf("update check: %w", err)
	}
	latest, okv := parseVersion(doc.Version)
	if !okv {
		return out, fmt.Errorf("update check: %q is not a version", doc.Version)
	}
	out.Latest, out.Notes, out.CheckedAt = doc.Version, doc.Notes, time.Now().UTC().Truncate(time.Second)
	if p, err := url.Parse(doc.URL); err == nil && p.Scheme == "https" {
		out.URL = doc.URL
	}
	cur, okc := parseVersion(req.Current)
	switch {
	case !okc:
		out.Note = "this is a development build, so it is not compared with releases"
	default:
		out.Newer = compareVersions(latest, cur) > 0
	}
	return out, nil
}

// version is a parsed release version; pre marks a pre-release
// (v1.2.3-rc1), which comes before the release of the same numbers.
type version struct {
	n   [3]int
	pre bool
}

// parseVersion reads v1.2.3 or 1.2.3 with an optional pre-release
// (-rc1) or build (+abc) suffix.
func parseVersion(s string) (version, bool) {
	var out version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s, out.pre = s[:i], true
	}
	v, ok := parseNumbers(s)
	out.n = v
	return out, ok
}

func parseNumbers(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func compareVersions(a, b version) int {
	for i := range a.n {
		if a.n[i] != b.n[i] {
			if a.n[i] > b.n[i] {
				return 1
			}
			return -1
		}
	}
	switch {
	case a.pre == b.pre:
		return 0
	case b.pre:
		return 1 // a release is newer than its pre-release
	default:
		return -1
	}
}
