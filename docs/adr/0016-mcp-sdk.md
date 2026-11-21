# ADR 0016: MCP server SDK

Status: Accepted (Phase 0, 22 Nov 2026)

## Context

Handoff section 6 leaves the MCP server SDK unpinned and asks for the official one if it is usable. The MCP surface is six tools over stdio (ADR 0015).

## Options considered

| Option | Notes |
| --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | Official SDK, maintained by the MCP project with the Go team. Tagged releases; v1.8.0 published 4 Sep 2026; v1.9.0-pre.1 is a pre-release. Typed tool handlers infer JSON schemas from Go structs (`jsonschema` tags), validates input, has stdio and in-memory transports. Licence: MIT, moving to Apache-2.0 for new contributions. |
| Third-party SDKs (for example `mark3labs/mcp-go`) | Popular before the official SDK reached v1; no reason to prefer one now that the official SDK is stable. |

## Decision

Use `github.com/modelcontextprotocol/go-sdk` **v1.8.0**, the latest stable tag listed by `go list -m -versions` on 22 Nov 2026. Skip pre-releases.

## Consequences

- `internal/mcp` imports the SDK as `sdk "github.com/modelcontextprotocol/go-sdk/mcp"`; tools are added in Phase 3 with `sdk.AddTool` and typed input and output structs, so every tool has a JSON schema.
- Verified locally: builds with `CGO_ENABLED=0` for all six targets; `internal/mcp/server_test.go` connects a client over the in-memory transport and reads the server's identity.
- Transitive dependencies (jsonschema-go, segmentio/encoding, uritemplate, x/oauth2, golang-jwt) are MIT or BSD licensed.
