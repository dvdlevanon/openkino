# openkino — rules for Claude Code

openkino is an offline, Netflix-like home cinema for a family LAN: raw video files go in,
a self-contained library with metadata and subtitles comes out, served by one static Go
binary with an embedded Svelte web UI.

The full design is in `docs/spec.md`. It is the source of truth. Read it before any task.
If the code and the spec disagree, or the spec is ambiguous, stop and ask — never guess.

## Architecture (non-negotiable)

- Four layers, built bottom up: **primitives → admin CLI → REST API → web UI**.
  A lower layer never imports a higher one.
- **Primitives** are plain Go packages, usable alone, with unit tests. Four kinds:
  - **Provider** — small interface to an outside source (`MetadataProvider`,
    `ArtworkProvider`, `PeopleProvider`, `SubtitleProvider`). Several implementations,
    tried in configured priority order; each is the fallback for the one before.
  - **Brain** — any judgment (`NameParser`, `Matcher`, `LanguageDetector`,
    `SubtitleScorer`, `Suggester`). Returns a decision, a confidence and a reason.
    First implementation is rules; it must be replaceable without touching callers.
  - **Tool** — deterministic step (`Probe`, `Encoder`, `SubtitleConverter`,
    `ImageResizer`, `Hasher`, `DiskSpace`).
  - **Store** — persistence behind an interface (`CatalogStore`, `StateStore`, `BlobStore`).
- Adding a provider = a new Go package + compile-time registration + a config entry.
  **No dynamic plugins of any kind.** If it doesn't compile together, it doesn't run together.
- Prefer small interfaces defined by the consumer. No god objects, no global state.
- Don't marry any library: wrap third-party code behind our own types at the package edge.

## Hard technical rules

- Go, latest stable. One static binary: `CGO_ENABLED=0`, no dynamic libs.
- `ffmpeg` and `ffprobe` are expected on `PATH`; never bundle or download them.
- SQLite only, via `modernc.org/sqlite`. **No ORM.** Plain SQL with sqlc-generated code.
  Migrations embedded in the binary.
- Two DBs: `catalog.db` (derived from `library/`, rebuildable any time) and `state.db`
  (all user state; never rebuilt).
- IDs: IMDb ids are the primary ids — titles `tt…`, episodes `tt…-s01e04`, people `nm…`.
  No IMDb id → `ok-<hash>`, which never changes; a later IMDb id is stored as a mapping.
- Config files are **YAML**. Data files (`meta.json`, `job.json`) are **JSON**.
- Every video folder in the library is self-contained via its `meta.json`.
- Media spec: AV1 (SVT-AV1) in MP4 with `+faststart`, AAC audio keeping source channels,
  resolution and HDR10 kept as is, subtitles as separate UTF-8 WebVTT, images as JPEG.
- Subtitles are a first-class feature. Languages come from config; nothing is hard-coded
  to a specific language.
- Watching must never need the internet. Only admin CLI steps and UI subtitle search may use it.
- Standard library first (`net/http`, `log/slog`, `io/fs`). Every new dependency needs a
  one-line justification in the commit message. Use the latest stable version of anything
  you add — check it, don't assume from memory.
- Web UI: Svelte 5 + Vite, client-only SPA, embedded with `go:embed`. Mouse-first.

## Testing

- Every primitive has unit tests. Table-driven where it fits.
- `e2e/` holds an end-to-end suite that grows with every task and **must pass after every task**.
- All tests run offline: outside providers (TMDB, OpenSubtitles) are faked with local
  HTTP servers using recorded responses.
- Test data: start from `/home/david/work/my-projects/my-collection/testdata` — copy what
  is useful into `testdata/` in this repo and adapt it. Generate tiny videos with ffmpeg's
  test sources when needed; keep fixtures small.

## How to work

- Work task by task from the **Build plan** in `docs/spec.md`. One task at a time.
- For each task:
  1. Restate the task and its "done when" in two or three lines; list open questions.
  2. Implement the smallest solid version that meets it.
  3. Run `go vet`, the linter, unit tests and the e2e suite. All green.
  4. Commit with a clear message (what and why). One task = one or a few commits.
  5. Update `docs/progress.md`: task number, status, notes, anything deferred.
- Stop at the end of each phase and wait for review before starting the next.
- Keep code boring and readable. No speculative features, no "future-proofing" beyond
  the interfaces the spec asks for.
- When you discover a gap or bug in the spec, write it in `docs/progress.md` under
  "Spec questions" and ask.