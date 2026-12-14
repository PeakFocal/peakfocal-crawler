// SPDX-License-Identifier: Apache-2.0

//go:build chrome

package render

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PeakFocal/peakfocal-crawler/internal/config"
	"github.com/PeakFocal/peakfocal-crawler/internal/fixturesite"
	"github.com/PeakFocal/peakfocal-crawler/internal/netpolicy"
)

// TestStrictPolicyKeepsTheBrowserOffInternalAddresses renders a page,
// served under a name that resolves to a public address, that loads
// scripts from a loopback literal, from localhost, from a name that
// resolves to a private address, through a redirect to loopback and with
// fetch(). The fixture's hit counter for the probe must stay at zero.
func TestStrictPolicyKeepsTheBrowserOffInternalAddresses(t *testing.T) {
	site := fixturesite.NewServer(t, nil)
	host := strings.TrimPrefix(site.URL, "http://")
	_, port, _ := net.SplitHostPort(host)
	seen := &lookups{}
	fn := fakeNet{target: host, names: map[string]string{"public.test": "93.184.215.14", "internal.test": "127.0.0.1"}, log: seen}
	pol := netpolicy.New(config.PolicyStrict, netpolicy.Options{Resolver: fn, Dialer: fn})
	p := startPool(t, t.Context(), Options{Policy: pol})

	f, err := httpGet(t, nil, site.URL+"/js/private-subresource")
	require.NoError(t, err)
	page := "http://public.test:" + port + "/js/private-subresource"
	res, err := p.Render(t.Context(), Request{URL: page, Status: 200, Header: f.header, Body: f.body})
	require.NoError(t, err)
	require.Equal(t, StatusOK, res.Status, res.Error)
	assert.Zero(t, site.Hits("/static/private-probe.js"), "the browser reached an internal address: %+v", res.Requests)
	assert.GreaterOrEqual(t, res.BlockedRequests, 4, "%+v", res.Requests)
	var reasons []string
	for _, r := range res.Requests {
		reasons = append(reasons, r.URL+" "+r.Outcome+" "+r.Reason)
	}
	all := strings.Join(reasons, "\n")
	assert.Contains(t, all, "via=literal blocked network_policy")
	assert.Contains(t, all, "via=localhost blocked network_policy")
	assert.Contains(t, all, "via=name blocked network_policy", "a name resolving to loopback is refused by the proxy")
	assert.Contains(t, all, "via=redirect blocked network_policy", "the redirect hop to loopback is refused")
	assert.Positive(t, site.Hits("/redirect/to-loopback-probe"), "the public redirect itself was allowed")

	// Under strict every connection of the browser goes through the
	// policy's resolver, so the names it resolved are everything the
	// browser tried to reach: only the page's own names, no background
	// traffic of the browser (updates, safe browsing, metrics).
	time.Sleep(3 * time.Second)
	assert.Subset(t, []string{"public.test", "internal.test"}, seen.list(), "the browser contacted other hosts")
	t.Logf("names resolved for the browser: %v", seen.list())

	// The same page under the local policy loads the probe: the test
	// would notice if the probe were unreachable for another reason.
	local := startPool(t, t.Context(), Options{})
	res, err = local.Render(t.Context(), Request{URL: site.URL + "/js/private-subresource", Status: 200, Header: f.header, Body: f.body})
	require.NoError(t, err)
	require.Equal(t, StatusOK, res.Status, res.Error)
	assert.Positive(t, site.Hits("/static/private-probe.js"))
}
