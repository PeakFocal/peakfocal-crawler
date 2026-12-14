// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionText(t *testing.T) {
	code, out, _ := runCLI(t, "version")
	require.Equal(t, exitOK, code)
	require.Contains(t, out, "PeakFocal Crawler dev")
}

func TestVersionJSON(t *testing.T) {
	code, out, errOut := runCLI(t, "version", "--json")
	require.Equal(t, exitOK, code, errOut)
	var v versionInfo
	require.NoError(t, json.Unmarshal([]byte(out), &v))
	require.Equal(t, "dev", v.Version)
	require.NotEmpty(t, v.Go)
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--no-such-flag"},
		{"no-such-command"},
		{"version", "extra-arg"},
	} {
		code, _, errOut := runCLI(t, args...)
		require.Equal(t, exitUsage, code, "args %v: %s", args, errOut)
		require.True(t, strings.HasPrefix(errOut, "peakfocal: "), errOut)
	}
}

func TestHelpIsOK(t *testing.T) {
	code, out, _ := runCLI(t)
	require.Equal(t, exitOK, code)
	require.Contains(t, out, "version")
}
