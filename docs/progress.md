# openkino — progress

`make check` (vet, lint, unit tests, static-binary check, e2e) must be green after every task.

## Tasks

| # | Task | Status | Notes |
| --- | --- | --- | --- |
| 1 | Repo skeleton: module, Makefile, linter, `openkino version` | done | Static proof twice: `make static` (`file`/`ldd`) and `e2e/TestBinaryIsStatic` (no `PT_INTERP`/`PT_DYNAMIC`, no imported libs). `make ui` is a no-op until phase 4 |
| 2 | Config: load and validate `openkino.yaml`, find the root | done | `internal/config` (YAML hidden behind it; provider settings are opaque `Settings` each provider decodes strictly). Every problem reported at once, with key path or line number. `internal/lang`: ISO 639 table generated from the `iso-codes` package. New subcommand `openkino config` (see Spec questions) |
| 3 | `openkino init`: create and verify the layout | done | `internal/layout` (fixed paths, idempotent `Init`, `Verify`: exists, is a dir, writable; symlinked dirs accepted). `openkino init [dir] [--subtitles he,en]` writes a commented default `openkino.yaml` (0600, never overwritten), refuses to nest inside another root, then verifies layout + config. `--subtitles` defaults to `en` |
| 4 | Test harness: testdata, fake provider servers, `e2e/` runner | done | See below |
| 5 | `catalog.db` schema, migrations, `CatalogStore` (sqlc) | done | All spec tables plus `videos` and `search_docs` (see Spec questions). `internal/store/sqlitedb`: open (FKs, WAL, busy timeout, immediate tx, retry on busy at creation) + embedded migration runner on `user_version` (one tx, refuses newer schemas). `catalog.Store` interface with aggregate writes (`PutTitle` replaces a title atomically) and reads; SQLite impl over sqlc code. Read-only open refuses stale/newer schemas. `openkino init` now creates/migrates `db/catalog.db`. `make gen` / `make gen-check` (`sqlc diff`, part of `check`) |
| 6 | `state.db` schema, migrations, `StateStore` | done | All seven spec tables; `state.Store` split into small interfaces (`Profiles`, `Watching`, `Subtitles`, `AccountUsage`) that consumers can depend on alone. Guest profile seeded (`keep_history = 0`). Injectable clock. `ReserveDownload` is check-and-increment in one `BEGIN IMMEDIATE` tx (tested racing 4 connections). Round trip + restart persistence tested. `openkino init` creates/migrates `db/state.db` |
| 7 | `BlobStore` interface + local filesystem implementation | done | `blob.Store` = `Reader` (Open/Stat, seekable for `http.ServeContent`) + `Mover` (never replaces; across filesystems: copy to a partial name, fsync, verify size, rename, then remove the source) + `Trasher` (`trash/<UTC date>/<rel path>`, suffix on collision, symlinks trashed as links; `Purge` deletes only dated trash dirs). Root-relative paths only. Tested: HTTP ranges, forced and real (`/dev/shm`) cross-device moves, failed copy keeps the source, symlinked library dir on another disk, purge cut-off |

**Phase 0 complete: waiting for review.**

### Task 4: test harness

- **Fixtures** (`testdata/README.md`): `sample.mp4` kept from the old project, nothing else reused.
  `testdata/gen-media.sh` (new) makes nine 2 s clips in ~2 s: H.264/AAC MKV, compliant AV1/AAC MP4,
  AV1 without faststart, AV1/Opus, 5.1 + second-language audio, embedded subs, HEVC HDR10,
  truncated, not-a-video. `internal/testkit.Media` generates them on demand (file lock + input hash).
  Subtitle fixtures: UTF-8, BOM+CRLF, windows-1255 Hebrew, ASS. NFO hints.
- **Fakes** (`internal/testkit/fakes`): replay `testdata/recorded/<provider>/*.json` (method, path,
  query and JSON-body matching, most specific wins, `{{BASE_URL}}` substitution, public file hosts),
  check API keys, log requests, per-test `Handle` overrides; an unmatched request fails the test.
  TMDB and OpenSubtitles fixtures are hand-written for Heat (1995) for now.
- **e2e**: `newEnv(t)` = fakes + `openkino init` + a config pointing at the fakes. The binary runs
  with a dead `HTTP(S)_PROXY`, and `make test`/`make e2e` run inside `scripts/offline.sh`
  (user + network namespace, loopback only), so a real network call cannot pass.
  `OFFLINE= make test` runs without the namespace.
- Inside the namespace tests run as mapped root, so `layout.TestVerifyNotWritable` skips there;
  it runs under a plain `go test`.

## Versions

Checked against the latest stable releases on 2026-11-22.

| What | Version | Why |
| --- | --- | --- |
| Go | 1.27.4 | Latest stable |
| golangci-lint | v2.15.0 | Latest; installed pinned into `.tools/` by the Makefile (the system one, v2.9.0, is built with go1.26) |
| go.yaml.in/yaml/v4 | v4.0.0 | First stable v4 (2026-11-04), maintained successor of `gopkg.in/yaml.v3`; strict known-field decoding and structured, line-numbered errors |
| modernc.org/sqlite | v1.63.0 | Latest (tagged 2026-11-22; v1.62.0 is the fallback if it misbehaves). Pure Go, SQLite 3.54.1, FTS5 included |
| sqlc | v1.31.1 | Latest; code generator only, installed pinned into `.tools/`, generated code committed |

## Decisions (from the 2026-11-22 review)

- Module path: `github.com/dvdlevanon/openkino`.
- Default subtitle language: a global `subtitle_lang` key in `openkino.yaml` (not per profile).
- UI "find more": the server may update `catalog.db` (and the title's files) for new candidates, using
  the same code paths `ingest.sh`'s subcommands use.
- `ok-<hash>` ids are deterministic: derived from the identity once (source file hash), so a rebuild
  always yields the same id. Episodes of an `ok-` series: `ok-<hash>-s01e04`. Episode-level IMDb ids
  are extra fields only.
- People without an IMDb id get `ok-<hash>` too; companies (no IMDb ids exist) use `tmdb-<n>`.
- Company logos stay PNG (resized copies too) to keep transparency.
- Provider responses for the fakes are hand-written from the API docs for now; real recordings later.
- `openkino init [dir]` creates the layout and a commented default `openkino.yaml`; it is the only
  command that does not search upward for the root.
- Each provider config entry accepts an optional `base_url` (used by tests to point at fakes).
- Language codes are ISO 639-1 everywhere; ffprobe's 639-2 tags are mapped at the edge.
- Migrations: a small embedded runner using `PRAGMA user_version`, no dependency.
- Test media: our own small generator script, output gitignored; Dolby Vision profile 5 is tested
  with recorded ffprobe JSON since ffmpeg cannot produce it.
- Exit codes: usage errors exit 1 (2 is reserved for "needs a human").

## Config file (as implemented in task 2)

```yaml
port: 8080                     # default 8080
languages:
  subtitles: [he, en]          # required, ISO 639-1, order of preference
  metadata: [en]               # default [en]
subtitle_lang: he              # default: first of languages.subtitles; must be in that list
encode: {crf: 28, preset: 5}   # SVT-AV1; crf 0-63, preset 0-13
providers:                     # priority order per capability; defaults shown
  metadata: [tmdb]
  artwork: [tmdb]
  people: [tmdb]
  subtitles: [opensubtitles]
provider_settings:             # one block per provider, decoded by the provider
  tmdb: {api_key: ..., base_url: ...}
  opensubtitles: {accounts: [{api_key, username, password, daily_limit}], base_url: ...}
gc: {trash_days: 30}
```

## Spec questions

- **`openkino config` (added in task 2, not in the spec's subcommand table):** validates
  `openkino.yaml` and prints the effective settings (secrets masked; `--json`). It gives the e2e
  suite something to run for task 2, and lets `ingest.sh` fail early on a bad config. Keep it?
- **Catalog schema additions (task 5).** Two tables beyond the spec's list:
  - `videos`: one row per playable file (a movie, or an episode), id = the movie's/episode's id.
    `audio_tracks` and `subtitles` are "per video" and need one table to reference; it also holds
    duration, resolution, HDR and size for the UI and the duplicate prompt.
  - `search_docs`: the content table behind the FTS5 `search` index (kept in sync by triggers), so
    a title/person can be replaced by id without scanning the index.
  Since `catalog.db` is rebuildable, changing either later is cheap. OK?
- **state.db design choices (task 6)**, please confirm:
  - `subtitle_choice` is keyed by (video or series id, **language**) with a `confirmed` flag:
    `subs pick` *suggests* (never overwrites a person's choice); the UI *confirms*. `gc` can use
    `confirmed` for "once a title has a confirmed choice".
  - Sync map = one row per anchor (`at`, `offset`, `hold`/`slide`); a save replaces the whole map.
  - Subtitle style: size as percent (50-300, default 100), colour, outline width in px (0-10,
    default 2), font (default `sans-serif`).
  - A `Guest` profile is seeded by the migration; enforcing "guest keeps no history" is left to
    the API (task 26), the store just stores.
  - Account usage is keyed by OpenSubtitles username and UTC day.
- **Catalog swap with WAL (for task 23 `build`).** Both databases use WAL. Renaming a new
  `catalog.db` over an open one while an old `-wal` file exists is a known corruption risk, so
  `build` must checkpoint and use `journal_mode=DELETE` on the temp file before the rename, and the
  server must reopen on swap. Flagging now so the build design accounts for it.
- **Encoder defaults** (`crf 28`, `preset 5`) are my guess for good-quality overnight encodes;
  tune them when task 13 lands.

## Deferred

- sqlc v1.31.1 leaves a repeated named parameter (`sqlc.arg(x)` used twice in one query)
  unsubstituted in the SQL. Avoided by not repeating parameters; the round-trip tests would catch
  it at runtime.

- `web/` and the embedded UI: phase 4 (task 28).
- `init` does not install `ingest.sh` yet: task 24.
- Checking that provider names in `providers:` are actually compiled in: task 9 (registry).
