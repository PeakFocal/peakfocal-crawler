# ADR 0023: A shared crawl library and a schema that older builds can read

Status: Accepted (owner, 20 Dec 2026). Amends ADR 0021 (crawl-file schema and migrations). The companion record in the paid edition's repository is its ADR 0019. This record covers what changes in the open crawler; the design reasons are in that record.

## Context

The owner wants the free crawler and the paid edition to share crawls: a crawl started in either app shows up in both, a person can continue a crawl in the other app, and can go back, with no step except opening the app. Nobody uses either product yet, so the design can be chosen freely.

What is true today (20 Dec 2026, checked on the owner's computer):

- Each crawl is one SQLite file (ADR 0005, ADR 0021), 0.7 to 6 MB in the owner's four files. `crawl_meta` holds `start_url`, `created_at`, `state` (one file is `interrupted`), `config` and `tool_version`. A file has no identifier of its own.
- The app lists previous crawls from `desktop.json` in the configuration folder (`Recent`). That list can point to files in any folder. The owner's list points to the `PeakFocal` folder and to a second folder with seven files. An old file in the `PeakFocal` folder has the earlier extension `.sitewise`.
- A build refuses a file with a newer schema (`ErrNewerSchema`, ADR 0021), without conditions. A read-write open by a newer build migrates an older file in place. After the v0.2 build opened the owner's files, one is schema 7 and three are schema 6. The v0.1.0 engine refuses the schema 7 file.

## Decision

1. **A file for each crawl stays.** Crawl data is not merged into one database. Opening a file from the operating system, sending one crawl, deleting one crawl by deleting a file, one writer for each crawl and a lock for each crawl all depend on it (ADR 0021 stands).

2. **A crawl library.** A new package, `internal/library`, keeps one SQLite database, `library.db`, in the per-user application-data folder (not the crawl folder, because that folder may be synced by a cloud service and a database with a write-ahead log can be damaged there). It records the crawl files that the computer knows: path, crawl key, start address, state, URL count, date, schema version and tool version, and the folders where files were found. It stores no site records and no crawl data.
   - It is an **index, not the truth**. If it is missing or damaged, the app rebuilds it by scanning the crawl folder, the folders in the recent list and the folders the person added ("Look for crawls in this folder"), and reading each file's `crawl_meta` read-only. Files with the old `.sitewise` extension are not read.
   - Any build of the app that wraps this engine may read and write it. The path and the file name are fixed (`<application-data>/peakfocal/library.db`), and do not depend on the build's binary name.
   - The app writes it when a crawl starts, opens, finishes or is deleted, and reads it for the home screen's list of previous crawls. `desktop.json` keeps the person's own state (active profile, window); its recent list becomes a source for the scan.

3. **A crawl key without changing any file.** The key is `created_at` and `start_url` from `crawl_meta`. Every file already has both, in schema 6 and 7, and they never change. A copy of a file (the same key in two paths) is listed once with its other paths.

4. **A service call that lists crawl files.** `internal/service` gains `ListFiles(ctx, folders)`, returning the metadata above without keeping each file open (a short read-only open, closed at once). It is the one way other builds read the library; they do not import `internal/library`. It needs its own addition to the paid edition's import list (its ADR 0017).

5. **A schema rule so older builds keep working** (amends ADR 0021).
   - A schema step is **additive** by default: new tables, nullable columns or columns with a default, new keys in `crawl_meta`. Older code ignores them.
   - Two new keys in `crawl_meta`: `min_reader_schema` (the oldest schema whose build may read the file) and `min_writer_schema` (the oldest that may also write to it, so resume and edit). A build whose schema is lower than the file's opens it **read-only** when it is at least `min_reader_schema`, and read-write only when it is also at least `min_writer_schema`. Below `min_reader_schema` it refuses, as today (`ErrNewerSchema`).
   - A **breaking** step (it changes the meaning of existing data) raises the two keys. Such a step needs an ADR. Before it migrates a file, the build saves a copy as `<name>.peakfocal.v<old>`, once. The copy is on by default and can be turned off in preferences; the app says it uses extra disk until the person deletes the copy.
   - The rule starts with the release that ships it. Earlier builds, including v0.1.0, refuse every newer file and cannot be changed afterwards.
   - A file the build cannot read is listed with the reason ("Made by a newer version") and is never altered.

6. **One writer at a time.** The exclusive lock of ADR 0021 stands and is the handoff between apps: a crawl open for writing in one app opens read-only in the other, with a message that says how to continue. Reading for the library, for the scan and for another app's analysis always uses the read-only mode.

7. **Releases.** The crawler is tagged first. A paid-edition release carries an engine whose schema version is at least that of the newest crawler release. A crawler release that does not change the schema does not need a paid release the same day. The crawler's release workflow publishes the schema version of each tag (in the release notes and in a small file the paid edition's build can read), so the paid edition's continuous integration can fail an old pin.

## Consequences

- **Order of work.** (1) Merge `feat/v0.2.0-rules` and tag v0.2.0; the paid edition moves its pin to that tag. (2) This record's items 2 to 6, in one minor release (**Proposed:** v0.3.0). (3) The paid edition adopts them. The redesign (ADR 0022) is independent of this work and does not depend on it.
- **ADR 0021** gets a line pointing here. Its sentence "a file newer than the build is refused" stays true for files below `min_reader_schema`.
- **The free app's home** lists previous crawls from the library (with the recent list as a source of the scan), so a crawl made by another build of the app appears with no step by the person. A file in another folder is shown with its folder.
- **Tests.** A fixture set of crawl files of schema 6, 7 and the next one, made by the real migrations; a test that deletes the library and rebuilds it; a test that opens a file with a raised `min_writer_schema` read-only; a test of the backup before a breaking step; a two-process test for the lock. All use temporary folders, never the person's folders.
- **Not verified yet** (to check before the code is written, in a scratch folder): that a read-only open succeeds while another process holds the exclusive lock of the same file; that a read-write open by this build migrates an older file in place (the owner's files suggest so); how large a scan of many files is (the read is a few rows of `crawl_meta`).
- **Privacy.** The library holds start addresses and file paths of the person's own crawls. It stays on the computer, is never sent anywhere, and is not part of a bug report unless the person shows and sends it.

Do not reopen without a concrete blocker.
