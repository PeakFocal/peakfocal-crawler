// SPDX-License-Identifier: Apache-2.0

package render

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// fetched is a response whose body has been read.
type fetched struct {
	status int
	header http.Header
	body   []byte
}

// httpGet fetches u with client (nil for the default client).
func httpGet(t *testing.T, client *http.Client, u string) (fetched, error) {
	t.Helper()
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if err != nil {
		return fetched{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return fetched{status: resp.StatusCode, header: resp.Header, body: body}, err
}
