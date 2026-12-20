# ADR 0021: Crawl-file schema and migrations

Status: Accepted (Phase 0, 22 Nov 2026). Amended by ADR 0023 (20 Dec 2026): a build may open a file with a newer schema read-only, or read-write, when the file's `min_reader_schema` and `min_writer_schema` allow it, from the release that ships that rule. The sentence below that a newer file is refused stays true for a file below `min_reader_schema`.

## Context

ADR 0005 fixes one SQLite file per crawl in WAL mode with `modernc.org/sqlite`. Handoff section 6 rules out a migration framework in favour of a small runner on `PRAGMA user_version`. Section 5 asks for one writer goroutine, a read-only pool and an index on every column the grid sorts or filters on.

## Decision

- **Identification:** `PRAGMA application_id = 0x53574346` ("SWCF"). Opening a SQLite file without it fails with `ErrNotCrawlFile`.
- **Migrations:** an append-only list of steps in `internal/store/schema.go`; step N moves `user_version` from N-1 to N inside one transaction, so a failed step leaves the previous version. A file newer than the build is refused (`ErrNewerSchema`); a read-only open of an older file returns `ErrNeedsUpgrade` instead of migrating.
- **Connections:** the write pool has one connection with `_journal_mode=WAL`, `_synchronous=NORMAL`, `_foreign_keys=1`, `_busy_timeout=10000` and `_txlock=immediate`; the read pool opens the same file with `mode=ro` and `_query_only=1`. Paths become `file:` URIs with `?`, `#`, `%` and spaces escaped. Close checkpoints the WAL (`TRUNCATE`) so the crawl is a single file when copied.
- **Writer:** one goroutine, batches of 200 operations or 500 ms, `Submit` (async), `Exec` (wait for commit) and `Flush`. It uses its own context so cancelling a crawl never drops committed-in-flight results. An operation error is a store failure: the writer stops and every later call returns the error.
- **Dedupe key:** `urls.url_hash` (xxhash64 of the normalised URL, as a signed 64-bit integer) is unique; `INSERT ... ON CONFLICT DO NOTHING` is the frontier dedupe. At a million URLs the chance of any collision is about 3 in 100 million; Phase 1 may compare the URL text on conflict if that ever matters.
- **Exclusive writer per file:** a read-write open takes a non-blocking exclusive OS lock on `<file>.lock` (`flock` on Unix, `LockFileEx` on Windows) and fails with `ErrLocked` if another process holds it. The OS drops the lock when a process dies, so a crash never leaves a stale lock. A Store allows one `Writer` (`ErrWriterExists`).
- **Grid sort columns live on `urls`:** SQLite cannot drive `ORDER BY` from the right side of a LEFT JOIN, so the raw page fields the URL grid sorts on are copied into `urls` in the same transaction that writes `page_fields`. The row-key tiebreak follows the direction of the last sort key so one index scan serves the whole `ORDER BY`. A plan test guards this.
- **Types:** times are Unix milliseconds, booleans 0 or 1, content hashes hex text; findings store evidence and rationale as JSON, and a CHECK keeps `confidence` on inferred findings only.

## Consequences

The schema is documented in `docs/ARCHITECTURE.md`; `internal/store/schema.go` is authoritative. New tables (AI-access checks in Phase 3) come as migration 2 and later, never as edits to migration 1 once a crawl file exists in the wild.
