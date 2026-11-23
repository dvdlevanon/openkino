-- catalog.db: everything here is derived from library/, people/ and
-- companies/ and can be rebuilt at any time. Ids are IMDb ids (tt…, nm…),
-- ok-<hash> when there is none, tmdb-<n> for companies. Times are Unix
-- seconds (UTC). Paths are relative to the drive root.

-- Movies and series.
CREATE TABLE titles (
    id             TEXT    PRIMARY KEY,
    kind           TEXT    NOT NULL CHECK (kind IN ('movie', 'series')),
    slug           TEXT    NOT NULL UNIQUE,
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    year           INTEGER,
    runtime_min    INTEGER,
    overview       TEXT    NOT NULL DEFAULT '',
    folder         TEXT    NOT NULL UNIQUE,
    added_at       INTEGER NOT NULL,
    poster         TEXT,                        -- file name in the folder, NULL if none
    backdrop       TEXT,
    tmdb_id        INTEGER
) STRICT;
CREATE INDEX titles_kind_year ON titles (kind, year);
CREATE INDEX titles_added_at ON titles (added_at);

-- Episodes of a series. Id: <series id>-s01e04.
CREATE TABLE episodes (
    id          TEXT    PRIMARY KEY,
    series_id   TEXT    NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    season      INTEGER NOT NULL CHECK (season >= 0),
    number      INTEGER NOT NULL CHECK (number >= 1),
    title       TEXT    NOT NULL DEFAULT '',
    overview    TEXT    NOT NULL DEFAULT '',
    runtime_min INTEGER,
    folder      TEXT    NOT NULL UNIQUE,
    still       TEXT,
    imdb_id     TEXT,                           -- the episode's own IMDb id, an extra field only
    tmdb_id     INTEGER,
    UNIQUE (series_id, season, number)
) STRICT;

-- One playable file: a movie, or an episode. Its id is the movie's or the
-- episode's id, so state.db can refer to it across rebuilds.
CREATE TABLE videos (
    id          TEXT    PRIMARY KEY,
    title_id    TEXT    NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    episode_id  TEXT    UNIQUE REFERENCES episodes (id) ON DELETE CASCADE,
    file        TEXT    NOT NULL UNIQUE,        -- e.g. library/movies/heat-1995-tt0113277/video.mp4
    duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    hdr         TEXT    NOT NULL CHECK (hdr IN ('sdr', 'hdr10', 'hlg')),
    size_bytes  INTEGER NOT NULL,
    CHECK ((episode_id IS NULL) = (id = title_id))
) STRICT;
CREATE INDEX videos_title ON videos (title_id);

CREATE TABLE genres (
    id   TEXT PRIMARY KEY,                      -- slug of the English name, e.g. science-fiction
    name TEXT NOT NULL
) STRICT;

CREATE TABLE title_genres (
    title_id TEXT NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    genre_id TEXT NOT NULL REFERENCES genres (id),
    PRIMARY KEY (title_id, genre_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX title_genres_genre ON title_genres (genre_id);

CREATE TABLE people (
    id      TEXT PRIMARY KEY,
    name    TEXT NOT NULL,
    bio     TEXT NOT NULL DEFAULT '',
    photo   TEXT,                               -- file name in people/<id>/, NULL if none
    tmdb_id INTEGER
) STRICT;

CREATE TABLE credits (
    title_id      TEXT    NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    person_id     TEXT    NOT NULL REFERENCES people (id),
    role          TEXT    NOT NULL CHECK (role IN ('actor', 'director', 'producer', 'writer')),
    character     TEXT    NOT NULL DEFAULT '',
    billing_order INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (title_id, person_id, role, character)
) STRICT, WITHOUT ROWID;
CREATE INDEX credits_person ON credits (person_id, role);

CREATE TABLE companies (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    logo TEXT                                   -- file name in companies/<id>/, NULL if none
) STRICT;

CREATE TABLE title_companies (
    title_id   TEXT NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    company_id TEXT NOT NULL REFERENCES companies (id),
    PRIMARY KEY (title_id, company_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX title_companies_company ON title_companies (company_id);

CREATE TABLE audio_tracks (
    video_id TEXT    NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    idx      INTEGER NOT NULL CHECK (idx >= 0), -- order among the file's audio streams
    language TEXT    NOT NULL DEFAULT '',       -- ISO 639-1, '' if unknown
    label    TEXT    NOT NULL DEFAULT '',
    channels INTEGER NOT NULL CHECK (channels >= 1),
    PRIMARY KEY (video_id, idx)
) STRICT, WITHOUT ROWID;

-- Subtitle candidates per video, ranked by subs pick.
CREATE TABLE subtitles (
    video_id  TEXT NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    file      TEXT NOT NULL,                    -- subs/<lang>.<source-id>.vtt, relative to the video's folder
    language  TEXT NOT NULL,
    source    TEXT NOT NULL CHECK (source IN ('embedded', 'loose', 'opensubtitles')),
    source_id TEXT NOT NULL,
    score     REAL NOT NULL DEFAULT 0,
    PRIMARY KEY (video_id, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX subtitles_language ON subtitles (language, video_id);

-- ok- ids for which an IMDb id turned up later. The ok- id stays the key.
CREATE TABLE id_mappings (
    ok_id   TEXT PRIMARY KEY CHECK (ok_id LIKE 'ok-%'),
    imdb_id TEXT NOT NULL UNIQUE
) STRICT;

-- Full-text search over titles, people and companies: search_docs holds one
-- row per searchable thing (indexed by kind and id, so it can be replaced
-- cheaply) and triggers keep the FTS5 index "search" in sync with it.
CREATE TABLE search_docs (
    id     INTEGER PRIMARY KEY,
    kind   TEXT    NOT NULL CHECK (kind IN ('title', 'person', 'company')),
    ref_id TEXT    NOT NULL,
    name   TEXT    NOT NULL,
    alt    TEXT    NOT NULL DEFAULT '',          -- original title and other names
    UNIQUE (kind, ref_id)
) STRICT;

-- One indexed column, so a query can name it ("search.body MATCH ?") and
-- still cover every name.
CREATE VIRTUAL TABLE search USING fts5 (
    body,
    content = '',
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '2 3'
);

CREATE TRIGGER search_docs_ai AFTER INSERT ON search_docs BEGIN
    INSERT INTO search (rowid, body) VALUES (new.id, new.name || ' ' || new.alt);
END;
CREATE TRIGGER search_docs_ad AFTER DELETE ON search_docs BEGIN
    INSERT INTO search (search, rowid, body) VALUES ('delete', old.id, old.name || ' ' || old.alt);
END;
CREATE TRIGGER search_docs_au AFTER UPDATE ON search_docs BEGIN
    INSERT INTO search (search, rowid, body) VALUES ('delete', old.id, old.name || ' ' || old.alt);
    INSERT INTO search (rowid, body) VALUES (new.id, new.name || ' ' || new.alt);
END;
