// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/cnu/sitewise/internal/brand"
)

func TestClientConnects(t *testing.T) {
	ctx := context.Background()
	srv := NewServer("test")
	st, ct := sdk.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	require.NoError(t, err)
	defer ss.Close()

	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	require.NoError(t, err)
	defer cs.Close()

	info := cs.InitializeResult()
	require.NotNil(t, info)
	require.Equal(t, brand.Binary, info.ServerInfo.Name)
	require.Equal(t, "test", info.ServerInfo.Version)
}
