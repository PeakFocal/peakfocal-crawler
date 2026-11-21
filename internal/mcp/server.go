// SPDX-License-Identifier: Apache-2.0

// Package mcp is the MCP interface: six tools over stdio (handoff section
// 11, ADR 0015) built on the official Go SDK,
// github.com/modelcontextprotocol/go-sdk (ADR 0016). Like the CLI it calls
// internal/service only.
//
// Phase 0 wires the SDK and proves a client can connect; Phase 3 adds the
// tools.
package mcp

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cnu/sitewise/internal/brand"
)

// NewServer returns an MCP server that identifies as this product. It has
// no tools until Phase 3.
func NewServer(version string) *sdk.Server {
	return sdk.NewServer(&sdk.Implementation{
		Name:       brand.Binary,
		Title:      brand.ProductName,
		Version:    version,
		WebsiteURL: "https://" + brand.Domain,
	}, nil)
}
