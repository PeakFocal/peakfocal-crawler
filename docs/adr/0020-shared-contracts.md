# ADR 0020: Shared contracts and where they live

Status: Accepted (Phase 0, 22 Nov 2026)

## Context

Later phases (and parallel workers) build against contracts fixed in Phase 0: the crawl-file schema, the windowed-query API, the page data model, the finding model, the crawl configuration and the service interface. The interfaces may import only `internal/service` (ADR 0008), yet a CLI or MCP tool must build query requests and read findings and page data.

## Decision

- **`internal/query` is a leaf package** (standard library only) holding views, the per-view field catalogue, operators, `Request`, `Result` and `Window[T]`. Both `internal/store` and `internal/service` import it, so interfaces never need the store to build a query.
- **Interfaces may import four module packages:** `internal/service` and the leaves `internal/brand`, `internal/config` and `internal/query`. Two wiring edges are also allowed: `cmd/sitewise` imports `internal/mcp` (for `sitewise mcp`) and the root `main.go` imports `internal/desktop`. Everything else they need comes through **type aliases** in `internal/service` (`Finding`, `Severity`, `Category`, `Kind`, `PageData`) or service types that wrap them (`StoredFinding` adds the numeric finding id). `internal/query` and `internal/brand` import only the standard library; the guard checks this. An alias carries no logic, so the rule "interfaces contain no crawl or analysis logic" holds.
- **The field catalogue is the SQL whitelist.** `query.Request.Validate` rejects unknown views, fields, operators and badly typed values before the store maps field names to fixed column expressions; values are always bound parameters.
- **Store operations are package-private.** `store.Op` has an unexported method, so only `internal/store` defines writes and SQL stays there.
- **The fixture site is `internal/fixturesite`** (library) **and `cmd/fixture`** (standalone command), not a package under `testdata/`: the go tool skips `testdata` in `./...`, so code there would never be built, vetted, linted or tested by CI. Static golden files still go in `testdata/` directories. Test files of interface packages may import `internal/fixturesite`.
- **`service.Unimplemented`** satisfies the interface and returns `ErrNotImplemented`, so the CLI and MCP can be built and tested before the engine is complete.

## Consequences

Adding a grid column is three edits: the catalogue entry in `internal/query/views.go`, the column mapping in `internal/store/query.go` and, if new, the column and index in a migration. Tests fail if any of the three is missing (`TestEveryViewField`, `TestSortableColumnsAreIndexed`).
