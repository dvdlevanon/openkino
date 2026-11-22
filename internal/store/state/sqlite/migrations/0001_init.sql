-- state.db: everything people did. Never rebuilt; back it up. Video and
-- title ids are catalog ids (IMDb or ok-), which survive catalog rebuilds,
-- so they are plain text here, not foreign keys. Times are Unix seconds (UTC).

CREATE TABLE profiles (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL UNIQUE CHECK (name <> ''),
    color        TEXT    NOT NULL DEFAULT '#e50914',
    keep_history INTEGER NOT NULL DEFAULT 1 CHECK (keep_history IN (0, 1)),
    -- Subtitle style, per profile.
    sub_size     INTEGER NOT NULL DEFAULT 100 CHECK (sub_size BETWEEN 50 AND 300),   -- percent of the default size
    sub_color    TEXT    NOT NULL DEFAULT '#ffffff',
    sub_outline  INTEGER NOT NULL DEFAULT 2 CHECK (sub_outline BETWEEN 0 AND 10),    -- outline width in px
    sub_font     TEXT    NOT NULL DEFAULT 'sans-serif',
    created_at   INTEGER NOT NULL
) STRICT;

-- The guest keeps no history.
INSERT INTO profiles (name, color, keep_history, created_at) VALUES ('Guest', '#808080', 0, 0);

CREATE TABLE progress (
    profile_id  INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    video_id    TEXT    NOT NULL,
    position_ms INTEGER NOT NULL CHECK (position_ms >= 0),
    duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
    watched     INTEGER NOT NULL DEFAULT 0 CHECK (watched IN (0, 1)),
    updated_at  INTEGER NOT NULL,
    PRIMARY KEY (profile_id, video_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX progress_recent ON progress (profile_id, updated_at DESC);

-- Chosen subtitle per video (or per series, as the default for its
-- episodes) and language, shared by all profiles. subs pick suggests one
-- (confirmed = 0); a person's choice in the UI confirms it (confirmed = 1)
-- and is never overwritten by a suggestion.
CREATE TABLE subtitle_choice (
    target_id  TEXT    NOT NULL,                -- video id, or series id for the series default
    scope      TEXT    NOT NULL CHECK (scope IN ('video', 'series')),
    language   TEXT    NOT NULL,
    file       TEXT    NOT NULL,                -- subs/<lang>.<source-id>.vtt, relative to the video folder
    confirmed  INTEGER NOT NULL DEFAULT 0 CHECK (confirmed IN (0, 1)),
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (target_id, language)
) STRICT, WITHOUT ROWID;

-- Sync map: anchors per video and subtitle file, shared by all profiles.
-- From each anchor on, the offset either holds until the next anchor or
-- slides linearly to the next anchor's offset.
CREATE TABLE subtitle_sync (
    video_id  TEXT    NOT NULL,
    file      TEXT    NOT NULL,
    at_ms     INTEGER NOT NULL CHECK (at_ms >= 0),
    offset_ms INTEGER NOT NULL,
    mode      TEXT    NOT NULL CHECK (mode IN ('hold', 'slide')),
    PRIMARY KEY (video_id, file, at_ms)
) STRICT, WITHOUT ROWID;

CREATE TABLE audio_choice (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    video_id   TEXT    NOT NULL,
    track_idx  INTEGER NOT NULL CHECK (track_idx >= 0),
    PRIMARY KEY (profile_id, video_id)
) STRICT, WITHOUT ROWID;

-- "Find more" subtitle requests from the UI: done live when online,
-- otherwise queued for the next ingest.sh run.
CREATE TABLE subtitle_requests (
    id           INTEGER PRIMARY KEY,
    video_id     TEXT    NOT NULL,
    language     TEXT    NOT NULL,
    status       TEXT    NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed')),
    message      TEXT    NOT NULL DEFAULT '',
    requested_at INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX subtitle_requests_status ON subtitle_requests (status, requested_at);

-- OpenSubtitles downloads per account per UTC day, shared by CLI and server.
CREATE TABLE subtitle_account_usage (
    account   TEXT    NOT NULL,                 -- the account's username
    day       TEXT    NOT NULL,                 -- YYYY-MM-DD, UTC
    downloads INTEGER NOT NULL CHECK (downloads >= 0),
    PRIMARY KEY (account, day)
) STRICT, WITHOUT ROWID;
