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
| 8 | `meta.json` schema: read, write, validate | done | `internal/meta` (see below) and `internal/ids` (id shapes: `tt…`, `nm…`, `ok-<hex>`, `tmdb-<n>`, episode ids). Golden v1 files pin the format |
| 9 | Provider interfaces, compile-time registry, priority/fallback chain | done | `internal/provider` (see below). Fake providers prove the order, the fallback on not-found/empty/errors, and that cancelling stops the chain |
| 10 | TMDB v3 provider: metadata, artwork, people | done | `internal/provider/tmdb` (see below). Tested against hand-written recorded responses for Heat, Breaking Bad and its episode, De Niro and Regency |
| 11 | OpenSubtitles provider + account pool, usage in `state.db` | done | `internal/provider/opensubtitles` (see below). `internal/provider/all` lists the compiled-in providers; every command now rejects unknown providers in `openkino.yaml` (e2e) |
| 12 | Tool: `Probe`, incl. Dolby Vision profile 5 detection | done | `internal/tool/probe` (see below). All nine generated clips classified correctly with the real ffprobe; DV 5, DV 8.1, HLG and cover art from recorded ffprobe output |
| 13 | Tool: `Encoder` (remux vs encode, HDR10 passthrough, AAC, faststart) | done | `internal/tool/encode` (see below). Every generated clip that needs work encodes (or remuxes) and then passes `probe.Check`; HDR10 metadata comes through exactly |
| 14 | Tool: `SubtitleConverter` (SRT/ASS → WebVTT, encodings) | done | `internal/tool/subconv` (see below). The windows-1255 fixture converts to exactly the same WebVTT as its UTF-8 twin, with or without the Hebrew hint first. New dependency: `golang.org/x/text` |
| 15 | Tools: `Hasher`, `ImageResizer` (JPEG), `DiskSpace` | done | `internal/tool/hasher`, `imgresize`, `diskspace` (see below). Hashes match an independent implementation; resized sizes and `df` figures checked |
| 16 | Brain: `NameParser` (movies, series conventions, hints) | done | `internal/brain/nameparse` (see below). Table tests over 50 real-world names: release names, folder layouts, multi-episode files, hints, .nfo |
| 17 | Brain: `Matcher` | done | `internal/brain/match` (see below). Ambiguous cases (same title without a year, remakes, a wrong year) stay at confidence ≤ 0.5 with a reason naming both candidates |
| 18 | Brain: `LanguageDetector` | done | `internal/brain/langdetect` (see below). The untagged Hebrew fixture and the windows-1255 one (decoded with only the configured languages) come out Hebrew; English fixtures English; 20 languages in the table |
| 19 | Brain: `SubtitleScorer` | done | `internal/brain/subscore` (see below). A hash match scores 1 and wins over a candidate perfect on every other count; ranking tests for group, frame rate, partial tracks, other cuts, popularity, embedded |
| 20 | Brain: `Suggester` | done | `internal/brain/suggest` (see below). A fixture library and history give the expected rows, labels and per-item reasons; rows rotate across visits; Guest gets only recently added and a surprise |
| 21 | Sync map: apply and export (hold vs slide) | done | `internal/syncmap` (see below). Exact cue times tested before, inside and after slides and holds, across a backward jump, at 0, and through export |
| 22 | Job state: `job.json`, step markers | done | `internal/job` (see below). A worker process is killed with SIGKILL inside the encode step; the job then resumes at encode, with probe still done and the lock free |
| 23 | CLI: subcommands over the primitives | done | `internal/ingest` (the steps) and `internal/cli` (thin commands); see below. e2e: each command alone, a movie and an episode through every step, unclear matches asked and not asked, a broken source to `failed/`, duplicates kept or replaced, quota → queued requests, `subs export`, `check`, and a full rerun that changes nothing |
| 24 | CLI: `ingest.sh` (plan + process), prompts, `resolve`, `gc` | done | See below. e2e: `ingest.sh` takes a movie, an episode and an unknown title from `raw/` to `library/` and `catalog.db`, a second run changes nothing, and a run on a terminal answers the waiting question; `resolve` (from `work/` and `failed/`), `gc` (dry run, trash, purge) |
| 25 | API: read endpoints | done | `internal/api` and `openkino serve` (see below). e2e against a library built by the real pipeline: profiles, browse with every filter, sort and paging, title and season detail, video (player) data, people, companies, search, home, history, errors, and a catalog swapped by `build` while serving |
| 26 | API: write endpoints: progress, subtitle choice, sync, export, style, requests | done | See below. e2e: every write, its validation, and the state still there after the server restarts; "find more" live against the fake and queued when the provider is unreachable |
| 27 | API: media and image serving with ranges | done | See below. Headless Chromium loads a library video from `openkino serve`, seeks to 1.5 s and gets there, through the server's 206 range responses; HTTP-level range, 416, 304, content-type and path-escape tests || 28 | UI: Svelte shell, API client, profile picker | done | `web/` (see below). Smoke test in a real Chromium: pick a profile, stay on it across a reload and a deep link, add one and switch to it; the server serves the embedded UI with a client-side-routing fallback |
| 29 | UI: home, movie, series pages | done | See below. Smoke tests: home as a new and a returning profile (resume card, rows with reasons, genres, "Surprise me", a card opening a title without reloading the app), the movie page (facts, credits, companies, up next, audio and subtitle choice, mark watched) and the series page (play next, seasons, episodes, series-wide subtitles, mark an episode watched) |
| 30 | UI: person, browse, search | done | See below. Smoke tests: a person (bio, photo, roles, role filter), a company, a missing company, search from the header (people, titles, nothing found), browse by type, genre, decade, person (found by name), status, subtitle language and sort, the header's Series link, and history (and the guest's lack of it) |
| 31 | UI: player: subtitle renderer, sync panel, style | done | See below. End to end in Chromium: Hebrew drawn right to left by openkino, a +1 s nudge adds an anchor that the server saves and that moves the cues, a fine nudge moves the same anchor, "save into the file" rewrites the `.vtt` with the shifted times and clears the map, the style is saved for the profile and resizes the text, another language, a live "find more", and the position saved on leaving and resumed on return |
| 32 | UI: phone layout | done | See below. Every screen at 390px (an emulated phone): one column, the bottom tab bar, the header's links hidden, nothing scrolling sideways, header and tab bar targets at least 44px; the tab bar and phone search work; the player's panel is a sheet under the video |
| 33 | Refresh: `refresh` and `refresh.sh`, searches recorded in `lookups` | done | See below. e2e: with Hebrew metadata and English subtitles added to the config, `refresh.sh` adds Hebrew title, series, episode and bio texts and English subtitles, and the catalog shows the Hebrew titles; with nothing new, and on a second run, no network calls at all; searches that found nothing run again only once aged 31 days; with the quota used up it stops and the next run finishes |

| 34 | Deferred encode: ingest without video encodes | done | See below. e2e: after `ingest.sh` Heat's MKV is in the library as `video.mkv`, served as `video/x-matroska`, with its embedded subtitles extracted, nothing in `raw/` or the trash, and `check` clean |
| 35 | Deferred encode: `encode <video id>`, `queue`, `encode.sh` | done | See below. e2e: the queue follows the order in `state.db`, `encode.sh --limit 1` encodes just the first, a half-written file is thrown away, a swap cut short is finished, the source is deleted (not trashed), the catalog is rebuilt, and an empty queue says so |
| 36 | Deferred encode: the encode queue in the API and UI | done | See below. e2e: `GET`/`PUT /api/encode-queue` (an id that does not wait is a 400; `openkino queue` follows the new order; encoded videos leave it); in Chromium, the queue page's "Top" and a title page's "Encode next" reorder it |
| 37 | Languages: posters per metadata language | done | See below. e2e: after Hebrew is added, `refresh` downloads Heat's Hebrew poster and resizes it; the English one is the poster ingest chose |
| 38 | Languages: every language in the catalog, picked per request | done | See below. e2e: the guest sees Heat as "היט" with the Hebrew overview and poster, Breaking Bad's overview in English (no Hebrew one), the Hebrew episode name and bio; Dana switches to English and sees all in English at once, the guest still Hebrew; search finds Heat by its Hebrew name |
| 40 | Playback details: the audio stopgap (`audio`) | done | See below. e2e `TestAudioStopgap`, `TestAudioStopgapRefresh` |
| 41 | Playback details: technical details (probe → meta → catalog → API → title page) | done | See below. e2e `TestAPITechDetails`, `TestRefreshProbe`; browser test opens the section |
| 42 | Playback details: the player's info drawer | done | Browser test `TestUITechDetailsAndInfoDrawer` |
| 43 | Interface languages: config, profile, API, row arguments | done | See below. e2e `TestAPIUILanguage`; config tests |
| 44 | Interface languages: English and Hebrew messages | done | See below. `lib/i18n.test.js`; `web/messages_test.go` |
| 45 | Interface languages: right to left | done | Browser test `TestUIHebrewInterface` |
| 46 | Admin: the top bar's language menu | done | Browser tests `TestUILanguageSwitch`, `TestUIHebrewInterface` |
| 47 | Admin: the admin page | done | See below. e2e `TestAPIAdmin`, `TestUIAdmin`; diskspace unit tests |
| 39 | Languages: metadata language per profile in the UI | done | See below. Browser test: Heat's heading is Hebrew, laid out right to left; the header switch shows "Heat" at once, and a new page load keeps it |
| 48 | Journeys: Brain `JourneyMaker` (directors, actors, eras) | done | `internal/brain/journey`. Unit: order, groups, thin kinds left out, the same journeys every time |
| 49 | Journeys: `journey_runs`, the API, progress this time through | done | e2e `TestAPIJourneys`, `TestAPIJourneyGroups` |
| 50 | Journeys: the UI (Journeys page, a kind, a journey; navigation and tab bar) | done | Browser test `TestUIJourneys` |
| 53 | Shelves: filmographies and missing cards (`shelves`) | done | See below. e2e `TestShelvesFetch`; unit `TestFilmography` (tmdb), `TestCounts`, `TestPick` (shelf) |
| 54 | Shelves: `ShelfMaker` (directors), stars, unwanted, the API | done | See below. e2e `TestAPIShelves`; unit `TestMake`, `TestStars`, `TestWants` (shelf), `TestUnwanted` (state) |
| 55 | Shelves: the UI (History becomes a top-bar icon) | done | See below. Browser test `TestUIShelves`; `TestUIHistory` clicks the icon |
| 56 | Shelves: IMDb lists | done | See below. e2e `TestShelvesLists`; unit `TestRated` (imdb), `TestMakeLists`, `TestMakeListShelves` (shelf) |
| 57 | Shelves: producers, franchises, series seasons | partly done | Producers done (unit `TestProducers`); franchises and series seasons wait for feedback |
| 58 | Shelves: actors | done | Asked: "an easy way to go from an actor to their shelf and back"; actors had no shelves yet. An actor with 3 library films billed in the top three gets a shelf of their lead roles (`shelf.Lead`, `MinLead`); `shelves` fetches their filmographies (cast billing was already kept). Tabs in a fixed order: directors, lists, producers, actors. The person page and a person's shelf already linked each other. Unit `TestActors`; e2e `TestAPIShelves` (Pacino's shelf, Ocean's Thirteen billed seventh left out), `TestLinks` (Pacino's page to his shelf and back) |
| 59 | Ratings: per profile, 1 to 10, movies, series and episodes; Browse's filter and sort | done | `ratings` in `state.db` (migration 0016; `state.Ratings`); `PUT`/`DELETE /api/ratings/{id}` (a title or an episode id, else 404; the guest's accepted, not kept); `my_rating` in titles, episodes, videos and history (`rate_id` says what a video or a history row rates); `GET /api/titles?rating=none|N&sort=-rating`. UI: `Rate.svelte` (ten stars; compact "★ 8" for episode and History rows), the movie and series pages, the player's end ("How was it?"), Browse's "My rating". e2e `TestAPIRatings`, browser `TestUIRatings`; unit `TestRatings` (state) |
| 60 | Trivia: facts from Wikidata, background from Wikipedia | done | `provider.TriviaProvider` (`trivia` capability, `wikidata` by default) in `internal/provider/wikidata/trivia.go`: one SPARQL query per language, then Wikipedia's TextExtracts; sections left out per language (English, Hebrew; other languages keep the lead); retries a busy service twice. `openkino trivia [ids]` (run by `ingest.sh` after `shelves`) and a `trivia` step in `refresh`, recorded in `lookups` (kind `trivia`, state migration 0017). `meta.json` `trivia` per language; catalog migration 0007 `title_trivia` (JSON per language, read per title). `GET /api/titles/{id}/trivia`; `Trivia.svelte` on the movie and series pages. Fixtures: real answers for Heat and Breaking Bad in English and Hebrew, trimmed. Unit `TestTrivia*`, `TestClip` (wikidata), `TestTrivia` (catalog); e2e `TestTrivia` |
| 61 | Watch later: per profile, home row, own section, bookmarks on cards | done | `watch_later` in `state.db` (migration 0018; `state.WatchLater`). `GET /api/later`, `PUT`/`DELETE /api/later/{id}` (a movie or a series, else 404; the guest's accepted, not kept); `later` in title summaries, `later` on home (up to 24). `putProgress` (on crossing 90%) and `putWatched` take a title off once all its videos are watched (`watchedOff`). UI: `LaterButton.svelte` (a button on the movie and series pages; a bookmark over every `TitleCard`, off on the lists' own rows), `RemoveButton.svelte` (the ✕, now shared with Continue watching), `Later.svelte` at `/later`, a section after Home ("Later" in the phone's tab bar, now seven tabs), home's row after Continue watching; `later.svelte.js` keeps every mark of a title on a page in step and refreshes home's row. Unit `TestWatchLater` (state); e2e `TestAPIWatchLater`, browser `TestUILater`. The fixture library has one episode, so a series part way through staying on the list is not tested end to end |
| fix | Right-to-left subtitles: punctuation at the wrong end | done | Many Hebrew files are written for left-to-right players (`?מה קרה`). `subconv.FixRTL` (run by `Convert`) spots such a file (more right-to-left lines start with `.,!?:…` than end with it) and swaps each right-to-left line's leading and trailing punctuation and dashes; correct files and left-to-right lines are untouched. The player does the same in `vtt.js` for files converted before, so the library needs no re-run. The overlay gives each line its own direction from most of its letters, instead of `unicode-bidi: plaintext` (first letter), so a Hebrew line starting with an English word or a number ends on the left. Unit `TestFixRTL`, `TestIsRTL`, `TestConvertFixesRTL`; ui `swapEdges`, `parse fixes reversed…`; e2e `TestUIPlayer` checks the full stop lands at the left. Arrows seen on screen (`<--`) were not reproduced: the converter keeps text as is, and a `-->` in a right-to-left line shows mirrored; waiting for an example |
| fix | A person's shelf says who they are | done | `GET /api/shelves/{id}` carries `person` for a director's or producer's shelf: the bio (in the profile's metadata language, as on the person page) and how many library titles they have in each role. The shelf page shows "About" them under the count: their roles, the shelf's own first ("Producer of 11 titles here · Director of 1 title here"), the bio folded after five lines ("Read more"), and "All about" them. e2e `TestAPIShelves` and `TestUIShelves` check Mann's bio and roles |
| 62 | Bios from Wikipedia | done | TMDB has almost no bios outside English (a real library: 68 Hebrew bios for 16,255 people); a sample of it found a Hebrew Wikipedia article for about a quarter of directors and producers and half of lead actors. `provider.BioProvider` (capability `bios`, `wikidata` by default; `BioChain` asks each provider for the people the ones before had none of). `wikidata.Bios`: one SPARQL query per 100 people finds their articles by IMDb id, Wikipedia's TextExtracts gives 20 leads per request (`exintro`, through redirects), each cut at 3,000 characters. `openkino bios` (`ingest.Env.Bios`) fills only missing bios, 500 people at a time, saving `bio` and `bio_source` in `people/<nm>/meta.json`; its searches are lookups of their own kind (`bio-article`, state migration 0019), so TMDB's past searches do not hold it back; `ingest.sh` and `refresh.sh` run it before `build`. `person_bios.source` (catalog migration 0008); `bio_source` in `GET /api/people/{id}` and a person's shelf; "From Wikipedia…" links the article under the bio on the person page and in a shelf's About box. Nothing is translated, names untouched. Unit `TestBios`, `TestBiosBatches`, `TestBiosQuery`; e2e `TestBios` (recorded Wikidata and Hebrew Wikipedia answers) |
| fix | Trivia: one Wikidata query per title, quiet log, waits as asked | done | A real ingest's trivia step took 5-75 s a query, twice per title (once per language), hit Wikidata's 429s and filled the log with whole SPARQL queries as warnings. Now one query asks for every missing language: names come from `rdfs:label` in the languages (and `mul`, `en`) instead of the label service, budget and box office kept outside the label lookup (with no item, it matched every label in Wikidata). Measured on a few titles: about 0.5 s instead of 6-20 s. A 429 or 503 is retried after its `Retry-After` (at most 5 min), else 10 s then 20 s; the curated lists and bios use the same retry. Outbound log lines show the query unescaped and each value cut at 120 characters; slowness alone is no longer a warning (failures still are). `trivia` prints progress every 10 s. `TriviaProvider.Trivia` takes the languages and answers by language. Unit tests adapted, `TestRetryAfter`; logx `TestTransport` checks a long query is cut; e2e recordings re-recorded (`trivia-heat.json`, `trivia-breaking-bad.json`, the latter trimmed to 8 awards) |
| fix | Trivia progress counts only titles to look up | done | On a real ingest the estimate averaged over titles that already had trivia (skipped instantly), so it said "0s left" and then grew. Now `trivia` first says how many titles need a lookup, then reports lookups done of those, with the time left from the lookups' pace ("under a minute", "7m", "1h20m"). A Wikidata retry logs its wait, so a 429/502 warning is followed by what happens next. `TestTimeLeft`; e2e `TestTrivia` checks the lines |
| fix | Trivia from Wikidata's API, 50 titles at a time | done | A real run still hit the query service's limit (each client gets 60 s of server time per 60 s; a title with many awards costs seconds, up to a minute uncached), stalling on 429s. Trivia now uses Wikidata's API (`api_url`, default `https://www.wikidata.org`), which has no such budget: per 50 titles one search (`haswbstatement:P345=tt…\|…`, 50 ids fit), one `wbgetentities` for claims and article links, `wbgetentities` labels for what the facts name (50 a request), currencies' ISO codes once per run; then the Wikipedia articles as before. Recorded: Heat and Breaking Bad in en and he, 4 API requests, 3.8 s with their 4 articles. `TriviaProvider.Trivia` takes many IMDb ids; `TriviaChain` asks later providers about the titles earlier ones did not know; `refresh` and `trivia` share the batched lookup. Unit tests on a fake API (`TestTriviaBatches`: 120 titles in 9 requests); e2e recordings `trivia-search`, `trivia-films`, `trivia-names`, `trivia-currencies` (trimmed to the read properties; Breaking Bad to 8 awards). Bios and curated lists still use the query service (few, light queries) |
| fix | The tab title follows every page | done | Only the title, person, company and player pages set `document.title`, and nothing reset it, so moving home (or to any section) kept the last name. `web/src/lib/pagetitle.svelte.js`: each route has its own name (the same message as its heading); pages that load a name (title, person, company, shelf, journey, journey kind, browse's heading, search, player) call `nameThisPage`, which holds only while the address stays; App sets the title on every move and language change. e2e `TestUITabTitle` clicks through profiles, home, a title, a person, the logo, sections, browser Back and Browse |
| 63 | On-screen keyboard: a floating keyboard for every text field | done | Asked: "virtual floating keyboard everywhere we can type"; chosen: a button in every field plus a per-profile "When I type" (look drawer), a layout per interface language with a globe key, a number pad for number fields, draggable and hidden on touch screens. `profiles.keyboard` (migration 0020), `PUT /api/profiles/{id}/keyboard`. `web/src/lib/keyboard.js` (layouts, edits; pure), `osk.svelte.js` (state and the `use:typing` action, which adds the button after the field), `components/Keyboard.svelte`. Keys prevent `pointerdown`, so the field keeps focus and caret; typing sets the value and fires `input`, so `bind:value` and the fields' handlers follow; Enter fires `change` on a number field, else sends the form. The drag divides by the page's zoom (tested at Large). Its place is per browser (`openkino.device.keyboard-pos`). `web/TestTextFieldsHaveKeyboard` fails for a new text field without `use:typing`; `TestKeyboardLayouts` wants a layout for each shipped interface language. Seen on the way, not fixed: on a touch phone at the Large size the top bar's tools overflow by 16px (the phone tests emulate no touch, so they miss it) |
| fix | The on-screen keyboard spans the screen | done | Asked for a keyboard "that takes almost all the width of the screen". The letters now run from 16px to 16px of the window's edges (zoomed with the page), keys stretched (wide keys 1.5, space 6), 56px tall; they drag only up and down. The number pad stays small. A place kept from before is brought back inside the window on opening. e2e `TestUIKeyboard` checks the width and a vertical drag at the large size |
| fix | The top bar always on screen | done | Asked: "keep the top bar always, both when we watch movies and when we scroll down". The header is `position: sticky` (z-index 30, the page's background at 88% with a blur) and is drawn on the player too (the phone's tab bar still is not). It writes its height to `--top-bar` on the root (a `ResizeObserver`): the player is fixed from there to the window's bottom, People's sticky letters stop under it, and a jump to a letter leaves room for both. Full screen still covers it (the browser's `:fullscreen` style puts the player at the screen's edges). Subtitles stay 5vh, so on the player with the bar they are a little larger than 5% of the picture. e2e `TestUITopBar` (scrolled, the player, full screen, a phone); `TestUISize` and the People jump now measure below the bar |
| fix | Only the first row stays | done | Asked: "the top bar shouldn't contain Home, Watch later etc, just the above line". The section tabs left `<header>` for a `nav.sections` after it (a sticky element sticks only inside its parent): the sticky bar is the one row (padding 12px top and bottom), the tabs scroll away with the page and are not drawn on the player (`Header tabs={!bare}`). e2e selectors `header nav` became `nav.sections`; `TestUITopBar` checks the bar has no section links, the tabs sit under it and scroll away, and the player has none |
| fix | UI zoom: five presets, then smaller and bigger | done | Asked: "3 sizes aren't enough - 5 presets but also + and - to zoom in and out without end". Chosen (open to change): presets 80, 90, 100, 125, 150%; − and + move 10% to the next multiple of 10; bounded 30-400% (`state.ZoomMin`/`ZoomMax`, checked against `themes.js` by `web/TestThemes`), past which the page is no use. state.db migration 0021 replaces `profiles.ui_size` with `ui_zoom` (small → 90, large → 125; `TestUIZoomMigration`); `PUT /api/profiles/{id}/zoom` `{"percent": n}` replaces `/ui-size`. `App.svelte` sets `--z` on the root, `app.css` zooms by it (at most 1.1 under 480px, as Large was). The drawer applies a zoom at once and sends the saves one after another, keeping only the latest answer: quick clicks each take a step and the server keeps the last (the first version lost steps). `TestUISize` covers presets, steps, both ends, the saved value, a drag, the player and a phone; it also waits for a row to scroll before dragging it (a flake seen once in five runs) |
| 64 | Copy to a USB drive | done | Asked: "someone wants some movies on their USB: connect it to the box, click download on the movie page, choose a folder; it puts the movie and the working subtitle (or all of them if we aren't sure), no posters or metadata". A copy, not a move. Chosen: only drives plugged in (`drives.roots`, default `/run/media` and `/media`, checked absolute and not `/`); subtitles as SRT, the confirmed one per language with its sync map applied, else every version numbered; per movie, series, season or episode (`Series (Year)/Season 01/…`); in the background with progress, stop, and room checked first. Tools: `drives` (mounts under the roots from `diskspace.Mounts`, folders, `Resolve` refuses `..`, links out and relative paths, writable by `access(W_OK)`), `filecopy` (to `name.part`, fsync, rename, the folder synced; never overwrites; the part removed on an error or a stop). `subconv.WriteSRT` (BOM, CRLF, entities unescaped). `drivecopy`: `Plan`, `Fits` (FAT32's 4 GiB, room plus 1 MiB), `Run` (a video there at the same size is kept, a different one is an error; a subtitle there is kept), `Clean` (FAT-safe names, 120 runes). API in `internal/api/drives.go`: the queue in memory, one copy at a time in the server's context, the last 20 finished kept. UI: `CopyButton`, `CopyDialog` ("Copy here" waits for the folder it shows), `CopyList`, `CopyStatus` (top bar), the queue page's third tab; `copies.svelte.js` polls each second while a copy is on its way. A drive on the library's own device (a desktop mounts the library's disk under `/run/media` too) is left off the list (`drives.SameDevice`). Not tested end to end: stopping a running copy (the fixture files copy in milliseconds; `drivecopy.TestRunCancelled` covers it) and a real FAT32 drive (`TestFits`) |
| fix | Copy to USB: from the player, a folder per title, names' language, subtitles picked | done | Asked: "accessible when watching; create a folder and put the movie and subs there; ask for the preferred language for the file and folder names (a default, but switchable); ask which subtitles to export (by default only the default checked); if only one sub is checked, name it exactly like the movie so players choose it automatically". `GET /api/copies/preview` gives the dialog the names per metadata language (`library.localized`, different ones only) and the subtitles with the one the player shows ticked (its language: the player's, else the browser's `subs.<title>`/`subs` pref, else the config's default). `POST /api/copies` takes `name_lang`, `files` (a movie or an episode) or `languages` (a series or a season, `perLanguage`), replacing the old rule (the chosen one per language, else all). `drivecopy.Video` lost `Chosen`: its `Subs` are what to copy; `Plan` names one subtitle as the video. A movie now goes in `Title (Year)/`. The player's copy button pauses the video and ignores the player's keys while the dialog is open; the dialog sits outside the player's fading controls. On a phone under 480px the copies button shows only while a copy runs or failed, in History's place: with the language menu the bar was 27px too wide. The dialog's heading isolates the title (U+2068/U+2069) so a Hebrew name stays whole in an English sentence. The copy tests have their own library with Hebrew metadata (`usbEnv`) |
| fix | No text cursor in texts one cannot edit | done | Seen: a blinking text cursor in the subtitles (and other texts) after a click. Nothing in the UI is editable but its fields: it is the browser's caret browsing (F7), reproduced by screenshots with the mode on. `caret-color` is now transparent everywhere but in `input` and `textarea` (`app.css`), and the subtitles over the video cannot be selected. Browser test `TestUICaret` sweeps the main pages, the player and its panel. |
| fix | UX pass: words and details | done | Asked: "the interface is useful but feels like a machine wrote it; tune the UX, nothing fundamental". Every screen was looked at with a real library, in both languages. Words rewritten in English and Hebrew (no "כותרים"; "Encode next" said "encode later" in Hebrew); days and lengths as one says them (`day`, `greeting` in `format.js`); reasons said once; thousands marked; one `Empty` component for empty pages; posters fade in, "Loading…" only after 350 ms. Glitches fixed: names in Latin letters flew to the far left on Hebrew pages (`text-align: match-parent`), a season's tab read "10/6" for season 1, 0 of 6, facts lines were scrambled right to left (`meta` isolates its parts). Unit tests and `TestUIHebrewInterface` cover them. |
| fix | No leading zero in season and episode numbers | done | Asked: "why the leading zero?". The encode queue, the subtitles queue (English) and the copies list still said `S01E04`; they now say "S1 E4" in the interface's language (`spokenName` in `words.js`). File names on a drive, library folders and ids keep the zeros: they make files sort. |
| 65 | Brain: `Programmer` (simple mode's editor) | done | `internal/brain/programme`: about 70 written themes in English and Hebrew, an editor's picks for the story themes (`picks.go`), rules that fill and space them. Read against a real library, which shaped it: plot words alone misfile films (hence the picks), and the best films all came in the first weeks (hence at most four famous ones a row). About a fifth of that library has no rating in what Shelves fetched; those get one place a row |
| 66 | `openkino programme`, `programme.sh` | done | Rows in `state.db` (`0022_programme.sql`); `ingest.sh` plans at its end. A managed script a newer openkino adds is now made by any command, as older ones are brought up to date. `Plays` moved from `api` to `ingest`, which needs it too. |
| 67 | API for simple mode | done | `GET /api/simple`, `PUT`/`DELETE /api/not-for-us/{id}`, `PUT /api/profiles/{id}/mode` (`0023_simple_mode.sql`). The first programme is planned by the server, so an upgrade needs no command |
| 68 | Simple mode's screens | done | `SimpleHome`, `SimpleTitle`, the mode button, a top bar with search, the mode button and the profile. Every profile, existing ones too, opens in simple mode after the upgrade. The e2e helper `as` picks a profile in advanced mode, `asIs` as it is |
| fix | "Already watched" in simple mode | done | On the title page, for a movie or a whole series (`PUT /api/watched/{id}` takes a series' id); what the profile watched leaves its rows at once |
| fix | The language and look menus in simple mode | done | In its top bar too; on a narrow phone the mode button is an icon, on home only |
| fix | No "Just arrived" in simple mode | done | It was in the first version of the design; using it showed it does not belong there |
| fix | Shelves: export the missing films as text | done | "Export as .txt" on the shopping list and on a shelf: the missing films' English names with their years, one per line ("Heat (1995)"; `GET /api/shelves/missing.txt?lang=&shelf=`); series and unwanted titles left out. Where a card has no English text, the name falls back to the metadata languages' order |
| fix | Shelves: a missing film's details over the page, its copy button; Browse's pages from the top | done | Asked: the details opened at the bottom of the shelf ("very confusing"); a copy button on hovering a missing film; Next/Previous in Browse kept the scroll at the bottom (only the query changes, so the router kept it). The details are a dialog now; Browse scrolls to the top on a page change and page 1 has no `?page=1`. e2e `TestUIBrowsePages` (page_size=1 through a patched fetch) |
| fix | Shelves: copy the missing films' names | done | Beside Export, "Copy <language> names", a button per metadata language (`MissingNames.svelte`), from the same text |

**Phases 0-4 complete; phase 4 reviewed 2026-11-23.** Phase 12 (Journeys) tasks 48-50 are done; 51 (franchises, topics) and 52 (box sets) wait for feedback on the first version. Phase 13 (Shelves) tasks 53-56, producers and actors (58) are done; franchises and series seasons (57) wait for feedback. Phase 15 (Watch later, task 61) is done and waits for review. Phase 16 (Bios from Wikipedia, task 62) is done and waits for review. Phases 5 (Refresh), 6 (Deferred encode), 7 (Languages), 8 (Playback details), 9 (Interface languages) and 10 (Admin) are waiting for review.

### Task 33: refresh

- `openkino refresh [title id | folder name…] [--dry-run]` and `refresh.sh` (refresh, then build;
  written and kept up to date by `init`, like `ingest.sh`). It only reads library titles and fills
  in what the config asks for and they lack: texts (`meta.json` `text`) of movies, series and
  episodes and people's bios in each metadata language, and subtitles in each subtitle language
  with no candidate (the same search, download and ranking as "find more").
- What counts as there: a language key in `text`, a non-empty bio, any candidate in the language.
  Genres, names and pictures are not looked up again.
- `state.db` migration 0003: `lookups` (item, kind, language → found, at). Ingest's `meta` and
  `subs fetch`, "find more" and refresh record every search; a search with a language queued for
  lack of quota is not recorded, so it is not taken for "found nothing". Refresh skips a language
  searched within 30 days (`ingest.LookupWait`); "find more" in the UI always searches.
- Quota used up, provider unreachable or not set up: that kind of lookup stops for the run, with
  one line saying how many items are left; the others go on.
- One TMDB call per title, episode or person that lacks a language (translations come with the
  details), never one per language.
- Titles placed before this task have no lookups recorded, so the first refresh searches once
  what they lack (e.g. Black Creek's Hebrew subtitles), then waits 30 days.

### Tasks 34-35: deferred encode

- The job's `encode` step extracts the source's text subtitles and, when the video is already
  AV1, remuxes or converts the audio as before. A video that needs encoding (`ingest.Deferred`:
  probe rejected the video stream) is left alone: `place` moves the source itself into the library
  as `video.<its extension>` (`meta.json` `video.file`; `meta.VideoExts` lists what is allowed).
- A library video waits for its encode when `meta.json` says its video is not 10-bit AV1
  (`ingest.Waiting`). `check` does not count it as a problem; `jobs` adds one line pointing to
  `openkino queue`, which lists the queue (order from `state.db` `encode_queue`, migration 0004,
  then oldest first) with an estimate from the last encode's speed (`work/.encode/speed.json`).
- `openkino encode <video id…>` encodes library videos: one at a time (lock in `work/.encode/`),
  free space checked, written to `.video.encoding.mp4` next to the source, verified (meets the
  media spec, lasts as long within 2 s or 0.5%), renamed to `video.mp4`, `meta.json` updated, then
  the source deleted outright. A `video.mp4` verified but not yet in `meta.json` (a crash mid-swap)
  is kept and the swap finished; a half-written file is thrown away. Progress goes to
  `work/.encode/progress.json`, and the live line as for the job encode.
- `encode.sh` (written by `init`): before each video it reads `queue --ids` again, so a new order
  in the UI counts; `build` after each; `--limit N`, `--hours H`; a video that fails is skipped for
  the rest of the run and the script exits 1 at the end.
- The server serves a waiting video with its own content type (`video/x-matroska`, …); the
  browser plays it or shows its error.

### After phase 10: a Series page (2026-11-30)

- Series in the navigation between Browse and Journeys (and the phone tab bar, now six tabs),
  taking back the 2026-11-24 decision that left it out.
- `GET /api/series`: every series with its seasons and episodes in the library, episodes
  watched, status (not started, watching, finished), the next episode (`nextEpisode`, as the
  series page's "Play") and the latest activity; watching first, latest first, then most
  recently added.
- `/series`: "Your series" (watching), each poster opening the series page at the next
  episode's season and a ▶ "S2 E5" button that plays it (posters still never play). Then all
  series as posters with their size and, once started, a bar and "3 of 12 watched". Filters
  (all, not started, watching, finished) and sort (recently added, name, year) are links, in the
  URL. English and Hebrew.
- A layout trap found on the way: the app's global `.bar` (the progress bar, 4 px and clipped)
  hid a row of filter links that a page had also called `bar`.
- Tests: e2e `TestSeriesPage` (the API through not started, part way and finished; the header
  link, the next-episode button, the filters; the phone's tab).
- With six sections the top bar wraps at the Large size, and the icons wrapped one by one: the
  theme drawer, which opens towards the start of the line from its button, went off the screen
  (`TestUISize` caught it). The search box now gives way first, and the icons wrap together and
  keep to the end of their line.

### After phase 13: list mosaics; names that fit (2026-12-02)

- The blurred cover with a big sign read as a placeholder. A list's cover is now a mosaic: the
  API gives a list card 9 posters spread evenly over all its films, owned and missing (a card's
  poster), unwanted left out; the UI tiles them 3 × 3 (2 × 2 with 4 to 8) with the list's sign in
  a small badge. Under 4 posters, the sign-and-name cover stays.
- Names were cut with an ellipsis on narrow cards (a phone at the Large size: "Clint East…"):
  journey card names (and the Journeys page's continue strip) wrap to two lines; a shelf's brass
  nameplate sizes its text to the card and wraps to three.
- Tests: e2e `TestShelvesLists` checks a list's cover includes a missing film's poster.

### After phase 13: list covers and what a list is (2026-12-02)

- A list shelf showed its first owned poster as its picture, so "The Criterion Collection" looked
  like a shelf of *Thief*. A list now wears its own cover (`ListCover`): a sign by family (Oscar
  statuette, Cannes palm, festival laurels, Criterion disc, the Registry's columns, an hourglass
  for decades, a clapperboard for genres, a star for IMDb's tops) and its name, over a dark blur
  of its posters; sized to the card, so it reads on a phone at the Large size too.
- A list's page has "About this list": what it is and how openkino made it (en and he), the
  Wikidata note for curated lists, and its sources (`web/src/lib/lists.js`: Wikipedia, the official
  site, Wikidata; IMDb's chart or the same search for the rated lists), opened in a new tab.
- Fixed a bug from the decade lists, found on the real library's new genre lists: the weighted
  rating's mean divided every title's ratings by the count of the kept ones (a decade's, a
  genre's), far above 10, so the fewer the votes the higher a film ranked ("Best of Crime" opened
  with films of 5,000 votes). The mean is now of every title. List files record `rules`
  (`shelf.ListRules`, now 2); lists made by older rules are made again at the next `shelves`, so
  the real library's wrong lists fix themselves with no command.
- Tests: unit `TestNarrowListWeighsVotes` (fails on the old mean), i18n about texts and sources;
  e2e `TestShelvesLists` checks the covers (no plain poster), the about box and its links, and that
  a list of older rules is made again.

### After phase 13: more lists (2026-12-02)

- Shelves had IMDb's Top 250, Top 100 series and the decades. Now also, from the same datasets,
  the best 50 of 15 genres ("Best of Horror", worded by genre id in both languages) and the Top 50
  miniseries; and curated lists from Wikidata: Oscar Best Picture (winners and nominees), Best
  International Feature, Best Animated Feature, the Palme d'Or, the Golden Lion, the Golden Bear,
  the Criterion Collection and the National Film Registry.
- A new capability `curated` (`CuratedProvider`, the `wikidata` provider, default; `base_url`
  setting for tests). One SPARQL query per list; a busy service is asked again twice after a pause;
  a list that still fails is left out, and its old file kept. The IMDb ratings give each curated
  title its name, year and votes; titles under 5,000 votes are left out.
- `shelves` fetches the curated lists when theirs are a month old, or missing (so an upgrade brings
  them at the next run, which also downloads IMDb's ratings once for the join).
- A list over 250 titles (Criterion, the Registry, the nominees) keeps on its shelf the owned
  titles and the 40 most voted others, so it can be completed; the IMDb lists stay whole.
- `catalog.db` migration 0006: `lists.genre`. List files gain `genre` and `curated`.
- Checked live: Best Picture 98 films, nominees 605, International 71, Animated 25, Palme d'Or
  84, Golden Lion 68, Golden Bear 90, Criterion 1,250, Registry 851 (before the 5,000-vote cut).
  Golden Globes and BAFTA were left out (a third of their winners missing on Wikidata).
- Tests: unit `TestCurated`, `TestCuratedFails` (wikidata), `TestMakeGenreAndMiniseriesLists`,
  `TestMakeCurated`, `TestLongListShelf`; i18n list wording; e2e `TestShelvesLists` with recorded
  Wikidata answers (trimmed to the fixtures' titles) and genres in the IMDb fixture.

### After phase 13: the Journeys page (2026-12-02)

- The page was three plain tiles under a title. Now: a road drawn from a Start pin to a Finish flag
  as the page opens (its dashes then keep moving); "Tonight's journey", a big card over a blur of
  its posters with the person's photo in its film frame, the first posters fanned, Start (makes it
  the profile's and plays the first title) and "See the whole journey"; the continue strip; then a
  wide band per kind with its sign (clapperboard, star, hourglass), name, count, its three biggest
  journeys by name and a tilted film strip of eight posters that runs on hover.
- API: `GET /api/journeys` adds `pick` (a card: not started, three titles or more, a director's or
  actor's with a photo first; chosen by the profile's home seed, so it holds until a shuffle) and,
  per kind, `examples` (its three biggest journeys: id, kind, label, args) and up to 8 posters
  (the first poster of each of its biggest journeys, no title twice).
- Fixed: the ✕ on Continue watching showed "{title}" in its tooltip (a plain string where the
  message needed its argument). The i18n test now fails on any placeholder left in a message.
- Tests: e2e `TestAPIJourneys` (pick stable, not a started one; examples; posters),
  `TestUIJourneys`, `TestUIJourneyPortraits` (the strip is wide, the pick's frame tall),
  `TestUIJourneyPick` (Start makes it the profile's and plays); unit i18n placeholders.

### After phase 13: a visual pass (2026-12-02)

- Asked for: more space (screens showed too much at once), bigger and livelier top-bar buttons,
  more response to the mouse and to clicks, a logo, a more professional look.
- The logo (`Logo.svelte`, also the favicon): a rounded film frame with a play sign, in the
  theme's accent, before "openkino" ("open" in the text colour, "kino" in the accent). The top bar
  has two tiers on a computer: brand, search (starts narrow and grows into free room, wider on
  focus) and the tools in three groups split by thin rules, then the six sections as 48px tabs with
  icons (`lib/sections.js`, shared with the phone's tab bar), the current one tinted. At the Large
  size the old single bar wrapped into a jumble; the tiers keep it in order.
- Shared tokens in `app.css`: `--accent-soft`, shadows, `--section-gap` (64px between home rows,
  36px on a phone), motion (`--ease`, `--dur-fast` 120ms, `--dur` 200ms; zero with reduced
  motion). Buttons, pills, selects, icons and tabs answer hover (lift, tint) and press (scale
  down); posters lift with an accent ring; row headings that are links get a chevron that moves;
  pages fade in (the animation is not held after it runs: a transform left on would anchor fixed
  parts to the page). Wider gutters (56px), posters 184px (176) with 24px gaps, grid gaps 36/24.
- `Busy.svelte`: a 3px accent bar along the top while any API call is in flight for more than
  150ms (`api.js` counts them; saves on the way out are left aside).
- Checked by screenshots of a real library at the Large size in Hebrew, desktop and phone.

### After phase 13: a peek is not a start (2026-12-02)

- Continue watching kept growing: every video opened, even for a few seconds to check the picture
  or the subtitles, landed there (on a real profile, 6 of its 10 were stopped between 0:32 and
  3:22). `state.db` now keeps `played_ms` per video (migration 0015; older rows take their position
  as played): the player adds up the time it really played, seeks left out, and sends it with each
  save. `state.Progress.Started`: watched, or played for five minutes or a tenth of the video,
  whichever is less (2:12 of a 22-minute episode). The API hides what is not started everywhere it
  shows progress (Continue watching, in-progress lists, a series being watched, resume points,
  history, suggestions); it is kept, so peeks add up. A client that does not send `played_ms`
  counts the position as played, as before.
- `DELETE /api/progress/{videoId}` takes a video off Continue watching (position and time played
  forgotten, watched kept); home's continue cards have a ✕ for it, shown on hover.
- Tests: unit `TestStarted`, `TestProgressAndHistory` (played, `ClearPosition`); e2e
  `TestAPIPeekIsNotAStart`.

### After phase 13: Back and only what plays (2026-12-02)

- The player's Back was a link to the title, so it pushed a new entry: the browser's Back then
  led into the player again. The router numbers the entries it pushes; the app's Back goes back in
  the browser's history when an app page is behind, else replaces itself with the title. Each
  entry keeps where its page was scrolled, and going back (either Back) scrolls there again once
  the page has loaded. The player's "next episode" replaces itself, so Back leaves the player.
- Every page but home has a big Back at the start of the top bar (mirrored right to left; an
  arrow alone on a phone, where the queues icon gives way): the browser's own is small and does
  not follow right to left. With no app page behind, it goes to the page above (a journey to its
  kind, a shelf to the shelves, else home).
- A toggle in the top bar (a play sign), saved per profile (`show`: `playable` or all): only what
  a browser plays now. Lists, rows, search, people, companies, genres and journeys leave out a
  title none of whose videos play: HEVC, MPEG-4 Part 2 and the like, AVI and other containers
  browsers do not open, or a first audio track in AC-3, DTS or TrueHD (the stopgap and the encode
  fix it). Continue watching leaves out a started video that does not play (first missed: a
  started HEVC series still showed there). A hidden title still opens by its id (a link, the
  history page). Shelves stay as they are:
  they show what the house has. HEVC counts as not playing: some browsers play it, many do not.
- Tests: unit `TestPlays`; e2e `TestPlayableOnly` (API and the toggle), `TestUIBack`.

### After phase 13: everything links (2026-12-01)

- A title's page and a person's page have a row "Journeys and shelves": the journeys and shelves
  the title is on (`GET /api/titles/{id}/links`), or the person's (`GET /api/people/{id}/links`).
  Each card says Journey or Shelf: a director's journey and shelf have the same name and picture.
- A person's journey and shelf link to the person ("All about …") and show the person's row,
  without themselves. A journey and a shelf of one person share an id (`director-nm…`), so the
  row leaves out a journey and a shelf apart.
- Tests: e2e `TestLinks` (both endpoints; title › shelf › journey › person in the browser).
- A director's journey and shelf both showed the photo and looked the same. A journey's picture is
  now a strip of film (sprocket holes, a route badge, a progress line once started); a shelf's
  stands on a wooden ledge with a fill gauge (gold when gold) and a books badge
  (`components/Frame.svelte`), on the cards and on their pages.
- One row of both on a title page mixed two things. A title's journeys are now a panel beside
  it, above Up next on a movie and beside the top of a series ("On these journeys": a small film
  strip, the name, "Title 2 of 3", the profile's place); its shelves are a row above the cast.
  The person page keeps the one row.
- The person page then got its own: their journeys and shelves sit under the name as wide tiles
  with posters (`PersonPaths.svelte`): a journey starts or continues from there, a shelf shows its
  stars and what is missing. The wooden ledge became a display case (velvet, brass rim, glass,
  a brass nameplate with the name and stars on the card; glowing when complete, gilded when gold).
- The journey page's list became a road (`Road.svelte`, an SVG drawn from the page's width): it
  winds from Start to Finish, each title a checkpoint with its card outside the road; seen ones are
  checked and the road up to the last one is painted (drawn in as the page opens), the next one
  pulses, and Finish is gilded when the journey is done. Right to left mirrors it.
- Noticed: "Mark as watched" keeps the saved position, so a film opened part way and then marked
  watched still counts as watching again, and a journey does not count it. Not changed.

### After phase 13: shelves says how it goes (2026-11-30)

- The first `shelves` on a real library (487 people, some 2,000 cards) ran for half an hour
  printing nothing: it only had its summary at the end. It now writes progress to stderr, at
  most every 10 seconds: filmographies checked and fetched, the lists' download and how many were
  made, cards made of how many with about how long is left. `ingest.sh` shows it as it runs.
- The missing count is made after the cards, which link a film's TMDB and IMDb ids, so a film on
  a director's shelf and a list counts once.

### After phase 13: films on several CDs are joined (2026-11-30)

- Two films came as `… CD1` and `… CD2` files: CD1 was placed as the whole film (half of it), and
  CD2 waited as a duplicate of it.
- `scan` now joins parts first (`internal/ingest/join.go`): a marker `CD`, `Disc`, `Disk` or `DVD`
  with a digit, between separators (`Movie - 1977 CD2`, `Movie.2001.CD1.XviD-GRP`, `Movie [CD1]`),
  groups files by the name without it, anywhere in `raw/`. Parts 1 to N each once are joined by
  `encode.Encoder.Concat` (ffmpeg's concat demuxer, `-c copy`, into Matroska) beside the first,
  checked (same video codec and size and audio codecs before; the length within 2 s or 1% after),
  then the parts and any job made of them go to the trash. Incomplete parts get no job.
- A part whose missing parts are library movies whose source was that part (a `… CD1` file),
  still the file they came as (not encoded), brings them back with `redo` first. So the next
  `ingest.sh` fixes the two half films by itself.
- Tried by hand on the two real pairs (an AVI, an MPEG): the joined lengths match the parts'.
- Tests: unit `TestPartOf`, `TestConcat` (encode); e2e `TestJoinParts`, `TestJoinPartFromLibrary`.
- Not covered: a miniseries' `1of2` stays two episodes; parts already encoded cannot be joined
  (reported).

### After phase 13: upgrading needs no command (2026-11-30)

- Deploying Shelves took `openkino init` (for `ingest.sh` to run `shelves`) and `openkino build`
  (the server refused the older catalog) by hand. Neither is needed any more: every command that
  opens the root brings the managed scripts up to date (`keepScripts`; renamed into place, so a
  running script reads on undisturbed; one edited by hand, without the marker, is left alone), and
  `serve` builds a catalog with an older schema before it serves.
- e2e `TestUpgradeNeedsNothing`.

### Task 57, part: producers (2026-11-30)

- A producer (the job "Producer", not executive) with 3 library films they produced gets a shelf
  (`producer-nm…`), like a director's; someone can have both. Their filmography is fetched when
  the library credits them so.
- `shelves` now asks the ShelfMaker itself which films are missing (the same shelves the server
  makes), so it makes cards only for real shelves: a director who produced one library film gets
  no producer cards.
- Deferred, waiting for feedback on the first version: franchises (with journeys task 51's
  collection data) and series missing seasons; actors (task 58).

### Task 56: IMDb lists (2026-11-30)

- A new capability, `lists`, and provider, `imdb` (`internal/provider/imdb`): IMDb's free datasets
  (`title.ratings`, `title.basics`, gzipped TSV, streamed: `basics` is some 200 MB), the movies
  and series with enough votes, not adult. `lists` defaults to `[imdb]`, so a config needs no edit.
- `shelf.MakeLists`: IMDb Top 250 (25,000 votes), Top 100 series (10,000), the best 25 of each
  decade from the 1930s (5,000), by IMDb's weighted rating (25,000 votes weigh as much as the
  average). `shelves` makes them at most monthly into `lists/<id>.json`; a list the new ratings no
  longer make is removed; a source with nothing (404) means no lists.
- A list with a library title is a shelf (kind `list`), its films best first; cards for what it
  lacks, found on TMDB by IMDb id; one TMDB does not know is recorded in `lookups` (kind `card`,
  state migration 13) and waits 30 days. Missing films are counted once when on two shelves.
- `catalog.db` migration 5: `lists`, `list_titles`. The server words list shelves in the UI
  ("IMDb Top 250", "Best of the 1990s", in Hebrew too).
- e2e: every scenario's IMDb provider points at a server with nothing, so `ingest.sh` (which runs
  `shelves`) makes no lists; `useLists` points it at the fake datasets.

### Task 55: the Shelves UI (2026-11-30)

- Shelves in the navigation (between Journeys and People) and the phone's tab bar; History is
  an icon in the top bar (on a narrow phone it takes the admin icon's place).
- `/shelves` (`?tab=` a kind, `complete`, `missing`): cards with the person's photo (else a poster),
  stars (`Stars.svelte`; gold ones glow), "3 of 4" and how many are missing; the shopping list:
  every missing film by priority, "Completes Michael Mann" or "Michael Mann: 3 missing", its IMDb
  id, and "Copy the list" (the Clipboard API where allowed, else a selected textarea, which works
  on a plain-HTTP LAN address).
- `/shelf/{id}`: the films in order; owned ones as posters (a gold rim when gold), missing ones
  greyed with a "Missing" badge; a missing one opens its details (runtime, rating, IMDb id,
  overview) with "Don't want"; unwanted ones in a fold with "Want again". English and Hebrew.

### Task 54: ShelfMaker, stars, unwanted, the API (2026-11-30)

- `shelf.Rules.Make`: a director's shelf when the library has 2 of their films; items in release
  order, each owned (with its title, gold when every video is AV1 and has subtitles in every
  configured language) or missing (wanted or unwanted). Stars: 1 started, 2 half or more, 3
  complete; gold when complete and every title gold. Order: the fewest missing first, complete
  ones last. `shelf.Wants`: every missing film once, by priority (share of its best shelf owned ×
  log votes of the film × log votes of the shelf), with the shelves it fills, its best first.
- `state.db` migration 12: `unwanted` (title id: the IMDb id, else `tmdb-<n>`), for the whole house.
- The server loads `filmographies` and `outside_titles` with the catalog; shelves are made per
  request (they depend on unwanted). `GET /api/shelves` (`?kind=`, `?stars=complete`), `GET
  /api/shelves/{id}`, `GET /api/shelves/missing`, `PUT`/`DELETE /api/unwanted/{id}`; card
  posters under `/img/missing/{card id}/…`.

### Task 53: filmographies and missing cards (2026-11-30)

- `provider.FilmographyProvider`: TMDB's `/person/{id}/movie_credits`, one entry per film with
  every job (director, producer, not executive producer; actor with billing), votes, rating,
  release date, documentary. Asked through the people chain (a people provider that has it), so
  no new config entry.
- `internal/outside`: `people/<nm>/filmography.json` and `missing/<id>/card.json`, plain JSON
  beside `meta.json` (whose reader refuses unknown fields, so an older openkino would have refused
  people's files).
- `internal/brain/shelf`: the rules so far: a film counts when released and with 500 votes or
  more; a shelf keeps the 40 most voted plus every one owned; directors of 2 library films.
- `openkino shelves` (`--dry-run`, `--json`): filmographies when missing or 90 days old; a card
  (title and text per metadata language, poster resized) for each film a shelf lacks, matched to
  the library by TMDB id, else by the IMDb id the card lookup finds (kept in the filmography).
  `ingest.sh` and `refresh.sh` run it before `build`. `missing/` is made when first needed (not a
  layout folder, so older roots need no `init`).
- `catalog.db` migration 4: `filmographies`, `outside_titles` (every film named, the card's
  details when there is one). The server refuses an older catalog until `build` runs.
- `gc` trashes a card once its film is in the library, or when no shelf wants it.

### After phase 10: a Hebrew title spelt another way (2026-11-30)

- A 1974 Israeli film named in Hebrew, spelt fuller than TMDB has it (an extra א), was asked
  about with only a wrong candidate: the whole title finds nothing, and of its two words only
  the one that matches the wrong film was looked up alone; the other has four letters, under
  the five-letter floor for single words.
- Hebrew and Arabic are written mostly without vowels, so their words are shorter: a word in
  those scripts is looked up alone from four letters. The matcher reads a Hebrew geresh (׳) as
  an apostrophe. The film's original title is then 0.9 alike with the year matching: taken.
- Tests: `TestSearchLoosely` ("short Hebrew word"), `TestMatch` ("Hebrew spelt fuller"),
  `TestSimilarity`.

### After phase 10: a Season 00 folder of a series without specials (2026-11-30)

- A show's episodes came in `Show/Season 00/2.mp4 … 12.mp4`: read as specials S00E02–S00E12 of a
  series that has none (TMDB: four seasons, no season 0), so they would have been placed under
  episodes that do not exist.
- `nameparse.Result.SeasonFromFolder` says the season is the folder's, not the file name's. When
  identify takes a series (by a hint, by itself or from a person) for a file whose season 0 came
  from its folder, and the series has no episodes in season 0, it is season 1; the reason says so.
  The other files of the show that get the person's choice get the same season. `S00E10` in the
  file name keeps season 0; a series TMDB does not know keeps the folder's.
- Tests: `TestSeasonFromFolder` (nameparse); e2e `TestSeasonZeroFolder` (two files, one question,
  both S01; Breaking Bad's `Season 00` stays season 0, as it has specials).

### Tasks 48-50: journeys (2026-11-29)

- **Brain** (`internal/brain/journey`): directors of 3+ titles, the two top-billed actors of 3+,
  a genre with 4+ titles in a decade (grouped by decade), each in release order (no year last),
  with an English label and reason and their parts (`args`) for the interface. Directors, then
  actors, then eras (newest decade first), biggest first. Computed in `indexLibrary`, so they
  follow every `build` and each language view.
- **Progress** ("this time through"): `journey_runs` keeps when a profile pressed Start (or
  Start again). A title counts as seen when its movie, or every episode of its series, was
  watched since, and not part way through a new viewing (watched flags never clear, so a
  re-watch half done must not count). Next is the first unseen after the last seen, else the
  first unseen. Titles watched before the start are marked "watched before". Times are in
  seconds, like `progress`.
- **UI**: Journeys in the header between Browse and People and in the phone tab bar (five tabs).
  `/journeys`: "Continue your journeys" (poster of the next title plays it; the name opens the
  journey) and a tile per kind. `/journeys/<kind>`: groups (eras' decades) or cards (a person's
  photo, else a poster collage), the profile's unfinished ones first. `/journey/<id>`: Start
  (plays the first), Continue: <title>, Start again, Leave; the titles numbered, the next one
  outlined. Breadcrumbs. Play is the player for a movie, the series' page for a series.
  English and Hebrew.
- Deferred: franchises and topics (task 51: TMDB collection and keywords, fetched and
  backfilled), box sets (task 52: the `raw/` folder recorded at `place`).

### After phase 10: a new binary judges waiting jobs again (2026-11-29)

- After the identify changes below were deployed, `ingest.sh` still counted 89 questions: its plan
  (`identify --no-ask`) never touches a job already waiting for a person, so only the asking pass
  tried the new rules, one job at a time, while the count included them all.
- Each job error now records the openkino version that wrote it (`errors[].version`;
  `Job.DecidedBy`). `identify --no-ask` leaves a waiting job alone only when the running version
  left it waiting; any other (a new binary, a job from before the field) judges it again, once.
- Tests: `job` (the version is recorded); e2e `TestWaitingJobTriedByNewBinary` (the same binary
  searches nothing new; a job without a version is tried again, then left alone).

### After phase 10: identify settles series by their episodes (2026-11-29)

- An ingest of a real library asked about many series episodes with an easy answer:
  - Documentary miniseries named `BBC.Some.Title.1of6.XviD…`: `1of6` was no episode marker (so "a
    movie", with "1of6" in the title), and "BBC" led the title. The parser reads `NofM` (`1 of 6`,
    `Part 2 of 3`; N ≤ M, M > 1; not `Extra1of2`) as episode N of the season (from the folder,
    else 1), keeping M in `Result.Of`, and drops a broadcaster before the title (BBC, PBS, ITV,
    NatGeo, National Geographic).
  - `Show.S01.EP01`: `EP` is allowed after the season.
  - A media server's `.nfo` titled with the start of the file name (`Show.S01E01.WEBRip`) was
    taken as written and found nothing; it now gives way to the file's own name (its year still
    counts). A tag right after the marker ("WEBRip") is no episode title.
  - Two series of one name and no year (a remake, a revival). New `Matcher.Confirm`: identify
    looks up the closest five series at the name's season and episode (`Facts`: the episode's
    titles; the season's episode count when the name says "of N"); the only one with the name's
    episode title (similarity ≥ 0.8), else the only one with the count and a close title, is the
    match (confidence 0.9); a candidate without the episode is out. The title counts first: two
    series of one name often both have three episodes. Episode titles too short (one word under
    four letters) or common (Pilot, Part 2) are not compared.
  - An episode title ending in "Web" lost it (a tag): a tag that is also a word ends a title only
    when more of the release name follows.
- Checked read-only against TMDB on that library's waiting jobs: all but a handful identified,
  each folder one show with one file per episode. Still asked: `Extra1of2` bonus programmes, a
  name TMDB does not know, and an episode TMDB files as a special (S00) under another number.
- Tests: nameparse table cases, `TestChannel`; match `TestConfirm`, `TestConfirmCandidates`; e2e
  `TestIdentifyByEpisode` (by episode title, by "2of3", a BBC `1of6` miniseries, all without a
  question; exits 2 with the old binary), with new hand-written TMDB fixtures.

### After phase 10: home seed, no banner, wheel volume (2026-11-29)

- From a weekend of use: the genre rows looked sorted by name (newest first, and a big ingest
  adds most titles together, so ties fell back to name order), the resume banner took the top
  of home, and the wheel did nothing in the player.
- **Home seed.** `state.db` keeps a seed per profile (`profiles.home_seed`, migration 0010).
  `GET /api/home` orders by it: the suggester's rows and items (as before, but now the same
  across visits) and the genre rows, each drawn from the whole genre with its own shuffle of
  the seed (so a title is not first in every genre it is in). `POST /api/profiles/{id}/shuffle`
  picks a new seed (below 2^53, safe in JSON). The top bar has a shuffle button (crossed
  arrows; "Surprise me" now has a die); Home loads again when the seed changes, and a shuffle
  from another page goes to Home. Below 480px the top bar has no room for a seventh icon (Large
  size would overflow), so there it sits in Home's top band. "Surprise me" sends its own
  random `?seed=`, so it still picks afresh.
- **No banner.** The resume card and the welcome card are gone; "Surprise me" is a slim band on
  top, then continue watching as a row (shown from one title, not two). Home has no `h1` now.
- **Wheel volume.** Over the picture, 5% a notch (100px of delta; lines and pages converted, so
  a touchpad's small steps add up), up louder; the level shows for a moment; ctrl + wheel is
  left to the browser's zoom. Saved like the slider's.
- Tests: `TestHomeSeed` (store); e2e `TestAPIHomeSeed` (same order on every visit, a shuffle
  changes the seed and the order, kept in the profile, 404 for an unknown profile),
  `TestUIShuffle` (the top bar's button reorders home at once; from Browse it goes home),
  `TestUIPlayerWheel` (notches, touchpad steps, to 0 and muted, back, remembered),
  `TestUIHome` (no banner; Heat in the continue row).

### After phase 10: chapters in meta.json, not in the MP4 (2026-11-26)

- A real `encode.sh` run encoded Cast Away for 27 minutes, then threw it away: "the encoded file
  does not meet the media spec or is not as long as the source". Its source has chapters, ffmpeg
  copies them by default, and an MP4 keeps them as a text track: a data stream, which `probe`
  counts as extra. Two ingest jobs (AV1 + Opus MKVs with 32 and 10 chapters, no data stream)
  failed at `place` the same way ("remux: 1 extra stream"): openkino's own remux made the track.
  Every source with chapters failed, so none had lost them.
- The encoder passes `-map_chapters -1` (remux, audio-only, full encode, stopgap). Chapters are read
  from the source (`Prober.Chapters`, `ffprobe -show_chapters`) into `meta.json` as
  `video.chapters` (`start_ms`, `end_ms`, `title`): by `place` at ingest (from the source in raw/,
  or the one already in the folder on a second try), and by a library encode and a stopgap before
  the source is replaced. Unreadable chapters are logged and skipped. Not in `catalog.db` or the
  API yet: kept for a later player feature.
- A failed encode now says why: "the encoded file is not kept: it does not meet the media spec:
  remux: 1 extra stream(s) …" or "it lasts 2:20:01, the source 2:23:46".
- Tests: fixtures `av1_opus_chapters.mkv`, `h264_chapters.mp4` (two chapters, the MP4's as a text
  track); `TestChapters` (probe), `TestChaptersStayOut` (encode; fails without the flag with the
  real message), e2e `TestChapters` (a remux at ingest and an encode later, both with their
  chapters in meta.json and nothing extra in video.mp4; fails with the old binary like Cast Away).

### After phase 10: a series is asked once per show (2026-11-26)

- The first series in a real ingest asked 127 questions: every episode of "After Life" was its own
  job and asked again ("After Life (2019) and Life After (2009) fit about equally"), though the
  answer for the first was the answer for all.
- When a person chooses a series (a number, an IMDb id, or `n`), identify gives it to the other
  waiting jobs of the same show: same title and year in the name, under the same folder of `raw/`
  (`showKey`), with an episode number. Each gets its own season and episode, `by: human`, reason
  "a person chose the series for <file>", and becomes active, so identify takes it without asking
  (in this run, or in `--no-ask` the next). A job another process holds is left alone. The answer
  says "the same series for N more episode(s) of it in raw/".
- The heading counts again at each question: asked so far, plus the jobs that may still ask (not
  identified, not matched by a person): "question 1 of 4" then "question 2 of 2".
- A show split across folders (`Show.S01…/`, `Show.S02…/`) is asked once per folder; a file
  directly in `raw/` groups with the other loose files of the same name.
- Tests: e2e `TestSeriesAskedOnce` (three episodes in one folder and one elsewhere: two questions,
  all four identified with their episodes; fails with the old binary: asked 4 times).

### After phase 10: `build` in one transaction (2026-11-26)

- On a real library on two USB disk drives under btrfs (1,381 movies, 15,972 people, 1,785
  companies), the catalog step of `ingest.sh` took 70 s and printed about 300 `slow commit`
  warnings (100 ms to 1.1 s each): every person, company and title was its own transaction, and
  every few dozen the WAL checkpoint synced the file. `catalog.db.new` is thrown away if the
  build fails, so it needs no syncs while it is written.
- `build` now writes it in one transaction (`Store.Batch`; each write keeps its own savepoint, so
  one that fails still leaves nothing), opened with `synchronous=OFF` (`Options.Scratch`,
  `sqlitedb.Options.NoSync`), and syncs the file once after `Seal`, before the rename.
  `PutIDMapping` now goes through the same transaction (it used the pool directly, which inside a
  batch would wait for the lock).
- Measured on a root of the same size (1,400 movies, 16,000 people, 1,800 companies): 749 fsyncs
  before, 5 after.
- Tests: `TestBatch` (rolled back on an error, a failed write leaves nothing and the batch goes
  on, no Batch inside Batch, sealed scratch catalog opens read-only), `TestNoSync`.

### After phase 10: subs.sh stops instead of spending calls (2026-11-26)

A real run with every account used up searched the whole queue (almost 2,000) at one call every
2 s, each answered 429, and ctrl+c left searches "running" for good.
- `provider.DownloadChecker` (`CanDownload`): opensubtitles answers from its counts, without a
  request; the chain says yes if any provider may. `subs requests` checks it before each search
  and stops ("N searches stay queued: no downloads left today"); `subs fetch` in the ingest queues
  the languages without searching.
- A run stops after 5 searches in a row came back unavailable (`UnansweredInARow`).
- Searches left "running" for 15 min (`StaleRequest`) are queued again at the start of a run; a
  ctrl+c queues the one in progress again (its update no longer uses the cancelled context: that
  was why they stuck, and why two were marked failed).
- The login's `base_url` (VIP users: `vip-api.opensubtitles.com`) is used for that account's
  downloads, only against the real API and only for `*.opensubtitles.com` hosts. Was deferred.
- Tests: `TestCanDownload`, `TestLoginBase`, e2e `TestSubsRequestsStop` (no search when used up,
  ingest too; the stuck one runs again; 429s stop after 5, 2 left queued).

### After phase 10: key-only OpenSubtitles accounts (2026-11-26)

- A subscription bought for an API key (2,000 downloads a day) did not count: openkino always
  logged in, and logged in OpenSubtitles counts the user's quota (`allowed_downloads: 20`, `vip:
  false`). The same key without a login answered `remaining: 1999`. An account may now be only
  `api_key` and `daily_limit`: it downloads without logging in, and is counted in state.db as
  `key-` and 6 hex digits of the key's SHA-256 (the key never shows in logs or messages). A
  password without a username is refused; the same key twice too.
- Tests: `TestKeyOnlyAccount` (no login, no Authorization, counted, used up), `TestNew` cases.

### After phase 10: server performance on a busy disk drive (2026-11-26)

Measured with `serve` on the real library (1091 titles, 13,473 people, 76,000 files under the
root, a spinning disk shared with a running ingest), the old binary against the new, with the
small files dropped from the page cache first (`posix_fadvise`), then warm:

| | before (cold / warm) | after (cold / warm) |
| --- | --- | --- |
| catalog load at start | 18.6 s / 0.46 s | 5 s / 0.9 s (catalog.db in 3,368 pieces; 1 after the next `build`) |
| `GET /api/admin` | 28.8 s / 0.4 s | 0.3 s first visit, then 20 ms |
| `GET /api/encode-queue` (every title page) | 6.5 s / 110 ms | 6.4 s once, in the background at start; then 12 ms |
| `GET /api/subtitle-queue` | 0.8-1.6 s / 12 ms | 12 ms |
| first search | 0.6-0.8 s at the first start of the day; 10 ms in the controlled run | 10 ms |
| Ctrl-C with a video playing | 5 s, then `ERROR stopped err="context deadline exceeded"` | 10 ms, `INFO stopped` |

- Admin: walking 76,000 inodes (people/ alone holds 45,000 pictures) on every visit. Sizes are
  now measured in the background, kept for `SizesFresh` (1 min); a visit waits up to 2 s for a
  measure it starts, else answers with the previous one and `sizes_pending`, and the page asks
  again every 2 s. Refresh sends `fresh=1`. `DirSize` takes a context, so Ctrl-C stops a walk.
- Encode queue: re-read and re-parsed all 1,091 `meta.json` per request, and every movie and
  series page asks for it (the "encode next" hint). The server's `ingest.Env` keeps parsed files
  while their inode, size and time stay the same (`meta.Save` renames a new file in); `serve` reads
  them all ahead at start. Parallel reads were tried: 6.2 s serial, 4.9 s with 32 readers: not worth it.
- `catalog.db` and `state.db` are read through once, in order, when opened (`sqlitedb.Preload`):
  one sweep instead of SQLite's scattered reads. `build` now ends with `VACUUM`: on btrfs the
  page-by-page writes left the catalog in thousands of pieces, and a copy written at random was in
  7,417; after `VACUUM`, 1.
- Ctrl-C: streams kept writing to players until the 5 s shutdown timeout. A stream now stops
  reading when the request's context ends and its write deadline is cut (a paused player blocks
  the write itself); requests still running after `ShutdownGrace` (2 s) are closed, logged at warn.
- Tests: `TestMetaCache`, `TestPreload`, `TestDirSize` (cancelled), e2e
  `TestServeStopsWithStreams` (two stalled streams; fails at 2 s without the fix),
  `TestAPIAdmin` (kept sizes, `fresh=1`).

### After phase 10: ingest.sh runs nothing slow; subs.sh (2026-11-24)

- The audio stopgaps held up bulk ingests: `ingest.sh` no longer runs `audio` or `subs requests`,
  nor does `refresh.sh` run `audio`. `encode.sh` runs `audio` (then `build`) before its encodes.
- New managed `subs.sh`: runs the queued subtitle searches (quota, outage, offline "find more"),
  then `build`; `--list` shows the queue (`subs requests --list`). `jobs` and the ingest summary
  say how many encodes and searches wait, and which script runs them.
- e2e `TestAudioStopgap` (ingest.sh leaves the audio; `audio` fixes it), `TestAudioStopgapEncodeSh`,
  `TestSubtitleQuotaQueuesRequests` (list, hint, subs.sh), `TestInit` (subs.sh written).

### After phase 10: browse by conditions, AND or OR (2026-11-25)

- Asked: see the filters in force, AND or OR between them (no nesting), each easy to switch off
  and on, 90s AND action AND an actor; actors and crew picked from photos with an A–Z bar, as on
  People; companies from their logos.
- `GET /api/titles`: `f=field:value` conditions (genre, decade, year, person, company) and
  `match=all|any`; the older single parameters are conditions (home's genre links keep working).
  Type, watched and subtitle language stay outside the AND/OR and always narrow: "movies OR
  action" would mean little. New `GET /api/companies` for the picker.
- UI: `lib/browse.js` reads and writes the URL (`f=` on, `off=` off, `match=any`); a bar of
  conditions with a check to switch each, ✕, the AND/OR between them (a click flips all) and a
  two-way switch, and the live count. `Picker.svelte` (photos or logos, type to narrow, A–Z jumps
  inside its own scroll box). Real logos are dark on clear (looked at 24 of the NAS's 585): they
  sit on light tiles; a company with none shows its name there.
- App no longer remounts Browse when only its query changes, so picking several people keeps the
  picker's typing and scroll; the results load in place.
- Tests: `TestConditions` (unit), `browse.test.js`, e2e `TestAPIBrowse` (AND, OR, narrowing, bad
  conditions, companies), `TestUIBrowse` (updated), `TestUIBrowseConditions` (crime AND 1990s AND
  Pacino; + Cranston: nothing, OR: both; off and on, kept on reload; a company; the phone).

### After phase 10: UI size (2026-11-25)

- Asked: "add to the same drawer something that switch between 3 sizes of fonts and icons and
  everything". Small, Normal, Large at the top of the theme drawer (now "Look: size and theme").
- CSS `zoom` on the root (`--zoom` 0.9 / 1 / 1.25; 1.1 for Large under 480px): one place, and
  everything in px scales with it. state.db migration 0009 `profiles.ui_size`,
  `PUT /api/profiles/{id}/ui-size`; `api.UISizes` checked against `themes.js`.
- Measured in Chrome before fixing: under zoom, `vh`/`vw` grow too (a 50vh box was 62.5% of the
  window at Large), and a dragged row ran 25% ahead of the mouse (75px for 60). Subtitles divide
  their 5vh by `--zoom` (they have their own size), as do the profile picker's full height and the
  drawer's width; the row drag divides by `currentCSSZoom`.
- e2e `TestUISize`: the logo is 1.25 and 0.9 times normal, a dragged card moves 60px for 60px,
  the player fills the window, a new load and another browser keep the size, the phone has no
  sideways scroll and 44px targets at Large. Screenshots looked at.

### After phase 10: colour themes (2026-11-25)

- Asked: a colour palette (custom colour, two colours or presets?), a background that is natural
  and fun and matches, chosen from a drawer in the top bar, stored in the profile. Agreed: presets
  only, one per profile colour, a new profile in its colour's theme, glows plus a faint motif.
- state.db migration 0008: `profiles.theme` (`''`: its colour's). `PUT /api/profiles/{id}/theme`
  (`putChoice`, shared with the two language endpoints, which now also refuse unknown fields by
  name). `api.Themes` and `web/src/lib/themes.js` are one list; `web/messages_test.go` checks they
  agree and that app.css draws each. ProfileEditor's colours come from the theme list.
- app.css: tokens per `[data-theme]` (root and the drawer's previews); the background is
  `body::before` (two radial glows) and `body::after` (the accent through an SVG mask, faded
  downward). The home hero's shade and the scroller arrows take the theme's background.
- Existing profiles take their colour's theme on the next load; the guest (grey) gets Plain.
- The palette icon made the phone top bar too wide with the language menu (it shows with two
  metadata languages, as on the NAS): `TestUIPhone` caught icons squeezed to 43px. Below 480px the
  wordmark is hidden (the tab bar's Home goes home) and the icons never shrink; `TestUITheme` runs
  with the language menu and checks every top-bar icon is 44px on a phone.
- Tests: store `TestTheme`, `themes.test.js`, e2e `TestAPITheme` and `TestUITheme` (default from the
  colour, the drawer, accent and background change, a new load keeps it, another browser sees it,
  the phone drawer without sideways scroll). `OPENKINO_SHOTS=<dir>` saves the test's screenshots;
  all eight were looked at.

### After phase 10: ids from Jellyfin folders; raw/ leftovers after Ctrl-C (2026-11-25)

- Regression from "an IMDb id knows its kind" (95eb32a): with an IMDb id in the name and a TMDB id
  in Jellyfin's movie.nfo, the hint lookup ran with no kind and TMDB refused the TMDB id ("needs a
  kind"): ten titles failed identify. `tmdb.Lookup` with both ids and no kind now goes through the
  IMDb id. Unit case in `TestLookup`; e2e `TestJellyfinFolder` (fails without the fix).
- A run stopped between `place` and cleaning raw/ (Ctrl-C) left the rest of the folder in raw/ for
  good, the job being done. `scan` of raw/ now sweeps: a top folder no job comes from, with no
  video, nothing downloading and no big file, goes to trash/; one with a big non-video file (an
  archive) stays and is named. e2e `TestScanSweepsLeftovers`.
- Checked in a scratch root shaped like the NAS raw/ (stand-in videos, the real .nfo files, sparse
  copies of other files) against live TMDB: the ten match by their IMDb ids; (500) Days of Summer's
  leftovers go to trash/; 12 Angry Men's 1.5 GB tar.gz is named.
- Then, at David's word ("if raw processed successfully we can safely move its content to trash"):
  a big non-video file no longer keeps a raw/ folder. After `place`, the release folder goes to
  the trash whole (archives too) once no other video or download is in it; the sweep does the
  same for leftovers, 12 Angry Men's tar.gz included. Only videos and files still downloading keep
  a folder. e2e `TestScanSweepsLeftovers` and `TestPlaceCleansRaw` (a 600 MB archive).
- And "once ingest.sh finished, we shouldn't have things in raw": a failed job (put aside with
  `f`, or a fatal step) takes its source with it into `failed/<job>/raw/<path as it was>` (the
  release folder whole when nothing else in it is to ingest). `resolve` puts it back in raw/ and
  the job goes on. Scan of raw/ first moves the sources failed jobs left there (a stop in between,
  or jobs failed before this). Moves merge into a folder already there, so a move cut short is
  finished next time. e2e `TestPutAside` (to the library after resolve),
  `TestUnusableSourceGoesToFailed`.
- "so many questions, i don't think they all make sense": the NAS run asked 25 questions in the
  first 270 jobs of raw/. Reproduced on a copy of the whole raw/ (names, .nfo and subtitle files
  as they are, stand-in videos with each video's real length) against live TMDB, old binary vs
  new. Why each was asked, and what changed:
  - 21 were extras (Featurettes/, Behind the scenes clips of Almost Famous, Chicago, Crazy Stupid
    Love, Coming Home): scan made jobs of them, the folder's id matched them to the film, and each
    then asked "also job …". Now extras folders and `….tmp.mp4` (Avatar's interrupted conversion
    left by an older tool) are not titles: not scanned, trashed with the release; a job an older
    scan made for one ends at identify.
  - "Beauty and the Beast - Heb": the .nfo title is the folder name; "Heb" is a tag. Cleaned now.
  - "BS1 Before Sunrise": searches now also drop words from the start.
  - A misspelt word ("Dangerous Liasons") or another spelling of a letter ("Stoerste" for "største") made TMDB find nothing: its search does not forgive them. With a year, each word of five letters or more is now also searched alone; the year narrows it and the matcher judges the pool against the full name. Checked on live TMDB: both found by themselves (tt0094947, tt11390442).
  - ingest.sh asks last: `identify --no-ask` matches everything it can by itself first (a job that needs a person waits), then `identify` asks about the waiting ones, numbered "question n of X" (X: the jobs that run takes).
  - Logging: one format everywhere (`internal/logx`: time, colored level, component, message, key=value). `serve` logs to stdout its start step by step until ready, every request (URL as asked, status, time, size, who, profile, error), catalog loads, and events; slow queries (sqlitedb times statements, rows and commits in the driver), outside calls (keys redacted) and slow requests; admin commands log to stderr (warn; --verbose or OPENKINO_LOG for more). `logs/` stays unused: redirect stdout for a file.
  - "Argo (Iranian Hostage Drama) … (2022)": the folder year is the media server's; the strict
    search found junk and stopped there. Searches now pool until a match is clear.
  - The duplicate question showed only "this file" when the other copy was a job: Breaker Morant's
    1080p copy went to the trash and the 720p one was kept. It now shows both (and the length).
  - Not asked before, but wrong: three Jellyfin ids were someone else's (After Hours 2024 for
    "[1985] After Hours", a 27-min BTTF II special, a 45-min Dark Knight documentary). A movie's id is
    now checked against the file's length and its own year. Cause Célèbre (file says 1989, the TV
    film is 1987) stays automatic: nothing fits 1989 better.
  - Result: 9 questions left, each needed: those 3 ids, Beanpole "pt1" (71 of 134 min), two real
    duplicates (Hebrew and English Beauty and the Beast, two Before Sunsets), and three names TMDB
    cannot find (Dangerous "Liasons", "Stoerste" for største, Die Hard 4 "(20070)").
  - Tests: TestHintDoubts, TestNotTitles, TestDuplicateShowsBoth, TestSearchLoosely, TestNotTitle,
    match "exact beats close", nameparse "[1985] After Hours" and "- Heb"; all fail without the change.

### After phase 10: "put it aside" at the identify question (2026-11-24)

- Answer `f` moves the job to `failed/<job>/` (ErrFatal) with the question's reason and how to
  bring it back (`openkino resolve <job> <imdb id | none>`) in `reason.txt`; the video stays in
  `raw/` and scan skips it. For "37 Days to war": the whole 3-part miniseries "37 Days"
  (tt3101352) in one 171-minute file, which the library cannot hold as one title yet.
- Checked against live TMDB in a scratch root with the NAS config (deleted after): 28 Days Later,
  28 Weeks Later, 48 Hrs. and 84 Charing Cross Road match on their own; 37 Days asks, and `f`
  puts it aside.
- e2e `TestPutAside`.

### After phase 10: genre rows, one Browse, People (2026-11-24)

- Home: `genre_rows` in `GET /api/home` (genres by size, up to 24 newest titles each); a `Row` per
  genre replaces the grid, its heading a link to Browse, "See all N" when it holds more.
- Header and phone tab bar: Home, Browse, People, History (Movies and Series gone; Browse's type
  filter does that).
- `GET /api/people?role=actor|director|writer|producer`: everyone credited in that role, collated
  by name, with photo and title count. `/people` page: role tabs, a sticky letter bar (A–Z, then
  other scripts' letters, then #; `lib/people.js`), groups by letter, photo grid.
- Tests: `lib/people.test.js`; e2e `TestUIPeople`; `TestUIHome` (genre row), `TestUIBrowse` and
  `TestUIPhone` (navigation).

### After phase 10: media servers' .nfo titles (2026-11-24)

- "37 Days to war", "48hrs" and "84 Charing Cross Road" were asked about with poor or no
  candidates: Jellyfin had left a `movie.nfo` beside each whose `<title>` is the file name, and an
  .nfo title wins over the name. An .nfo title that is the file name, or has brackets, is now
  cleaned like a file name; others stay as written ("Charlotte's Web" keeps "Web").
- The search also tries digits and letters apart ("48hrs" finds "48 Hrs.").
- The matcher's reason said "the title is different …, so does the year"; now "the year matches".
- Unit cases in `nameparse` `TestNFO`; e2e `TestMediaServerNFO`.

### After phase 10: identify finds more before asking (2026-11-24)

- "37 Days to War (BBC) (2014) …" asked with no candidates: TMDB knows it as the miniseries
  "37 Days", and identify only searched movies for the whole name. `search` now goes on, until
  something comes: without the year, either kind (when "movie" only meant no episode marker), then
  the title with words dropped from the end, down to two. The matcher still judges.
- An IMDb id typed at the question, or in the name, is looked up as either kind.
- Choosing a series for a file with no episode number asked nothing and failed the job; it now asks
  which episode (4, s01e04, 1x04).
- e2e `TestLooseSearch` (fixtures `search-{movie,tv}-37-days*`, `search-tv-nothing`), unit
  `TestEpisodeAnswer`.

### After phase 10: review of redo, encode.sh, subtitle queue, drag (2026-11-24)

- `redo` takes one argument and erases every trace: library folder and jobs deleted (not trashed),
  `state.ForgetVideo` deletes the video's rows (progress, subtitle choices and sync, audio choice,
  subtitle requests, lookups, encode order); a series left empty is forgotten too. Re-ingesting
  goes through the normal identify (which asks when unsure, and takes an IMDb link as the answer).
- `encode.sh` goes video by video: `audio --dry-run <id>`, and if it needs one, `audio <id>` and
  `build`; then `encode <id>`; then the next.
- Queues page: tabs "Encode queue" and "Subtitle searches" (`GET /api/subtitle-queue`), the header
  icon is "Queues"; the admin page counts the subtitle searches. A queued search now records why it
  waits (the quota or outage error) from the start.
- Scroller: the mouse drags the strip; a drag does not open the card it ends on.
- Tests: `TestForgetVideo` (store), `TestRedo` (progress gone, no trash, no job), `TestUISubtitleQueue`,
  `TestUIHome` (drag), `TestAudioStopgapEncodeSh` (stopgap between the video's heading and its encode).

### After phase 10: `redo` (2026-11-24)

- `openkino redo <id | UI address> [right IMDb id | address]` (`--dry-run`): the video file to
  `raw/<release>/<release>[ [imdbid-tt…]].<ext>`, its library folder (and a series left empty) and
  its jobs (work/ and failed/, so scan makes a new job even for an unchanged source) to `trash/`,
  queued subtitle searches dropped, catalog rebuilt. A title id redoes all its videos. It takes the
  video's lock, so not while it is encoded. History and choices stay under the old id.
- e2e `TestRedo`: dry run, Heat back to raw/ with its id and in again, the only episode of a series.

### After phase 10: titles that start with a number (2026-11-24)

- "28 Weeks Later 2007 1080p … BONE.mkv" beside another file was read as episode 28 of a series
  named after its folder, and matched to an unrelated show. A bare leading number followed by a
  year is now a movie's title. Unit test in `nameparse`.

### After phase 10: rows scroll with arrows (2026-11-24)

- Sideways strips (home rows, a title's cast) hide the scrollbar: `components/Scroller.svelte`
  shows arrows at the edges on hover, only where there is more, paging by most of a width;
  right to left in Hebrew. Touch screens swipe (no arrows); trackpads and Shift+wheel still work.
- e2e `TestUIHome` squeezes a row and pages it.

### After phase 10: encode.sh beside ingest.sh (2026-11-24)

- `encode.sh` failed every title ("another encode is running") while `ingest.sh` made an audio
  stopgap: both took `work/.encode`. Now the encode holds `work/.encode`, the stopgaps
  `work/.audio`, and each also the video it changes (`work/.locks/<video id>`). `encode` exits 3
  when another encode runs (encode.sh stops at once, saying so) and 4 when the stopgap has the video
  (encode.sh goes on with the next and comes back after a minute; `OPENKINO_BUSY_WAIT` in tests).
  The stopgap skips a video being encoded. Its progress is in `work/.audio`, so `queue` no longer
  shows a stopgap as "ENCODING".
- e2e `TestStopgapBesideEncode`, `TestEncodeShBusy`.

### After phase 10: posters never play (2026-11-24)

- "Continue watching" and next-episode cards on the home page, and History's entries, went straight
  to the player. Every poster now opens the title's page (a series at the episode's season,
  `links.page`), where Resume and Play are; only buttons that say Play or Resume start playing, and
  a series' episode rows.

### Tasks 46-47: admin (2026-11-24)

- The one-click "עב/EN" switch became a menu (`LangMenu.svelte`, a globe and the interface's
  language): "Interface" and "Titles and descriptions", each language named in itself
  (`nativeName`), applied at once. A section with one language is left out; with none, no button.
- `diskspace.FilesystemOf` (device, mount point, source, type from `/proc/self/mountinfo`, plus
  space) and `diskspace.DirSize` (regular files, symlinks not followed). Tests against `df` and
  `findmnt`.
- `GET /api/admin` gathers on each request: the root's top-level folders (walked: a moment on a big
  drive), grouped by filesystem; `catalog.db` and `state.db` (with WAL) as part of `db`; counts from
  the loaded catalog; `ListJobs`, the encode queue; `config.Effective()` (secrets masked).
- No access control: like the rest of the UI, anyone on the LAN can open it. It changes nothing.
- Byte values in Hebrew sentences are wrapped in LRI…PDI isolates (made at run time: Svelte refuses
  bidi characters in source) so "969 MB" stays in order.
- Seen in screenshots: admin on desktop (English) and phone (Hebrew), the language menu open.

### Tasks 43-45: interface languages (2026-11-24)

- Config: `languages.ui` (default `[en]`; each must be one openkino ships: `config.UILangs`, which
  `web/messages_test.go` checks against `web/src/lib/messages/*.js`) and `languages.default_ui`.
  state.db migration `0007_profile_ui_lang.sql`; `PUT /api/profiles/{id}/ui-language` (shares
  `putLang` with the metadata language); `GET /api/languages` adds `ui`, `default_ui`.
- `lib/i18n.js` (plain JS, testable with node): `t(key, args)`, `setLocale` (sets `<html lang dir>`),
  English fallback per key. Messages are strings or functions of their arguments (plurals, names).
  `App.svelte` keys the whole tree on the language, so a change draws everything again.
- The suggester's rows and items, and the title page's up next, carry `args` (and `reason_kind`)
  besides their English text; `lib/words.js` words them per language, falling back to the English.
  Genres are translated by id (TMDB's English names, slugged).
- Right to left: physical CSS turned logical (`inset-inline`, `margin-inline-*`, `text-align: start`,
  `border-inline-start`); the player's bottom bar and the sync nudges are `dir="ltr"`; the back
  chevron flips (`.flip-rtl`); technical values are `<bdi>` so a Latin value sits right in a Hebrew row.
- The header's switch sets the metadata language and, when it is in `languages.ui`, the interface's.
- Not translated: the server's own messages (API errors; "find more" and export results show a short
  local message instead in Hebrew); the encode queue's codec names; the up-next episode label
  ("S1 E4") from the API on the player's top bar.
- Seen in screenshots (desktop and phone): home, browse, title with technical details, player with
  the info drawer. On a phone with a side panel open the subtitles are large (5% of the window, not
  of the video): not new, not changed.
- The drive's `openkino.yaml` needs `ui: [en, he]` under `languages:` to offer Hebrew.

### After phase 8: a real ingest run's problems (2026-11-24)

- The identify question took only a bare `tt…`; an IMDb link or a sentence with one is now read
  for its id (`reIMDbID`).
- Ctrl-C did not stop `ingest.sh`: openkino catches the signal and exits cleanly, and bash goes on
  unless its child was killed by the signal. `ingest.sh` and `refresh.sh` now trap INT and exit 130
  (as `encode.sh` did); openkino exits 130 when interrupted; a question waiting for an answer gives
  up at once (`Asker.Ask` takes a ctx; the read goes on in a goroutine and the next Ask takes its
  line). A stopped step says "stopped (Ctrl-C): this step runs again next time" (skipped), not
  "failed: context canceled".
- Ctrl-C during a probe read as "the file is cut short" (the terminal's SIGINT reached ffprobe
  too, before openkino's context was cancelled). ffprobe and ffmpeg now run in their own process
  group, so only openkino gets the signal and stops them; the probe checks the context before
  judging a failed read. (Nothing moved to failed/ before either: a step stopped by Ctrl-C never
  does.)
- Scan met a folder twice when a file that is neither video nor subtitle came first (a cover):
  "job … exists" skips. Each folder is listed once now.
- "(1970) Title 1080p (uploader) (2022)": a year in parentheses before the title is the year (it
  beat the folder's upload year before). And a search that finds nothing with the name's year is
  tried again without it; the matcher still weighs the year.
- e2e `TestCtrlCAtAQuestion`, `TestWrongYearSearchesAgain`, `TestLeadingYear`, two more
  `TestUnclearMatchAnswers` cases.

### After phase 8: raw/ cleaned whole (2026-11-24)

- On the drive, raw/ kept every release folder with its clutter (screenshots, cover art, tracker
  notes, samples): `place` trashed only the job's own files. Now `cleanRaw` trashes the highest
  folder in raw/ that holds nothing else still to ingest (`pending`: another non-sample video, a
  file still downloading — `.part`, `.!qB`, `.crdownload`… — or any file of 500 MB or more), in one
  piece; otherwise only the job's files, as before. The sample is no longer left behind.
- Scan took subtitles only from a `Sub`/`Subs` folder beside the video; `Subtitles` and `Subtitle`
  now count too (`reSubsDir`).
- e2e `TestPlaceCleansRaw`.

### Tasks 40-42: playback details (2026-11-24)

- Found on the drive: a deferred H.264 MKV with Hindi AC-3 first and English AC-3 5.1 second played
  silent (browsers do not decode AC-3) and would have played Hindi (browsers play the first track).
- `encode.Shape{CopyVideo, FirstAudio}` shapes a plan: the video copied, the first track in a
  language moved to the front (`-disposition:a:0 default`, the others 0). `encode.AudioOrder`.
- `ingest.Stopgaps` (CLI `audio`): needs one when a waiting video has audio outside aac, mp3, opus,
  flac, or a first track not in the title's original language while another is. Runs under the
  encode lock (skips, exit 0, while `encode.sh` runs), writes `.video.stopgap.mp4`, verifies (MP4, as
  long, every track AAC), swaps it in as `video.mp4`, deletes the source. Targets: video ids, title
  ids or title folder names (what `refresh.sh` passes on).
- Not done: saved audio choices in `state.db` point at track indexes, which a reorder changes. They
  only matter in Safari (the only browser that switches tracks).
- Catalog migration `0003_video_details.sql`: container, codec, bit depth, fps, source name and
  size, colour (`catalog.Color`) on `videos`; codec, layout, sample rate, bit rate on
  `audio_tracks`. `meta.VideoStream`/`AudioStream` keep the same (all `omitempty`); `refresh` probes
  a video again when its `pix_fmt` is empty (written before).
- API: `video.tech` (with `color`) and audio `codec`, `layout`, `sample_rate`, `bit_rate`. UI:
  `lib/tech.js` turns them into groups of label, value and a one-line explanation;
  `TechDetails.svelte` on the movie page (collapsed `<details>`) and in `InfoDrawer.svelte`. Series
  pages show no details (an episode's are in the player's drawer).
- The e2e poster test now fetches every poster size (the per-language posters were 404s: commit
  ceaa49d).

### Tasks 37-39: languages

- TMDB artwork now also returns the best poster in each language asked and the best without text
  (`provider.Artwork.Posters`, key `xx` for no text; `provider.Image.Language`). Ingest saves them
  as `poster.<lang>.jpg` next to `poster.jpg` (reusing `poster.jpg` when it is the same picture)
  and lists them in `meta.json` `posters`; `images` resizes them (`img/poster.he-200.jpg`), `place`
  moves them. `refresh` fills in missing ones (lookups kind `poster`, state.db migration 0005).
- `catalog.db` migration 0002: `title_langs`, `episode_langs`, `person_bios`. The API keeps the
  library in memory as before and makes, per language order, a copy with each title's, episode's
  and person's text and poster picked (`library.localized`, cached until the catalog changes), so
  every endpoint follows the profile's language without change. Order: the profile's language,
  then `languages.metadata` (default first); a poster takes one without text before other
  languages.
- `openkino.yaml` `languages.default_metadata` decides the order for profiles without a choice;
  changing it needs a `serve` restart (it reads the config at start), no `build`.
- state.db migration 0006: `profiles.metadata_lang`; `PUT /api/profiles/{id}/metadata-language`;
  `GET /api/languages` also lists the metadata languages and the default.
- UI: a header button with the language's short native name ("עב", "EN") moves to the next
  language; profile settings have "Titles and descriptions in" (the default, or a language).
  Titles, overviews and bios have `dir="auto"`.
- After deploying, `catalog.db` must be rebuilt once (`openkino build`): the server refuses an
  older catalog schema.

### Task 36: the encode queue in the UI

- `GET /api/encode-queue` (items with poster, codec, size, length, estimate; the running encode's
  percent and time left) and `PUT /api/encode-queue` (`{"video_ids": [...]}`, the full new order).
  The server reads the queue from the library's `meta.json` files, through the ingest code, so it
  is right even before `build`.
- A "Queue" page (an icon in the header next to the profile, phones included; not in the main navigation) with "Top", "↑"
  and "↓" per video, and on movie and series pages a note that the video waits for its encode,
  with "Encode next" (all of a series' waiting episodes go first, in their order). Ordering logic
  in `web/src/lib/queue.js`, tested with `node --test`.

### After phase 5: a readable `openkino jobs` (2026-11-23)

- `jobs` prints a count line, then one block per job with labelled lines (state, progress, title,
  source, last error) under a rule. No line is wider than `cli.width` (new `openkino.yaml` key,
  default 150, at least 40) or `--width`: long values wrap at spaces, and past a few lines are cut
  with "…". A running job's old error is not shown.
- Ctrl-C is no longer recorded as a job's error, and never moves a job to `failed/`: a probe
  stopped by its context used to say "not a readable video" (and the probe step would then have
  sent the job to `failed/`). Errors older versions recorded for Ctrl-C are not shown.

### TMDB checked against the live API (2026-11-23)

- With a real API key, the TMDB provider ran against the live API: search, lookup by IMDb id,
  movie and series details with Hebrew and English text, credits, companies, an episode, poster,
  backdrop and still choice, image download, a person and a company logo. All worked.
- One gap fixed: TMDB now leaves `episode_run_time` empty for many series; the series runtime
  falls back to the latest episode's. The `tv-1396` fixture now has it empty, as TMDB sends it.
- The key lives only in `openkino.yaml` on the drive; nothing in the repo has it. The fixtures are
  still hand-written (shapes verified against the live answers).

### Task 28: web UI shell

- `web/` is a Svelte 5 + Vite app (plain JavaScript, no TypeScript): `svelte` 5.59.1, `vite` 8.3.8,
  `@sveltejs/vite-plugin-svelte` 7.3.1, pinned exactly, dev dependencies only. `make` builds it into
  `web/dist`, which `package web` embeds; `cmd/openkino` hands it to `openkino serve`, so the API
  layer never imports the UI. `web/dist` is not committed; a `.gitkeep` keeps `go:embed` compiling
  on a fresh clone, and a binary built without the UI serves a page saying so.
- The build needs Node.js 20.19+. `scripts/node-dir.sh` picks the first new enough `node` on PATH
  (this machine has a v10 in `/usr/local/bin` ahead of the system's v26). `npm ci` runs only when
  the lock file changes; `go.mod` ignores `web/node_modules`.
- The server serves the UI's files (`/assets/*` cached as immutable), and `index.html` (no-cache)
  for any other path, so deep links work; the client routes with the History API through a small
  router of our own (`src/lib/router.svelte.js`); plain `<a href>` links everywhere.
- The active profile is remembered per browser (`localStorage`) and sent as `X-Profile`; it is
  re-checked on load and forgotten if the profile is gone.
- System fonts only: the mockups' Google Fonts would need the internet.
- Tests: JavaScript logic with Node's own `node --test` (`make ui-test`, offline); smoke tests in
  `e2e/` drive the system Chromium with chromedp v0.24.0 (test-only dependency; skips without a
  browser) and fail on any console error or uncaught exception.

### Task 29: home, movie and series pages

- Home: a "continue watching" card (else a welcome), "Surprise me" narrowed by kind and genre
  (`/api/home?surprise_kind=&surprise_genre=`), the suggestion rows with their reasons (an item's own
  reason shows when it differs from the row's), and the genre grid.
- Movie: play (or resume, with "Play from start"), facts with genre links, mark watched, audio and
  subtitles before playing, up next with reasons, cast, crew (one chip per person, roles joined),
  companies (logos when there are some).
- Series: play or resume the next episode, season tabs (`?season=n`, default: the next episode's),
  episodes with stills, progress and a "mark watched" button that shows on hover.
- **Subtitles, decided here** (the spec does not say who owns what): the *language* shown is the
  profile's, remembered in the browser (per title, falling back to the last one picked, then the
  configured default); which *file* in a language is the shared choice in `state.db`, as the spec
  says. The series page's "subtitles for all episodes" sets the profile's language for the series
  and saves the shared series default (scope `series`, the best candidate of the next episode).
  An episode whose chosen file is another episode's (a series default) shows its own best match.
- Svelte warnings (accessibility, reactivity) fail the build.

### Task 30: person, company, browse, search, history

- Person: photo, roles, bio, their titles (one card per title, every role on it), filter by role
  and sort by year, title or unwatched first (`?role=&sort=`, client-side).
- Company: logo, name, titles. Search: the header box searches as you type (`/search?q=`, the page
  replaces itself rather than stacking history); titles, people and companies.
- Browse: every filter in the URL. "Browse by" genre (with counts), year (decades back to the
  1920s, or one year), actor or crew and company: both are found by name through `/api/search`,
  then become the `person=` / `company=` filter, shown as a chip you can remove. Side filters:
  type, status, "has subtitles in", sort; 48 per page with previous/next.
- History: the profile's watch history, newest first; a guest is told no history is kept.
- **New endpoint `GET /api/languages`** (configured subtitle languages and the default), for the
  "has subtitles in" filter: nothing else gives the UI the config's languages. Added to the
  spec's API table; to confirm at the phase review.
- The e2e browser harness fails a test on any console error; a test that expects one (a 404 page
  makes the browser log the failed request) says so with `allowError`.

### Task 31: the player

- `/watch/{videoId}` (`?t=` seconds to start elsewhere; otherwise it resumes where the profile
  left off, unless that is in the last 10 s). Native `<video>` with our own controls: ±10 s,
  timeline, play/pause, full screen, keys (space/k, arrows, f, Esc), controls hide after 3 s of
  no mouse movement while playing. At the end of an episode it offers the next one.
- **Subtitles are drawn by openkino** (`SubtitleOverlay`), never by the browser's track renderer:
  the `.vtt` is fetched and parsed (`src/lib/vtt.js`: italic, bold and underline kept, other tags
  dropped, entities decoded), the sync map applied (`src/lib/syncmap.js`, a port of
  `internal/syncmap` tested with the same cases), and the cues showing are found on every frame.
  Right-to-left languages get `dir="rtl"`; the text is raised while the controls show.
- **Sync**: −1 s, −0.1 s, +0.1 s, +1 s at the current point. The point is turned into subtitle
  time (the map's anchors are in the subtitle's own timeline); an anchor within 10 s there is
  moved, else a new one is added, holding (so what was already in sync before it stays so). Each
  anchor between two others can be switched between "holds" and "slides", or removed; Reset
  clears them. The map is saved 0.6 s after the last change (and on leaving), for everyone.
  "Save into the file" is export.
- Panel also has: every candidate with its source and score, Off, "find more" for the language
  (its live or queued message shown), audio tracks (the choice is saved; the browser switches
  only where it supports `audioTracks`; Chrome plays the first track), and the profile's style:
  size 50-300 %, outline 0-10 px, four colours, three font families, saved 0.4 s after a change.
- Progress is saved every 5 s while playing, on pause, at the end and on leaving (`keepalive`).
- Fixed on the way: `/media/...` and `/img/...` paths that match no route (e.g. an empty file
  name) returned the UI's `index.html`; they are now 404.

### Task 32: phone layout

- Below 720px: the header keeps the logo, a search button and the profile; the sections move to
  a bottom tab bar (Home, Movies, Series, Browse, History); the search page gets its own box;
  rows of cards get smaller cards; grids two or three across; the player's panel becomes a
  sheet under the video. The player has no header or tab bar at any width.
- Found by the tap-size check: the logo link was 24px tall; every header link is 44px now.
- e2e: Chrome will not make a window narrower than 500px, so phone tests emulate a 390x844
  mobile viewport. `clickText` clicks the first *visible* match (the tab bar's links exist,
  hidden, on desktop).

### After phase 4: seeing ingest work (2026-11-23)

- The encoder reports position, speed and size from ffmpeg's `-progress`. While encode runs, the
  job folder has `progress.json` (written every 2 s, removed at the end).
- `openkino jobs` tells a running job from a waiting one by its lock: `RUNNING encode: 34% · 0:34:10
  of 1:41:02 · 1.8x · 1.2 GB · ETA 37m (for 12m)`; any other running step shows its name and how
  long. A stopped encode shows how far it got ("starts over": a partial file is not resumable).
  `--json` has the same as `running` / `stopped`.
- Step commands (so `ingest.sh` too) draw the progress live on a terminal, or print a line every
  10% when the output is not one; `ingest.sh` says "job 2 of 5" and when each job started.

- Player volume (missing until now): a mute button and a slider, ↑/↓ and m on the keyboard,
  remembered per profile in the browser. Phones keep only the mute button (their own buttons set
  the volume).

- **Subtitles of another film (Black Creek, 2017).** OpenSubtitles has no Hebrew subtitles for it;
  the search fell back to the release name as free text, which found other "Black … 2017" films
  (Black Butterfly), and the best of those was picked. Release-name results that name another
  title are now dropped when the title's id is known (ones naming no title are kept). "Find more"
  (now "Search … subtitles again" in the player) also repairs a title already in the library:
  the language's OpenSubtitles candidates the search no longer finds for it go to `trash/`,
  unless someone chose one.

- **Profile icons.** A profile can show an emoji (32 to pick from: animals, objects) on its colour
  instead of its initial; `state.db` migration 2 adds `profiles.icon`. Profiles can now be edited
  ("Manage profiles": name, colour, icon) through the new `PUT /api/profiles/{id}`; the guest too
  (it still keeps no history). The server takes any single emoji, not only the 32.

- **"database is locked" on "find more".** After saving the new subtitles to `catalog.db`, the
  server sealed it (journal mode back to DELETE), which needs the file to itself and fails at once
  while the server (or a browser's request) reads it. The server now changes the catalog in place
  without touching its journal mode, and so does `init`; only `build`, which writes a new file
  and swaps it in, seals. e2e: six searches while four clients browse and save progress.

### Phase 4 review (2026-11-23)

- Keep `GET /api/languages`.
- Subtitle language per profile (in the browser), file choice shared in `state.db`; series-wide
  subtitles set both: accepted.
- New sync anchors hold; a nudge within 10 s of an anchor moves it: accepted.
- Audio choice saved but only Safari switches tracks: fine for now.
- System fonts: accepted.

### OpenSubtitles checked against the live API (2026-11-23)

- With a real API key, subtitle search ran live: a movie by IMDb id and by TMDB id, an episode
  by the series' id plus season and episode, the release-name fallback, a hash search, and an
  empty answer (not found). The download answer (`link`, `remaining`) has the shape we parse.
- Two gaps fixed:
  - **Paging.** The API answers 50 per page; we read only page 1, so Heat in he+en kept 10 of
    its 16 Hebrew subtitles. Searches now follow `total_pages`, up to 5 pages.
  - **Hash collisions.** A hash search returns every file with that hash, including other
    titles (live: one hash matched Vikings, Futurama and two films). A hash match scores 1, so
    a stranger could win. Hash results now count only when `feature_details` names the title
    searched (for an episode: the series, season and episode); with no id, all are kept.
    Sending the id along with the hash does not filter them on the server.
- Not checked live: login and downloads through an account, since no username and password
  were given. Downloads with only an API key also work (5 a day), but accounts stay required,
  as the spec says. The login answer's `base_url` (a VIP account gets another host) is ignored.
- The key lives only in `openkino.yaml` on the drive; nothing in the repo has it.

### Task 27: media and pictures

- `GET /media/{videoId}/video` (`video/mp4`), `GET /media/{videoId}/subs/{file}` (`text/vtt;
  charset=utf-8`, only the video's own candidates) and `GET /img/{kind}/{id}/{name}` (`kind` is
  `title`, `episode`, `person` or `company`; `name` is an original like `poster.jpg` or a resized
  copy like `poster-400.jpg`, served from `img/`) are plain files through `http.ServeContent`:
  byte ranges, `Last-Modified`, an `ETag` (size and time), `304`, `416`. Nothing is transcoded.
- Video and pictures: `Cache-Control: private, max-age=3600`; subtitles `no-cache` (export
  rewrites them in place).
- Paths are never built from the request: the video's file comes from the catalog, a subtitle must
  be one of the video's, and picture names must match `poster|backdrop|still|photo|logo` with an
  optional width, so nothing outside the title's folder can be reached.
- **Seeking in a real browser** (the task's "done when"): `TestSeekInBrowser` serves a page that
  loads a library video from `openkino serve` in headless Chromium, seeks to 1.5 s, and checks
  that the browser got there and that the server answered with `206` range responses. It runs in
  the offline namespace too; it skips only where no Chromium/Chrome is installed.

### Task 26: write endpoints

- `PUT /api/progress/{videoId}` `{position_ms, duration_ms}`: past 90% the video is watched, and a
  later rewind does not unwatch it. `PUT /api/watched/{videoId}` `{watched}` sets it by hand. The
  guest's writes are accepted and not kept (no history).
- `PUT /api/subtitles/{videoId}/choice` `{language, file, scope}`: a person's choice (confirmed,
  so `subs pick` never overrides it), for the video or, for an episode, as the series default;
  the file must be one of the video's candidates.
- `PUT /api/subtitles/{videoId}/sync` `{file, anchors: [{at_ms, offset_ms, mode}]}`: validated by
  the sync map rules; an empty list clears it. `POST .../export` `{file}` bakes it into the file and
  clears it (the same code as `subs export`); subtitle files are served `no-cache` so the player
  sees the new one.
- `PUT /api/profiles/{id}/subtitle-style` (every problem reported at once) and `PUT
  /api/audio/{videoId}` `{track}`.
- `POST /api/subtitles/{videoId}/requests` `{language}`: "find more" runs `ingest.FindMore` live
  (45 s limit); the new candidates go into the title's `meta.json` and `subs/`, and into `catalog.db`
  (the server's one catalog write, as agreed), which it then reloads. Provider unreachable, quota
  used up or no account: queued (202) for the next `ingest.sh` (`subs requests`); open requests
  show in the video's data.

### Task 25: read endpoints

- `openkino serve [--addr host:port] [--verbose]`: the API, the media files and (for now) a
  placeholder page instead of the UI. Graceful stop on SIGTERM. It lives in `internal/api` and is
  handed to the CLI by `main`, so the CLI layer never imports the API.
- The server loads the whole catalog into memory (a family library is small; browsing is plain Go)
  and stats `catalog.db` on each request: when `build` swaps in a new file it reloads, no restart.
  No `catalog.db` yet: an empty library. Requests from outside the LAN (not loopback, private or
  link-local) get 403.
- Every profile-specific endpoint needs `X-Profile: <id>` of an existing profile (400 otherwise).
  Errors are JSON `{"error": "..."}`.
- Endpoints as in the spec, plus four the UI needs that the table lacks (see Spec questions):
  `POST /api/profiles`, `GET /api/genres`, `GET /api/videos/{videoId}` (the player's data: file URL,
  audio tracks, subtitle candidates with their sync maps and right-to-left flag, the choice per
  language — the video's own, else the series default — progress, the profile's subtitle style,
  open requests) and `PUT /api/audio/{videoId}`.
- Browse filters: `genre`, `year`, `decade`, `person`, `company`, `kind`, `status`
  (`watched`/`unwatched`/`in-progress` for the profile), `sublang` (every video has a subtitle in
  it), `sort` (`title`, `year`, `-year`, `added`), `page`, `page_size` (≤ 200, default 48).
- Pictures come as `{"original": url, "200": url, ...}` per the resized widths. Home: continue
  watching (unfinished, most recent first), the Suggester's rows with each reason (they rotate per
  visit; `?seed=` pins them), and the genre grid with counts. Title pages: credits by role,
  companies, the movie's video, a series' seasons with watched counts, and "up next" (the next
  episode; then unwatched titles by the same director, a lead actor, or a genre, each saying why).
- Search: the FTS index (titles in every metadata language, people, companies); an IMDb or ok- id
  finds its title directly.

### Task 24: ingest.sh, resolve, gc

- **`ingest.sh`** (written by `openkino init` into the root; rewritten when openkino changes unless
  you delete its "managed by openkino init" line): plan (`scan`, `identify`, so every question
  comes first), then per ready job `probe` → `encode` → `meta` → `people` → `images` → `subs
  fetch/convert/pick` → `place` (a failed step stops that job, not the run; `encode` checks disk
  space first), then `subs requests`, `build`, and a summary: added, waiting for you, failed,
  will retry. It uses `./openkino` next to it, else `openkino` on PATH.
- A job that waits for a person is left untouched when nobody can answer, so a rerun changes
  nothing; on a terminal it is asked again. Answering ends the wait.
- **`resolve <job> <imdb id | none>`**: sets the match by hand (the season and episode still come
  from the name), brings a job back from `failed/`, and runs identify again (which keeps the
  person's match and asks about duplicates), so the job continues on the next run.
- **`gc`** (everything to `trash/` first; `--dry-run` lists): unchosen subtitle candidates of
  titles older than `gc.trash_days` once a subtitle in that language is confirmed (also removed
  from `meta.json`); library folders without `meta.json`; half-finished jobs untouched that long;
  temporary files over a day old; people and companies no title credits. Empty folders are
  removed (never the layout's own). `--purge` deletes trash past `gc.trash_days`; `--purge --now`
  empties it.
- **`subs requests`**: runs the queued subtitle searches (languages a quota or an outage left
  pending; later the UI's "find more"): searches, downloads, converts into the title's `subs/`,
  re-ranks that language in `meta.json`, suggests the best. Still no quota: stays queued.
  `ingest.FindMore` is what the server will call.
- **`jobs`**: lists jobs in `work/` and `failed/`; `--ready` prints the ids ready to process (for
  `ingest.sh`); `--summary [--since]` is the end-of-run report.

### Task 23: subcommands

- **`internal/ingest`** holds the work, one function per step, so the server can reuse the subtitle
  steps for "find more". `internal/cli` only parses flags, prints and sets the exit code.
- Every step command (`identify`, `probe`, `encode`, `meta`, `people`, `images`, `subs
  fetch|convert|pick`, `place`) works on the jobs named on the command line, or on every job ready
  for it. Each job is locked while it runs; a step already done is skipped (`--force` reruns it),
  and a step whose earlier steps are not done says so. `--json`, `--verbose`; flags may come
  anywhere. Exit 0 done, 1 failed, 2 waiting for a person.
- What happens to a job when a step fails: a source that can never be used (`probe`: Dolby Vision 5,
  cut short) moves the job to `failed/<id>/` with `reason.txt`, and scan does not bring it back; a
  question with nobody to ask leaves it `needs-human` in `work/`; anything else (network, disk
  space) is recorded and retried on the next run.
- **scan**: videos in `raw/` (samples under 500 MB skipped), each grouped with its loose subtitles
  and `.nfo` (with one video in a folder, all of them and a `Subs/` folder; with several, those
  named after the video). Job id from the release name and file hash.
- **identify**: hints, then search + Matcher. Unclear: asks on the terminal (a candidate, an IMDb
  id, "not on IMDb" → ok- id, or skip); stdin not a terminal → waits for a person.
  `OPENKINO_INTERACTIVE=1` forces asking (scripts, tests). Already in the library (or another job):
  shows both side by side (size, resolution, codec, HDR, audio, subtitles) and asks keep / replace
  / skip; keep sends the new source to the trash.
- **encode**: as probe says; also extracts embedded text subtitles, detecting the language of
  untagged ones there and then, so `subs fetch` knows the release covers it.
- **meta**: title (or series + episode) in the metadata languages, up to 15 billed actors plus
  directors, writers, producers, each resolved to an IMDb id (or an ok- id from the TMDB id); people
  already in `people/` need no lookup. Pictures downloaded (non-JPEG converted to JPEG).
- **people** / **images**: shared `people/` and `companies/` (PNG logos kept), resized copies.
- **subs fetch**: loose files (language from the name: `.he.`, `.heb.`, `.Hebrew.`), then
  OpenSubtitles only for configured languages the release does not cover: one download when the
  hash matches, else two. Quota used up or provider down: the missing languages are queued in
  `state.db` (`subtitle_requests`) and the job goes on. **subs convert** / **subs pick**: as in the
  spec; the best per language is suggested in `state.db`.
- **place**: verifies the video against the spec and `meta.json` as complete, assembles the folder
  in `work/<id>/place/`, moves it into `library/` in one step, then sends the source and loose files
  to the trash, and the finished job folder too. Episodes create or refresh the series folder.
  Crash-safe: rerunning picks up a half-assembled folder or sees it is already placed.
- **build**: catalog into `catalog.db.new`, sealed (WAL checkpointed, journal mode DELETE), renamed
  over the live one. Broken items are left out and listed. Other-language titles go into search.
- **check**: missing/invalid/incomplete `meta.json`, missing files, non-spec videos (`--deep`
  re-probes), missing subtitle languages (or "queued"), unused people/companies, waiting and failed
  jobs. Exit 1 when it finds anything.
- **subs export** `<video id or folder>`: bakes each sync map into its `.vtt`, then clears it.
- `serve` comes with the API (phase 3). Fixtures added for the people, companies, images and
  episode subtitles the pipelines need; a catch-all empty OpenSubtitles search for the clips'
  hashes.

### Task 22: Job state

- `work/<job-id>/job.json` (schema 1, newer refused, unknown fields refused): id, times, status
  (`active`, `needs-human`, `failed`, `done`), the source (path, loose subtitle and .nfo files,
  size, OpenSubtitles hash, release name), the match (kind, id, ids, title, year, season,
  episode, confidence, reason, and whether a hint, the matcher or a person decided), per-step
  markers (started, done, attempts) and errors.
- Steps in order: scan, identify, probe, encode, meta, people, images, subs-fetch, subs-convert,
  subs-pick, place. `Begin`/`Finish` save at once; `Next` is the first step not done;
  `Interrupted` lists steps begun but not finished; `Reset(step)` forgets it and everything
  after (for `resolve`); `Fail` records the error (needs-human for questions); `Reason()` is the
  text for `failed/<job>/reason.txt`.
- The job id is the release name's slug (at most 48 characters) plus the first 8 hex digits of the
  hash, so scanning the same file again finds the same job (`Create` returns `ErrExists`).
- Atomic saves (temp file, fsync, rename, fsync dir). `Lock(dir)` takes a `flock` on
  `work/<id>/.lock`: a second process gets `ErrLocked`, and a crashed process's lock is gone.

### Task 21: Sync map

- An anchor's time is in the **subtitle file's own timeline** (before shifting); see Spec questions.
  Before the first anchor its offset applies, after the last the last one's. Between two anchors
  the first one's mode decides: `hold` keeps its offset (a jump), `slide` moves linearly to the next
  anchor's offset (drift). Offsets are computed to the millisecond.
- `Apply` shifts each cue's start and end by the offset at that time, so a slide stretches cues the
  way drift needs; a cue crossing a backward jump keeps its length; cues ending before 0 are
  dropped, ones starting before 0 start at 0; the result is sorted by start.
- `Export(vtt, anchors)` bakes the map into a WebVTT file (via `subconv`'s parser and writer).
  Clearing the map in state.db afterwards is the caller's job (API, task 26).
- `Validate`: increasing times from 0, a known mode, offsets within an hour; every problem is
  reported.

### Task 20: Suggester

- `Suggester` interface, `Rules` first. `Suggest(Input{library, the profile's history, now, seed,
  surprise filter, limit})` returns rows, each with a kind, a label ("More from Michael Mann"), a
  reason ("You watched Heat, directed by Michael Mann") and items that each say why ("Directed by
  Michael Mann, like Heat"). Pure: the API (task 25) builds the input from the catalog and state.db.
- Rules, as in the spec: next episode of each series in progress (after the last watched one, so a
  skipped episode does not pull you back: "Next: S1 E5"); same director, and same lead actor (the
  two top-billed), as something watched recently; unwatched in the most-watched genre + decade
  ("Unwatched 90s crime"); recently added ("Added yesterday"); a random unwatched pick with
  optional kind/genre filters ("Surprise me").
- "Watched" means a movie seen to the end, or a series with any episode seen; a half-watched movie
  does not drive suggestions (the resume card is for it). Watched movies and started series are
  never suggested again outside the next-episode row.
- Rotation: the seed picks which recent director/actor gets a row (in turn, one step per visit),
  shuffles the order of the director, actor and genre rows and of their items. Next episodes stay
  first; recently added and the surprise stay last. The same seed gives the same rows.

### Task 19: SubtitleScorer

- `Scorer` interface, `Rules` first. `Rank(video, candidates)` scores every candidate 0-1 with a
  reason and returns them best first; `Best(ranked, lang)` picks the default per language.
- A hash match on the original source scores 1 and wins outright; nothing else can reach 1.
- Otherwise: release similarity 40% (shared words, with the release group worth half, since a
  group's subtitles fit its own cut), frame rate 20% (equal, or 0 when it differs), duration fit
  25% (the last cue in the last 15% of the video, or up to 30 s past it, is a fit; down to 0 at 60%
  — a partial or forced track — or at 3 minutes past the end — another cut), popularity 15%
  (log of downloads, relative to the most downloaded candidate). Unknown parts count 0.5.
  Embedded subtitles count as the same release and frame rate.
- Ties: more downloads, then file name, so the order is stable.

### Task 18: LanguageDetector

- `Detector` interface, `Rules` first. `Detect(text)` → ISO 639-1 code, confidence, reason.
- Scripts used mainly by one language decide it (Hebrew, Greek, Thai, Korean, Georgian, Armenian,
  Devanagari → Hindi; kana → Japanese; Han alone → Chinese). Arabic script: Urdu or Persian by the
  letters only they use, else Arabic. Cyrillic: Ukrainian (і ї є ґ), Serbian (ђ ј љ њ ћ џ),
  Bulgarian (ъ without ы/э), else Russian.
- Latin script: counts each language's ~25 most common short words (17 languages); the margin over
  the runner-up and the amount of text set the confidence. Danish and Norwegian can tie (unsure).
- Fewer than 20 letters caps the confidence at 0.5. Tags and timings in the text are just noise.

### Task 17: Matcher

- `Matcher` interface, `Rules` first. `Match(Query{title, year, kind}, candidates)` returns the best
  candidate, a confidence, a reason, and every candidate ranked with its own score and reason (for
  the interactive prompt). It does no I/O: `identify` (task 23) asks the providers and decides
  whether to ask a person (`match.AutoAccept` = 0.75).
- Title similarity: the better of word overlap and edit distance, against the title and the
  original title, ignoring case, accents (Unicode normalisation from x/text, already a
  dependency), punctuation, apostrophes, `&`/`and` and a leading article.
- Score: the title similarity, times 1 for the right year, about 0.89 one year off, 0.69 two off,
  0.55 otherwise; 0.8 when the name has no year (so a year-less match is never certain); halved
  for the wrong kind. Popularity only orders ties; it never raises confidence.
- Ambiguity: a runner-up within 0.1 of the best caps the confidence at 0.5, and the reason says
  "Heat (1995) and Heat (1986) fit about equally; there is no year to tell them apart".

### Task 16: NameParser

- `Parser` interface with `Rules` as the first implementation. `Parse(Input{Path under raw/, NFO
  text, Siblings})` returns kind, title, year, season/episode (and the last episode of a
  multi-episode file), episode title, IMDb/TMDB hints, release name and group, a confidence and a
  reason.
- **Hints** decide (confidence 1): `tt…` anywhere in the path, `{tmdb-949}`/`[tmdbid=949]`,
  `[imdbid-tt…]`, and in an `.nfo` an IMDb URL or id, Kodi `<uniqueid type="tmdb">`, or a TMDB URL.
  An `.nfo`'s title and year win over the name (a person wrote them).
- **Movies**: the title ends at the last standalone year that is not the first word (`1917.2019`,
  `2001.A.Space.Odyssey.1968`, `Blade.Runner.2049.2017`), or at the first release tag (`1080p`,
  `BluRay`, `x265`…). Brackets (`[YTS.MX]`) are dropped. The file name is used first; the folder
  only when the file name is generic (`movie.mkv`) or lacks the year the folder has.
- **Series**: `S01E04`, `s01.e04`, `S01E01E02`, `S10E17-E18`, `1x04`, `Season 2 Episode 5`; inside a
  season folder (`Season 01`, `S01`, `s2`, `Specials`, and the same word in several languages)
  also `E04`, `Episode 4` and a bare leading number. Files right under a series folder are season 1.
  The series name comes from the file name before the marker, else from the series folder (the
  folder also gives the year when the file lacks it). `1920x1080` and `DDP5.1` are not episodes.
- Confidence: hints 1; S/E markers 0.9; `1x04` 0.85; episode number with the season from the
  folder 0.8; title and year 0.8; a bare number 0.6; a title without a year 0.5; nothing usable 0.

### Task 15: Hasher, ImageResizer, DiskSpace

- **Hasher**: the OpenSubtitles hash (file size + the first and last 64 KiB as little-endian 64-bit
  words), 16 hex digits; files under 64 KiB are read whole for both ends. `OKID(hash)` gives
  `ok-<hash>`. Expected values in the test come from a separate Python implementation.
- **ImageResizer**: `Resize(src, dir, name, widths)` writes `<name>-<width>.jpg` (PNG stays PNG,
  for logos with transparency), keeping the aspect ratio and never upscaling: a width larger than
  the original gives the original size under that name, so the UI can always ask for the same
  names. Area-averaging downscale in premultiplied colour (stdlib only: no resampling package
  needed for shrinking). Default widths per kind: poster 200/400/800, backdrop 640/1280, still
  400/800, photo 200/400, logo 200/400. JPEG quality 85. Atomic writes.
- **DiskSpace**: free (excluding root-reserved blocks) and total bytes of the filesystem holding a
  path, via `statfs`; `Check(path, need)` returns `ErrNotEnough` with both sizes in the message.
  Linux only (the binary's target); other systems get a clear error.

### Task 14: SubtitleConverter

- `Convert(Input{Data, Format, Languages, FPS})` → UTF-8 WebVTT plus the parsed cues, the input's
  format and encoding, and how many cues were dropped (empty, or ending before they start).
- **Encodings**: UTF-8 (BOM or not) and UTF-16 with a BOM are taken as is. Anything else is a legacy
  code page: each likely language (the subtitle's tag first, then the configured languages)
  suggests one (he → windows-1255, ru → windows-1251, ar → windows-1256, el, tr, central European,
  Baltic, Vietnamese, Thai, Japanese, Chinese, Korean; anything else windows-1252), and the one
  whose decoded words look real in its script wins. Nothing is hard-coded to one language.
- **Formats**: SRT (missing blank lines, odd timestamps, `<font>` and `{\an8}` dropped, `<i>/<b>/<u>`
  kept and balanced), ASS/SSA (`[Events]` in the file's own field order, `\N`, italic/bold/underline
  overrides kept, drawings skipped), MicroDVD (frames, with the file's or the video's fps), and
  WebVTT itself (header, NOTE, STYLE, REGION, cue settings ignored). VobSub is refused (needs OCR).
  Text is escaped for WebVTT, and `-->` inside text is made safe.
- `Parse`, `WriteVTT` and `Timestamp` are exported for the sync map (task 21) and the scorer.
- New dependency `golang.org/x/text` v0.44.0 (latest, 2026-11-09): the standard library has no
  legacy code pages, and x/text is the Go team's own package for them. Used only inside `subconv`.
- Encoder fix found here: the `-progress` pipe is drained to the end, so ffmpeg can never block.

### Task 13: Encoder

- `MakePlan(probe result, report)` builds the ffmpeg arguments from what `probe.Check` rejected,
  and nothing else: the video is re-encoded with SVT-AV1 (10-bit 4:2:0, CRF and preset from config)
  only if the report says so, otherwise copied; each audio track becomes AAC only if it isn't
  already (64 kb/s per channel, at least 128, channels as in the source), otherwise copied. Only
  the main video and the audio tracks are mapped (no subtitles, cover art or data); stream language
  and title tags are kept, global tags dropped; `+faststart`. Mode is `remux` when nothing is
  re-encoded.
- HDR10: colour primaries, transfer and matrix are set explicitly, and the mastering display and
  content light metadata go to SVT-AV1 as `mastering-display=…:content-light=…`. Tested: the
  values read back from the AV1 file equal the source's.
- `Encode` writes `<dst>.partial` and renames it only on success, never replaces an existing
  `dst`, and cleans up on failure or cancel. Optional progress callback from `-progress`.
- `ExtractSubtitles` writes each text subtitle stream to `embedded-<n>.srt` (`.ass` kept for
  ASS/SSA, so the converter keeps styling); image subtitles are skipped.
- Probe fix found here: MP4 keeps a track's title in the `name` tag; Probe now reads it.
- Encoder defaults stay `crf 28`, `preset 5`. SVT-AV1's guidance puts good 1080p quality around
  CRF 25-30 and preset 4-6 for slow offline encodes; real tuning needs real films, not 2 s clips,
  so it is listed under Deferred.

### Task 12: Probe

- Three ffprobe calls per file: format and streams; the first video frame (HDR10 mastering display
  and content light metadata often live only there); the video packets of the last 10 seconds, so
  a file **cut short** is caught (its header still claims the full duration). Faststart is read
  from the MP4 box order directly (moov before mdat).
- `Result`: container, duration, size, faststart, the main video stream (codec, pixel format, bit
  depth, chroma, size, fps, colour, HDR10 metadata, Dolby Vision record), audio tracks (index,
  codec, channels, layout, ISO 639-1 language, title), subtitle streams (text or image), and a
  count of extra streams (cover art, data). `Meta()` gives the `meta.json` form.
- `Check` is the media spec as code. `Report` says what is fatal (→ `failed/`), why the video must
  be re-encoded, which audio tracks must become AAC, and why a remux is needed (container,
  faststart, subtitle or extra streams inside). The encoder (task 13) acts only on this.
- Dolby Vision: profile 5 (no base layer to keep) is fatal. Profiles with an HDR10 base layer
  (8.1, 7) count as HDR10, since that is what an AV1 encode keeps; SDR-compatible ones as SDR.
- Recorded ffprobe JSON in `internal/tool/probe/testdata/` covers what ffmpeg cannot make.

### Task 11: OpenSubtitles

- Settings `base_url` and `accounts: [{api_key, username, password, daily_limit}]` (at least one;
  all fields required; usernames unique). It needs `state.AccountUsage` (state.db) to count.
- **Search**: by the source's OpenSubtitles hash and by the title's IMDb id (TMDB id if no IMDb
  id; series id + season + episode for episodes), merged (a file found both ways keeps the hash
  match); only if both find nothing, by release name. Hash matches first, then most downloaded.
  Regional codes (`pt-BR`) count as their language; multi-part (CD1/CD2) subtitles are skipped.
- **Download**: the account with the most quota left today (state.db count; ties go to config
  order) is reserved atomically, then used. A reservation lost to another process moves on to the
  next account. Login once per account per process; a rejected token is renewed once. If the
  server says an account is used up (406, or `remaining: 0`) or its login fails, that account is
  skipped for the rest of the process. Nothing left: `ErrQuota` when every account is out of
  quota, `ErrUnavailable` when some failed for another reason (bad password: fix the config).
  A counted download whose request then fails stays counted (never over the limit).
- 429/5xx retried 3 times; API keys and passwords never appear in errors.
- `internal/provider/all` is the one list of providers in the build. `openkino config`, `init` and
  every later command check `providers:` against it.

### Task 10: TMDB

- Settings `api_key` (required) and `base_url`. One request per title: details with
  `append_to_response=credits,external_ids,translations`, so every metadata language comes from one
  call; `en` falls back to TMDB's default (en-US) fields. IMDb ids are looked up through `/find`;
  a bare TMDB id needs the kind (movie and series ids overlap).
- Credits: cast as actors in billing order; crew jobs Director, Writer/Screenplay and Producer
  (not Executive Producer); series creators count as writers; each person once per role. Genre
  ids are `meta.Slug` of the English name.
- Artwork from `/images` with `include_image_language=<langs>,null`: posters prefer the first
  metadata language, then textless; backdrops and stills prefer textless; ties go to the best voted,
  then the widest. Image URLs are built from `/configuration` (fetched once).
- Errors: 404 → `ErrNotFound`; 401 (with a hint to check the key), 429, 5xx, network and bad JSON →
  `ErrUnavailable`. 429 and 5xx are retried 3 times, honouring `Retry-After`. The API key (sent as
  `api_key`) never appears in error messages.
- `config.Settings.Decode` now reports provider setting problems like the rest of the config
  (`provider_settings.tmdb: line 4: unknown key "apikey"`), without Go type names.
- Fixtures added under `testdata/recorded/tmdb/` (all hand-written, to be replaced by real recordings
  once there is an API key).

### Task 9: providers

- **Interfaces** (one per capability, all in `internal/provider`): `MetadataProvider` (`Lookup` by
  ids, `Search` by name, `Title`, `Episode`), `ArtworkProvider` (`Artwork` for a title or an
  episode still), `PeopleProvider` (`Person`, `Company`), `SubtitleProvider` (`SearchSubtitles`,
  `DownloadSubtitle`); artwork and people providers also `Fetch` the images they return. Ids travel
  as `meta.IDs` (IMDb plus the provider's own), so the next provider in a chain can use the IMDb id.
- **Registry**: a `Factory` (name, capabilities, `New(Deps)`) per provider, passed explicitly to
  `NewRegistry`; no `init()` side effects, no global state. `Check` validates a `providers:` config
  without creating anything; `Build` creates each provider once (even if it serves several
  capabilities) and returns a `Set` with one chain per capability. `Deps` = its settings block,
  an HTTP client, `state.AccountUsage` (for quotas) and a logger.
- **Chains** implement the same interfaces, so callers never know there are several. Each call tries
  providers in config order and returns the first result that is neither an error nor empty;
  fallbacks are logged. If all fail, a `ChainError` lists each provider's error:
  `errors.Is(err, ErrNotFound)` holds only when *every* provider said not found;
  `ErrQuota`/`ErrUnavailable` hold when *any* did (a later run may do better, e.g. "subs pending").
  Images and subtitle downloads go back to the provider that returned them, never to a fallback.
  A cancelled context stops the chain at once.
- `openkino config`/`init` will check provider names against the registry from task 11, once both
  default providers (`tmdb`, `opensubtitles`) are compiled in.

### Task 8: `meta.json`

- One format with five kinds, each file starting with `"schema": 1` and `"kind"`: `movie`, `series`
  (no episode list; each episode folder has its own file), `episode`, `person`, `company`.
- **Versions:** a file with a newer `schema` is refused with "upgrade openkino" (`ErrTooNew`), never
  half-read; a missing or non-integer schema is an error. Unknown fields are errors, so a typo
  never silently drops data. `internal/meta/testdata/v1/*.json` are golden files: they must load and
  re-encode byte for byte forever, so a format change needs a new version and an upgrade path.
- **Writing:** `Marshal` always gives the same bytes for the same document (fixed field order, sorted
  language keys, two-space indent, no HTML escaping). `Save` is atomic (temp file, fsync, rename,
  fsync dir) and leaves the file untouched when nothing changed, so a rerun changes nothing.
- **Validation:** `Validate` checks the shape of whatever is present and reports every problem with
  its path (`video.subtitles[1].language: "iw" is not an ISO 639-1 language code`). `Complete`
  also checks what a library folder needs (slug, a title, `added_at`, video with source hash and
  probe), for `place` and `check`. Derived checks (slug ends in the id, subtitle file name, episode
  id) are skipped when their inputs are already wrong, so one mistake gives one message.
- **Shape choices** (see Spec questions): translated text lives in `text: {<lang>: {title, overview,
  tagline}}`, and `PickText(texts, metadata_langs)` picks per field with fallback; other providers'
  ids in `ids: {imdb, tmdb}` (`ids.imdb` on an `ok-` item is the later-found mapping); the source
  file's hash is the OpenSubtitles hash (`video.source.oshash`); subtitle files are named
  `subs/<lang>.<source>-<source id>.vtt`; the scorer's inputs (release name, fps, downloads, hash
  match) and its output (score, reason) are kept per candidate.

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
| golang.org/x/text | v0.44.0 | Latest (2026-11-09); legacy subtitle encodings (windows-1255 and others), which the standard library lacks |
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

None open.

### Accepted at the Phase 3 review (2026-11-23)

- Four API endpoints beyond the spec's table stay: `POST /api/profiles`, `GET /api/genres`,
  `GET /api/videos/{videoId}`, `PUT /api/audio/{videoId}`.

### Accepted at the Phase 2 review (2026-11-23)

- `openkino jobs` and `openkino subs requests` stay (not in the spec's subcommand table).

### Accepted at the Phase 1 review (2026-11-23)

- **HLG is kept as HLG** (not sent to `failed/`): `hlg` is a dynamic range in `meta.json` and
  `catalog.db` next to `sdr` and `hdr10`; the encoder passes HLG's colour tags through (tested with
  a generated HLG clip). Dolby Vision 8.4 (HLG base layer) counts as HLG.
- Dolby Vision 8.1 and 7 count as HDR10 (the HDR10 base layer is kept, the Dolby Vision layer dropped).
- Sync anchor times are in the subtitle file's own timeline.
- `meta.json`: text per metadata language (the catalog shows the first configured one and indexes
  the others' titles for search); the file hash is the OpenSubtitles hash; subtitle files are
  `subs/<lang>.<source>-<source id>.vtt`.
- The catalog schema's `hdr` CHECK was widened in `0001_init.sql` itself rather than in a new
  migration: nothing has shipped, and `build` always writes a fresh catalog.

### Accepted at the Phase 0 review (2026-11-23)

- `openkino config` stays: validates `openkino.yaml` and prints the effective settings (secrets
  masked; `--json`).
- Catalog tables beyond the spec: `videos` (one row per playable file; audio tracks and subtitles
  hang off it) and `search_docs` (content table behind the FTS5 `search` index).
- state.db: `subtitle_choice` keyed by (video or series id, language) with a `confirmed` flag
  (`subs pick` suggests, the UI confirms); one row per sync anchor; style size in percent (50-300),
  outline in px (0-10); `Guest` seeded by the migration; account usage keyed by username + UTC day.
- Encoder defaults `crf 28`, `preset 5`, to be tuned in task 13.
- `build` (task 23) must checkpoint and switch the temp catalog to `journal_mode=DELETE` before
  renaming it over the live one; the server reopens on swap.
- CLI stays on the standard library `flag` package (no cobra/viper).

## Deferred

- Tune `encode.crf`/`encode.preset` on a few real films (quality vs size vs overnight time).

- sqlc v1.31.1 leaves a repeated named parameter (`sqlc.arg(x)` used twice in one query)
  unsubstituted in the SQL. Avoided by not repeating parameters; the round-trip tests would catch
  it at runtime.

- `web/` and the embedded UI: phase 4 (task 28).
- The login response's `base_url` (VIP accounts get `vip-api.opensubtitles.com`): done
  (2026-11-26), for downloads; searches go to the configured `base_url`.
