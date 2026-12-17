# openkino — design spec

Nov 22, 2026 · @David Levanon

## Overview & principles

openkino is an offline, Netflix-like home cinema: drop raw files into `raw/`, run one script, and they appear in a family-friendly web UI with metadata, posters and subtitles in the family's languages.

**Goals**

- Adding movies is effortless and done in bulk: 10 or 100 a week, handled as cattle, not pets.
- The family browses and watches like Netflix: in simple mode from a small programme that openkino's own editor picks and changes slowly, in advanced mode with no opinion on what to watch.
- Everything lives on one 20TB drive and runs from its root.

**Hard requirements**

- No accounts. Watching never needs the internet; admin CLI steps and the UI's subtitle search use it when available.
- Go, one static binary, no dynamic libs. `ffmpeg` and `ffprobe` are expected on `PATH`.
- No dynamic plugins: every provider is compiled in. If it doesn't compile together, it doesn't run together.
- Separation of concerns: primitives (Go packages with unit tests) → admin CLI → REST API → UI; each layer usable on its own.
- AV1 video only; no live transcoding.
- Subtitles are a first-class citizen, not a plugin or an afterthought: every title has them in any number of configured languages; ingest prepares candidates, and the UI lets people choose, download more, sync and style them, all persisted.
- Mouse-first UI; keyboard is a nice extra. Works on browser, TV browser and phone.
- The browser tab names the page on every move, home included: "<page> · openkino", the page being its heading (a section's name, or the title, person, company, shelf or journey once loaded), in the interface's language; never the page before's.
- Movies and TV series.
- Unix philosophy: small subcommands doing one job, composed by one aggregator script.
- Convention over configuration: a fixed directory layout, minimal config. Config files are YAML; data files (meta.json, job.json) are JSON.
- Latest stable versions of Go, libraries and tools.

**Non-goals**

- Live transcoding or support for old codecs.
- Library editing by family members, other than subtitles and watched state.
- ORMs, databases other than SQLite, runtime plugins.
- Parental controls and age ratings, user accounts, passwords, remote access.

## Architecture

Four layers, each built and tested before the next: primitives → admin CLI → REST API → web UI. Primitives are plain Go packages, usable alone, that know nothing about the CLI or the server.

| Kind | What it is | Examples |
| --- | --- | --- |
| Provider | Small interface to an outside source. Several implementations are tried in priority order, each the fallback for the one before | `MetadataProvider`, `ArtworkProvider`, `PeopleProvider`, `SubtitleProvider`, `FilmographyProvider`, `ListProvider`, `CuratedProvider`, `TriviaProvider`. TMDB (API v3) implements the metadata, artwork, people and filmographies (a people provider that can list them, asked through the people chain), OpenSubtitles the subtitles, IMDb's datasets the lists, Wikidata the curated lists and the trivia (with Wikipedia's articles) |
| Brain | Makes a judgment and returns a decision, a confidence and a reason. First implementation is rules; swappable later | `NameParser`, `Matcher`, `LanguageDetector`, `SubtitleScorer`, `Suggester`, `JourneyMaker`, `ShelfMaker`, `Programmer`; later auto-sync |
| Tool | Deterministic step, no judgment | `Probe`, `Encoder`, `SubtitleConverter`, `ImageResizer`, `Hasher`, `DiskSpace` |
| Store | Persistence behind an interface | `CatalogStore`, `StateStore` (SQLite), `BlobStore` (local filesystem, follows symlinks) |

- Adding a provider = a new Go package, compile-time registration and a config entry; nothing else changes.
- Config lists providers per capability in priority order; the first is preferred, the next is the fallback.
- Encoding always works on local files; `BlobStore` covers reading, serving with seek, moving and trash.

**Identity.** The IMDb id is the id: titles use it as is (`tt0113277`), episodes add their number (`tt0903747-s01e04`), people use theirs (`nm0000134`). It is the key in the DB, the API and folder names, with no mapping table. A title with no IMDb id gets `ok-<hash>`, which never changes; if an IMDb id turns up later, it is recorded as a mapping beside it, never as a rename. Other providers' ids are extra fields.

**Self-contained files.** Every video folder has a `meta.json` holding everything known about it: metadata, the source file's hash and release name, probe results, and its subtitle candidates with source, language and score. The library can be rebuilt from these files alone; only what people did lives in `state.db`.

## Directory layout

One fixed layout under the drive root; every tool finds everything by convention, so there are no paths to configure.

```
<root>/                          # btrfs root, grows by adding disks
  openkino                       # the static binary
  openkino.yaml                  # config: providers, API keys, languages, port
  ingest.sh                      # the aggregator: raw/ -> library/
  refresh.sh                     # brings library titles up to date with the config
  programme.sh                   # plans the simple mode's coming weeks
  encode.sh                      # audio stopgaps, then video encodes, by hand
  subs.sh                        # runs the queued subtitle searches (quota, find more)
  raw/                           # drop zone, any mess goes here
  work/<job-id>/                 # in-progress items, resumable
    job.json                     # match, steps done, errors
  failed/<job-id>/               # needs a human; reason.txt inside
  library/
    movies/<slug>/               # slug = title-year-id, e.g. heat-1995-tt0113277
      video.mp4                  # video.<ext> (the source as it came) until encoded
      meta.json                  # everything about this video, incl. source hash and subtitle candidates
      poster.jpg  backdrop.jpg   # originals
      poster.<lang>.jpg          # a poster per metadata language (xx: without text), when it differs
      img/                       # resized JPEG copies for the UI
      subs/<lang>.<source-id>.vtt
    series/<slug>/
      meta.json  poster.jpg  backdrop.jpg
      s01/e01/video.mp4  meta.json  subs/
  people/<nm-id>/                # shared by all titles
    meta.json  photo.jpg
    filmography.json             # for Shelves: their films, when fetched
  companies/<id>/
    meta.json  logo.png
  missing/<tt-id>/               # a title a shelf lacks: a small card, no video (made when first needed)
    card.json  poster.jpg  img/
  lists/<list-id>.json           # outside lists (IMDb's datasets, Wikidata), with when they were made
  db/
    catalog.db                   # rebuilt from library/ at any time
    state.db                     # profiles, progress, subtitle choice + sync, style, account usage
  trash/<date>/                  # gc moves here first, purges after 30 days
  logs/
```

- Each title folder is self-contained: copy it to another openkino drive and `build` picks it up.
- `people/` and `companies/` are the only shared folders, to avoid storing the same photo hundreds of times. `missing/` and `lists/` are not library titles: they only feed Shelves, and `gc` trashes a `missing/` card once its title is in the library or no shelf wants it.
- `catalog.db` is disposable; `state.db` is the only file that must be backed up.
- A job moves `raw/` → `work/` → `library/` (or `failed/`); the source is deleted only after the final file is verified.

## Media spec

Every title in `library/` is one MP4 with AV1 video, all original audio tracks in one codec, and subtitles as separate WebVTT files, once it is encoded. Until then it holds its source file as it came (see **Deferred encode**).

| Part | Spec | Notes |
| --- | --- | --- |
| Container | MP4, `+faststart` | Index at the front so playback and seeking start at once |
| Video | AV1, 10-bit 4:2:0, SVT-AV1 via ffmpeg | Source resolution kept, 4K included, never upscaled; HDR stays HDR (HDR10 metadata kept, HLG kept as HLG), SDR stays SDR; CRF and preset in config |
| Audio | AAC, every source track kept | Channels as in the source (5.1 stays 5.1), no extra stereo track; language and title tags kept |
| Subtitles | WebVTT, UTF-8, `subs/<lang>.<source-id>.vtt` | Never burned in; text subs extracted from the source |
| Chapters | Not in the MP4; in `meta.json` (`video.chapters`: start, end, title) | Read from the source before any remux or encode: an MP4 keeps chapters as a text track, a stream the spec does not allow. Kept for a later player feature |
| Images | Resized copies of every original | JPEG: common, easy to work with, and Go writes it with no extra library |

- **Skip work when possible:** a source that is already AV1 with compliant audio is only remuxed, not re-encoded.
- **`probe` is the single source of truth** for compliance; `encode` touches only what `probe` rejects.
- Image-based subtitles (PGS/VobSub) cannot become WebVTT without OCR; they are dropped for now.

**Deferred encode.** Encoding takes hours per title, so it never holds up adding one:

- `ingest.sh` places a title as soon as its fast steps are done. A source whose video is not AV1 is moved into the library as it is (`video.<its extension>`); one whose video is already AV1 but whose container or audio is not is remuxed or has its audio converted during ingest, which takes minutes.
- A title waiting for its encode is listed and playable in the UI like any other; if the browser cannot play its file, the player shows the browser's error. A profile can choose to see only what plays now (the top bar's toggle): its lists, rows, search, people and journeys then leave out a title none of whose videos a browser plays (video other than AV1, H.264, VP8 or VP9; a container other than MP4, MOV, Matroska or WebM; a first audio track other than AAC, MP3, Opus or FLAC). Such a title still opens by its link; shelves are unchanged.
- Every page but home has a Back button at the start of the top bar (the player has its own), mirrored right to left. It goes back in the browser's history when an app page is behind, else to the page above (a journey to its kind, a shelf to the shelves, else home); going back returns to where the page was scrolled.
- There is one copy of a title at all times, except while it is being encoded: the AV1 file is written next to the source, verified (it passes `probe` and has the source's duration), swapped in, and the source is then deleted outright, not trashed.
- Encodes run only when the admin runs `encode.sh` from a terminal, one title at a time, in the order of the encode queue (see Web UI). Never from the UI, never on a timer. It is meant to run when nobody is watching: the file is replaced in place.
- The title keeps its id, folder, subtitles, choices, sync maps and history; the video's timeline does not change.

## CLI

The admin runs one command, `./ingest.sh`, which turns everything in `raw/` into finished library titles; it is a thin script over small `openkino` subcommands that can also be run alone.

**Rules for every subcommand**

- Does one job on one item (a job dir or a title dir), or on all items when given none.
- Idempotent: running it twice changes nothing the second time. Steps record completion in `job.json`.
- Finds the root by walking up from the current dir to `openkino.yaml`; no path flags needed.
- Human-readable output by default, `--json` for scripts. Exit 0 = done, 1 = failed, 2 = needs a human.
- **Upgrading needs no command.** A new `openkino` is copied over the old one and that is all: no migration step, no one-time command, nothing to read first. Databases bring their schemas up to date when opened; every command brings the managed scripts (`ingest.sh`, `refresh.sh`, `encode.sh`, `subs.sh`, `programme.sh`, those still carrying the `managed by openkino init` line) up to date with itself, without disturbing one that is running; `serve` builds `catalog.db` itself when an older openkino made it; data a new feature needs (Shelves' filmographies, lists and cards) is fetched by the next `ingest.sh` or `refresh.sh`, since each fetches whatever is missing.
- Never deletes user data directly; removal goes through `trash/`. The one exception: a source replaced by its verified AV1 encode is deleted at once (see Deferred encode).

**Subcommands**

| Command | Job |
| --- | --- |
| `scan` | First, films that came in parts are joined: files named alike but for a part marker (`CD1`, `CD 2`, `Disc1`, `DVD2`, wherever they are in `raw/`) become one Matroska file beside the first part, losslessly (ffmpeg's concat, every stream copied; the parts must have the same codecs and picture size), its length checked against theirs; the parts go to the trash with any job made of them. A part whose other parts are in the library as a film of their own (an older openkino took CD1 as the whole film) brings them back first, as `redo` would, when they are still the files they came as; parts still missing wait, with no job. Then find videos in `raw/` (not samples, not a release's extras in `Featurettes/`, `Extras/`, `Behind The Scenes/`… folders, not temporary `….tmp.mp4` files: those go to the trash with the release), group each with its loose subs/nfo files, create one `work/<job>` per title or episode, compute the file hash and keep the release name. A scan of all of `raw/` also sweeps it: a failed job's source still in `raw/` goes to its folder in `failed/`; a folder no job comes from, with no video and nothing downloading (what a run stopped right after placing a title leaves), goes to `trash/` whatever else it holds |
| `identify` | (`--no-ask`: asks nothing, a job that needs a person waits. A waiting job is judged again only by another openkino than the one that left it waiting (each job error records its version), so after a new binary `ingest.sh`'s plan takes what it now decides alone, and the question count is right from the start.) `NameParser` + `Matcher` brains over the metadata providers. Hard hints win (`tt…` id, `{tmdb-…}`, `.nfo`), unless the file speaks against a movie's id (media servers write their own guesses there): its length is far from the title's runtime (more than 25 min and 30%; files under 10 min are not compared), or its own name has a year more than one off that something the name finds fits better; then it asks, the id's title among what the file's name finds. An `.nfo` title that is the file name or the folder's (media servers write those) or has brackets is cleaned like a file name (`Beauty and the Beast - Heb`); one that is only the start of the file name (`Show.S01E01.WEBRip`) gives way to the file's own name. Episode markers besides `S01E04`, `1x04` and `E04`: `S01.EP01`, and a miniseries' `1of6` (`Part 2 of 3`), which also says how many episodes there are (not `Extra1of2`). A broadcaster's name before a title (`BBC`, `PBS`, `ITV`, `NatGeo`, `National Geographic`) is not the title. A tag that is also a word (`Web`, `Complete`, `Extended`…) ends a title only when more of a release name follows (`The Tangled Web` keeps it). A name is searched more loosely until a match is clear: without its year, as a movie or a series, with digits and letters apart (`48hrs`), with words dropped from the end, then from the start (`BS1 Before Sunrise`), down to two, and, when the year is known, each word of five letters or more alone with it (a misspelt word hides the title: `Dangerous Liazons`, `Den Stoerste Forbrytelsen`); what each search finds is pooled and the matcher judges the pool, so a loose find is asked about, not taken. Of close candidates, the only one with the exact title and year is clear. A series still unclear is checked against what the name says about its episode: the closest candidates (up to five) are looked up at the name's season and episode, and the only one whose episode has the name's episode title (`Yes Minister S01E01 Open Government`, one of two series of that name), or, failing that, the only one whose season has as many episodes as `1of6` says, with a close title, is clear; a candidate without the episode is ruled out. Episode titles too short or too common (`Pilot`, `Part 2`) say nothing. A season taken from a `Season 00` (or `Specials`) folder is season 1 when the series matched has no specials (`Show/Season 00/10.mp4`); a file named `S00E10` keeps season 0. Ambiguous → asks you interactively (exit 2 when not interactive); an IMDb id or link is a valid answer, of either kind; `f` puts the job aside in `failed/` to look into later (its files go with it, `resolve` brings them back); and a series chosen for a file without an episode number asks which episode it is. A series a person chooses for one episode goes to the show's other episodes waiting in `raw/` (the same title and year in the name, under the same folder of `raw/`), each with its own episode, so a show is asked about once; the question count shrinks with it. Already in the library, or another job in `raw/` → asks which to keep, showing both side by side: resolution, HDR, codec, length, size, audio tracks, subtitles, file name |
| `probe` | Check a video against the media spec, report what fails. Dolby Vision profile 5 (no HDR10 fallback) → `failed/` |
| `encode` | In a job: extract text subs; when the video is already AV1, remux or convert audio that `probe` rejected. Given library video ids (`encode tt0113277`): check free disk space, encode what `probe` rejected (HDR10 metadata passed through explicitly), verify, swap in, delete the source, update `meta.json`; one at a time |
| `queue` | The encode queue: library videos waiting for their encode, in order, with estimates and the one encoding now; `--ids` for `encode.sh` |
| `meta` | Fetch title metadata, poster, backdrop, cast, crew, companies into `meta.json`, in the configured metadata languages |
| `people` | Fetch missing bios and photos into `people/`, logos into `companies/` |
| `shelves` | Fetch what Shelves need (see Shelves): the filmographies of the people with a shelf into `people/<nm>/filmography.json`, the outside lists into `lists/`, and a card for each title a shelf lacks into `missing/<id>/card.json` (with its poster). Only what is missing or stale (a filmography 90 days old) is fetched, so a second run makes no network calls; `--dry-run` counts. It says how it goes on stderr, a line at most every 10 seconds (filmographies checked, the lists' download, cards made and about how long is left). `ingest.sh` and `refresh.sh` run it before their `build`; a failure (no internet) leaves the shelves as they were |
| `bios` | Fill the bios people lack in a metadata language from Wikipedia (see Bios from Wikipedia); `--dry-run` counts. `ingest.sh` and `refresh.sh` run it before their `build`; a failure (no internet) leaves the bios as they were |
| `images` | Make resized JPEG copies |
| `subs fetch` | Search and download subtitle candidates (see Subtitles) |
| `subs convert` | SRT/ASS/SUB → UTF-8 WebVTT; detect the text encoding (windows-1255 and others) and, with `LanguageDetector`, the language when it isn't tagged. A file whose right-to-left lines were written for a left-to-right player (most of them start with their closing punctuation, `?מה קרה`) gets each such line's leading and trailing punctuation swapped back (`מה קרה?`, a trailing dialogue dash to the start) |
| `subs pick` | `SubtitleScorer` brain ranks candidates into `meta.json`; the best becomes the default in `state.db` |
| `subs export` | Bake a title's sync map into its `.vtt` file |
| `place` | Verify the job, write the final `meta.json`, move it into `library/` with its video (the source itself, when the encode is deferred), and clean the rest out of `raw/`: the release's folder goes to the trash whole once it holds nothing else to ingest (no other video, no file still downloading; archives, images and notes go with it); otherwise only the job's files |
| `check` | Report library problems: missing files, no subtitles for a configured language, non-compliant video, orphans |
| `build` | Rebuild `catalog.db` from `library/`, written to a temp file (one transaction, no syncs until it is complete), vacuumed (one piece on disk, read in one sweep), synced, then swapped in |
| `gc` | Clean up (see below) |
| `redo` | Puts a library video (or every video of a title) back into `raw/`, as if it had never been ingested, for `ingest.sh` to take from the start: for a wrong match. Takes an id or a UI address. The video goes to `raw/<release>/<release>.<ext>` (the name it came with); everything else is erased: its library folder (and a series left without episodes), its jobs, and what `state.db` keeps about it (progress, choices, sync, subtitle searches, lookups, encode order); the catalog is rebuilt. `--dry-run` |
| `serve` | Run the server. It logs to stdout (redirect it for a file): each step from the start until ready (config, state.db, listening, catalog loaded, the LAN addresses, "ready" with the time it took), then every request (method and URL as asked, status, time, bytes, who asked, the profile, the error answered; the API and media at info, images and web UI files at debug, shown with `--verbose`), catalog reloads, and what changes something (profiles, subtitle exports, "find more", the encode order) |
| `resolve <job> <imdb-id>` | Fix a failed match by hand, then the job continues |
| `jobs` | List jobs, one block each (state, progress, title, source, last error), no line wider than `cli.width` in `openkino.yaml` (default 150) or `--width`; `--ready` for ingest.sh, `--summary` for its report |
| `programme` | Plan the coming weeks of the simple mode's programme and show it (see Simple mode); `--dry-run` keeps nothing, `--weeks N`, `--lang`, `--quiet` |
| `refresh` | Bring library titles up to date with the config (see below); `--dry-run` lists what it would look up |
| `trivia [ids]` | Fetch the trivia library titles (all, or those named) lack in a metadata language into `meta.json`: facts from Wikidata and the Wikipedia article (see Trivia); a search that found nothing waits 30 days, a busy service is asked twice more and else left for the next run; `--dry-run` |
| `audio [ids]` | A stopgap for library videos waiting for their encode: audio browsers cannot play (AC-3, DTS, TrueHD…) becomes AAC and the original language's track goes first, the video copied as is (see below); `--dry-run` |
| `subs requests` | Run queued subtitle searches (quota left them pending, or "find more" without internet) |

**Series naming.** `Series Name/S01/…`, `s01`, `Season 01` and similar are all accepted; episode files directly under the series folder are season 1.

**`ingest.sh`** (bash) runs in two phases, so every question comes first and the long work runs unattended overnight, one job at a time:

1. **Plan:** `scan`; `identify --no-ask` matches every job it can by itself, and leaves the rest waiting; then `identify` asks about those, one after another, each headed with its place (`── question 3 of 9 ──`): ambiguous matches and duplicates.
2. **Process**, per job: `probe` → `encode` (subtitle extraction, and a remux only when the video is already AV1) → `meta`, `people`, `images` → `subs fetch`, `subs convert`, `subs pick` → `place`. Video encodes are left for `encode.sh`.
3. `shelves`, then `trivia` (what titles lack, new ones and those from before trivia existed), then `build` once at the end, then a summary: added, failed, why, and what `encode.sh` and `subs.sh` have left. Nothing slow runs here: audio stopgaps and encodes belong to `encode.sh`, queued subtitle searches to `subs.sh`, so a bulk ingest is not held up.

**`encode.sh`** (bash) works video by video: it takes the first video of `queue --ids` (read again before each, so a new order counts); if browsers cannot play its audio it first runs `audio` on it (the stopgap, minutes, so it plays with sound while it encodes) and `build`; then `encode`, then `build` so the UI shows it encoded; then the next. It runs until the queue is empty, or for `--limit N` titles or `--hours H` (it finishes the title it is on); arguments are passed on. Ctrl-C drops the half-written file and keeps the source; the next run starts that title over. Run from a terminal (often on another machine, with the drive mounted); only one runs at a time: a second stops at once (`encode` exits 3). It runs beside `ingest.sh` and `refresh.sh`. A video that an `audio` run by hand is changing is skipped (`encode` exits 4) and tried again once the rest are done, after a minute's wait.

**Audio stopgap.** Browsers play only the first audio track, and not AC-3, E-AC-3, DTS or TrueHD, so a video waiting for its encode can play silent or in the wrong language. `audio` rewrites such a video as `video.mp4` (MP4 with `+faststart`): the video stream copied, every audio track AAC with its channels kept, the title's original-language track first and marked default. Minutes, not hours; no internet. It runs beside `encode.sh`: each process locks the video it changes (`work/.locks/<video id>`), so a video being encoded is skipped and the encode fixes its audio; one stopgap process at a time (`work/.audio`). Like an encode it is verified (as long as the source, every track AAC) before it replaces the source, which is then deleted, and a swap cut short is finished on the next run. The video stays in the encode queue; its encode later copies this audio.

**`refresh.sh`** (bash) runs `refresh`, then `build`. Run it after changing the config; it touches only library titles and never runs on its own (not from `ingest.sh`, not from the server).

**`subs.sh`** (bash) runs `subs requests` (the queued subtitle searches: languages a quota or an outage left pending in `ingest.sh` or `refresh.sh`, and "find more" from the UI without internet), then `build`. A search that still cannot run stays queued. The run stops, the rest staying queued, once no account has a download left today (no search is spent then) and after 5 searches in a row OpenSubtitles did not answer (throttling, an outage); a search a crash or Ctrl-C left running for 15 minutes is queued again. `./subs.sh --list` (`subs requests --list`) only shows the queue; `jobs` and the ingest summary say how many wait.

**`refresh`** fills in, for every library title (or the titles named), what the config now asks for and the title lacks:

- Title and episode text (title, overview, tagline) in each metadata language; people's bios in each metadata language.
- A poster in each metadata language, and one without text.
- Subtitle candidates in each subtitle language that has none, searched and picked as in `subs fetch` and `subs pick`.
- The probe details the technical details show (colour, codec profile, audio layout and sample rate), for videos probed before they were kept: the file is probed again, locally.
- Trivia in each metadata language, as `trivia` fetches it.

**Trivia.** From Wikidata (CC0, no key; the `wikidata` provider, configured for `trivia` by default) by the title's IMDb id, through Wikidata's API (`api_url`, `https://www.wikidata.org` by default), not its query service, which gives each client only a minute of work a minute: 50 titles at a time, one search finds their items (`haswbstatement:P345=…`), one request reads their claims and article links, and the names of what the facts point to are read 50 items a request, in every missing language at once (a currency's ISO code is read once per run): awards won and nominations (with their year), the work it adapts, where it is set and was filmed, the films before and after it, its budget and box office (the largest figure; US dollars before other currencies), names in the language (else in any, else English), and its Wikipedia article in that language. Facts that are not awards or nominations take Wikidata's best rank (preferred, else normal); deprecated claims are left out. A busy answer (429, 503) is asked again after the wait it gives (else 10 s, then 20 s), and `trivia` says how it goes on stderr: first how many titles need a lookup, then a line at most every 10 seconds (titles looked up of those, about how long is left, from the lookups' own pace); each retry is logged with its wait. The article (CC BY-SA 4.0, credited and linked on the page) comes from Wikipedia's plain-text extracts (`wikipedia_url`, `https://{lang}.wikipedia.org` by default): its lead and every section but the story (spoilers), the cast, the episodes and an article's apparatus (see also, notes, references, external links…), each section within 5,000 characters and all of it within 40,000. Which sections to leave out is known for English and Hebrew; in another language only the lead is kept. `meta.json` keeps it per language (`trivia`), `catalog.db` in `title_trivia`, read one title at a time.

**Bios from Wikipedia.** TMDB rarely has a bio in a language other than English (a real library: 68 Hebrew bios for 16,000 people), while Wikipedia has an article about many of them in many languages. `bios` fills a bio a person lacks in a metadata language with the lead of their Wikipedia article in that language (CC BY-SA 4.0, credited and linked where the bio is shown), found through Wikidata by their IMDb id (the `wikidata` provider, configured for `bios` by default). It asks in batches, so a large library takes minutes: one SPARQL query for up to 100 people's articles in a language, then Wikipedia's plain-text extracts for up to 20 articles at a time. The lead is cut, past 3,000 characters, at the end of a paragraph or sentence. A bio TMDB has is never replaced; nothing is translated: a person no Wikipedia has an article about in a language keeps the bio in the next language, as before. A search that found nothing waits 30 days before it runs again (its own wait, apart from TMDB's), so a second run asks for nothing. `people/<nm>/meta.json` keeps the bio and its source per language (`bio`, `bio_source`); `catalog.db` keeps the source with the bio.

Rules:

- Only what is missing is fetched; what is there is never fetched or downloaded again, so a second run does nothing and makes no network calls.
- Every search of an outside source (by ingest, `refresh` or the UI's "find more") is recorded in `state.db` with its result. A search that found nothing is not repeated by `refresh` for 30 days; the UI's "find more" always searches.
- It never encodes, never identifies a title again and never changes an id; people's choices (confirmed subtitles, sync maps) are kept. Removing a language from the config removes nothing.
- When the subtitle quota runs out it stops searching subtitles and says how many titles are left; the next run goes on.

**`gc` cleans**

- Subtitle candidates that were not chosen, once a title has a confirmed choice and is older than 30 days.
- Empty or orphan folders, half-finished `work/` jobs older than 30 days, temp files.
- `people/` and `companies/` no title refers to.
- Everything goes to `trash/<date>/` first; `gc --purge` deletes trash older than 30 days (configurable); --purge --now empties it at once. `--dry-run` lists what it would do.

## Subtitles

Subtitles are part of every title, not an add-on. For each language in the config (any number, in order of preference, e.g. \[he, en\]), ingest prepares ranked candidates and pre-selects the best; the perfect match is usually confirmed by a person in the UI, where anyone can switch candidates, fetch more and fix sync, and those choices are saved.

**Sources, in order**

1. Text subtitles inside the source file.
2. Loose subtitle files that came with it in `raw/`.
3. OpenSubtitles, searched by file hash first, then by TMDB/IMDb id, then by release name.

**Picking the best match** (`subs pick`)

- File-hash match on the original source wins outright. The hash is computed in `scan`, before any re-encode, and kept in the title's `meta.json`, so later searches from the UI can still use it.
- Otherwise score by release-name similarity, frame rate, duration fit (last cue vs video length) and popularity.
- Candidates and scores are recorded in `meta.json`; the top one per language becomes the default choice in `state.db`. Unchosen candidates stay until `gc` cleans them.

**OpenSubtitles key pool**

- `openkino.yaml` lists several accounts: API key, username, password, daily download limit. An account of only an API key (and its limit) downloads without logging in, on the key's own quota: a subscription bought for an API key counts only that way; logged in, the user's quota counts.
- Usage per account per day lives in `state.db`, written by both the CLI and the server; each download uses the account with the most remaining quota.
- All accounts exhausted → the job keeps its other subtitles, is marked "subs pending", and the next run retries it; with no download left at all, it does not search first.
- A logged-in account downloads from the API host its login names (`vip-api.opensubtitles.com` for VIP users).

**In the UI**

- **Choose:** all candidates with source and score; the choice is saved per title (or per series as the default for its episodes), shared by all profiles.
- **Sync while watching:** a sync map of anchors, each a time and an offset, e.g. `00:00 → +1s`, `20:23 → +2s`. Between anchors the offset either holds (a jump, for a different cut) or slides to the next anchor (fixes drift). Pause where it's off, nudge ±0.1s or ±1s, and an anchor is added there. Shared by all profiles.
- **Export:** bakes the sync map into the `.vtt` file and clears the map.
- **Style, per profile:** size, colour, outline and font. openkino draws subtitles itself over the video rather than using the browser's built-in renderer, for full control and correct right-to-left text. Each line takes its direction from most of its letters (a Hebrew line starting with an English word is still right to left), and a file converted before the converter swapped back reversed punctuation is fixed the same way as it is drawn.
- **Find more:** searches OpenSubtitles live when the server has internet; without it, the request is queued for `subs.sh`. Internet helps but is never required.
- The chosen file and its sync map are what `gc` keeps; unchosen candidates are removed after 30 days.

## Data model

Two SQLite files: `catalog.db` is derived from `library/` and can be deleted and rebuilt at any time; `state.db` holds what people did and is never rebuilt.

**Ids.** Titles and episodes use their IMDb id (see Architecture), so a rebuilt catalog still lines up with existing state.

**catalog.db** (read-only for the server)

| Table | Holds |
| --- | --- |
| `titles` | Movies and series: id, kind, slug, title, original title, year, runtime, overview, folder, added date, images |
| `episodes` | Id, series id, season, number, title, overview, runtime, folder |
| `genres`, `title_genres` | Genre list and links |
| `people`, `credits` | Person bio and photo; role per title (actor, director, producer, writer), character, billing order |
| `companies`, `title_companies` | Production companies and logos |
| `audio_tracks` | Per video: index, language, label, channels |
| `subtitles` | Per video: candidates with language, file, source, score |
| `id_mappings` | `ok-` ids → IMDb ids found later |
| `filmographies` | Person + film (TMDB id) + job (director, producer, actor with billing): from `people/<nm>/filmography.json` |
| `outside_titles` | Every film a filmography or list names, owned or not: TMDB and IMDb id, kind, title, release date, votes, rating; with its card (overview, poster, texts per language) when a shelf lacks it |
| `title_trivia` | A title's trivia in each metadata language (facts and article, as JSON); read for one title's page, not held in memory |
| `lists`, `list_titles` | An outside list (from `lists/<id>.json`; its kind, decade or genre) and its titles in rank order: IMDb id, kind, title, year, votes, rating |
| `search` | FTS5 index over titles, people and companies |
| `title_langs`, `episode_langs`, `person_bios` | Title, overview and poster; episode title and overview; bio and where it comes from (a Wikipedia article's link, or none for TMDB's), per metadata language (the main tables hold the default language's) |

**state.db** (written by the server)

| Table | Holds |
| --- | --- |
| `profiles` | Name, colour, icon, keep-history flag, subtitle style (size, colour, outline, font), metadata language (`''`: the config's default), colour theme (`''`: its colour's), UI zoom (percent, 30 to 400; 100: normal), on-screen keyboard (`''`: from its button, `auto`: on focus), home seed (orders the home rows) |
| `progress` | Profile, video id, position, duration, watched flag, updated time |
| `subtitle_choice` | Video id (or series id as default) → chosen subtitle file |
| `subtitle_sync` | Video id + subtitle file → sync map (anchors, each holding or sliding) |
| `audio_choice` | Profile + video id → audio track |
| `subtitle_requests` | "Find more" requests from the UI and their status |
| `subtitle_account_usage` | OpenSubtitles account, day, downloads used |
| `encode_queue` | Video id → position, as people ordered the encode queue; titles not in it come after, oldest first |
| `journey_runs` | Profile + journey id → when it last started it (Start, Start again) |
| `unwanted` | Title id → when the house said it does not want it (Shelves leave it out; for everyone) |
| `ratings` | Profile + item id (a movie, a series as a whole, or an episode) → the profile's rating, 1 to 10, and when; a rating is about the film, so a redo keeps it |
| `watch_later` | Profile + title id (a movie or a series) → when it went on the profile's Watch later list; taken off when the profile has watched it all, or by hand; a redo keeps it |
| `lookups` | Item (video, title or person) + kind (subtitles, text, bio, poster, card: a missing title found by its IMDb id) + language → when it was last searched and whether anything was found |

Subtitle choice and sync map live only in `state.db`; the server and `gc` read them from there. `state.db` is the one file to back up.

## Server & REST API

`openkino serve` is one process serving the embedded web UI, a JSON API, and the media files with HTTP range requests; it reads `catalog.db` and the library, and writes only `state.db` (plus a subtitle file on export).

- No login; the active profile is sent with each request (`X-Profile` header).
- Listens on the LAN only. Its only outbound calls are subtitle searches and downloads asked for in the UI; everything else works with no internet.
- Notices when `build` swaps in a new `catalog.db` and reopens it without a restart. At start, a `catalog.db` an older openkino built (an older schema) is built again before serving.
- Made for a disk drive that encodes and ingests are busy with: it reads `catalog.db` and `state.db` through once, in order, when it opens them; it reads every library `meta.json` once at start in the background and then only those that change (the encode queue); the admin page's folder sizes are measured in the background and kept a minute. Ctrl-C stops it at once: streams stop, and other requests get 2 s.
- Video, subtitles and images are plain files served with ranges and cache headers; nothing is transcoded.

| Method & path | Returns / does |
| --- | --- |
| `GET /api/profiles` | Profiles for the picker |
| `PUT /api/profiles/{id}/subtitle-style` | Save size, colour, outline, font |
| `GET /api/series` | Every series: seasons and episodes in the library, episodes watched, not started / watching / finished, the next episode, the latest activity |
| `GET /api/journeys` | The profile's unfinished journeys with their next title, and the kinds with their counts and posters |
| `GET /api/journeys?kind=` | A kind's groups (eras, topics) and journeys, with the profile's progress; `&group=` narrows to one group |
| `GET /api/journeys/{id}` | A journey: its titles in order, each seen this time or watched before, the next one, whether it is the profile's |
| `POST /api/journeys/{id}/start` | The profile starts it, or starts it again |
| `DELETE /api/journeys/{id}/start` | The profile leaves it |
| `GET /api/shelves?kind=&stars=` | The shelves, the closest to complete first: kind, name, picture, owned, missing, stars, gold |
| `GET /api/shelves/{id}` | A shelf: its titles in order, each owned (with encode and subtitle state) or missing (its card), unwanted ones apart |
| `GET /api/shelves/missing` | The shopping list: every missing title of every shelf, by priority, with the shelves that want it |
| `GET /api/shelves/missing.txt?lang=&shelf=` | The missing films as plain text to download, a name and its year per line ("Heat (1995)"): the shopping list's by priority, or one shelf's in its order; names in `lang` where the cards have it (else the metadata languages' order); series and unwanted titles left out |
| `PUT /api/unwanted/{titleId}`, `DELETE …` | The house does not want a title / wants it again |
| `GET /api/simple` | Simple mode's home: `big` (a title summary with its overview, or null), `continue`, and the programme's `rows` on now (theme, name and line in the profile's interface language, title summaries). Plans the first programme when there is none |
| `PUT /api/not-for-us/{id}`, `DELETE …` | Keep a movie or a series out of the programme, for the whole house, or let it back in (else 404); a title's page has `not_for_us` |
| `GET /api/home` | Continue watching, suggestion rows (each with its reason), recently added, genres; ordered by the profile's home seed (`?seed=` overrides it: tests, and "Surprise me", which picks afresh each click) |
| `GET /api/titles?f=&match=&kind=&status=&sublang=&sort=&page=` | Browse list. `f=field:value` (repeated) is a condition on `genre`, `decade`, `year`, `person` (any role) or `company`; `match=all` (default, AND) or `any` (OR) joins them all; `kind`, `status` and `sublang` narrow either. The older `genre=`, `decade=`, `year=`, `person=`, `company=` are conditions too |
| `GET /api/companies` | Every company of the library's titles, by name, with its logo and title count (browse's company picker) |
| `GET /api/titles/{id}` | Movie or series detail: credits, companies, audio, subtitles, up next |
| `GET /api/titles/{id}/links` | The journeys and shelves the title is on, as their cards; each journey with where the title sits in it |
| `GET /api/titles/{id}/seasons/{n}` | Episodes with progress |
| `GET /api/people/{id}` | Bio and their titles in the library, by role |
| `GET /api/people/{id}/links` | The person's journeys and shelves, as their cards |
| `GET /api/companies/{id}` | Company and its titles |
| `GET /api/search?q=` | Titles, people, companies |
| `GET /api/history` | This profile's watch history |
| `PUT /api/progress/{videoId}` | Save position and the time really played since the last save; marks watched past 90% |
| `DELETE /api/progress/{videoId}` | Take a video off Continue watching: forget its position and time played (watched stays) |
| `PUT /api/watched/{videoId}` | Mark or unmark watched; given a series' id, every episode of it the library has |
| `GET /api/titles/{id}/trivia` | A title's facts in the profile's metadata language (else the next there is) and its article in the first language that has one, each saying its language |
| `PUT /api/ratings/{id}`, `DELETE …` | The profile rates a movie, a series or an episode 1 to 10 (`{"rating": n}`), or takes it back; the guest's are accepted, not kept. Titles, episodes, videos and history rows carry `my_rating` (videos and history rows also `rate_id`, what they rate); `GET /api/titles` takes `rating=` (`none`, or a number for that or more) and `sort=-rating` |
| `GET /api/later`, `PUT /api/later/{id}`, `DELETE …` | The profile's Watch later list (title summaries, the latest added first), a movie or a series put on it or taken off (else 404); the guest's are accepted, not kept. Title summaries carry `later`; home has `later` (up to 24). A video becoming watched takes its title off once all of it is watched |
| `PUT /api/subtitles/{videoId}/choice` | Choose a subtitle (or set the series default) |
| `PUT /api/subtitles/{videoId}/sync` | Save the sync map |
| `POST /api/subtitles/{videoId}/export` | Bake the sync map into the file |
| `POST /api/subtitles/{videoId}/requests` | Find more candidates (live if online, else queued) |
| `GET /media/{videoId}/video` | The MP4, with range support |
| `GET /media/{videoId}/subs/{file}` | A WebVTT file |
| `GET /img/{kind}/{id}/{name}` | Posters, backdrops, photos, logos (kinds: title, episode, person, company, and missing: a missing title's card) |
| `POST /api/profiles` | Add a profile (name, colour, icon) |
| `PUT /api/profiles/{id}` | Change a profile's name, colour and icon |
| `GET /api/genres` | Genres with title counts, for browse |
| `GET /api/videos/{videoId}` | Everything the player needs for one video |
| `PUT /api/audio/{videoId}` | Choose an audio track |
| `GET /api/languages` | The configured subtitle languages (for the browse filter) and metadata languages, with their defaults |
| `PUT /api/profiles/{id}/metadata-language` | The language a profile sees titles, overviews, bios and posters in (`""`: the default) |
| `PUT /api/profiles/{id}/theme` | A profile's colour theme: one of the themes (`cinema`, `night`, `forest`, `sunset`, `dusk`, `sunny`, `candy`, `plain`), or `""` for its colour's; anything else is a 400 |
| `PUT /api/profiles/{id}/show` | Which titles a profile's lists show: `playable` (only what a browser plays now) or `""` (all); anything else is a 400 |
| `PUT /api/profiles/{id}/zoom` | How big a profile's UI is drawn: `{"percent": n}`, n from 30 to 400 (100 is normal); anything else is a 400 |
| `PUT /api/profiles/{id}/mode` | Which openkino a profile sees: `advanced` or `""` (simple mode, the default); anything else is a 400 |
| `PUT /api/profiles/{id}/keyboard` | When a profile's on-screen keyboard opens: `auto` (whenever a text field gets focus) or `""` (only from its button); anything else is a 400 |
| `GET /api/drives` | The drives plugged into the box, under `drives.roots` (default `/run/media` and `/media`), but not the library's own disk mounted there too: path, name, filesystem, free and total bytes; and the roots |
| `GET /api/drives/folder?path=` | A folder under the roots: its subfolders (hidden ones left out), its parent while that is under the roots, whether it can be written to, its filesystem and free space. A path outside the roots (through `..` or a link too) or a relative one is a 404 |
| `POST /api/drives/folder` | Make a folder: `{"path": parent, "name": name}`, under the roots; returns it (201) |
| `GET /api/copies/preview?id=&season=&subs=` | What the copy dialog offers (X-Profile): the names in each metadata language (label, folder, file; different ones only) and the profile's language; the number of videos and their bytes; the subtitles: per version for a movie or an episode (file, language, source, score, confirmed, shown), per language for a series or a season (episodes having one), the shown one in `subs` (else the configured default, else the first; `off`: none) marked `default` and first |
| `POST /api/copies` | Copy to a drive (X-Profile): `{"id": movie, series or episode id, "season": n (a series' season; 0 or none: all of it), "dir": folder, "name_lang": the names' language ("": the profile's), "files": subtitle files (a movie or an episode), "languages": subtitle languages (a series or a season: each episode's shown version)}`; the title gets a folder of its own in `dir`. Refused before it starts: a folder outside the roots or not writable, a language not fetched, a subtitle the video has not, files too big for FAT32, too little room. Queued (202); copies run one at a time |
| `GET /api/copies` | The copies since the server started (the last 20 finished): label, folder, status (`queued`, `running`, `done`, `failed`, `cancelled`), bytes and files done of all, the file being copied, the error |
| `DELETE /api/copies/{id}` | Stop a queued or running copy (its half-written file is removed); a finished one leaves the list |
| `POST /api/profiles/{id}/shuffle` | A new random home seed for the profile (the top bar's shuffle); returns the profile |
| `GET /api/encode-queue` | Titles waiting for their encode, in queue order, with source size, duration and an estimate |
| `PUT /api/encode-queue` | Save a new order (the full list of video ids) |

## Web UI

The starting point is the [screen mockups](https://claude.ai/artifact/YShhSwB4Q1tRiTSgpJp17y); they set the structure and will keep changing.

| Screen | What it shows |
| --- | --- |
| Who's watching | Profile picker, no passwords; guest keeps no history |
| Home | "Surprise me" random pick in a slim band on top (no banner; a greeting by the hour, with the profile's name, and the six biggest genres to narrow by), then continue watching (most recent first; resume is there), Watch later (the latest added first, each card with a ✕; its heading leads to the list's page), suggestion rows each with its reason, recently added, then a row per genre (biggest first, its titles drawn from the whole genre in the order of the profile's home seed; its heading and "See all" lead to Browse). Sideways rows have arrows and mouse drag, no scrollbar |
| Movie | Video/backdrop with play, info, audio + subtitle choice before playing; "Up next" on the right; cast, director/producers, companies at the bottom; ten stars for the profile's rating (a click rates, a click on the rating it has takes it back); a series has them too, and each episode a small "★ 8" that opens them. Below the shelves, "Trivia & background": the facts by kind (a few each, the rest on a click), the article's lead and its sections, each opened on a click, and the sources (Wikipedia, credited, linked; Wikidata); a series page too |
| Series | Seasons as tabs, episodes with progress, series-wide subtitle default |
| Person | Bio (one from Wikipedia ends "From Wikipedia", linked to the article), photo, their titles in the library, filter by role |
| People | Everyone in the library's credits in one role (tabs: actors, directors, writers, producers), by name, with photos; a sticky bar of letters jumps to the first name starting with one (letters nobody's name starts with are greyed out). No typing needed |
| Browse | Conditions from four tabs: genres, decades and years, actors and crew (photos by role, a box to type in, an A–Z bar, as on People), companies (logos on light tiles, the same box and bar). The conditions in force sit in a bar at the top: each switched off (kept, crossed out) or on with a click, removed with ✕, joined all by AND or all by OR (a two-way switch, or a click on any AND/OR between them), with the live title count. Type, watched and subtitles in a language always narrow the result; sort; all in the URL. With conditions on arrival (a link, a bookmark) the tabs start closed, so the results come first. "My rating" narrows too (any, 9, 8, 7 or 5 or more, not rated yet) and sorts; a card shows the profile's rating |
| Player | Native video element, ±10s, timeline, the mouse wheel over the picture turns the volume (5% a notch, the level shown for a moment); subtitles drawn by openkino; side panel with candidates, live sync anchors, export, audio track, per-profile subtitle style. At the end, "How was it?" with the ten stars |
| Series | Every series in the library. On top, "Your series": the ones the profile is part way through, the latest watched first, each with a ▶ button for its next episode ("S2 E5") that plays it; the poster opens the series page at that season. Then all series as posters with their seasons and episodes in the library and, once started, a bar of the episodes watched. Filters: all, not started, watching, finished; sort: recently added (the default), name, year. All in the URL |
| Shelves | See Shelves |
| Queues | Three tabs. **Encode queue:** titles waiting for their encode, in order, with estimates; anyone can reorder them, and a title page has "encode next". It only orders; encodes run from `encode.sh`. **Subtitle searches** (`?show=subtitles`): the queued searches `subs.sh` runs, oldest first, each with its language, when it was queued and why it waits (view only). **Copies to drives** (`?show=copies`): the copies to USB drives, as in the top bar. Reached from an icon in the header, next to the profile, not from the main navigation |
| Phone | Same screens in a single column with a bottom tab bar; below 480px wide the top bar has only its icons (the tab bar's Home replaces the wordmark) |
| Watch later | The profile's own list of movies and series to watch, the latest added first, each card with a ✕ that takes it off. A title goes on from its page (a button beside the others) or from any title card (a bookmark over the poster, shown on hover and on a card already on the list, always on touch screens); the same bookmark takes it off. A movie leaves once watched (to the end or marked), a series once every episode is; a redo keeps it. The guest keeps none, so sees no bookmarks |
| Navigation | Home, Watch later, Browse (movies and series, filtered by type there), Series, Journeys, Shelves, People. History is an icon in the top bar beside the queues and the profile, so the bar keeps seven sections (the phone's tab bar says "Later"); on a narrow phone the admin icon gives way to it |
| Top bar | On a computer, two tiers: Back, the logo (a film frame with a play sign, in the theme's accent) and "openkino", search, the tools in groups (only what plays and shuffle; language and theme; history, queues and admin) and the profile; below them the six sections as big tabs with icons, the current one tinted in the accent. A phone keeps one row and the bottom tab bar. The first row is always on screen: it stays at the top while a page scrolls (sticky letters and jumps stop under it), and on the player too, whose picture fills the window below it; only full screen covers it. The section tabs are part of the page under it: they scroll away, and the player has none |

**Behaviour**

- Mouse first: every action is a visible click target of at least 44px; hover shows extra actions. Arrow keys and Enter work but are not required.
- **Feels alive.** Everything that can be clicked answers the mouse: buttons, tabs and icons light up on hover and press in on a click; posters lift with an accent ring; a new page fades in; a thin accent bar runs along the top while the app waits for the server (after 150ms, so quick answers show nothing). Motion is short (120-320ms) and off for those who ask for reduced motion. Pages are airy: wide margins, a big gap between rows, fewer and larger posters in view.
- Right-to-left subtitle languages (e.g. Hebrew, Arabic) render right-to-left; so do titles, overviews and bios in them. The UI itself is English.
- **Metadata language per profile.** Each profile sees titles, overviews, episode names, bios and posters in its language: its own choice (profile settings, or the header's switch, which moves to the next language), else `languages.default_metadata`; a field missing in that language falls back to the next language in `languages.metadata`, a poster first to one without text. The server picks per request, so a change needs no rebuild. Genres, people's names and slugs stay as they are. Search finds a title by its name in any language.
- **Interface language per profile.** Buttons, menus and messages come in English or Hebrew (`languages.ui` in `openkino.yaml` lists those offered, `languages.default_ui` the default; openkino ships `en` and `he`). Each profile chooses in profile settings, or in the top bar's language menu (a globe): two short lists, the interface's language and the titles', each language named in itself, applied at once. A right-to-left language lays the whole page out right to left, except the player's controls and timeline, which stay left to right as in every video player. The server's home rows and up-next reasons carry their kind and arguments, worded by the interface; genres are translated by id. The server's own messages (errors, "find more" results) stay in English.
- **Colour theme per profile.** Eight dark themes, one per profile colour (Cinema amber, the default; Night blue; Forest green; Sunset coral; Dusk lavender; Sunny yellow; Candy pink; Plain grey). Each is designed whole: accent, the text on it, surfaces tinted toward it, and a background of soft glows in its colours at the top of the page with a faint motif (film perforations, stars, leaves, waves, moons, suns, confetti; Plain has none), drawn in CSS, fixed while the page scrolls, never animated; the player stays black. Presets only, no custom colours: each is checked to stay readable. A profile sees its colour's theme until it picks one in the top bar's theme drawer (a palette icon: a preview card per theme, applied at once and saved in the profile, so every device shows it). The profile picker shows the default.
- **UI zoom per profile.** The same drawer has the UI's size above the themes: five presets (80%, 90%, 100%, 125%, 150%) and, under them, smaller and bigger buttons around the current zoom, each a step of 10% (to the next multiple of 10) from 30% to 400%. They zoom the whole page, text, icons, spacing and posters alike; a change shows at once, and quick clicks each take a step and are saved in order. On phones under 480px wide the zoom is at most 110%, so the top bar still fits. The player's controls grow too; subtitles keep their own size setting. Saved in the profile.
- **On-screen keyboard.** For a TV or a computer with only a mouse: every text field (searches, a profile's name, Browse's year) has a keyboard button at its end that opens a floating keyboard over the page. It types into the field as typing would (search follows as it goes); a layout per language, the interface's first, then the other interface and metadata languages that have one, switched by a globe key (openkino ships English, with a one-shot shift for capitals, and Hebrew); a number pad for number fields; delete, space and Enter (sends the field: a search, a year, a new profile) and a close button. Its keys never take the focus, so the field keeps its caret. The letters span the screen's width (less a margin), keys stretched to fill it, at the bottom, and drag up and down by the top bar; the number pad is small and drags anywhere; the place is kept in the browser. Clicking outside the fields closes it. The look drawer's "On-screen keyboard" choice, saved in the profile: "From its button" (the default) or "When I type" (it also opens whenever a text field gets focus). Touch screens (phones, tablets) have their own keyboard: no button, no choice, it never opens.
- **Words.** The interface speaks as a person would: "Yesterday", "Thursday", "two hours and 19 minutes" rather than dates and codes; season and episode numbers have no leading zero ("S1 E4"; only file names and ids keep "S01E04", so they sort); nothing is said twice (a row's cards do not repeat its reason); an empty page says what to do next; no jargon (encode, AV1) outside the queues, admin and the technical details. In a right-to-left interface, names in another script line up with the text around them, and each part of a facts line keeps its own direction.
- **Text cursor.** Shown only in text fields, also when the browser's caret browsing (F7) is on; the subtitles over the video cannot be selected.
- **Copy to a USB drive.** For a friend who brings a USB stick: plug it into the box, and "Copy to USB" on a movie's page, a series' page, a season (by the season tabs), an episode (a small button on its row) or the player (which pauses for it) opens a dialog. First what to copy: the language of the file and folder names (one per metadata language, the profile's first; shown only when they differ), the folder and file that will be made, and the subtitles to take, ticked: only the one shown when watching (the player's language, else this browser's for the title, else the configured default; in it the chosen version, else the best). A movie or an episode lists each version (language, source, match, "chosen"); a series or a season lists languages, each episode taking its shown version. Then where: the drives plugged in under `drives.roots` (refreshed every 2 seconds, so one plugged in meanwhile shows up; the library's own disk is left out), or the roots themselves; inside a drive, folders open one by one, Back goes up (never above the roots), and "New folder" makes one. "Copy here" (free space beside it) makes the title a folder of its own there and copies the video (the library keeps its own) and the subtitles ticked, nothing else: `Heat (1995)/Heat (1995).mp4`, an episode `Breaking Bad (2008)/Season 01/Breaking Bad S01E04 - Cancer Man.mp4`; names keep to what FAT32 allows. Subtitles are SRT (UTF-8 with a BOM, which TVs read), sync map applied. One subtitle is named as its video (`Heat (1995).srt`), so players load it by themselves; several are named by language (`….he.srt`), numbered within one (`….he.1.srt`). It is refused at once when a file is over 4 GB on FAT32 or the room is short. A copy runs in the background, one at a time; the top bar's copies button (shown once there was a copy; on a phone only while one runs or after one failed, in History's place; a ring fills as it goes) lists them with progress, a stop button and "safe to unplug" when done (files are flushed to the drive). Stopping removes the half-written file. A video already there with the same size is kept; a different file under its name stops the copy rather than overwrite it. The copies are kept in memory: a restart forgets them. The files are AV1, which older TVs may not play.
- No library editing in the UI, except subtitle choice, sync, "find more", marking watched and ordering the encode queue.
- Progress saves every few seconds and on pause or close; resume is the default action everywhere.
- **A peek is not a start.** A video counts as started only once it has really played (seeks left out, peeks added up) for five minutes or a tenth of it, whichever is less, or is watched. Until then nothing shows it: not Continue watching, the series the profile is watching, progress bars, a resume point, the history or the suggestions. A card on Continue watching has a ✕ (on hover) that takes it off.

## Suggestions (no ML)

Suggestions are plain rules computed from the profile's own history and the library; every row and item says why it is there.

| Rule | Example label |
| --- | --- |
| Same director as something watched recently | "More from Michael Mann" |
| Same lead actor | "More with Robert De Niro" |
| Unwatched in the profile's most-watched genre + decade | "Unwatched 90s crime" |
| Next episode of a series in progress | "Next: S1 E5" |
| Recently added to the library | "Recently added" |
| Random unwatched pick, optional filters | "Surprise me" |

- Watched titles are never suggested again, except in history.
- **Home seed per profile.** The order of the home rows (which history rows, the titles in them and in the genre rows) comes from a seed kept in the profile: the same on every visit and device until the profile asks for a new one with the shuffle button in the top bar (crossed arrows; on narrow phones it sits in Home's top band). A shuffle elsewhere goes to Home. Continue watching, next episodes and recently added keep their own order (most recent first).
- `Suggester` is a brain: rules first; another implementation can replace it without touching the API or UI.

## Journeys (no ML)

A journey is a run of titles worth watching in order, made by plain rules from the library: all of a director's films, an actor's lead roles, a decade's crime films. They are there for tired evenings: pick one, press Continue, no choosing. Journeys hold every title they cover, watched or not (people re-watch).

**Kinds** (each a `JourneyMaker` rule; a kind with no journeys is not shown)

| Kind | Rule | Order | Example |
| --- | --- | --- | --- |
| Directors | A director of 3 or more library titles | Release order | "Quentin Tarantino", 6 films |
| Actors | One of the two top-billed on 3 or more titles | Release order | "Al Pacino" |
| Eras | A genre with 4 or more titles in one decade; grouped by decade | Release order | "1990s › Crime" |
| Franchises | TMDB's collection of a movie, 2 or more in the library | Release order | "The Godfather Collection" |
| Topics | A TMDB keyword on 4 or more titles, grouped under broad topics | Release order | "War › World War II" |
| Box sets | Titles that came from one folder of `raw/` holding several titles | Folder order | "History of World War II" |

Directors, actors and eras come from the catalog as it is. Franchises and topics need TMDB's collection and keywords in `meta.json` (fetched at ingest, backfilled by `refresh`); box sets need the `raw/` folder a title came from, recorded at `place`.

**Progress.** Per profile, "this time through": a journey is the profile's once it presses Start on it (`journey_runs` in `state.db`), and from then a title counts as seen when its movie, or every episode of its series, was watched since. Continue is the title after the last one seen in the journey's order, else the first not seen; when all are seen the journey is finished and offers Start again (a new start time). Leave forgets it. Titles watched before the start are marked "watched before" but do not count.

**Pages** (Journeys sits in the navigation between Browse and People)

| Page | Shows |
| --- | --- |
| Journeys | A road drawn from Start to Finish across the top, under it the name and what journeys are. "Tonight's journey": one the profile has not started (a director or actor with a photo, three titles or more), picked by the profile's home seed (it changes with the shuffle), large, over a blur of its posters, with its first posters fanned and a big Start that makes it the profile's and plays the first title. A strip "Continue your journeys": the profile's unfinished journeys, the one with the latest activity first, each with its next title, one click to play. Then a wide band per kind: its sign, name, how many journeys, its three biggest by name ("+62 more"), and a tilted strip of film with eight of its posters that runs while the mouse is over it |
| A kind | A card per journey (photo or posters, name, title count, "3 of 6" when the profile's); its own first, then the biggest. Eras and topics show their groups (decades, broad topics) first, one click to their journeys |
| A journey | Its name and why it exists ("6 films directed by Quentin Tarantino"), a big Continue (or Start, or Start again), then the titles in order as a road from Start to Finish: each title a checkpoint with its card outside the road, a check on those seen this time ("watched before" on the card), the road painted up to the last one seen, the next one pulsing; Finish turns gold when the journey is done. Wide screens swing the road between two lanes; phones keep it at the edge. Breadcrumbs: Journeys › Directors › Quentin Tarantino |

Play goes to the player for a movie, to the series' page for a series.

- `JourneyMaker` is a brain: rules first; another implementation can replace it without touching the API or UI.
- Journeys are computed from the catalog when it is opened, so they follow every `build`; only the runs are stored.

## Shelves (no ML)

A shelf is a set of titles the house can complete: every film a director made, an IMDb top list, a franchise, the seasons of a series. Each shows what is in the library and what is missing, and earns stars as it fills. It is the collector's side of openkino: what to get next, and the pleasure of a full shelf. Shelves cover titles owned or not; Journeys cover only what is owned.

**Kinds** (each a `ShelfMaker` rule; built in this order)

| Kind | A shelf for | What counts | Example |
| --- | --- | --- | --- |
| Directors | Every director with 2 or more library titles | Their feature films as director, released | "Quentin Tarantino", 10 of 10 |
| Lists | Each outside list with 1 or more library titles | Its titles, best first (a curated list in its own order) | "IMDb Top 250", "Best of the 1970s", "Best of Horror", "Cannes: Palme d'Or" |
| Producers | Every producer (the job "Producer", not executive) with 3 or more library titles | Their feature films as producer, released | "Jerry Bruckheimer" |
| Franchises | Every TMDB collection with a library title | Its released films | "The Godfather Collection", 2 of 3 |
| Series | Every library series missing a season or an aired episode | Its seasons | "Breaking Bad", 4 of 5 seasons |
| Actors | Every actor with 3 or more library titles in a lead role (billed in the top three) | Their lead roles in feature films, released | "Al Pacino" |

- A title counts only when it is known enough: 500 or more votes on TMDB (or 5,000 on IMDb). So an unknown short or a TV appearance never keeps a shelf from completing. A title in the library always counts.
- A shelf over 40 titles keeps the 40 most voted (plus every one owned), so it can still be completed.

**Lists.** Made from IMDb's datasets (`title.basics`, `title.ratings`; free for personal, non-commercial use; the `imdb` provider, configured for `lists` by default, no key), downloaded by `shelves` at most once a month (a source with no files means no lists). They use IMDb's weighted rating (votes weigh in, 25,000 votes the weight; few votes pull a title to the average). The lists: Top 250 movies (25,000 votes or more), Top 100 series (10,000), the best 25 movies of each decade from the 1930s (5,000), the best 50 movies of each of 15 genres (action, adventure, animation, comedy, crime, documentary, family, fantasy, horror, mystery, romance, science fiction, thriller, war, western; 5,000) and the Top 50 miniseries (10,000). **Curated lists** come from Wikidata (free, CC0, no key; the `wikidata` provider, configured for `curated` by default), each one SPARQL query fetched with the IMDb lists: the winners of the Oscar for Best Picture, for Best International Feature and for Best Animated Feature, the Best Picture nominees, the Palme d'Or, the Golden Lion and the Golden Bear (each newest first), the Criterion Collection (by spine number) and the US National Film Registry (newest pick first). A curated title takes its name, year and votes from IMDb's ratings; one they lack (under 5,000 votes) is left out. Curated lists missing from `lists/` are fetched at the next `shelves` even when the IMDb lists are fresh; one that cannot be fetched keeps its old file. A list file records the version of the rules it was made by; a list made by older rules is made again at the next `shelves`, not a month later. A list longer than 250 titles keeps on its shelf the titles owned and the 40 most voted others, in its order. Each list file keeps the ids, titles, years, votes and ratings, best first. A list is a shelf once the library has one of its titles; only then are cards made for what it lacks, each found on TMDB by its IMDb id (one TMDB does not know is looked up again after 30 days).

**Stars**

| Stars | When |
| --- | --- |
| ☆ | Started: at least one title |
| ★★ | Half or more |
| ★★★ | Complete |
| Gold ★★★ | Complete, every title encoded, with subtitles in every configured subtitle language |

A title the house marked as unwanted is left out of the count, so a shelf can complete without it. Unwanted is for the whole house (`unwanted` in `state.db`), and can be taken back.

**Priority** of a missing title, for the shopping list and within a shelf: the share of its best shelf already owned × how known the shelf's person or list is (their titles' votes) × how known the title is (its votes, on a log scale). The one film missing from a nearly complete director comes first; an obscure film of a director with one title comes last.

**Pages** (Shelves sits in the navigation between Journeys and People)

| Page | Shows |
| --- | --- |
| Shelves | Tabs per kind (directors, lists, producers, actors) and "Complete" (the trophy shelf). Cards with a picture (the person's photo, the franchise's posters; a list wears its own cover: a 3 × 3 mosaic of nine posters spread evenly over the whole list, owned and missing alike, with its sign in a corner (a statuette for the Oscars, a palm for Cannes, a disc for Criterion, a star for IMDb's tops); with fewer than four posters, its sign and name over a dark blur of them, so no one film reads as the list; names wrap rather than end in an ellipsis), the name, "8 of 10", the stars, the closest to complete first |
| A shelf | Its name, stars and count; a list's "About this list": what it is, how it was made, and links to where it comes from (Wikipedia, the official site, Wikidata, or IMDb's own chart or search for the same cut), opened in a new tab; a person's shelf (a director's, a producer's) "About" them: their roles with how many library titles in each ("Producer of 11 titles here · Director of 1"), their bio (folded after five lines, "Read more"), and "All about" them; its titles in order (release order, or rank for a list), owned ones as normal posters (gold rim when encoded and subtitled), missing ones as greyed cards with "Missing" and the year, and on hover (always on a touch screen) a copy button that puts "Name (Year)" on the clipboard; a missing card opens its details in a dialog over the page (Escape or a click outside closes it), with "Copy the name" and "Don't want" (unwanted ones in a fold at the bottom, with "Want again"); under the count, "Copy English names" (a button per metadata language) puts its missing films' names on the clipboard, one per line, and "Export as .txt" downloads them in English |
| Shopping list | Every missing title by priority, each with the shelves it would fill ("completes Tarantino"); a button copies it as plain text (title, year, IMDb id), a button per metadata language copies only the missing films' names in that language ("Copy Hebrew names"), one per line, and "Export as .txt" downloads them in English |

**Telling them apart.** A journey's picture is framed as a strip of film (sprocket holes down both sides, a route badge, a progress line once started); a shelf's is a display case: velvet inside a brass rim, glass over the picture, a brass gauge of how full it is and, on its card, a brass nameplate with the name and stars; the rim glows when complete and the case is gilded when gold. Everywhere they appear: cards, their own pages, the row below.

**Everything links.** A movie's page has its journeys beside it, above Up next ("On these journeys": a small film strip each, its name, "Title 2 of 3", the profile's place); a series' page has them beside its top. The shelves the title is on are a row above the cast ("On these shelves"). A person's page has their journeys and shelves under their name, as wide tiles with posters (the photo is already there): a journey with Start or Continue (the next title) right there, a shelf with its stars, count and what is missing. A person's journey and shelf link to the person ("All about Michael Mann") and show the same row, so a director's journey, shelf and page are a click apart.

- `ShelfMaker` is a brain: rules first; another implementation can replace it without touching the API or UI.
- Shelves are computed from the catalog when it is opened, like journeys, so a title placed by `ingest.sh` fills its shelves at the next `build`, matched by its IMDb id. Only "unwanted" is stored.
- Nothing here needs the internet while watching: filmographies, lists and cards are fetched by `shelves` (admin) and kept in the drive.

## Simple mode (no ML)

openkino shows everything the house owns, and that is too much on a tired evening. Simple mode is openkino as a channel with an editor: someone who knows films and series picks a few things from the library, gives each group a name and a reason, and changes them slowly. The library as it is today becomes advanced mode.

**Two modes**, per profile, kept in `state.db`:

| | Simple (the default) | Advanced |
| --- | --- | --- |
| For | Sitting down and watching | Exploring, learning, reading, managing |
| Home | One big title, Continue watching, the programme's rows | Today's home |
| Navigation | Home and search; the language and the look menus | Today's sections, queues, admin |
| A title | Play or continue, a few lines about it, the episodes of a series, "Already watched", "Not for us" | Today's page |
| Player | Today's player, without the technical details | Today's player |

- One button in the top bar switches mode, both ways; the profile remembers it (`profiles.mode`). Nothing is removed from advanced mode. Languages, colours and size are in the top bar of both, and hold in both.
- Hidden is not locked: search in simple mode covers the whole library, and a link to any page still opens it.
- No shuffle, no "see all", no genres to narrow by in simple mode: more to choose from is what it is there to avoid.
- No "just arrived" row: what is new is news for advanced mode. New titles come in through the rows, at the next planning.
- **"Not for us"** takes a title out of the programme for good, for the whole house (its page undoes it, in both modes). Of a franchise, the first film out keeps the rest out.
- **"Already watched"** marks a movie, or a whole series, watched by the profile: it leaves the profile's rows at once and is not planned again for the house.
- Those two are the only controls: no pinning, no ordering, no asking for more.
- The big title comes from the rows on and stays for a week, or until it is watched or taken out. Rows come with the one that started last first.

**The programme** is 6 rows of about 10 titles, one for the whole house: people choose together, often on one profile.

- **Slow.** Each Thursday the row of one place gives way to a new one, in turn, so a row is on for six weeks. A row stays until the next one of its place starts: when nothing more is planned, the last rows stay. Opening the page never changes anything.
- A row has a theme, a name and a line ("Behind bars: getting in is easy."), in every interface language.
- Only titles a browser plays now, that no profile finished or began, and of a franchise only the first one unseen. A title is in one row at a time, and rests 26 weeks after it leaves; a theme (and a person) rests 40.
- Rows on together differ: at most two about a kind of story and two about a mood, and one each by era, length, praise, person, with children, series, and true stories. Some themes belong to a season (winter, summer, horror in October, the Oscars) and go first then.
- A row has at most four very famous films (but for the rows that are about those), so the great ones last for months beside ones to discover; at most one film with no rating (unless most of the library has none); and one film by a director or with a star, unless it is that person's row.

**The editor** (`Programmer`) is a brain: rules first; another implementation can replace it without touching its callers.

- The themes are written (about 70, in `internal/brain/programme/themes.go`), each with the rule for what fits: genres, years, length, lists, ratings, words in the English overview. People with eight films or more get a theme each.
- The story themes also have an editor's picks (`picks.go`): well-known films by name and year, from any library. Those the house has go first.
- Ratings come from what Shelves already fetched (the outside lists and the filmographies), votes weighed in; what the house rated or finished nudges the choice.
- The same library, history and day give the same programme.

**Planning.** `programme.sh` (bash) runs `programme`, which plans the next 13 weeks (`--weeks N`) and keeps them in `state.db`; `--dry-run` only shows them, `--lang he` in another language. `ingest.sh` runs it at its end. What is on stays as it is; only the rows to come are chosen again, from the whole library as it is now, so new titles may join them and titles watched since leave them. When there is no programme at all (an upgrade, a new library), `serve` plans the first when simple mode's home is opened. It never needs the internet.

## Tech stack & build

One Go module builds one static `openkino` binary (`CGO_ENABLED=0`) with the web UI embedded; the drive needs nothing else except `ffmpeg`/`ffprobe` on `PATH` for ingest.

| Area | Choice | Why |
| --- | --- | --- |
| Language | Go, latest stable | Static binary, simple concurrency |
| SQLite | `modernc.org/sqlite` (pure Go) | Keeps the build CGO-free; FTS5 for search |
| SQL | sqlc: typed Go generated from plain SQL; no ORM | Output is plain `database/sql`, no lock-in |
| Migrations | Embedded in the binary (goose or a small runner) | Schema upgrades itself on start |
| HTTP | Standard library `net/http` with method + path patterns | No framework needed |
| Logging | `log/slog` with our own handler (`internal/logx`): one line per record in columns (time, level colored on a terminal, component, message, then `key=value`). `serve` logs to stdout at info; admin commands to stderr at warn (stdout is their output, which scripts read), info with `--verbose`; `OPENKINO_LOG=debug\|info\|warn\|error` sets the level of any command. Always logged at their level: outside calls (URL with keys and tokens taken out, status, time, size; failures and calls of 5 s or more at warn), statements and commits of 100 ms or more and transactions that waited for a lock (warn), requests of 1 s or more except video streams (warn), each job step with its time | Standard library |
| Config | YAML, one small file | Readable, few keys |
| Web UI | Svelte 5 + Vite, client-only single-page app, embedded with `go:embed` | Small, fast bundles for weak TV browsers; Node only on the dev machine |
| Video | `ffmpeg` with SVT-AV1 | Best available AV1 encoder |
| Metadata | TMDB API v3 (first provider) | Movies, series, people, companies, IMDb ids |
| Subtitles | OpenSubtitles REST API (first provider) | Hash search, multiple accounts |

- Dependencies are kept to a minimum and pinned; versions are checked against the latest stable release when the project starts.
- Every primitive has unit tests; an end-to-end suite in `e2e/` grows with each phase and must pass after every task.
- Test data: start from the existing fixtures in `/home/david/work/my-projects/my-collection/testdata` and adapt them; providers are faked with local HTTP servers so all tests run offline.
- `make` builds the UI, then the binary; the result is copied to the drive root.

## Build plan

Seventeen phases, bottom up (the last twelve, Refresh, Deferred encode, Languages, Playback details, Interface languages, Admin, Journeys, Shelves, Ratings and trivia, Watch later, Bios from Wikipedia, and Simple mode, came after using it); every task ends with passing unit tests, a green end-to-end run and a commit. Phase 1 will be refined further before coding starts.

| # | Phase | Task | Done when |
| --- | --- | --- | --- |
| 1 | Infra | Repo skeleton: Go module, Makefile, linter, `openkino version` | Binary builds fully static |
| 2 | Infra | Config: load and validate `openkino.yaml`, find the root | Bad configs fail with clear errors |
| 3 | Infra | `openkino init`: create and verify the layout | e2e: a fresh root is initialised |
| 4 | Infra | Test harness: adapt existing testdata, fake provider servers, `e2e/` runner | e2e runs offline |
| 5 | Infra | `catalog.db` schema, migrations, `CatalogStore` (sqlc) | Round-trip tests pass |
| 6 | Infra | `state.db` schema, migrations, `StateStore` | Round-trip tests pass |
| 7 | Infra | `BlobStore` interface + local filesystem implementation | Seek, move, trash, symlinks tested |
| 8 | Primitives | `meta.json` schema: read, write, validate | Round-trip and version tests |
| 9 | Primitives | Provider interfaces, compile-time registry, priority/fallback chain | Fake providers prove the fallback order |
| 10 | Primitives | TMDB v3 provider: metadata, artwork, people | Tests against recorded responses |
| 11 | Primitives | OpenSubtitles provider + account pool, usage in `state.db` | Rotation and quota exhaustion tested |
| 12 | Primitives | Tool: `Probe`, incl. Dolby Vision profile 5 detection | Fixtures classified correctly |
| 13 | Primitives | Tool: `Encoder` (remux vs encode, HDR10 passthrough, AAC, faststart) | A 2s clip encodes and passes `Probe` |
| 14 | Primitives | Tool: `SubtitleConverter` (SRT/ASS → WebVTT, encodings) | windows-1255 fixture converts correctly |
| 15 | Primitives | Tools: `Hasher`, `ImageResizer` (JPEG), `DiskSpace` | Known hashes match; sizes correct |
| 16 | Primitives | Brain: `NameParser` (movies, series conventions, hints) | Table tests over real-world names |
| 17 | Primitives | Brain: `Matcher` | Ambiguous cases return low confidence + reason |
| 18 | Primitives | Brain: `LanguageDetector` | Untagged and non-Unicode fixtures detected |
| 19 | Primitives | Brain: `SubtitleScorer` | Hash match wins; ranking tests |
| 20 | Primitives | Brain: `Suggester` | Rows and reasons for a fixture history |
| 21 | Primitives | Sync map: apply and export (hold vs slide) | Exact cue times in tests |
| 22 | Primitives | Job state: `job.json`, step markers | Resume after a simulated crash |
| 23 | CLI | Subcommands over the primitives | Each runs alone on fixtures |
| 24 | CLI | `ingest.sh` (plan + process), interactive match and duplicate prompts, `resolve`, `gc` | e2e: raw → library → catalog; a rerun changes nothing |
| 25 | API | Read endpoints | e2e against a built fixture library |
| 26 | API | Write endpoints: progress, subtitle choice, sync, export, style, requests | State persists across restarts |
| 27 | API | Media and image serving with ranges | Seeking works in a real browser |
| 28 | UI | Svelte shell, API client, profile picker | Smoke test passes |
| 29 | UI | Home, movie, series pages | Smoke tests pass |
| 30 | UI | Person, browse, search | Smoke tests pass |
| 31 | UI | Player: subtitle renderer, sync panel, style | Sync anchors and export work end to end |
| 32 | UI | Phone layout | Smoke tests at phone width |
| 33 | Refresh | `refresh` and `refresh.sh`, searches recorded in `lookups` | e2e: adding a language fills it in; a second run makes no network calls; a search that found nothing waits 30 days |
| 34 | Deferred encode | Ingest without video encodes: subtitle extraction and probing in ingest, remux/audio only when the video is already AV1, `place` moves the source in as is; `check` does not count titles waiting for their encode as problems; `queue` lists them | e2e: after `ingest.sh` an H.264 MKV is in the library and served, with its subtitles, `raw/` is empty and there is one copy |
| 35 | Deferred encode | `encode` on library titles, `encode_queue` order, `encode.sh` (`--limit`, `--hours`), verify, swap, delete the source, rebuild | e2e: the queue runs in order; Ctrl-C keeps the source; after an encode there is one AV1 file, `meta.json` updated, choices, sync and history kept |
| 36 | Deferred encode | API and UI: encode queue page, reorder, "encode next" | Browser test: a new order is saved and `encode.sh` follows it |
| 37 | Languages | Posters per metadata language (and without text) in `meta.json`, from ingest and `refresh` | e2e: `refresh` adds the Hebrew poster, resized; a second run fetches nothing |
| 38 | Languages | `catalog.db` keeps every language; the server picks per request; search in any language | e2e: two profiles see Heat in Hebrew and English, posters included, with field-by-field fallback |
| 39 | Languages | Metadata language per profile: `state.db`, API, profile settings, header switch, right-to-left text | Browser test: the switch shows English at once and the choice stays |
| 40 | Playback details | `audio`: the audio stopgap for waiting videos, from `ingest.sh` and `refresh.sh` | e2e: an H.264 file with Hindi then English AC-3 plays from `video.mp4` with English AAC 5.1 first, one copy, still queued; its encode keeps that audio |
| 41 | Playback details | Technical details: probe, `meta.json`, `catalog.db` and the API keep container, codecs, profile, colour (primaries, transfer, matrix, range, subsampling, HDR10 light levels), audio layout and sample rate; `refresh` probes older videos again; a collapsed "Technical details" section on the movie page, each value explained in a line | e2e: the API returns them before and after the encode; refresh probes an old `meta.json` once; browser test opens the section |
| 42 | Playback details | The player's info drawer, closed by default: title, facts, the episode's and the title's description, director, cast, technical details; one side panel at a time; `i` or Escape | Browser test: Info opens it with the cast and details, Audio & subtitles replaces it, Escape closes it |
| 43 | Interface languages | `languages.ui`/`default_ui`; a profile's interface language in `state.db` and the API; home rows and up-next reasons with kind and arguments | Unit: config validation; e2e: `GET /api/languages`, `PUT …/ui-language` (an unknown language is a 400) |
| 44 | Interface languages | Every screen's text from `lib/messages/<lang>.js` (English and Hebrew), numbers, dates and language names in the interface's language | Unit: both catalogs have every key, every key the screens use exists, every message renders |
| 46 | Admin | Language menu in the top bar: interface and titles, each applied at once | Browser tests: the menu changes the titles' language alone, and the interface's alone |
| 47 | Admin | A read-only admin page (`GET /api/admin`, an icon in the top bar): the filesystems the root's folders are on (mount, device, type, used, free), each folder's size and file count (measured in the background, kept a minute; Refresh measures again), the databases; the library in numbers (titles, episodes, people, watch time, encoded or waiting, codecs, resolutions, HDR, containers, subtitle and audio languages); jobs and the encode queue; version and setup (secrets masked) | e2e: sizes, one filesystem, counts, a masked key; browser test opens it |
| 45 | Interface languages | Right to left: logical CSS, mirrored arrows, the player's controls left to right; profile settings and the header's switch | Browser test: the switch makes the page Hebrew and right to left, a new load keeps it, the player's timeline stays left to right, profile settings set it back |
| 48 | Journeys | Brain: `JourneyMaker` with directors, actors and eras | Unit: a fixture library gives the expected journeys, groups, order and reasons; thin kinds are left out |
| 49 | Journeys | `journey_runs` in `state.db`; `GET /api/journeys` (and `?kind=`, `{id}`), `POST`/`DELETE …/start`; progress this time through | e2e: a start, a title watched after it counts and one before does not, Continue moves on, Start again clears, Leave forgets |
| 50 | Journeys | UI: Journeys in the navigation and tab bar; the Journeys page (continue strip, kinds), a kind's page (groups, cards), a journey page (Start/Continue, titles in order); breadcrumbs; English and Hebrew | Browser test: Journeys › Directors › a director, Start plays the first film, the strip shows it with the next one |
| 51 | Journeys | Franchises and topics: TMDB collection and keywords in `meta.json` and `catalog.db`, fetched at ingest and backfilled by `refresh`; their journeys | e2e: refresh adds a collection once; a collection journey and a keyword journey appear |
| 52 | Journeys | Box sets: the `raw/` folder a title came from, recorded at `place`; titles from one folder make a box set | e2e: three series ingested from one folder make a box set in folder order |
| 53 | Shelves | `FilmographyProvider` (TMDB person credits); `shelves` fetches directors' filmographies into `people/<nm>/filmography.json` and a card per missing title into `missing/`; from `ingest.sh` and `refresh.sh`; `filmographies` and `outside_titles` in `catalog.db` | e2e: a second run makes no network calls; a stale one (90 days) fetches again; `gc` trashes a card once its title is placed |
| 54 | Shelves | Brain: `ShelfMaker` (directors), stars, priority; `unwanted` in `state.db`; `GET /api/shelves` (and `{id}`, `missing`), `PUT`/`DELETE /api/unwanted/{id}` | Unit: thresholds, the 40 cap, stars and gold, priority order; e2e: placing the missing film completes the shelf, unwanted completes it too |
| 55 | Shelves | UI: Shelves in the navigation and tab bar (History becomes a top-bar icon); the Shelves page, a shelf, the shopping list with copy; English and Hebrew | Browser test: Shelves › Directors › a director shows a missing card, Don't want moves it down and the stars change |
| 56 | Shelves | `ListProvider` with IMDb's datasets; the lists in `lists/`, monthly; their shelves | e2e: a small fixture dataset makes the Top 250 and decade lists in the right order; a second run within the month downloads nothing |
| 57 | Shelves | Producers, franchises (TMDB collection, shared with task 51) and series seasons | e2e: a franchise shelf of 2 of 3; a series missing a season |
| 58 | Shelves | Actors (lead roles) | Unit and e2e: billing past three does not count |
| 59 | Ratings and trivia | Ratings: `ratings` in `state.db`, `PUT`/`DELETE /api/ratings/{id}`, `my_rating` in the views, Browse's filter and sort; ten stars on the movie and series pages, each episode, History and the player's end; English and Hebrew | e2e `TestAPIRatings`; browser test `TestUIRatings`: rate on the page, an episode, History, the end of a film; Browse narrows and sorts; the guest sees none |
| 60 | Ratings and trivia | Trivia: `TriviaProvider` (Wikidata facts and the Wikipedia article), `trivia` (from `ingest.sh`) and `refresh` into `meta.json`, `title_trivia` in `catalog.db`, `GET /api/titles/{id}/trivia`, "Trivia & background" on the movie and series pages; English and Hebrew | Unit: facts, money, the sections kept per language, busy and missing services. e2e `TestTrivia` with recorded answers: English and Hebrew, a second run asks nothing, the page shows facts and opens a section |
| 61 | Watch later | `watch_later` in `state.db`, `GET /api/later`, `PUT`/`DELETE /api/later/{id}`, `later` in title summaries and home; taken off when watched in full; the Watch later section (home row, page, nav and tab bar), a button on the movie and series pages and a bookmark on every title card; English and Hebrew | Unit `TestWatchLater` (state); e2e `TestAPIWatchLater`: per profile, a movie leaves at its end, a series when all its episodes are watched, the guest keeps none; browser `TestUILater`: add from a page and a card, home's row follows, the page's ✕, the phone's tab |
| 62 | Bios from Wikipedia | `BioProvider` (`wikidata`: Wikidata finds people's articles by IMDb id in batches, Wikipedia gives their leads); `bios` fills missing bios per metadata language, with their source, from `ingest.sh` and `refresh.sh`; the source in `catalog.db`, the API, and "From Wikipedia" under a bio on the person page and a person's shelf | Unit: the batch query, leads cut, a person without an article; e2e: `bios` gives Michael Mann his Hebrew bio from Wikipedia, a second run asks for nothing, the person page links the article |
| 63 | On-screen keyboard | `profiles.keyboard` in `state.db`, `PUT /api/profiles/{id}/keyboard`; the floating keyboard (layouts per language, number pad, drag), a button in every text field, the look drawer's choice; English and Hebrew | Unit `TestKeyboard` (state), `keyboard.test.js`; `web/TestTextFieldsHaveKeyboard`; e2e `TestAPIKeyboard`, browser `TestUIKeyboard`: types a search in English and Hebrew, Enter, a dragged place kept at the large size, on focus, a year from the number pad, a profile's name, none on a touch phone |
| 64 | Copy to a USB drive | `drives.roots` in the config; tools `drives` (drives and folders under the roots, no way out; the library's disk left out) and `filecopy` (a `.part` file, flushed, renamed); `subconv.WriteSRT`; `drivecopy` (names, room, the copy; one subtitle named as its video); `GET /api/drives`, `GET`/`POST /api/drives/folder`, `GET /api/copies/preview`, `POST`/`GET`/`DELETE /api/copies`; the dialog (names' language, subtitles ticked, folders) on the title pages and the player, the top bar's copies, the queue page's tab; English and Hebrew | Unit `drives`, `filecopy`, `drivecopy`, `TestWriteSRT`; e2e `TestAPICopyToDrive`: no way out of the roots, a new folder, the preview's names and default subtitle, a movie in its folder with its chosen Hebrew subtitle alone named as it and 1.5 s later, Hebrew names with two subtitles, a season by language, refusals; browser `TestUICopyToDrive`: names switched to English, one subtitle ticked, the copy, the player pauses for it, a season |
| 65 | Simple mode | Brain: `Programmer` with written themes, picks and rules | Unit: thirty weeks over a fixture library keep every rule; a plan made again is the same and leaves what is on; sequels wait |
| 66 | Simple mode | `programme_rows` in `state.db`; `openkino programme`, `programme.sh`, run by `ingest.sh` too | Unit `TestProgramme` (state); e2e `TestProgramme`: planned, kept, planned again after films were added; read against a real library |
| 67 | Simple mode | API: the mode per profile, the rows on, the big title, "Not for us"; without a programme `serve` plans the first | Unit `TestSimpleMode` (state); e2e `TestAPISimple`: the first rows planned by the server, the same when opened again; a title taken out leaves and is not planned, until let back in |
| 68 | Simple mode | UI: the mode switch, simple home, title page, navigation and search; English and Hebrew | Browser `TestUISimple`: a new profile opens in simple mode, plays from a row, finds a title by search, "Not for us" and back, switches to everything and back; a phone |

**Future phases** (not planned in detail yet)

- **Re-processing heavy steps.** A title is never re-encoded once in the library; to re-encode (new settings, an encoder fix), the admin moves it back to `raw/` (`redo`) and runs `ingest.sh`. To settle: how `encode` is told to run on a file that already meets the media spec, how the title keeps its id, subtitles and sync, and whether a new openkino version marks steps to run again.
- **Per-profile settings, the rest.** The metadata language (phase 7) and the interface language (phase 9) per profile are done. Still to bring under the same model (the config sets the default, a profile overrides it, choosing only among what the config prepares): the subtitle language, now remembered per browser. Encoding, providers and fetched languages stay in the config only.
- **More interface languages, and the server's messages translated.**

## Open questions & decision log

**Open questions**

None right now.

**Decision log**

| Date | Decision |
| --- | --- |
| 2026-12-16 | Simple mode: a small programme for the whole house, changed one row a week, is the default, and today's openkino is advanced mode. Its editor is written themes and rules, no AI for now (no key, no cost, nothing leaves the house); planned by `programme.sh`, by hand and from `ingest.sh` |
| 2026-11-22 | Name: openkino |
| 2026-11-22 | Movies and series; profiles without passwords; no parental controls |
| 2026-11-22 | AV1 only, MP4, AAC with source channels, 4K kept, HDR10 kept as is; Dolby Vision profile 5 → `failed/` |
| 2026-11-22 | Subtitles as separate WebVTT; images as JPEG |
| 2026-11-22 | IMDb ids as primary ids: titles `tt…`, episodes `tt…-s01e04`, people `nm…`. `ok-<hash>` fallback never changes; a later IMDb id is a mapping |
| 2026-11-22 | Every video folder has a self-contained `meta.json` (incl. source hash, release name, subtitle candidates) |
| 2026-11-22 | `state.db` holds all user state (choices, sync, style, progress, account usage); no `subs.json` |
| 2026-11-23 | Phase 0 review: keep `openkino config`; extra catalog tables `videos` and `search_docs`; subtitle choice per video (or series) and language with a confirmed flag; CLI on the standard library, no cobra/viper |
| 2026-11-23 | Phase 4 review: keep `GET /api/languages`; the subtitle language shown is per profile, the file in a language is shared; new sync anchors hold; system fonts |
| 2026-11-23 | Phase 1 review: HLG is kept as HLG (like HDR10); Dolby Vision 8.1/7 keep their HDR10 base layer; sync anchor times are in the subtitle's own timeline |
| 2026-11-23 | Phase 2 review: extra subcommands `jobs` (lists jobs; feeds ingest.sh and its summary) and `subs requests` (runs queued subtitle searches) |
| 2026-11-25 | After phase 10: `scan` sweeps raw/ folders left behind after placing (no job, no video) into trash/ |
| 2026-11-30 | Films on several CDs are joined by `scan` before anything else (lossless concat into MKV), and a CD1 the library took as a whole film is brought back to be joined |
| 2026-11-30 | Upgrading needs no command: every command keeps the managed scripts current, `serve` rebuilds an older catalog, new features fetch what they need in the next `ingest.sh`; no migration guides |
| 2026-11-30 | Shelves (phase 13): sets of titles the house can complete (directors, IMDb lists, producers, franchises, series seasons, actors last), with what is owned and what is missing, stars (half, complete, gold when encoded and subtitled) and a shopping list by priority; "don't want" is for the whole house; data fetched by a new admin step `shelves`, kept in `missing/` and `lists/`; History leaves the navigation for an icon in the top bar |
| 2026-11-30 | Series get their own page in the navigation (next to Browse): the series the profile is watching with a play button for the next episode, then all series with their progress; this takes back the 2026-11-24 decision that left Series out of the navigation |
| 2026-11-29 | Journeys (phase 12): runs of titles made by rules (directors, actors, eras; then franchises, topics, box sets) on their own page between Browse and People, by kind, then group, then journey; progress per profile counts from Start, so re-watching works |
| 2026-11-29 | Identify reads more names and settles more series: `1of6` and `S01.EP01` are episodes, a leading `BBC` is not the title, an `.nfo` title that is only the start of the file name gives way to the file's; a series no year tells apart is settled by its episode's title, else by the "of N" count |
| 2026-11-29 | Home: no resume banner (continue watching is a row); the home rows' order comes from a seed kept per profile, changed by the top bar's shuffle, instead of changing on every visit; the mouse wheel over the player turns the volume |
| 2026-12-03 | Ratings and trivia (phase 14): each profile rates movies, series and episodes 1 to 10 (on their pages, at the end of playback, in History) and Browse filters and sorts by it; the title page gets facts and background from Wikidata and Wikipedia |
| 2026-12-06 | Watch later (phase 15): each profile keeps a list of movies and series to watch, added from a title's page or any card's bookmark, shown as a home row and its own section; a title leaves once watched in full, or by its ✕ |
| 2026-12-06 | Bios from Wikipedia (phase 16): a person's bio missing in a metadata language comes from the lead of their Wikipedia article in it, found through Wikidata; nothing is machine translated (that may come later), and names stay as they are |
| 2026-12-02 | A list's cover is a mosaic of nine posters from across the whole list (a glimpse of all it holds), not a blur with its sign; journey and shelf names wrap to two or three lines instead of being cut |
| 2026-12-02 | A list shelf wears its own cover (its sign and name), never one film's poster, and its page says what the list is and links to its sources. Fixed: a decade's and a genre's lists weighed votes against a wrong mean and put little-known films first; lists made by older rules are made again at once |
| 2026-12-02 | More lists for Shelves: the best of 15 genres and the Top 50 miniseries from IMDb's datasets, and curated lists from Wikidata (Oscar winners and Best Picture nominees, Palme d'Or, Golden Lion, Golden Bear, the Criterion Collection, the National Film Registry). Golden Globes and BAFTA are left out: Wikidata lacks a third of their winners; AFI's lists, Sight & Sound and "1001 Movies" are not on it in a usable form |
| 2026-12-02 | The Journeys page leads with a journey picked for tonight and shows each kind as a band with a running film strip |
| 2026-12-02 | A visual pass: a logo, a two-tier top bar with the sections as big tabs, more space between a page's parts, hover and press feedback everywhere, and a loading bar |
| 2026-12-02 | A video opened to check something (a minute's look, a jump to the middle) no longer lands on Continue watching: it counts as started after five minutes really played, or a tenth of it; Continue watching cards can be removed by hand |
| 2026-11-26 | Chapters are kept in `meta.json`, not in the MP4 (where they are a text track that failed every encode of a source with chapters) |
| 2026-11-26 | A series chosen for one episode is chosen for the show's other episodes in the same `raw/` folder: asked once per show, not per episode |
| 2026-11-25 | Identify asks less and catches more: extras and temporary files are not titles; loose searches pool and drop leading words; an exact title and year is clear; a media server's id is checked against the file's length and year; the duplicate question shows both files |
| 2026-11-25 | A failed job takes its source out of raw/ into failed/<job>/raw/…; resolve puts it back. After ingest.sh, raw/ holds only what is still to ingest |
| 2026-11-25 | Once a title is placed, the rest of its raw/ folder goes to the trash whole, big non-video files (archives) included |
| 2026-11-24 | After phase 10: home shows a row per genre instead of the genre grid; Movies and Series leave the navigation (Browse filters by type); a People page browses actors, directors, writers and producers by photo with a letter bar |
| 2026-11-24 | After phase 10: identify searches more loosely when the name finds nothing (either kind, words dropped from the end); a series chosen for a file with no episode number asks for the episode |
| 2026-11-24 | After phase 10: `redo` puts a wrongly matched video back into `raw/` and erases every other trace of it (folder, jobs, its `state.db` rows); a bare leading number before a year starts a movie's title, not an episode. `encode.sh` goes video by video (its stopgap, then its encode). The queues page shows the subtitle searches too. Sideways rows: arrows and mouse drag, no scrollbar |
| 2026-11-24 | After phase 10: `ingest.sh` runs nothing slow: the audio stopgaps move to `encode.sh` (before its encodes; also out of `refresh.sh`), queued subtitle searches to a new `subs.sh` |
| 2026-11-24 | Phase 10, admin: a read-only admin page for storage, the library in numbers, jobs and setup, with no access control (like everything on the family LAN); a language menu in the top bar replaces the one-click switch |
| 2026-11-24 | Phase 9, interface languages: English and Hebrew, per profile (`languages.ui`, `default_ui`); right to left for Hebrew except the player's controls; one header switch for titles and interface; the server words nothing for the screens it can avoid (rows and reasons carry kind and arguments) |
| 2026-11-24 | Phase 8, playback details: a waiting video whose audio browsers cannot play gets an audio stopgap (video copied, AAC, original language first) from `ingest.sh` and `refresh.sh`; technical details with plain explanations on the title page and in the player's info drawer |
| 2026-11-23 | Phase 7, languages: posters per metadata language (and without text); every language in `catalog.db`, picked per request for the profile's metadata language (its choice, else `default_metadata`), field by field; profile settings and a header switch; the guest has its own choice |
| 2026-11-23 | Language defaults live under `languages:` in `openkino.yaml`: `default_subtitles` (was the top-level `subtitle_lang`, now refused with a hint) and `default_metadata` (the language shown first; the rest of `metadata` is the fallback); each is optional and defaults to the first of its list. Profiles will override them in the per-profile settings phase |
| 2026-11-23 | Phase 6, deferred encode: ingest places titles with their source as is; `encode.sh`, run by hand from a terminal, encodes them one at a time in the order people set in the UI; one copy at all times except during an encode; the replaced source is deleted, not trashed; remux/audio-only fixes stay in ingest |
| 2026-11-23 | Phase 5: `refresh.sh` brings library titles up to date with the config (metadata and subtitle languages only); searches that found nothing wait 30 days; re-encoding, per-profile settings and a multi-language UI are future phases |
| 2026-11-23 | Phase 3 review: extra endpoints `POST /api/profiles`, `GET /api/genres`, `GET /api/videos/{videoId}`, `PUT /api/audio/{videoId}` |
| 2026-11-22 | Providers: small Go interfaces, compiled in, priority + fallback chain; TMDB v3 first. No dynamic plugins |
| 2026-11-22 | Brains: every judgment is an interface returning decision, confidence and reason |
| 2026-11-22 | SQLite only, no ORM, sqlc; storage behind interfaces |
| 2026-11-22 | Subtitles are first-class; languages from config, language detected when untagged. Metadata languages: a separate list, English by default |
| 2026-11-22 | Subtitle choice and sync map per title, shared; subtitle style per profile; export bakes sync into the file |
| 2026-11-22 | Config files YAML, data files JSON; job state in `job.json`, outside the DB |
| 2026-11-22 | `ingest.sh` in bash, two phases (ask first, then process overnight), one job at a time, free space checked per job |
| 2026-11-22 | Duplicates: ask which to keep, with both versions' specs side by side |
| 2026-11-22 | Internet optional: admin CLI and UI subtitle search may use it; watching never needs it |
| 2026-11-22 | `gc` keeps trash 30 days; manual purge any time |
| 2026-11-22 | Single btrfs root, grown by adding disks |
| 2026-11-22 | Go static binary; Svelte 5 UI embedded |
| 2026-11-22 | Build bottom up: primitives → CLI → API → UI, e2e after every task |
| 2026-12-14 | Copy to a USB drive: a copy, never a move (the library keeps the title); only drives under `drives.roots`; per movie, series, season or episode, also from the player; each title in a folder of its own, named in a metadata language picked in the dialog; subtitles as SRT with their sync, picked in the dialog (only the one shown when watching, by default), one alone named as the video; in the background, one at a time, kept in memory |
