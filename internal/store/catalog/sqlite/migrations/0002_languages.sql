-- Every metadata language of a title, an episode and a person, so the
-- server can show each profile its language. The columns in titles,
-- episodes and people keep the default language's text.
CREATE TABLE title_langs (
    title_id TEXT NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    language TEXT NOT NULL,                   -- ISO 639-1, or xx: a poster without text
    title    TEXT NOT NULL DEFAULT '',
    overview TEXT NOT NULL DEFAULT '',
    poster   TEXT NOT NULL DEFAULT '',        -- file name in the title's folder
    PRIMARY KEY (title_id, language)
) STRICT, WITHOUT ROWID;

CREATE TABLE episode_langs (
    episode_id TEXT NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    language   TEXT NOT NULL,
    title      TEXT NOT NULL DEFAULT '',
    overview   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (episode_id, language)
) STRICT, WITHOUT ROWID;

CREATE TABLE person_bios (
    person_id TEXT NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    language  TEXT NOT NULL,
    bio       TEXT NOT NULL,
    PRIMARY KEY (person_id, language)
) STRICT, WITHOUT ROWID;
