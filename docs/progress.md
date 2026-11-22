# openkino — progress

`make check` (vet, lint, unit tests, static-binary check, e2e) must be green after every task.

## Tasks

| # | Task | Status | Notes |
| --- | --- | --- | --- |
| 1 | Repo skeleton: module, Makefile, linter, `openkino version` | done | Static proof twice: `make static` (`file`/`ldd`) and `e2e/TestBinaryIsStatic` (no `PT_INTERP`/`PT_DYNAMIC`, no imported libs). `make ui` is a no-op until phase 4 |

## Versions

Checked against the latest stable releases on 2026-11-22.

| What | Version | Why |
| --- | --- | --- |
| Go | 1.27.4 | Latest stable |
| golangci-lint | v2.15.0 | Latest; installed pinned into `.tools/` by the Makefile (the system one, v2.9.0, is built with go1.26) |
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

## Spec questions

None open.

## Deferred

- `web/` and the embedded UI: phase 4 (task 28).
